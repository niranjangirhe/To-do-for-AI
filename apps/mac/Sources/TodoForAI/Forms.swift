import SwiftUI
import TodoCore

/// Me, An agent, Someone else, with a name field for the last.
struct AssigneePicker: View {
    @Binding var assignee: Assignee
    var problem: String?
    @State private var name = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            Picker("Who is it for?", selection: Binding(
                get: { if case .someone = assignee { 2 } else { assignee == .me ? 0 : 1 } },
                set: { assignee = $0 == 0 ? .me : $0 == 1 ? .agent : .someone(name) }
            )) {
                Text("Me").tag(0)
                Text("An agent").tag(1)
                Text("Someone else").tag(2)
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            if case .someone(let n) = assignee {
                TextField("Name", text: Binding(get: { n }, set: { name = $0; assignee = .someone($0) }), prompt: Text("Their name"))
                    .textFieldStyle(.roundedBorder)
                FieldProblem(problem)
            }
        }
    }
}

struct FieldProblem: View {
    let text: String?
    init(_ text: String?) { self.text = text }

    var body: some View {
        if let text {
            Label(text, systemImage: "exclamationmark.triangle.fill")
                .font(.callout)
                .foregroundStyle(Theme.needs)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
        }
    }
}

private struct PriorityPicker: View {
    @Binding var priority: String
    var body: some View {
        Picker("Priority", selection: $priority) {
            Text("Low").tag("low")
            Text("Normal").tag("normal")
            Text("High").tag("high")
        }
        .pickerStyle(.segmented)
        .labelsHidden()
    }
}

private struct ProjectPicker: View {
    @Binding var projectID: String
    /// The item's own project, in case it isn't loaded yet.
    var current: Project?

    var body: some View {
        let all = ListStore.shared.projects
        Picker("Project", selection: $projectID) {
            Text("No project").tag("")
            if let current, !all.contains(where: { $0.id == current.id }) { Text(current.name).tag(current.id) }
            ForEach(all) { Text($0.name).tag($0.id) }
        }
        .labelsHidden()
    }
}

private struct Labeled<Content: View>: View {
    let label: String
    /// The server's name for it, to scroll to when it has a problem.
    var field: String?
    var problem: String?
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label).fontWeight(.semibold)
            content.accessibilityLabel(label)
            FieldProblem(problem)
        }
        .id(field ?? label)
    }
}

// MARK: New

struct NewItemView: View {
    @Environment(\.dismiss) private var dismiss
    @Bindable private var store = ListStore.shared
    @State private var details = false
    @State private var saving = false
    @State private var error: String?
    @FocusState private var titleFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 7) {
                Text("New to-do").font(.system(size: 15, weight: .bold)).accessibilityAddTraits(.isHeader)
                TextField("What needs doing?", text: $store.newDraft.title)
                    .textFieldStyle(.roundedBorder)
                    .controlSize(.large)
                    .focused($titleFocused)
            }
            VStack(alignment: .leading, spacing: 7) {
                Text("Who is it for?").fontWeight(.semibold)
                AssigneePicker(assignee: $store.newDraft.assignee)
            }
            if details {
                Labeled(label: "Summary") {
                    TextField("What and why, in a sentence or two", text: $store.newDraft.summary, axis: .vertical)
                        .textFieldStyle(.roundedBorder)
                        .lineLimit(2...5)
                }
                HStack(alignment: .top, spacing: 16) {
                    Labeled(label: "Priority") { PriorityPicker(priority: $store.newDraft.priority) }
                    Labeled(label: "Project") { ProjectPicker(projectID: $store.newDraft.projectID) }
                }
            } else {
                Button("Add details") { details = true }
                    .buttonStyle(.plain).fontWeight(.semibold).foregroundStyle(Theme.link)
            }
            FieldProblem(error ?? (store.newDraft.hasTitle ? store.newDraft.problem : nil))
            HStack {
                Spacer()
                if saving { ProgressView().controlSize(.small) }
                Button("Cancel") {
                    store.newDraft = NewDraft()
                    dismiss()
                }
                .tint(.primary)
                .keyboardShortcut(.cancelAction)
                Button("Add") { Task { await save() } }
                    .prominentButton()
                    .keyboardShortcut(.defaultAction)
                    .disabled(!canAdd)
            }
            .controlSize(.large)
            // Command-Return too, as everywhere else that sends something.
            .background {
                Button("") { Task { await save() } }
                    .keyboardShortcut(.return, modifiers: .command)
                    .disabled(!canAdd)
                    .opacity(0)
                    .accessibilityHidden(true)
            }
        }
        .padding(22)
        .frame(width: 440)
        .onAppear {
            titleFocused = true
            if case .project(let id) = store.shownProject, store.newDraft == NewDraft() { store.newDraft.projectID = id }
            details = !store.newDraft.summary.isEmpty || !store.newDraft.projectID.isEmpty || store.newDraft.priority != "normal"
        }
    }

    private var canAdd: Bool { store.newDraft.hasTitle && store.newDraft.problem == nil && !saving }

    private func save() async {
        saving = true
        error = nil
        defer { saving = false }
        do {
            let item = try await store.add(store.newDraft)
            store.newDraft = NewDraft()
            dismiss()
            store.reveal(item.id)
            store.toastAdded(item)
        } catch {
            self.error = error.localizedDescription
        }
    }
}

