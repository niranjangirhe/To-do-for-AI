import SwiftUI
import TodoCore

/// One to-do: the question, progress, notes for the agent and details.
struct DetailView: View {
    let id: String
    private var store: ListStore { .shared }
    @State private var showContext = false

    var body: some View {
        ScrollView {
            if let row = store.row(id) {
                VStack(alignment: .leading, spacing: 22) {
                    header(row)
                    if let item = store.detail(id) {
                        content(item)
                    } else {
                        ProgressView().controlSize(.small).frame(maxWidth: .infinity)
                    }
                }
                .frame(maxWidth: 760, alignment: .leading)
                .padding(.horizontal, 34)
                .padding(.top, 14)
                .padding(.bottom, 70)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .background(Theme.detailBackground)
        .softScrollEdges()
        .environment(\.openURL, OpenURLAction { url in
            guard Markdown.isSafe(url) else { return .discarded }
            NSWorkspace.shared.open(url)
            return .handled
        })
    }

    private func header(_ row: ItemSummary) -> some View {
        let item = store.detail(id)
        return VStack(alignment: .leading, spacing: 0) {
            Text(row.title)
                .font(.system(size: 24, weight: .bold))
                .tracking(-0.24)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
            Text(meta(row, item))
                .foregroundStyle(Theme.secondary)
                .padding(.top, 8)
            if let s = row.summary, !s.isEmpty {
                Text(s)
                    .font(.system(size: 14))
                    .lineSpacing(4)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.top, 12)
            }
        }
        .textSelection(.enabled)
    }

    /// "Needs you, Claude Code, To-do for AI"
    private func meta(_ row: ItemSummary, _ item: Item?) -> String {
        var parts = [item.map(isAnswered) == true ? "Answered" : Wording.status(row.status)]
        if let item {
            let who = Wording.who(item, me: store.me)
            parts.append(row.isHandoff ? "Handoff for \(who == "Me" ? "me" : who == "Any agent" ? "any agent" : who)" : who)
        } else if row.isHandoff {
            parts.append("Handoff")
        }
        parts.append((row.project ?? "").isEmpty ? "No project" : row.project!)
        return parts.joined(separator: ", ")
    }

    private func isAnswered(_ item: Item) -> Bool {
        item.group == .ready && item.lastWorkEntry.map { $0.step == "answer" && !$0.author.isAgent } == true
    }

    @ViewBuilder
    private func content(_ item: Item) -> some View {
        if let q = item.question { AskCard(id: id, question: q) }
        if isAnswered(item) {
            Text("Your answer is saved. The agent reads it when you give it the start prompt.")
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, 16)
                .padding(.vertical, 12)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Theme.listBackground, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
        }
        if let notes = item.notes, !notes.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                SectionTitle("Notes")
                MarkdownView(text: notes)
            }
        }
        if let progress = item.progress, !progress.isEmpty {
            VStack(alignment: .leading, spacing: 10) {
                SectionTitle("Progress")
                ProgressList(entries: progress.reversed(), kind: item.kind)
            }
        }
        if let context = item.context, !context.isEmpty { contextSection(item, context) }
        details(item)
    }

    private func contextSection(_ item: Item, _ context: String) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Divider()
            Button { showContext.toggle() } label: {
                HStack {
                    SectionTitle("Notes for the agent")
                    Spacer()
                    Text(showContext ? "Hide" : "Show").fontWeight(.semibold).foregroundStyle(Theme.link)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Notes for the agent")
            .accessibilityValue(showContext ? "Shown" : "Hidden")
            if showContext {
                MarkdownView(text: context)
                if item.contextVersion > 1 {
                    Button("Earlier versions (\(item.contextVersion - 1))") { Actions.history(id) }
                        .buttonStyle(.plain)
                        .fontWeight(.semibold)
                        .foregroundStyle(Theme.link)
                }
            }
        }
    }

    private func details(_ item: Item) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            Divider()
            Grid(alignment: .topLeading, horizontalSpacing: 12, verticalSpacing: 7) {
                DetailRow("ID") {
                    HStack(spacing: 6) {
                        Text(item.id).font(.system(size: 12, design: .monospaced)).textSelection(.enabled)
                        Button { store.copyID(item.id) } label: {
                            Image(systemName: "square.on.square").font(.system(size: 11, weight: .medium))
                                .foregroundStyle(Theme.link)
                                .contentShape(Rectangle().inset(by: -5))
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel("Copy ID")
                        .help("Copy ID (⌥⌘C)")
                    }
                }
                DetailRow("Priority") { Text(Wording.priority(item.priority)) }
                if let tags = item.tags, !tags.isEmpty {
                    DetailRow("Tags") { Text(tags.joined(separator: ", ")).textSelection(.enabled) }
                }
                DetailRow("Updated") { Ago(date: item.updatedAt) }
            }
        }
    }
}

