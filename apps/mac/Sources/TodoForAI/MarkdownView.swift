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
            ScrollView(.horizontal) {
                Text(text).font(.system(size: 12, design: .monospaced)).fixedSize().padding(10)
            }
            .background(Theme.listBackground, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(Theme.hairline))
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
                        line(item.text)
                    }
                    .padding(.leading, CGFloat(min(item.level, 6)) * 18)
                }
            }
        case .table(let header, let rows):
            ScrollView(.horizontal) {
                Grid(alignment: .topLeading, horizontalSpacing: 16, verticalSpacing: 6) {
                    GridRow { ForEach(Array(header.enumerated()), id: \.offset) { _, c in cell(c).fontWeight(.semibold) } }
                    Divider()
                    ForEach(Array(rows.enumerated()), id: \.offset) { _, row in
                        GridRow { ForEach(Array(row.enumerated()), id: \.offset) { _, c in cell(c) } }
                    }
                }
                .padding(.bottom, 6)
            }
        case .rule:
            Divider()
        }
    }

    private func cell(_ s: String) -> some View {
        Text(Markdown.inline(s)).frame(maxWidth: 260, alignment: .leading).fixedSize(horizontal: false, vertical: true)
    }

    @ViewBuilder
    private func marker(_ m: MarkdownBlock.ListItem.Marker) -> some View {
        switch m {
        case .bullet: Text("•").foregroundStyle(Theme.secondary)
        case .number(let n): Text("\(n).").monospacedDigit().foregroundStyle(Theme.secondary)
        case .task(let done):
            Image(systemName: done ? "checkmark.square" : "square")
                .foregroundStyle(Theme.secondary)
                .accessibilityLabel(done ? "Done" : "Not done")
        }
    }
}
