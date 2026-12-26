import Foundation
import TodoCore

/// A copy run with its own data folder (FETCHUP_HOME), as in testing.
/// The launchd service, login items, the todo command, agent configs and
/// updates belong to the installed app, so such a copy leaves them alone.
enum Instance {
    /// Its data folder, or "". TODO_FOR_AI_HOME is the name before 0.6.
    static let home: String = {
        let env = ProcessInfo.processInfo.environment
        return ["FETCHUP_HOME", "TODO_FOR_AI_HOME"].compactMap { env[$0] }.first { !$0.isEmpty } ?? ""
    }()
    static let isSideBySide = !home.isEmpty

    static let explanation = "This copy runs with its own data folder (FETCHUP_HOME), so agents, Login Items, the todo command and updates are left alone."

    static func refuseIfSideBySide() throws {
        if isSideBySide { throw TodoCLI.Failure(message: explanation) }
    }
}

/// Runs the bundled `todo` binary. The app keeps no logic of its own for
/// agents, config or the server: it calls `todo` commands, which the CLI and
/// the Windows app share (docs/MAC-APP-PLAN.md D1).
enum TodoCLI {
    struct Failure: LocalizedError {
        let message: String
        /// What it printed on standard output, e.g. a problem as JSON.
        var output = Data()
        var errorDescription: String? { message }
    }

    /// The `todo` binary: next to the app's executable in the bundle
    /// (Contents/MacOS/todo). For development, TODO_BIN overrides it, and
    /// ~/.local/bin/todo (`make install`) is the fallback.
    static var binary: URL? {
        let fm = FileManager.default
        if let env = ProcessInfo.processInfo.environment["TODO_BIN"], fm.isExecutableFile(atPath: env) {
            return URL(fileURLWithPath: env)
        }
        if let url = Bundle.main.url(forAuxiliaryExecutable: "todo"), fm.isExecutableFile(atPath: url.path) {
            return url
        }
        let dev = fm.homeDirectoryForCurrentUser.appendingPathComponent(".local/bin/todo")
        return fm.isExecutableFile(atPath: dev.path) ? dev : nil
    }

    /// Runs `todo args…` off the main thread and returns stdout. A non-zero
    /// exit throws with the command's error message. `input` goes to
    /// standard input (secrets go there, not in the arguments).
    static func run(_ args: [String], input: String? = nil) async throws -> Data {
        guard let bin = binary else {
            throw Failure(message: "The todo program is missing from the app. Reinstall Fetchup.")
        }
        return try await exec(bin, args, input: input)
    }

    static func exec(_ program: URL, _ args: [String], input: String? = nil) async throws -> Data {
        try await Task.detached(priority: .userInitiated) {
            let p = Process()
            p.executableURL = program
            p.arguments = args
            let out = Pipe(), err = Pipe()
            p.standardOutput = out
            p.standardError = err
            let inPipe = input.map { _ in Pipe() }
            p.standardInput = inPipe ?? FileHandle.nullDevice
            try p.run()
            if let inPipe, let input {
                inPipe.fileHandleForWriting.write(Data((input + "\n").utf8))
                try? inPipe.fileHandleForWriting.close()
            }
            // Outputs are small, so reading one pipe after the other is fine.
            let data = out.fileHandleForReading.readDataToEndOfFile()
            let errData = err.fileHandleForReading.readDataToEndOfFile()
            p.waitUntilExit()
            guard p.terminationStatus == 0 else {
                let msg = String(decoding: errData.isEmpty ? data : errData, as: UTF8.self)
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                    .replacingOccurrences(of: "todo: ", with: "")
                throw Failure(message: msg.isEmpty ? "\(program.lastPathComponent) \(args.first ?? "") failed" : msg, output: data)
            }
            return data
        }.value
    }

    /// Starts this copy's own server. Only for a side-by-side copy: there
    /// `todo server start` and `restart` would act on the launchd service of
    /// the installed app. The server keeps running after the app quits.
    static func startOwnServer() async throws {
        guard Instance.isSideBySide else { throw Failure(message: "Only for a side-by-side copy.") }
        guard let bin = binary else {
            throw Failure(message: "The todo program is missing from the app. Reinstall Fetchup.")
        }
        let p = Process()
        p.executableURL = bin
        p.arguments = ["serve", "--quiet"]
        p.standardInput = FileHandle.nullDevice
        p.standardOutput = FileHandle.nullDevice
        p.standardError = FileHandle.nullDevice
        try p.run()
        for _ in 0..<60 {
            if try await status().running { return }
            if !p.isRunning { break }
            try await Task.sleep(for: .milliseconds(250))
        }
        throw Failure(message: "The server didn't start. See the logs folder in the data folder.")
    }

    struct Cancelled: Error {}

