import Foundation

/// The three places a list can be (docs/DATABASE-SETTINGS-PLAN.md).
public enum ListPlace: String, CaseIterable, Sendable, Identifiable {
    case thisMac, online, shared
    public var id: String { rawValue }

    /// `mode` and `database` as `todo status --json` gives them.
    public init(mode: String, database: String?) {
        self = mode == "remote" ? .shared : (database ?? "local") == "local" ? .thisMac : .online
    }

    public var title: String {
        switch self {
        case .thisMac: "Only on this Mac"
        case .online: "Online, for all your devices"
        case .shared: "A list someone shares with you"
        }
    }

    public var explanation: String {
        switch self {
        case .thisMac: "Your list stays on this computer. Nothing to set up."
        case .online: "Your list is kept in an online database you own, so your other computers can use it too."
        case .shared: "Connect to a To-do for AI server that you or your team already runs."
        }
    }
}

/// An online database as typed in: its address, or its parts.
public struct DatabaseTarget: Equatable, Sendable {
    public var usesParts = false
    public var address = ""
    public var host = "", port = "", database = "", user = ""
    public var password = ""

    public init(address: String = "") { self.address = address }

    public var isEmpty: Bool {
        (usesParts ? host : address).trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    /// The parts that `todo … --stdin` reads.
    public var json: String {
        var o: [String: Any] = [:]
        if usesParts {
            o["host"] = host
            o["user"] = user
            o["database"] = database
            let p = port.trimmingCharacters(in: .whitespaces)
            if !p.isEmpty { o["port"] = Int(p) ?? -1 }  // -1: refused with a clear message
        } else {
            o["address"] = address
        }
        if !password.isEmpty { o["password"] = password }
        let data = (try? JSONSerialization.data(withJSONObject: o)) ?? Data("{}".utf8)
        return String(decoding: data, as: UTF8.self)
    }

    /// Moves a password that was pasted with the address to its own field,
    /// so it doesn't stay readable on screen.
    public mutating func hidePassword() {
        guard let scheme = address.range(of: "://"),
              let at = address.range(of: "@", options: .backwards), at.lowerBound >= scheme.upperBound else { return }
        let info = address[scheme.upperBound..<at.lowerBound]
        guard let colon = info.firstIndex(of: ":") else { return }
        let raw = String(info[info.index(after: colon)...])
        address.removeSubrange(colon..<at.lowerBound)
        // Supabase's placeholder isn't a password.
        if !raw.isEmpty, raw.uppercased() != "[YOUR-PASSWORD]" { password = raw.removingPercentEncoding ?? raw }
    }
}

public extension Wording {
    /// "no to-dos", "1 to-do", "24 to-dos".
    static func toDos(_ n: Int) -> String { n == 0 ? "no to-dos" : n == 1 ? "1 to-do" : "\(n) to-dos" }
}
