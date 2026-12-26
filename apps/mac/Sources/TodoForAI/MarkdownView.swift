import SwiftUI
import TodoCore

/// Markdown as native views (see TodoCore/Markdown.swift for what is left out).
struct MarkdownView: View {
    private let blocks: [MarkdownBlock]

    init(text: String) { blocks = Markdown.parse(text) }

    var body: some View {
        BlocksView(blocks: blocks)
            .textSelection(.enabled)
            .tint(Theme.link)
    }
}

private struct BlocksView: View {
    let blocks: [MarkdownBlock]

    var body: some View {
        LazyVStack(alignment: .leading, spacing: 10) {
            ForEach(Array(blocks.enumerated()), id: \.offset) { _, b in block(b) }
        }
    }

    private func line(_ s: String) -> some View {
        Text(Markdown.inline(s)).lineSpacing(3).fixedSize(horizontal: false, vertical: true)
    }

    @ViewBuilder
    private func block(_ b: MarkdownBlock) -> some View {
        switch b {
        case .heading(let level, let text):
            line(text)
                .font(.system(size: level == 1 ? 17 : level == 2 ? 15 : 13, weight: .semibold))
                .padding(.top, 6)
                .accessibilityAddTraits(.isHeader)
        case .paragraph(let text):
            line(text)
        case .code(let text):
            code(text)
        case .quote(let inner):
            AnyView(BlocksView(blocks: inner))
                .foregroundStyle(Theme.secondary)
                .padding(.leading, 12)
                .overlay(alignment: .leading) { Capsule().fill(Theme.hairline).frame(width: 3) }
        case .list(let items):
            VStack(alignment: .leading, spacing: 5) {
                ForEach(Array(items.enumerated()), id: \.offset) { _, item in
                    HStack(alignment: .firstTextBaseline, spacing: 7) {
                        marker(item.marker).frame(minWidth: 14, alignment: .trailing)
                        if item.isCode { code(item.text) } else { line(item.text) }
                    }
                    .padding(.leading, CGFloat(min(item.level, 6)) * 18)
                }
            }
        case .table(let header, let rows, let align):
            TableView(header: header, rows: rows, align: align)
        case .rule:
            Divider()
        }
    }

    private func code(_ text: String) -> some View {
        ScrollView(.horizontal) {
            Text(text).font(.system(size: 12, design: .monospaced)).fixedSize().padding(10)
        }
        .background(Theme.listBackground, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(Theme.hairline))
    }

    @ViewBuilder
    private func marker(_ m: MarkdownBlock.ListItem.Marker) -> some View {
        switch m {
        case .none: Text(" ").accessibilityHidden(true)
        case .bullet: Text("•").foregroundStyle(Theme.secondary)
        case .number(let n): Text("\(n).").monospacedDigit().foregroundStyle(Theme.secondary)
        case .task(let done):
            Image(systemName: done ? "checkmark.square" : "square")
                .foregroundStyle(Theme.secondary)
                .accessibilityLabel(done ? "Done" : "Not done")
        }
    }
}

/// A table as wide as it needs to be. Long cells wrap; only when the columns
/// don't fit even then does it scroll sideways.
private struct TableView: View {
    private let cells: [Cell]
    private let columns: Int
    private let least: [CGFloat]

    private struct Cell {
        var text: AttributedString
        var label: String?
    }

    private let align: [MarkdownBlock.ColumnAlignment]

    init(header: [String], rows: [[String]], align: [MarkdownBlock.ColumnAlignment]) {
        let names = header.map { String(Markdown.inline($0).characters) }
        var cells: [Cell] = []
        var words = Array(repeating: CGFloat(0), count: header.count)
        for (r, row) in ([header] + rows).enumerated() {
            for (c, source) in row.enumerated() {
                let text = Markdown.inline(source)
                words[c] = max(words[c], Self.longestWord(String(text.characters), code: source.contains("`")))
                // VoiceOver says the column too. A cell with a link keeps its
                // own words, so that the link can still be opened.
                let named = r > 0 && !names[c].isEmpty && !source.isEmpty && !text.runs.contains { $0.link != nil }
                cells.append(Cell(text: text, label: named ? "\(names[c]): \(String(text.characters))" : nil))
            }
        }
        self.cells = cells
        self.align = align
        columns = header.count
        least = words
    }

    var body: some View {
        // The first one is chosen when the columns' least widths fit.
        ViewThatFits(in: .horizontal) {
            table
            ScrollView(.horizontal) { table.padding(.bottom, 10) }
        }
    }

    private var table: some View {
        TableLayout(columns: columns, longestWords: least, align: align) {
            ForEach(cells.indices, id: \.self) { i in cell(i) }
            // A line above every row but the header's.
            ForEach(1..<max(1, cells.count / max(1, columns)), id: \.self) { r in
                Rectangle().fill(r == 1 ? Theme.ring.opacity(0.6) : Theme.hairline).accessibilityHidden(true)
            }
        }
    }

