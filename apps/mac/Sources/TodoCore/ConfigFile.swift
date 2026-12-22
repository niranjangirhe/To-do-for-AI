import Foundation

/// The server's address and access token, from config.toml in the data
/// folder (internal/config/config.go), for the mode that is in use.
public struct Endpoint: Sendable, Equatable, CustomStringConvertible {
    public var baseURL: URL
    public var token: String

    public init(baseURL: URL, token: String) {
        self.baseURL = baseURL
        self.token = token
    }

    /// Without the token, so it can't end up in a log.
    public var description: String { baseURL.absoluteString }
}

public enum ConfigFile {
    public enum Problem: LocalizedError, Equatable {
        case unreadable, noToken, badAddress

        public var errorDescription: String? {
            switch self {
            case .unreadable: "The settings file can't be read."
            case .noToken: "The settings file has no access token."
            case .badAddress: "The server address in the settings isn't valid."
            }
        }
    }

    public static func endpoint(dataFolder: String) throws -> Endpoint {
        let url = URL(fileURLWithPath: dataFolder).appendingPathComponent("config.toml")
        guard let data = try? Data(contentsOf: url) else { throw Problem.unreadable }
        return try endpoint(toml: String(decoding: data, as: UTF8.self))
    }

    public static func endpoint(toml: String) throws -> Endpoint {
        let v = TopLevelTOML.parse(toml)
        let remote = v["mode"] == "remote"
        var address = remote ? v["server_url"] ?? "" : "http://127.0.0.1:\(Int(v["port"] ?? "") ?? 47821)"
        while address.hasSuffix("/") { address.removeLast() }
        guard let url = URL(string: address), ["http", "https"].contains(url.scheme?.lowercased()), url.host != nil else {
            throw Problem.badAddress
        }
        let token = v[remote ? "remote_token" : "token"] ?? ""
        guard !token.isEmpty else { throw Problem.noToken }
        return Endpoint(baseURL: url, token: token)
    }
}

/// Reads the top-level `key = value` pairs of a TOML file: all four string
/// kinds with their escapes, and bare values (numbers, true/false) as text.
/// Tables, arrays and dates are skipped; config.toml has none.
public enum TopLevelTOML {
    public static func parse(_ text: String) -> [String: String] {
        var p = Parser(text)
        return p.run()
    }

    private struct Parser {
        // Unicode scalars, because "\r\n" is a single Character.
        private var s: [Unicode.Scalar]
        private var i = 0

        init(_ text: String) {
            s = Array(text.unicodeScalars)
            if s.first == "\u{FEFF}" { i = 1 }
        }

        private var c: Unicode.Scalar? { i < s.count ? s[i] : nil }
        private func has(_ t: String) -> Bool {
            let u = Array(t.unicodeScalars)
            return i + u.count <= s.count && Array(s[i..<i + u.count]) == u
        }
        private mutating func skipBlanks() { while c == " " || c == "\t" { i += 1 } }
        private mutating func skipLine() {
            while let ch = c, ch != "\n" { _ = ch; i += 1 }
            i += 1
        }

        mutating func run() -> [String: String] {
            var out: [String: String] = [:]
            while i < s.count {
                skipBlanks()
                guard let ch = c else { break }
                if ch == "[" { break }  // a table: no top-level keys follow
                if ch == "#" || ch == "\n" || ch == "\r" { skipLine(); continue }
                guard let key = value(until: "="), c == "=" else { skipLine(); continue }
                i += 1
                skipBlanks()
                if let v = value(until: "#") { out[key] = v }
                skipLine()
            }
            return out
        }

        /// A quoted string, or bare text up to `end` or the end of the line.
        private mutating func value(until end: Unicode.Scalar) -> String? {
            if has("\"\"\"") { return string("\"\"\"", escapes: true, multiline: true) }
            if has("'''") { return string("'''", escapes: false, multiline: true) }
            if c == "\"" { return string("\"", escapes: true, multiline: false) }
            if c == "'" { return string("'", escapes: false, multiline: false) }
            var out = String.UnicodeScalarView()
            while let ch = c, ch != "\n", ch != end { out.append(ch); i += 1 }
            let t = String(out).trimmingCharacters(in: .whitespacesAndNewlines)
            return t.isEmpty ? nil : t
        }

        private mutating func string(_ quote: String, escapes: Bool, multiline: Bool) -> String? {
            i += quote.unicodeScalars.count
            if multiline {  // a line break right after the opening is dropped
                if c == "\r" { i += 1 }
                if c == "\n" { i += 1 }
            }
            var out = String.UnicodeScalarView()
            while let ch = c {
                if has(quote) {
                    i += quote.unicodeScalars.count
                    skipBlanks()
                    return String(out)
                }
                if ch == "\n" && !multiline { return nil }
                i += 1
                guard ch == "\\", escapes else { out.append(ch); continue }
                guard let e = c else { return nil }
                i += 1
                switch e {
                case "b": out.append("\u{8}")
                case "t": out.append("\t")
                case "n": out.append("\n")
                case "f": out.append("\u{C}")
                case "r": out.append("\r")
                case "e": out.append("\u{1B}")
                case "\"", "\\": out.append(e)
                case "u", "U", "x":
                    let n = e == "u" ? 4 : e == "U" ? 8 : 2
                    guard i + n <= s.count else { return nil }
                    let hex = String(String.UnicodeScalarView(s[i..<i + n]))
                    guard let code = UInt32(hex, radix: 16), let u = Unicode.Scalar(code) else { return nil }
                    out.append(u)
                    i += n
                case " ", "\t", "\r", "\n":  // line continuation
                    guard multiline else { return nil }
                    while let w = c, w.properties.isWhitespace { _ = w; i += 1 }
                default: return nil
                }
            }
            return nil
        }
    }
}
