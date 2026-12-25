import AppKit
import Observation
import TodoCore
import WebKit

/// The install and its server, for the menus and Settings: the result of `todo status --json`, refreshed on a
/// timer and after every action.
@MainActor
@Observable
final class AppState {
    static let shared = AppState()

    private(set) var status: InstallStatus? {
        didSet { ListStore.shared.statusChanged(status) }
    }
    /// The last action's result, shown in the window that started it.
    private(set) var message: String?
    var settingsTab: SettingsTab = .general
    private(set) var lastError: String?
    private(set) var busy = false
    private(set) var service: ServerService.State = .unavailable

    @ObservationIgnored private var timer: Timer?
    /// The launchd service was registered, or tried to be, in this launch.
    @ObservationIgnored private var serviceMatched = false
    /// Server versions this launch already tried to replace, so a server
    /// that keeps coming back as another version isn't restarted in a loop.
    @ObservationIgnored private var replacedVersions: Set<String> = []
    @ObservationIgnored private var lastStartAttempt: Date?
    /// When the user stopped the server, so keepServerCurrent leaves it
    /// stopped. Cleared by Start Server, or when a status check begun after
    /// the stop sees it running (an agent started it).
    @ObservationIgnored private var userStoppedAt: Date?

    private init() {}

    /// Begins watching the install; called once at launch.
    func start() {
        guard timer == nil else { return }
        Task { await refresh() }
        // Cheap (one short process), and keeps the menu-bar icon honest if
        // the server stops while the menu is closed.
        timer = Timer.scheduledTimer(withTimeInterval: 15, repeats: true) { [weak self] _ in
            Task { @MainActor in await self?.refresh() }
        }
    }

    var problem: String? {
        if let lastError { return lastError }
        if service == .needsApproval { return "The server is turned off in Login Items" }
        return status?.problem
    }

    var statusLine: String {
        guard let s = status else { return lastError == nil ? "Checking…" : "Not available" }
        let state = s.running ? "Running" : "Stopped"
        let version = s.serverVersion.map { " · v\($0)" } ?? ""
        return "\(state) · \(s.place == .online ? "online list" : "on this Mac")\(version)"
    }

    func refresh() async {
        guard !switching else { return }  // the server is away for a moment
        service = ServerService.state
        let began = Date()
        do {
            status = try await TodoCLI.status()
            lastError = nil
        } catch {
            lastError = error.localizedDescription
            ListStore.shared.statusFailed(error.localizedDescription)
            return
        }
        if let s = status, s.running, let stopped = userStoppedAt, began > stopped {
            userStoppedAt = nil
        }
        if !serviceMatched {
            await matchService()
        } else if let s = status {
            await keepServerCurrent(s)
        }
    }

    /// The launchd service runs the server. Runs once, at launch.
    private func matchService() async {
        serviceMatched = true
        guard ServerService.state != .unavailable else { return }
        do {
            if ServerService.isStale {
                // Registered by another build: launchd won't start it.
                try await ServerService.unregister()
            }
            if ServerService.state == .off {
                // Free the port first: if another server (say, from an
                // older `todo` on the PATH) holds it, launchd's first run
                // exits at once and launchd holds the next start back.
                _ = try? await TodoCLI.run(["server", "stop"])
                try ServerService.register()
            }
        } catch {
            lastError = "Couldn't start the server service: \(error.localizedDescription)"
        }
        service = ServerService.state
        if let s = try? await TodoCLI.status() { status = s }
        if let s = status { await keepServerCurrent(s) }
    }

    /// After an app update the old server keeps running until replaced; a
    /// server started outside the service (an older `todo` on the PATH) can
    /// also hold the port. `todo server restart` stops whichever it is and
    /// starts the bundled version through launchd.
    private func keepServerCurrent(_ s: InstallStatus) async {
        guard service == .on else { return }
        let args: [String]
        if s.running, let running = s.serverVersion, running != s.version,
           !replacedVersions.contains(running) {
            replacedVersions.insert(running)
            args = ["server", "restart"]
        } else if !s.running, userStoppedAt == nil, lastStartAttempt.map({ -$0.timeIntervalSinceNow > 60 }) ?? true {
            // launchd restarts crashes by itself; this covers a clean stop
            // the user didn't ask for here.
            lastStartAttempt = Date()
            args = ["server", "start"]
        } else {
            return
        }
        // Not perform(): it calls refresh(), which would come back here.
        busy = true
        defer { busy = false }
        do {
            _ = try await TodoCLI.run(args)
            status = try await TodoCLI.status()
        } catch {
            lastError = error.localizedDescription
            await reregisterOnce()
        }
    }

