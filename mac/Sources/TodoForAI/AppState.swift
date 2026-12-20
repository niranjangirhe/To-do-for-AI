import AppKit
import Observation

/// What the menu shows: the result of `todo status --json`, refreshed on a
/// timer and after every action.
@MainActor
@Observable
final class AppState {
    private(set) var status: InstallStatus?
    private(set) var lastError: String?
    private(set) var busy = false

    @ObservationIgnored private var timer: Timer?

    init() {
        Task { await refresh() }
        // Cheap (one short process), and keeps the menu-bar icon honest if
        // the server stops while the menu is closed.
        timer = Timer.scheduledTimer(withTimeInterval: 15, repeats: true) { [weak self] _ in
            Task { @MainActor in await self?.refresh() }
        }
    }

    var problem: String? { lastError ?? status?.problem }

    var statusLine: String {
        guard let s = status else { return lastError == nil ? "Checking…" : "Not available" }
        let state = s.running ? "Running" : (s.mode == "remote" ? "Not reachable" : "Stopped")
        let version = s.serverVersion.map { " · v\($0)" } ?? ""
        return "\(state) · \(s.mode)\(version)"
    }

    func refresh() async {
        do {
            status = try await TodoCLI.status()
            lastError = nil
        } catch {
            lastError = error.localizedDescription
        }
    }

    /// Adds or removes the To-do for AI bridge in an agent's config.
    func setAgent(_ agent: AgentStatus, enabled: Bool) async {
        await perform(enabled ? ["setup", agent.agent] : ["setup", "--remove", agent.agent])
    }

    private func perform(_ args: [String]) async {
        busy = true
        defer { busy = false }
        do {
            _ = try await TodoCLI.run(args)
            lastError = nil
        } catch {
            lastError = error.localizedDescription
            NSSound.beep()
        }
        await refresh()
    }
}
