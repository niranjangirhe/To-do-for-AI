import Foundation

/// The blocks of a Markdown text, for native views. Agents write the text
/// and it can hold anything copied from the web, so raw HTML stays visible
/// as text, images become their description, and only http and https links
/// work.
public indirect enum MarkdownBlock: Sendable, Equatable {
    case heading(Int, String)
    case paragraph(String)
    case code(String)
    case quote([MarkdownBlock])
    case list([ListItem])
    case table(header: [String], rows: [[String]])
    case rule

    public struct ListItem: Sendable, Equatable {
        public enum Marker: Sendable, Equatable { case bullet, number(Int), task(Bool) }
        public var marker: Marker
        public var level: Int
        public var text: String

        public init(marker: Marker, level: Int, text: String) {
            self.marker = marker
            self.level = level
            self.text = text
        }
    }
}

public enum Markdown {
    public static func parse(_ text: String, depth: Int = 0) -> [MarkdownBlock] {
        let lines = text.replacingOccurrences(of: "\r\n", with: "\n").components(separatedBy: "\n")
        var out: [MarkdownBlock] = []
        var para: [String] = []
        var items: [MarkdownBlock.ListItem] = []
        var indents: [Int] = []
        var i = 0

        func flushParagraph() {
            if !para.isEmpty { out.append(.paragraph(para.joined(separator: "\n"))) }
            para = []
        }
        func flushList() {
            if !items.isEmpty { out.append(.list(items)) }
            items = []
            indents = []
        }
        func flush() { flushParagraph(); flushList() }

        while i < lines.count {
            let line = lines[i]
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            let indent = indentation(line)

            if let fence = fence(trimmed) {
                var body: [String] = []
                i += 1
                while i < lines.count {
                    let t = lines[i].trimmingCharacters(in: .whitespaces)
                    if t.hasPrefix(fence), t.allSatisfy({ $0 == fence.first }) { break }
                    body.append(removing(indent, from: lines[i]))
                    i += 1
                }
                i += 1
                flush()
                out.append(.code(body.joined(separator: "\n")))
                continue
            }
            if trimmed.isEmpty {
                flushParagraph()
                // A list goes on after an empty line if another item or an
                // indented line follows.
                if !items.isEmpty {
                    let next = lines[(i + 1)...].first { !$0.trimmingCharacters(in: .whitespaces).isEmpty }
                    if next.map({ listItem($0) == nil && indentation($0) < 2 }) ?? true { flushList() }
                }
                i += 1
                continue
            }
            if let h = heading(trimmed) {
                flush()
                out.append(h)
                i += 1
                continue
            }
            if isRule(trimmed) {
                flush()
                out.append(.rule)
                i += 1
                continue
            }
            if trimmed.hasPrefix(">"), depth < 4 {
                flush()
                var inner: [String] = []
                while i < lines.count {
                    var t = lines[i].trimmingCharacters(in: .whitespaces)
                    guard t.hasPrefix(">") else { break }
                    t.removeFirst()
                    if t.hasPrefix(" ") { t.removeFirst() }
                    inner.append(t)
                    i += 1
                }
                out.append(.quote(parse(inner.joined(separator: "\n"), depth: depth + 1)))
                continue
            }
            if let (marker, rest) = listItem(line) {
                flushParagraph()
                while let last = indents.last, indent < last { indents.removeLast() }
                if indents.last.map({ indent >= $0 + 2 }) ?? true { indents.append(indent) }
                items.append(.init(marker: marker, level: indents.count - 1, text: rest))
                i += 1
                continue
            }
            if trimmed.contains("|"), i + 1 < lines.count, isTableDivider(lines[i + 1]) {
                flush()
                let header = cells(trimmed)
                var rows: [[String]] = []
                i += 2
                while i < lines.count, lines[i].contains("|"), !lines[i].trimmingCharacters(in: .whitespaces).isEmpty {
                    var row = cells(lines[i])
                    row = Array(row.prefix(header.count)) + Array(repeating: "", count: max(0, header.count - row.count))
                    rows.append(row)
                    i += 1
                }
                out.append(.table(header: header, rows: rows))
                continue
            }
            if !items.isEmpty {  // a wrapped line of the last list item
                items[items.count - 1].text += "\n" + trimmed
            } else {
                para.append(trimmed)
            }
            i += 1
        }
        flush()
        return out
    }