    @ObservationIgnored private var reregistered = false

    /// The service looks enabled but launchd can't start it (say, the app
    /// was replaced while running): register it again, once per launch.
    private func reregisterOnce() async {
        guard !reregistered, service == .on else { return }
        reregistered = true
        do {
            try await ServerService.unregister()
            _ = try? await TodoCLI.run(["server", "stop"])
            try ServerService.register()
            _ = try await TodoCLI.run(["server", "start"])
            status = try await TodoCLI.status()
            lastError = nil
        } catch {
            lastError = "Couldn't restart the server service: \(error.localizedDescription)"
        }
        service = ServerService.state
    }

    func allowInLoginItems() {
        ServerService.openLoginItemsSettings()
    }

    /// True (with an explanation) in a copy that must leave this alone.
    private func refusedSideBySide() -> Bool {
        if Instance.isSideBySide { lastError = Instance.explanation }
        return Instance.isSideBySide
    }

    /// Adds or removes the To-do for AI bridge in an agent's config.
    func setAgent(_ agent: AgentStatus, enabled: Bool) async {
        guard !refusedSideBySide() else { return }
        await perform(enabled ? ["setup", agent.agent] : ["setup", "--remove", agent.agent])
    }

    /// Sets up these agents. Named one by one, not `todo setup all`, which
    /// would also rewrite one the person pointed at a server URL on purpose.
    func setUp(_ agents: [AgentStatus]) async {
        guard !refusedSideBySide() else { return }
        await perform(["setup"] + agents.map(\.agent))
        if lastError == nil { message = "Agents set up." }
    }

    // MARK: Server (Q4: Quit leaves it running; stopping is separate)

    func stopServer() async {
        // Until the stop is done, no refresh may clear it.
        userStoppedAt = .distantFuture
        await perform(["server", "stop"])
        // If the stop failed, the next refresh sees it running and clears it.
        userStoppedAt = Date()
    }

    func startServer() async {
        userStoppedAt = nil
        lastStartAttempt = Date()
        if Instance.isSideBySide {
            await perform { try await TodoCLI.startOwnServer() }
        } else {
            await perform(["server", "start"])
        }
    }

    func restartServer() async {
        if Instance.isSideBySide {
            await stopServer()
            await startServer()
        } else {
            await perform(["server", "restart"])
        }
    }

    // MARK: Where the list is kept

    /// True while the server moves to another list; status checks and the
    /// list window wait until it is done.
    @ObservationIgnored private var switching = false

    var place: ListPlace { status?.place ?? .thisMac }

    /// Looks at a list without changing anything. No target: the one on
    /// this Mac, or the saved online one.
    func testDatabase(_ place: ListPlace, _ target: DatabaseTarget? = nil) async -> Result<DatabaseAnswer, DatabaseProblem> {
        await database(["config", "test", "database", place == .online ? "online" : "local"], target)
    }

    /// Moves to the list on this Mac or to an online one. `todo` tests it
    /// first, restarts the server, and goes back if the list doesn't open.
    /// It refuses while changes made here aren't online, unless told to leave
    /// them: they stay on this Mac and are sent when that list is used again.
    func useDatabase(_ place: ListPlace, _ target: DatabaseTarget? = nil, leaveUnsent: Bool = false, upgrade: Bool = false) async -> Result<DatabaseAnswer, DatabaseProblem> {
        busy = true
        switching = true
        userStoppedAt = nil
        message = nil
        ListStore.shared.pause()
        let result = await database(["config", "set", "database", place == .online ? "online" : "local"] + (leaveUnsent ? ["--leave-unsent"] : []) + (upgrade ? ["--upgrade"] : []), target)
        switching = false
        await refresh()
        ListStore.shared.resume()
        busy = false
        return result
    }

