import SwiftUI
import TodoCore

/// One to-do: its ID and details, the question, progress and context.
struct DetailView: View {
    let id: String
    /// In a window of its own: a linked to-do then opens in another one.
    var ownWindow = false
    private var store: ListStore { .shared }
    @State private var showContext = false
    /// The answered question whose answer is being changed.
    @State private var changing: String?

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
            facts(row, item)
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

    /// What is looked up most: the ID to copy, the priority and tags, and
    /// the last change.
    private func facts(_ row: ItemSummary, _ item: Item?) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                Text(row.id).font(.system(size: 12, design: .monospaced)).fixedSize()
                Button { store.copyID(row.id) } label: {
                    Image(systemName: "square.on.square").font(.system(size: 11, weight: .medium))
                        .foregroundStyle(Theme.link)
                        .contentShape(Rectangle().inset(by: -5))
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Copy ID")
                .help("Copy ID (⌥⌘C)")
                Text(Wording.facts(priority: row.priority, tags: item?.tags ?? []))
                    .foregroundStyle(Theme.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.leading, 6)
            }
            if let item, let by = item.updatedBy { Did("Last changed", by: by, at: item.updatedAt) }
        }
        .padding(.top, 6)
    }

    /// "Needs you, Claude Code, To-do for AI"
    private func meta(_ row: ItemSummary, _ item: Item?) -> String {
        var parts = [item.map(isAnswered) == true ? "Answered" : Wording.status(row.status, group: item?.group ?? row.group)]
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
        ForEach(item.asking, id: \.replyKey) { q in AskCard(id: id, question: q) }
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
                LongMarkdown(text: notes)
            }
        }
        let earlier = (item.questions ?? []).filter { !$0.isOpen }
        if !earlier.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                SectionTitle(item.openQuestions.isEmpty ? "Questions" : "Earlier questions")
                ForEach(earlier) { q in
                    if changing == q.id {
                        AskCard(id: id, question: Question(q), change: q.answer ?? "") { changing = nil }
                    } else {
                        AnsweredQuestion(question: q, canChange: item.group != .done) { changing = q.id }
                    }
                }
            }
        }
        if let links = item.links, !links.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                SectionTitle("Linked to-dos")
                Grid(alignment: .topLeading, horizontalSpacing: 12, verticalSpacing: 7) {
                    ForEach(Array(links.enumerated()), id: \.offset) { _, l in LinkedRow(link: l, ownWindow: ownWindow) }
                }
            }
        }
        let timeline = item.timeline
        if !timeline.isEmpty {
            VStack(alignment: .leading, spacing: 10) {
                SectionTitle("Progress")
                ProgressList(entries: timeline, kind: item.kind)
            }
        }
        if let context = item.context, !context.isEmpty { contextSection(item, context) }
    }

    private func contextSection(_ item: Item, _ context: String) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Divider()
            HStack(spacing: 16) {
                Button { showContext.toggle() } label: {
                    HStack {
                        SectionTitle("Context")
                        Spacer()
                    }
                    .contentShape(Rectangle().inset(by: -5))
                }
                .accessibilityLabel("Context")
                .accessibilityValue(showContext ? "Shown" : "Hidden")
                Button { store.copyContext(context) } label: {
                    Text("Copy").fontWeight(.semibold).foregroundStyle(Theme.link).contentShape(Rectangle().inset(by: -5))
                }
                .accessibilityLabel("Copy the context")
                .help("Copy the whole context as Markdown")
                // The same as a click on the title, which VoiceOver and Tab use.
                Button { showContext.toggle() } label: {
                    Text(showContext ? "Hide" : "Show").fontWeight(.semibold).foregroundStyle(Theme.link).contentShape(Rectangle().inset(by: -5))
                }
                .focusable(false)
                .accessibilityHidden(true)
            }
            .buttonStyle(.plain)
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
}

/// "Last changed by Claude Code, 5 min ago"
private struct Did: View {
    let what: String
    let by: Author
    let at: Date

    init(_ what: String, by: Author, at: Date) {
        self.what = what
        self.by = by
        self.at = at
    }