// MARK: Edit

struct EditView: View {
    let id: String
    @Environment(\.dismiss) private var dismiss
    private var store: ListStore { .shared }

    @State private var original: ItemDraft?
    @State private var draft: ItemDraft?
    @State private var item: Item?
    @State private var saving = false
    @State private var error: (field: String?, message: String)?
    @State private var newerNotes = false
    @State private var question: Confirmation?
    @FocusState private var titleFocused: Bool

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Text("Edit to-do").font(.system(size: 15, weight: .bold)).accessibilityAddTraits(.isHeader)
                Spacer()
            }
            .padding(EdgeInsets(top: 20, leading: 22, bottom: 12, trailing: 22))
            if let draft = Binding($draft) {
                ScrollViewReader { scroll in
                    ScrollView { form(draft).padding(EdgeInsets(top: 2, leading: 22, bottom: 20, trailing: 22)) }
                        .onChange(of: error?.message) {
                            if let field = error?.field { withAnimation { scroll.scrollTo(field, anchor: .center) } }
                        }
                }
            } else if let error {
                VStack(spacing: 12) {
                    FieldProblem(error.message)
                    Button("Try Again") { Task { await load() } }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            }
            Divider()
            if newerNotes {
                FieldProblem("Someone saved newer notes for the agent while you were editing. Replace them with yours, or cancel to keep them. Replaced notes stay in the earlier versions.")
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(EdgeInsets(top: 12, leading: 22, bottom: 0, trailing: 22))
            }
            HStack(alignment: .center) {
                if draft != nil, let error, !shownFields.contains(error.field ?? "") { FieldProblem(error.message) }
                Spacer()
                if saving { ProgressView().controlSize(.small) }
                Button("Cancel") { if hasChanges { askToDiscard() } else { dismiss() } }
                    .tint(.primary)
                    .keyboardShortcut(.cancelAction)
                Button(newerNotes ? "Replace Notes" : "Save") { Task { await save() } }
                    .prominentButton()
                    .keyboardShortcut("s")
                    .disabled(!hasChanges || saving)
            }
            .controlSize(.large)
            .padding(16)
            .background {
                Button("") { Task { await save() } }
                    .keyboardShortcut(.return, modifiers: .command)
                    .disabled(!hasChanges || saving)
                    .opacity(0)
                    .accessibilityHidden(true)
            }
        }
        .frame(width: 560, height: 620)
        .interactiveDismissDisabled(hasChanges)
        .task { await load() }
        .confirms($question)
    }

    private func askToDiscard() {
        question = Confirmation(title: "Discard your changes?", button: "Discard Changes", cancel: "Keep Editing",
                                returnConfirms: false, action: { dismiss() })
    }

    private let shownFields = ["title", "summary", "for", "tags", "notes", "context"]

    private var hasChanges: Bool {
        guard let draft, let original else { return false }
        return draft != original
    }

    private func problem(_ field: String) -> String? { error?.field == field ? error?.message : nil }

    private func form(_ d: Binding<ItemDraft>) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            Labeled(label: "Title", field: "title", problem: problem("title")) {
                TextField("Title", text: d.title, axis: .vertical).textFieldStyle(.roundedBorder).lineLimit(1...3)
                    .focused($titleFocused)
                    .onAppear { titleFocused = true }
            }
            Labeled(label: "Summary", field: "summary", problem: problem("summary")) {
                TextField("What and why, in a sentence or two", text: d.summary, axis: .vertical)
                    .textFieldStyle(.roundedBorder).lineLimit(2...6)
            }
            Labeled(label: "Who is it for?", field: "for") { AssigneePicker(assignee: d.assignee, problem: problem("for")) }
            HStack(alignment: .top, spacing: 16) {
                Labeled(label: "Priority") { PriorityPicker(priority: d.priority) }
                Labeled(label: "Project") { ProjectPicker(projectID: d.projectID, current: item?.project) }
            }
            Labeled(label: "Tags", field: "tags", problem: problem("tags")) {
                TextField("Separate tags with commas", text: d.tags).textFieldStyle(.roundedBorder)
            }
            Labeled(label: "Notes", field: "notes", problem: problem("notes")) { editor(d.notes, height: 90) }
            Labeled(label: "Notes for the agent", field: "context", problem: problem("context")) {
                editor(d.context, height: 170, monospaced: true)
            }
        }
    }

    private func editor(_ text: Binding<String>, height: CGFloat, monospaced: Bool = false) -> some View {
        TextEditor(text: text)
            .font(monospaced ? .system(size: 12, design: .monospaced) : .body)
            .scrollContentBackground(.hidden)
            .padding(6)
            .frame(minHeight: height)
            .background(Theme.field, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(Theme.hairline))
    }

    private func load() async {
        error = nil
        do {
            let i = try await store.fresh(id)
            item = i
            original = ItemDraft(i, me: store.me)
            draft = original
        } catch {
            self.error = (nil, error.localizedDescription)
        }
    }

    private func save() async {
        guard let draft, let original else { return }
        if let p = draft.problem(me: store.me) { return error = p }
        saving = true
        error = nil
        defer { saving = false }
        do {
            let context = draft.context == original.context ? nil : draft.context
            if context != nil, let had = item {
                let now = try await store.fresh(id)
                if now.contextVersion != had.contextVersion {
                    // Ask once; the next Save replaces that version.
                    item = now
                    newerNotes = true
                    return
                }
            }
            try await store.update(id, draft.changes(from: original, me: store.me), context: context)
            dismiss()
            store.show(Toast("Saved"))
        } catch let e as APIError {
            error = (e.field == "for_agent" ? "for" : e.field, e.localizedDescription)
        } catch {
            self.error = (nil, error.localizedDescription)
        }
    }
}