    /// Bold, italic, code and links of one block. Falls back to plain text.
    public static func inline(_ text: String) -> AttributedString {
        let opt = AttributedString.MarkdownParsingOptions(interpretedSyntax: .inlineOnlyPreservingWhitespace,
                                                          failurePolicy: .returnPartiallyParsedIfPossible)
        guard var s = try? AttributedString(markdown: text, options: opt) else { return AttributedString(text) }
        for run in s.runs {
            if run.imageURL != nil { s[run.range].imageURL = nil }
            if let link = run.link, !isSafe(link) { s[run.range].link = nil }
        }
        return s
    }

    /// Only web links leave the app.
    public static func isSafe(_ url: URL) -> Bool {
        ["http", "https"].contains(url.scheme?.lowercased() ?? "") && url.host?.isEmpty == false
    }

    // MARK: Pieces

    private static func indentation(_ line: String) -> Int {
        var n = 0
        for ch in line {
            if ch == " " { n += 1 } else if ch == "\t" { n += 4 } else { break }
        }
        return n
    }

    private static func removing(_ n: Int, from line: String) -> String {
        String(line.dropFirst(min(n, line.prefix { $0 == " " }.count)))
    }

    private static func fence(_ t: String) -> String? {
        for ch in ["`", "~"] {
            let run = String(t.prefix { String($0) == ch })
            if run.count >= 3, !t.dropFirst(run.count).contains("`") { return run }
        }
        return nil
    }

    private static func heading(_ t: String) -> MarkdownBlock? {
        let n = t.prefix { $0 == "#" }.count
        guard (1...6).contains(n) else { return nil }
        let rest = t.dropFirst(n)
        guard rest.isEmpty || rest.hasPrefix(" ") else { return nil }
        var text = rest.trimmingCharacters(in: .whitespaces)
        if let r = text.range(of: #"\s+#+$"#, options: .regularExpression) { text.removeSubrange(r) }
        return .heading(n, text)
    }

    private static func isRule(_ t: String) -> Bool {
        let s = t.filter { $0 != " " }
        return s.count >= 3 && ["-", "*", "_"].contains { m in s.allSatisfy { String($0) == m } }
    }

    private static func listItem(_ line: String) -> (MarkdownBlock.ListItem.Marker, String)? {
        let t = line.trimmingCharacters(in: .whitespaces)
        if let f = t.first, "-*+".contains(f), t.dropFirst().hasPrefix(" "), !isRule(t) {
            let rest = t.dropFirst(2).trimmingCharacters(in: .whitespaces)
            for (box, on) in [("[ ] ", false), ("[x] ", true), ("[X] ", true)] where rest.hasPrefix(box) {
                return (.task(on), String(rest.dropFirst(4)))
            }
            return (.bullet, rest)
        }
        let digits = t.prefix { $0.isASCII && $0.isNumber }
        if (1...9).contains(digits.count), let n = Int(digits) {
            let rest = t.dropFirst(digits.count)
            if rest.hasPrefix(". ") || rest.hasPrefix(") ") {
                return (.number(n), rest.dropFirst(2).trimmingCharacters(in: .whitespaces))
            }
        }
        return nil
    }

    private static func isTableDivider(_ line: String) -> Bool {
        let t = line.trimmingCharacters(in: .whitespaces)
        return t.contains("-") && t.contains("|") && t.allSatisfy { "|-: ".contains($0) }
    }

    private static func cells(_ line: String) -> [String] {
        var t = line.trimmingCharacters(in: .whitespaces)
        if t.hasPrefix("|") { t.removeFirst() }
        if t.hasSuffix("|"), !t.hasSuffix("\\|") { t.removeLast() }
        return t.replacingOccurrences(of: "\\|", with: "\u{1}").components(separatedBy: "|")
            .map { $0.replacingOccurrences(of: "\u{1}", with: "|").trimmingCharacters(in: .whitespaces) }
    }
}
