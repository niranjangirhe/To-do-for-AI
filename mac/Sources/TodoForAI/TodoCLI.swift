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
    /// exit throws with the command's error message.
    static func run(_ args: [String]) async throws -> Data {
        guard let bin = binary else {
            throw Failure(message: "The todo program is missing from the app. Reinstall To-do for AI.")
        }
        return try await Task.detached(priority: .userInitiated) {
            let p = Process()
            p.executableURL = bin
            p.arguments = args
            let out = Pipe(), err = Pipe()
            p.standardOutput = out
            p.standardError = err
            p.standardInput = FileHandle.nullDevice
            try p.run()
            // Outputs are small, so reading one pipe after the other is fine.
            let data = out.fileHandleForReading.readDataToEndOfFile()
            let errData = err.fileHandleForReading.readDataToEndOfFile()
            p.waitUntilExit()
            guard p.terminationStatus == 0 else {
                let msg = String(decoding: errData.isEmpty ? data : errData, as: UTF8.self)
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                    .replacingOccurrences(of: "todo: ", with: "")
                throw Failure(message: msg.isEmpty ? "todo \(args.first ?? "") failed" : msg)
            }
            return data
        }.value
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