    /// An empty list on this Mac in place of the one before (`todo reset`).
    /// An online list isn't deleted, only its address. Returns what went
    /// wrong, if anything. It refuses while changes made here aren't online,
    /// unless told to discard them.
    func startFresh(discardUnsent: Bool = false) async -> DatabaseProblem? {
        busy = true
        switching = true
        userStoppedAt = nil
        message = nil
        ListStore.shared.pause()
        var failure: DatabaseProblem?
        if case .failure(let p) = await database(["reset", "--yes"] + (discardUnsent ? ["--discard-unsent"] : []), nil) { failure = p }
        switching = false
        await refresh()
        ListStore.shared.resume()
        busy = false
        return failure
    }

    /// Counts the to-dos in the list in use that another one doesn't have.
    func countNew(for place: ListPlace, _ target: DatabaseTarget? = nil) async -> Result<DatabaseAnswer, DatabaseProblem> {
        await database(["copy", "--to", place == .online ? "online" : "local", "--dry-run"], target)
    }

    /// Copies to-dos into the list in use, or only counts them.
    func copyList(from place: ListPlace, _ target: DatabaseTarget? = nil, dryRun: Bool) async -> Result<DatabaseAnswer, DatabaseProblem> {
        if !dryRun { busy = true }
        let result = await database(["copy", "--from", place == .online ? "online" : "local"] + (dryRun ? ["--dry-run"] : []), target)
        if !dryRun {
            busy = false
            if case .success = result {
                ListStore.shared.pause()
                ListStore.shared.resume()
            }
        }
        return result
    }

    private func database(_ args: [String], _ target: DatabaseTarget?) async -> Result<DatabaseAnswer, DatabaseProblem> {
        let dec = JSONDecoder()
        dec.keyDecodingStrategy = .convertFromSnakeCase
        do {
            let out = try await TodoCLI.run(args + (target == nil ? [] : ["--stdin"]) + ["--json"], input: target?.json)
            return .success(try dec.decode(DatabaseAnswer.self, from: out))
        } catch let f as TodoCLI.Failure {
            return .failure((try? dec.decode(DatabaseProblem.self, from: f.output)) ?? DatabaseProblem(message: f.message))
        } catch {
            return .failure(DatabaseProblem(message: error.localizedDescription))
        }
    }

    // MARK: Command-line tool (D4)

    /// Links `todo` into /usr/local/bin (admin prompt), or into ~/.local/bin
    /// if the user declines, then points set-up agents at the link.
    func installCommandLineTool() async {
        guard !refusedSideBySide() else { return }
        busy = true
        defer { busy = false }
        message = nil
        var failure: String?
        do {
            do {
                try await TodoCLI.linkInUsrLocalBin()
                _ = try await TodoCLI.run(["cli", "install"])
                message = "Installed: run todo in any new terminal."
            } catch is TodoCLI.Cancelled {
                _ = try await TodoCLI.run(["cli", "install", "--user"])
                message = "No admin password, so todo went into ~/.local/bin and ~/.zprofile adds it to the PATH. Open a new terminal to use it."
            }
        } catch {
            failure = error.localizedDescription
            NSSound.beep()
        }
        await refresh()
        if let failure { lastError = failure }
    }

    // MARK: Uninstall (B4)

    /// Sends what isn't online yet. Says what is left and would be lost with
    /// the data on this Mac, or nil.
    func unsentWarning() async -> String? {
        struct Answer: Decodable { var message: String? }
        busy = true
        defer { busy = false }
        guard let out = try? await TodoCLI.run(["sync", "--json"]) else { return nil }  // `todo uninstall` checks again
        return (try? JSONDecoder().decode(Answer.self, from: out))?.message
    }

    /// What uninstall() did: the lines `todo uninstall` printed, and the
    /// problems that kept it from finishing, if any.
    struct UninstallResult {
        var done: [String] = []
        var problems: [String] = []
    }