struct SectionTitle: View {
    let text: String
    init(_ text: String) { self.text = text }
    var body: some View { Text(text).fontWeight(.semibold).accessibilityAddTraits(.isHeader) }
}

private struct DetailRow<Content: View>: View {
    let label: String
    let content: Content

    init(_ label: String, @ViewBuilder content: () -> Content) {
        self.label = label
        self.content = content()
    }

    var body: some View {
        GridRow {
            Text(label).foregroundStyle(Theme.secondary).frame(width: 78, alignment: .leading)
            content
        }
    }
}

/// The agent's question with a reply box.
private struct AskCard: View {
    let id: String
    let question: Question
    @Bindable private var store = ListStore.shared
    @FocusState private var focused: Bool

    init(id: String, question: Question) {
        self.id = id
        self.question = question
    }

    var body: some View {
        let text = Binding(get: { store.replies[id] ?? "" }, set: { store.replies[id] = $0 })
        let sending = store.sending.contains(id)
        VStack(alignment: .leading, spacing: 0) {
            Label(question.isAsked ? "\(question.asker) is asking" : "Waiting for you", systemImage: Theme.symbol(.needs))
                .font(.callout.weight(.semibold))
                .foregroundStyle(Theme.needs)
            Text(Markdown.inline(question.text))
                .font(.system(size: 15, weight: .semibold))
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
                .tint(Theme.link)
                .padding(.top, 5)
            HStack(alignment: .bottom, spacing: 8) {
                TextField("Write an answer", text: text, axis: .vertical)
                    .textFieldStyle(.plain)
                    .lineLimit(1...8)
                    .focused($focused)
                    .onSubmit(send)
                    .padding(.horizontal, 11)
                    .padding(.vertical, 6.5)
                    .background(Theme.field, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .strokeBorder(focused ? Theme.accent : Theme.askBorder, lineWidth: focused ? 2 : 1))
                    .accessibilityLabel("Your answer")
                    .help("Return sends it. Option-Return starts a new line.")
                Button(sending ? "Sending…" : "Send", action: send)
                    .prominentButton()
                    .controlSize(.large)
                    .fontWeight(.semibold)
                    .disabled(sending || store.isOffline || text.wrappedValue.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
            .padding(.top, 12)
        }
        .padding(EdgeInsets(top: 14, leading: 16, bottom: 16, trailing: 16))
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.askBackground, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 16, style: .continuous).strokeBorder(Theme.askBorder))
        .accessibilityElement(children: .contain)
        .onChange(of: focused) { store.replyFocus = focused ? id : nil }
        .onDisappear { if store.replyFocus == id { store.replyFocus = nil } }
    }

    private func send() { if !store.isOffline { Task { _ = await store.sendAnswer(id) } } }
}

struct ProgressList: View {
    let entries: [ProgressEntry]
    let kind: String

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ForEach(Array(entries.enumerated()), id: \.offset) { n, e in
                ProgressRow(entry: e, kind: kind, isNewest: n == 0)
            }
        }
    }
}

struct ProgressRow: View {
    let entry: ProgressEntry
    let kind: String
    let isNewest: Bool
    @State private var expanded = false

    var body: some View {
        let words = Wording.progress(entry, kind: kind)
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Circle().fill(isNewest ? Theme.accent : Theme.ring)
                .frame(width: 8, height: 8)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 3) {
                Text("\(Text(words.text)) \(Text(Names.by(entry.author, me: ListStore.shared.me)).foregroundStyle(Theme.secondary))")
                    .fixedSize(horizontal: false, vertical: true)
                    .help(entry.author.sessionName.map { "Chat: \($0)" } ?? "")
                if let note = words.note {
                    let long = note.count > 400 || note.filter { $0 == "\n" }.count > 6
                    Text(Markdown.inline(note))
                        .foregroundStyle(Theme.secondary)
                        .tint(Theme.link)
                        .lineLimit(long && !expanded ? 5 : nil)
                        .fixedSize(horizontal: false, vertical: true)
                    if long {
                        Button(expanded ? "Show less" : "Show all") { expanded.toggle() }
                            .buttonStyle(.plain).font(.callout.weight(.semibold)).foregroundStyle(Theme.link)
                    }
                }
            }
            .textSelection(.enabled)
            Spacer(minLength: 8)
            Ago(date: entry.at, timeline: true).foregroundStyle(Theme.secondary).fixedSize()
        }
    }
}