    var body: some View {
        // One text, so that it wraps in a narrow window.
        TimelineView(.everyMinute) { _ in
            Text("\(what) \(Names.by(by, me: ListStore.shared.me)), \(Wording.timeline(at))")
                .fixedSize(horizontal: false, vertical: true)
        }
        .help(Wording.full(at))
        .font(.callout)
        .foregroundStyle(Theme.secondary)
    }
}

struct SectionTitle: View {
    let text: String
    init(_ text: String) { self.text = text }
    var body: some View { Text(text).fontWeight(.semibold).accessibilityAddTraits(.isHeader) }
}

extension Question {
    /// Where its answer is kept while being written: under its own ID.
    var replyKey: String { id ?? "" }
}

/// One question with a reply box. With `change`, the question is answered
/// already and gets a new answer, starting from the one it has.
private struct AskCard: View {
    let id: String
    let question: Question
    var change: String?
    var done: () -> Void = {}
    @Bindable private var store = ListStore.shared
    @FocusState private var focused: Bool

    init(id: String, question: Question, change: String? = nil, done: @escaping () -> Void = {}) {
        self.id = id
        self.question = question
        self.change = change
        self.done = done
    }

    /// The question's own ID, or the to-do's for a blocked one without.
    private var key: String { question.id ?? id }

    var body: some View {
        let text = Binding(get: { store.replies[key] ?? "" }, set: { store.replies[key] = $0 })
        let sending = store.sending.contains(key)
        VStack(alignment: .leading, spacing: 0) {
            Label(change != nil ? "\(question.asker) asked" : question.isAsked ? "\(question.asker) is asking" : "Waiting for you",
                  systemImage: Theme.symbol(.needs))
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
                    .accessibilityLabel(question.isAsked ? "Your answer to: \(question.text)" : "Your answer")
                    .help("Return sends it. Option-Return starts a new line.")
                Button(sending ? "Sending…" : "Send", action: send)
                    .prominentButton()
                    .controlSize(.large)
                    .fontWeight(.semibold)
                    .disabled(sending || text.wrappedValue.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                if change != nil {
                    Button("Cancel") {
                        store.replies[key] = nil
                        done()
                    }
                    .controlSize(.large)
                }
            }
            .padding(.top, 12)
        }
        .padding(EdgeInsets(top: 14, leading: 16, bottom: 16, trailing: 16))
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.askBackground, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 16, style: .continuous).strokeBorder(Theme.askBorder))
        .accessibilityElement(children: .contain)
        .onAppear {
            guard let change else { return }
            if (store.replies[key] ?? "").isEmpty { store.replies[key] = change }
            focused = true
        }
        .onChange(of: focused) {
            if focused { store.replyFocus = (id, question.id) } else if store.replyFocus?.question == question.id, store.replyFocus?.item == id { store.replyFocus = nil }
        }
        .onDisappear { if store.replyFocus?.item == id, store.replyFocus?.question == question.id { store.replyFocus = nil } }
    }

    private func send() {
        Task { if await store.sendAnswer(id, question: question.id) { done() } }
    }
}

/// A question that was answered, or closed without an answer.
private struct AnsweredQuestion: View {
    let question: ItemQuestion
    let canChange: Bool
    let change: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            LongText(text: question.question).fontWeight(.semibold)
            if question.isAnswered {
                LongText(text: question.answer ?? "")
                HStack(spacing: 4) {
                    Text(Wording.answered(question, me: ListStore.shared.me) + ",")
                    if let at = question.answeredAt { Ago(date: at, timeline: true) }
                    if canChange {
                        Text("·").accessibilityHidden(true)
                        Button("Change answer", action: change)
                            .buttonStyle(.plain)
                            .fontWeight(.semibold)
                            .foregroundStyle(Theme.link)
                    }
                }
                .font(.callout)
                .foregroundStyle(Theme.secondary)
            } else {
                HStack(spacing: 4) {
                    Text("Closed without an answer" + (question.closedAt == nil ? "" : ","))
                    if let at = question.closedAt { Ago(date: at, timeline: true) }
                }
                .font(.callout)
                .foregroundStyle(Theme.secondary)
            }
        }
        .textSelection(.enabled)
    }
}