    @ViewBuilder
    private func cell(_ i: Int) -> some View {
        let c = cells[i]
        let text = Text(c.text)
            .fontWeight(i < columns ? .semibold : nil)
            .lineSpacing(2)
            .multilineTextAlignment(align[i % columns] == .leading ? .leading : align[i % columns] == .center ? .center : .trailing)
        if let label = c.label {
            text.accessibilityLabel(label)
        } else {
            text.accessibilityAddTraits(i < columns ? .isHeader : [])
        }
    }

    /// The width of the longest word, which a column should have room for.
    private static func longestWord(_ s: String, code: Bool) -> CGFloat {
        guard let word = s.split(whereSeparator: \.isWhitespace).max(by: { $0.count < $1.count }) else { return 0 }
        let font = code ? NSFont.monospacedSystemFont(ofSize: 13, weight: .regular) : NSFont.systemFont(ofSize: 13, weight: .semibold)
        return ceil((String(word.prefix(60)) as NSString).size(withAttributes: [.font: font]).width) + 1
    }
}

/// The cells row by row, then the lines between the rows. Column widths come
/// first, and every row is as high as its cells are at those widths. (A Grid
/// in a sideways ScrollView measures them on one line, and wrapped cells then
/// run into the next row.)
private struct TableLayout: Layout {
    let columns: Int
    let longestWords: [CGFloat]
    let align: [MarkdownBlock.ColumnAlignment]
    private let gap: CGFloat = 18
    private let pad: CGFloat = 6

    struct Cache {
        var ideal: [CGFloat]
        var least: [CGFloat]
        /// By the width offered: SwiftUI asks for the same ones many times.
        var plans: [CGFloat: Plan] = [:]
    }

    struct Plan {
        var widths: [CGFloat]
        var heights: [CGFloat]
        var size: CGSize
    }

    func makeCache(subviews: Subviews) -> Cache {
        var ideal = Array(repeating: CGFloat(0), count: columns)
        for i in 0..<cellCount(subviews) {
            ideal[i % columns] = max(ideal[i % columns], ceil(subviews[i].sizeThatFits(.unspecified).width))
        }
        return Cache(ideal: ideal, least: zip(ideal, longestWords).map { CGFloat(TableWidths.least(ideal: $0, longestWord: $1)) })
    }

    /// With n cells there are (rows - 1) lines, so rows * columns + rows - 1 views.
    private func cellCount(_ s: Subviews) -> Int { (s.count + 1) / (columns + 1) * columns }

    private func plan(_ width: CGFloat?, _ subviews: Subviews, _ cache: inout Cache) -> Plan {
        let gaps = gap * CGFloat(columns - 1)
        // No width offered: the narrowest, which tells ViewThatFits and a
        // sideways ScrollView what the table needs.
        let offered = max(0, (width ?? 0) - gaps)
        if let known = cache.plans[offered] { return known }
        let widths = TableWidths.fit(least: cache.least.map(Double.init), ideal: cache.ideal.map(Double.init), available: offered).map { CGFloat($0) }
        var heights = Array(repeating: CGFloat(0), count: cellCount(subviews) / columns)
        for i in 0..<cellCount(subviews) {
            let h = subviews[i].sizeThatFits(.init(width: widths[i % columns], height: nil)).height
            heights[i / columns] = max(heights[i / columns], ceil(h) + 2 * pad)
        }
        let p = Plan(widths: widths, heights: heights,
                     size: CGSize(width: widths.reduce(0, +) + gaps, height: heights.reduce(0, +)))
        cache.plans[offered] = p
        return p
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout Cache) -> CGSize {
        plan(proposal.width, subviews, &cache).size
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout Cache) {
        let p = plan(proposal.width, subviews, &cache)
        let cells = cellCount(subviews)
        var y = bounds.minY
        for (r, height) in p.heights.enumerated() {
            var x = bounds.minX
            for (c, width) in p.widths.enumerated() {
                let (at, anchor): (CGFloat, UnitPoint) = switch align[c] {
                case .leading: (x, .topLeading)
                case .center: (x + width / 2, .top)
                case .trailing: (x + width, .topTrailing)
                }
                subviews[r * columns + c].place(at: CGPoint(x: at, y: y + pad), anchor: anchor, proposal: .init(width: width, height: height - 2 * pad))
                x += width + gap
            }
            if r > 0 {
                subviews[cells + r - 1].place(at: CGPoint(x: bounds.minX, y: y), proposal: .init(width: p.size.width, height: 1))
            }
            y += height
        }
    }
}