// MARK: Earlier versions of the notes for the agent

struct HistoryView: View {
    let id: String
    @Environment(\.dismiss) private var dismiss
    private var store: ListStore { .shared }

    @State private var versions: [ContextVersion] = []
    @State private var selected: Int?
    @State private var changesOnly = true
    @State private var lines: [DiffLine] = []
    @State private var error: String?

    var body: some View {
        VStack(spacing: 0) {
            HSplitView {
                List(versions, selection: $selected) { v in
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Version \(v.version)").fontWeight(.semibold)
                        HStack(spacing: 4) {
                            Text(Names.author(v.author, me: store.me) + ",")
                            Ago(date: v.createdAt)
                        }
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    }
                    .padding(.vertical, 3)
                    .tag(v.version)
                }
                .listStyle(.sidebar)
                .frame(minWidth: 170, idealWidth: 190, maxWidth: 240)
                ScrollView {
                    if let error { FieldProblem(error).padding(16) }
                    LazyVStack(alignment: .leading, spacing: 0) {
                        ForEach(Array(lines.enumerated()), id: \.offset) { _, l in
                            HStack(alignment: .firstTextBaseline, spacing: 8) {
                                Text(l.kind == .added ? "+" : l.kind == .removed ? "−" : " ").frame(width: 10)
                                    .accessibilityLabel(l.kind == .added ? "Added" : l.kind == .removed ? "Removed" : "")
                                Text(l.text.isEmpty ? " " : l.text)
                                    .strikethrough(l.kind == .removed)
                                    .fixedSize(horizontal: false, vertical: true)
                                Spacer(minLength: 0)
                            }
                            .font(.system(size: 12, design: .monospaced))
                            .padding(.horizontal, 14)
                            .padding(.vertical, 1.5)
                            .background(l.kind == .added ? Theme.accent.opacity(0.16) : l.kind == .removed ? Theme.needs.opacity(0.14) : .clear)
                        }
                    }
                    .padding(.vertical, 10)
                    .textSelection(.enabled)
                }
                .frame(minWidth: 380, maxWidth: .infinity, maxHeight: .infinity)
                .background(Theme.detailBackground)
            }
            Divider()
            HStack {
                Toggle("Show what changed", isOn: $changesOnly).disabled(selected == 1)
                Spacer()
                Button("Close") { dismiss() }.tint(.primary).keyboardShortcut(.cancelAction)
            }
            .padding(14)
        }
        .frame(width: 740, height: 520)
        .task {
            do {
                versions = try await store.versions(id)
                selected = versions.first?.version
            } catch { self.error = error.localizedDescription }
        }
        .task(id: "\(selected ?? 0) \(changesOnly)") { await show() }
    }

    private func show() async {
        guard let selected else { return }
        do {
            let text = try await store.context(id, version: selected)
            let old = changesOnly && selected > 1 ? try await store.context(id, version: selected - 1) : nil
            let result = await Task.detached { DiffLine.between(old ?? text, text) }.value
            guard !Task.isCancelled else { return }
            lines = result
            error = nil
        } catch is CancellationError {
        } catch { self.error = error.localizedDescription }
    }
}