/// A linked to-do: how it belongs to this one, its title and its status.
private struct LinkedRow: View {
    let link: LinkedItem
    let ownWindow: Bool

    /// As in the list: "Needs you" while it has an open question.
    private var status: String { Wording.status(link.status, group: link.group) }

    var body: some View {
        GridRow {
            Text(Wording.relation(link.relation)).foregroundStyle(Theme.secondary).frame(width: 96, alignment: .leading)
            VStack(alignment: .leading, spacing: 1) {
                Button {
                    if ownWindow { Windows.shared.showItem(link.id) } else { ListStore.shared.open(link) }
                } label: {
                    Text(link.title)
                        .foregroundStyle(Theme.link)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("\(Wording.relation(link.relation)): \(link.title), \(status)")
                .help("Open this to-do")
                if let by = link.createdBy, let at = link.createdAt { Did("Added", by: by, at: at) }
            }
            Text(status).foregroundStyle(Theme.secondary).gridColumnAlignment(.trailing)
        }
    }
}

/// The newest entries, and the rest once asked for.
private struct ProgressList: View {
    let entries: [TimelineEntry]
    let kind: String
    @State private var expanded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ForEach(expanded ? entries : Array(entries.prefix(Wording.progressShown))) { e in
                ProgressRow(line: e, kind: kind, isNewest: e.id == entries.first?.id)
            }
            if entries.count > Wording.progressShown {
                MoreButton(expanded: $expanded).padding(.leading, 18)
            }
        }
    }
}

private struct ProgressRow: View {
    let line: TimelineEntry
    let kind: String
    let isNewest: Bool

    var body: some View {
        let words = Wording.progress(line, kind: kind)
        let author = line.entry.author
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Circle().fill(isNewest ? Theme.accent : Theme.ring)
                .frame(width: 8, height: 8)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 3) {
                Text("\(Text(words.text)) \(Text(Names.by(author, me: ListStore.shared.me)).foregroundStyle(Theme.secondary))")
                    .fixedSize(horizontal: false, vertical: true)
                if let chat = Wording.chat(author) {
                    Text(chat).font(.callout).foregroundStyle(Theme.secondary).fixedSize(horizontal: false, vertical: true)
                }
                if let note = words.note { LongText(text: note).foregroundStyle(Theme.secondary) }
            }
            .textSelection(.enabled)
            Spacer(minLength: 8)
            Ago(date: line.entry.at, timeline: true).foregroundStyle(Theme.secondary).fixedSize()
        }
    }
}

/// "Show more" and "Show less", for everything that is cut off.
private struct MoreButton: View {
    @Binding var expanded: Bool

    var body: some View {
        Button(Wording.more(expanded)) { expanded.toggle() }
            .buttonStyle(.plain)
            .font(.callout.weight(.semibold))
            .foregroundStyle(Theme.link)
    }
}

/// Text with links; five lines of it when it is long.
private struct LongText: View {
    let text: String
    @State private var expanded = false

    var body: some View {
        let long = Wording.isLong(text)
        VStack(alignment: .leading, spacing: 3) {
            Text(Markdown.inline(text))
                .tint(Theme.link)
                .lineLimit(long && !expanded ? 5 : nil)
                .fixedSize(horizontal: false, vertical: true)
            if long { MoreButton(expanded: $expanded) }
        }
    }
}

/// The person's notes: the height of five lines when they are long.
private struct LongMarkdown: View {
    let text: String
    @State private var expanded = false

    var body: some View {
        let cut = Wording.isLong(text) && !expanded
        VStack(alignment: .leading, spacing: 6) {
            MarkdownView(text: text)
                .frame(maxHeight: cut ? 95 : nil, alignment: .top)
                .clipped()
                .mask {
                    // The last line fades: it may be cut through.
                    LinearGradient(stops: [.init(color: .black, location: 0.75), .init(color: cut ? .clear : .black, location: 1)],
                                   startPoint: .top, endPoint: .bottom)
                }
            if Wording.isLong(text) { MoreButton(expanded: $expanded) }
        }
    }
}