    /// Links /usr/local/bin/todo to the bundled binary, asking for an admin
    /// password with the standard macOS prompt (MAC-APP-PLAN D4). Throws
    /// Cancelled if the user declines.
    static func linkInUsrLocalBin() async throws {
        try Instance.refuseIfSideBySide()
        guard let bin = binary?.resolvingSymlinksInPath() else {
            throw Failure(message: "The todo program is missing from the app. Reinstall Fetchup.")
        }
        let link = "/usr/local/bin/todo"
        // Never replace a real file someone else put there.
        let shell = "/bin/mkdir -p /usr/local/bin && " +
            "if [ -e \(link) ] && [ ! -L \(link) ]; then echo '\(link) is another program; not replacing it' >&2; exit 1; fi && " +
            "/bin/ln -sfn \(shellQuote(bin.path)) \(link)"
        let script = "do shell script \(appleScriptString(shell)) with prompt " +
            "\(appleScriptString("Fetchup wants to add the todo command to /usr/local/bin.")) " +
            "with administrator privileges"
        do {
            _ = try await exec(URL(fileURLWithPath: "/usr/bin/osascript"), ["-e", script])
        } catch let f as Failure where f.message.contains("-128") {
            throw Cancelled()
        }
    }

    /// Removes /usr/local/bin/todo if it is a link into an app bundle (what
    /// linkInUsrLocalBin made), asking for an admin password only if the
    /// folder isn't writable. Returns false if there was nothing to remove.
    /// Throws Cancelled if the user declines the prompt.
    @discardableResult
    static func unlinkFromUsrLocalBin() async throws -> Bool {
        try Instance.refuseIfSideBySide()
        let link = "/usr/local/bin/todo"
        let fm = FileManager.default
        guard let target = try? fm.destinationOfSymbolicLink(atPath: link),
              target.contains(".app/Contents/") else { return false }
        if (try? fm.removeItem(atPath: link)) != nil { return true }
        let shell = "if [ -L \(link) ]; then /bin/rm \(link); fi"
        let script = "do shell script \(appleScriptString(shell)) with prompt " +
            "\(appleScriptString("Fetchup wants to remove the todo command from /usr/local/bin.")) " +
            "with administrator privileges"
        do {
            _ = try await exec(URL(fileURLWithPath: "/usr/bin/osascript"), ["-e", script])
        } catch let f as Failure where f.message.contains("-128") {
            throw Cancelled()
        }
        return true
    }

    private static func shellQuote(_ s: String) -> String {
        "'" + s.replacingOccurrences(of: "'", with: "'\\''") + "'"
    }

    private static func appleScriptString(_ s: String) -> String {
        "\"" + s.replacingOccurrences(of: "\\", with: "\\\\").replacingOccurrences(of: "\"", with: "\\\"") + "\""
    }

    static func status() async throws -> InstallStatus {
        let data = try await run(["status", "--json"])
        let dec = JSONDecoder()
        dec.keyDecodingStrategy = .convertFromSnakeCase
        return try dec.decode(InstallStatus.self, from: data)
    }
}

/// `todo status --json`.
struct InstallStatus: Decodable, Sendable {
    let version: String
    let schema: Int
    let dataFolder: String
    let database: String?       // "local", or the online database's host
    let provider: String?       // "Neon", "Supabase"
    let onlineAddress: String?  // in use or used before; without the password
    let running: Bool
    let serverVersion: String?
    let managed: Bool
    let problem: String?
    let problemDetail: String?
    let cli: String?
    let agents: [AgentStatus]

    var place: ListPlace { ListPlace(database: database) }
}

/// The answer of `todo config test|set database` and `todo copy`, with --json.
struct DatabaseAnswer: Decodable, Sendable {
    let ok: Bool
    var host: String?
    var provider: String?
    var items: Int?
    var projects: Int?
    var skipped: Int?
    /// An older version made the list; using it here changes it.
    var upgrade: Bool?
}

/// Why a database can't be used: what to do, and the technical message.
struct DatabaseProblem: LocalizedError, Decodable, Sendable {
    let message: String
    var detail: String?
    /// "unsent": changes made here aren't online yet.
    var code: String?
    var isUnsent: Bool { code == "unsent" }
    var errorDescription: String? { message }
}

struct AgentStatus: Decodable, Sendable, Identifiable {
    let agent: String
    let name: String
    let installed: Bool
    let configured: Bool
    let configPath: String
    let problem: String?
    /// Set up, but without the guide for agents (from before 0.6).
    let needsGuide: Bool?
    var id: String { agent }

    /// What Set Up would do something for.
    var wantsSetup: Bool { (installed && !configured) || needsGuide == true }

    /// Its box during setup: ticked if installed, unless the person unticked it.
    func isTicked(leavingOut leftOut: Set<String>) -> Bool {
        configured || (installed && !leftOut.contains(agent))
    }
}
