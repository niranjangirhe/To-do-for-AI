import Foundation

/// Runs the bundled `todo` binary. The app keeps no logic of its own for
/// agents, config or the server: it calls `todo` commands, which the CLI and
/// the Windows app share (docs/MAC-APP-PLAN.md D1).
enum TodoCLI {
    struct Failure: LocalizedError {
        let message: String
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
            throw Failure(message: "The todo program is missing from the app. Reinstall To-do for AI.")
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
                throw Failure(message: msg.isEmpty ? "\(program.lastPathComponent) \(args.first ?? "") failed" : msg)
            }
            return data
        }.value
    }

    /// Adds a to-do (`todo add --json`) and returns its id.
    static func add(title: String, summary: String, priority: String) async throws -> String {
        var args = ["add", "--json", "--priority", priority]
        if !summary.isEmpty { args += ["--summary", summary] }
        args += ["--", title]
        let data = try await run(args)
        struct Created: Decodable { struct Item: Decodable { let id: String }; let item: Item }
        return try JSONDecoder().decode(Created.self, from: data).item.id
    }

    struct Cancelled: Error {}

    /// Links /usr/local/bin/todo to the bundled binary, asking for an admin
    /// password with the standard macOS prompt (MAC-APP-PLAN D4). Throws
    /// Cancelled if the user declines.
    static func linkInUsrLocalBin() async throws {
        guard let bin = binary?.resolvingSymlinksInPath() else {
            throw Failure(message: "The todo program is missing from the app. Reinstall To-do for AI.")
        }
        let link = "/usr/local/bin/todo"
        // Never replace a real file someone else put there.
        let shell = "/bin/mkdir -p /usr/local/bin && " +
            "if [ -e \(link) ] && [ ! -L \(link) ]; then echo '\(link) is another program; not replacing it' >&2; exit 1; fi && " +
            "/bin/ln -sfn \(shellQuote(bin.path)) \(link)"
        let script = "do shell script \(appleScriptString(shell)) with prompt " +
            "\(appleScriptString("To-do for AI wants to add the todo command to /usr/local/bin.")) " +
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
        let link = "/usr/local/bin/todo"
        let fm = FileManager.default
        guard let target = try? fm.destinationOfSymbolicLink(atPath: link),
              target.contains(".app/Contents/") else { return false }
        if (try? fm.removeItem(atPath: link)) != nil { return true }
        let shell = "if [ -L \(link) ]; then /bin/rm \(link); fi"
        let script = "do shell script \(appleScriptString(shell)) with prompt " +
            "\(appleScriptString("To-do for AI wants to remove the todo command from /usr/local/bin.")) " +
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

    /// A one-time sign-in link for the viewer. `todo open` also makes sure
    /// the local server is running first.
    static func signInLink(item: String? = nil) async throws -> URL {
        var args = ["open", "--print"]
        if let item { args.append(item) }
        let text = String(decoding: try await run(args), as: UTF8.self)
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard let url = URL(string: text), url.scheme?.hasPrefix("http") == true else {
            throw Failure(message: "Unexpected sign-in link: \(text)")
        }
        return url
    }
}

/// `todo status --json`.
struct InstallStatus: Decodable, Sendable {
    let version: String
    let schema: Int
    let dataFolder: String
    let mode: String
    let serverUrl: String
    let running: Bool
    let serverVersion: String?
    let managed: Bool
    let problem: String?
    let cli: String?
    let agents: [AgentStatus]
}

struct AgentStatus: Decodable, Sendable, Identifiable {
    let agent: String
    let name: String
    let installed: Bool
    let configured: Bool
    let configPath: String
    let problem: String?
    var id: String { agent }
}