    /// Stops the server service, then runs `todo uninstall`: removes the
    /// agent entries, the CLI links and the ~/.zprofile line it added, and
    /// with deleteData the items, settings and logs. The app itself is moved
    /// to the Trash afterwards by the caller (finishUninstall).
    func uninstall(deleteData: Bool, discardUnsent: Bool = false) async -> UninstallResult {
        guard !Instance.isSideBySide else { return UninstallResult(problems: [Instance.explanation]) }
        busy = true
        defer { busy = false }
        timer?.invalidate()
        var result = UninstallResult()

        // First, so launchd doesn't start the server again while (or after)
        // `todo uninstall` stops it and maybe deletes its data.
        do {
            try await ServerService.unregister()
        } catch {
            result.problems.append("Couldn't remove the server from Login Items: \(error.localizedDescription)")
        }
        do {
            try await LoginItem.shared.remove()
        } catch {
            result.problems.append("Couldn't remove the app from Login Items: \(error.localizedDescription)")
        }

        // Needs an admin password on most Macs, which `todo` can't ask for.
        do {
            if try await TodoCLI.unlinkFromUsrLocalBin() { result.done.append("removed /usr/local/bin/todo") }
        } catch is TodoCLI.Cancelled {
            result.problems.append("/usr/local/bin/todo was kept (no admin password). Remove it with: sudo rm /usr/local/bin/todo")
        } catch {
            result.problems.append("/usr/local/bin/todo: \(error.localizedDescription)")
        }

        var args = ["uninstall"]
        if deleteData { args += ["--delete-data", "--yes"] }
        if discardUnsent { args.append("--discard-unsent") }
        do {
            let out = try await TodoCLI.run(args)
            result.done += Self.lines(out)
        } catch {
            // `todo uninstall` reports each problem on its own line.
            let lines = error.localizedDescription.split(separator: "\n")
                .map { $0.trimmingCharacters(in: .whitespaces) }
                .filter { !$0.isEmpty && !$0.hasPrefix("finished with problems") }
            result.problems += lines.isEmpty ? [error.localizedDescription] : lines
        }
        return result
    }

    private static func lines(_ data: Data) -> [String] {
        String(decoding: data, as: UTF8.self).split(separator: "\n").map {
            $0.trimmingCharacters(in: .whitespaces).replacingOccurrences(of: "✓  ", with: "")
        }.filter { !$0.isEmpty }
    }

    /// Forgets the app's own settings and web data, moves the app to the
    /// Trash and quits.
    func finishUninstall() async {
        guard !Instance.isSideBySide else { return Self.quitFromSheet() }
        await Self.removeWebData()
        if let id = Bundle.main.bundleIdentifier {
            UserDefaults.standard.removePersistentDomain(forName: id)
        }
        let app = Bundle.main.bundleURL
        if app.pathExtension == "app" {
            _ = try? await NSWorkspace.shared.recycle([app])
        }
        Self.quitFromSheet()
    }

    /// Quits while a sheet is open. AppKit ignores terminate then, unless
    /// the sheet says it may.
    static func quitFromSheet() {
        for window in NSApp.windows { window.preventsApplicationTerminationWhenModal = false }
        NSApp.terminate(nil)
    }

    /// Up to 0.2 the list was a web view; its cookies and caches may still
    /// be on this Mac.
    private static func removeWebData() async {
        await WKWebsiteDataStore.default().removeData(
            ofTypes: WKWebsiteDataStore.allWebsiteDataTypes(), modifiedSince: .distantPast)
    }

    func clearMessage() { message = nil }

    func note(_ text: String, appending: Bool = false) {
        if appending, let m = message, !m.contains(text) { message = m + " " + text } else { message = text }
    }

    private func perform(_ args: [String]) async {
        await perform { _ = try await TodoCLI.run(args) }
    }

    private func perform(_ action: () async throws -> Void) async {
        busy = true
        defer { busy = false }
        message = nil
        var failure: String?
        do {
            try await action()
        } catch {
            failure = error.localizedDescription
            NSSound.beep()
        }
        await refresh()
        // After refresh(), which clears errors when status works.
        if let failure { lastError = failure }
    }
}
