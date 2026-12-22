import Foundation

/// Parses Server-Sent Events from raw bytes. (URLSession's `lines` drops
/// empty lines, which are what ends an event.)
public struct SSEParser: Sendable {
    public struct Event: Sendable, Equatable {
        public var name: String
        public var data: String
    }

    private var line: [UInt8] = []
    private var name = ""
    private var data: [String] = []
    private var lastWasCR = false

    public init() {}

    public mutating func feed(_ byte: UInt8) -> Event? {
        defer { lastWasCR = byte == 13 }
        if byte == 10 && lastWasCR { return nil }  // the second half of \r\n
        guard byte == 10 || byte == 13 else {
            line.append(byte)
            return nil
        }
        let text = String(decoding: line, as: UTF8.self)
        line.removeAll(keepingCapacity: true)
        return end(text)
    }

    public mutating func feed(_ bytes: some Sequence<UInt8>) -> [Event] { bytes.compactMap { feed($0) } }

    private mutating func end(_ text: String) -> Event? {
        if text.isEmpty {
            defer { name = ""; data = [] }
            return data.isEmpty ? nil : Event(name: name.isEmpty ? "message" : name, data: data.joined(separator: "\n"))
        }
        if text.hasPrefix(":") { return nil }  // a comment: the server's ping
        let parts = text.split(separator: ":", maxSplits: 1, omittingEmptySubsequences: false)
        var value = parts.count > 1 ? String(parts[1]) : ""
        if value.hasPrefix(" ") { value.removeFirst() }
        switch parts[0] {
        case "event": name = value
        case "data": data.append(value)
        default: break
        }
        return nil
    }
}

/// How long to wait before connecting again: 1, 2, 4 … 30 seconds.
public struct Backoff: Sendable {
    private var attempt = 0
    public init() {}
    public mutating func next() -> TimeInterval {
        defer { attempt += 1 }
        return min(30, pow(2, Double(min(attempt, 5))))
    }
    public mutating func reset() { attempt = 0 }
}
