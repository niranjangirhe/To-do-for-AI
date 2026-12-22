import SwiftUI
import TodoCore

/// Quick Add, from anywhere with its shortcut: a title, and as much more as
/// wanted. What is typed stays until it is added.
@MainActor
final class QuickAdd {
    static let shared = QuickAdd()
    private lazy var panel = FloatingPanel { QuickAddView() }

    func show() { if !panel.isVisible { panel.showCentred(width: 530) } }
    func toggle() { panel.isVisible ? close() : show() }
    func close() { panel.close() }
}

private struct QuickAddView: View {
    @Bindable private var store = ListStore.shared
    @AppStorage("quickAddProject") private var lastProject = ""
    @State private var details = false
    @State private var saving = false
    @State private var error: String?
    @State private var added: Item?
    @State private var copied = false
    @FocusState private var focus: Field?
    private enum Field { case title, name, summary }

    var body: some View {
        Group {
            if let added { confirmation(added) } else { form }
        }
        .padding(18)
        .frame(width: 530)
        .fixedSize(horizontal: false, vertical: true)
        .panelSurface(cornerRadius: 28)
        .tint(Theme.accent)
        .onAppear {
            focus = .title
            if store.quickDraft == NewDraft(), store.projects.contains(where: { $0.id == lastProject }) {
                store.quickDraft.projectID = lastProject
            }
            details = !store.quickDraft.summary.isEmpty || store.quickDraft.priority != "normal"
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Quick Add")
    }

    private var form: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 12) {
                Image(systemName: "plus").font(.system(size: 18, weight: .medium)).foregroundStyle(Theme.link)
                    .accessibilityHidden(true)
                TextField("What needs doing?", text: $store.quickDraft.title)
                    .textFieldStyle(.plain)
                    .font(.system(size: 21))
                    .focused($focus, equals: .title)
                    .onSubmit { save(copy: false) }
                    .accessibilityLabel("New to-do")
                if saving { ProgressView().controlSize(.small) }
            }
            .padding(.horizontal, 4)
            HStack(spacing: 8) {
                forMenu
                projectMenu
                Button(details ? "Hide details" : "Add details") {
                    details.toggle()
                    focus = details ? .summary : .title
                }
                .chip()
            }
            .controlSize(.large)
            if case .someone(let name) = store.quickDraft.assignee {
                TextField("Their name", text: Binding(get: { name }, set: { store.quickDraft.assignee = .someone($0) }))
                    .textFieldStyle(.roundedBorder)
                    .focused($focus, equals: .name)
                    .onSubmit { save(copy: false) }
            }
            if details {
                TextField("Summary: what and why, in a sentence or two", text: $store.quickDraft.summary, axis: .vertical)
                    .textFieldStyle(.roundedBorder)
                    .lineLimit(2...4)
                    .focused($focus, equals: .summary)
                    .onSubmit { save(copy: false) }
                HStack {
                    Text("Priority")
                    Picker("Priority", selection: $store.quickDraft.priority) {
                        Text("Low").tag("low")
                        Text("Normal").tag("normal")
                        Text("High").tag("high")
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    .fixedSize()
                }
            }
            FieldProblem(error ?? (store.quickDraft.hasTitle ? store.quickDraft.problem : nil))
            HStack {
                Text("Return adds it")
                Spacer()
                Button("⌘Return adds it and copies the prompt") { save(copy: true) }
                    .buttonStyle(.plain)
                    .keyboardShortcut(.return, modifiers: .command)
            }
            .padding(.horizontal, 4)
        }
    }

    private func confirmation(_ item: Item) -> some View {
        HStack(spacing: 12) {
            Image(systemName: "checkmark.circle.fill").font(.system(size: 20)).foregroundStyle(Theme.link)
            Text(copied ? "Added, and the prompt is copied" : "Added").font(.system(size: 15, weight: .semibold))
            Spacer()
            if !copied {
                Button("Copy prompt") {
                    store.copyPrompt(item.id)
                    copied = true
                }
                .chip()
            }
            Button("Open") {
                QuickAdd.shared.close()
                Windows.shared.showList(selecting: item.id)
            }
            .chip()
        }
        .task {
            try? await Task.sleep(for: .seconds(3))
            if !Task.isCancelled { QuickAdd.shared.close() }
        }
    }

    private var forMenu: some View {
        Menu {
            Button("Me") { store.quickDraft.assignee = .me }
            Button("An agent") { store.quickDraft.assignee = .agent }
            Button("Someone else…") {
                store.quickDraft.assignee = .someone("")
                focus = .name
            }
        } label: {
            switch store.quickDraft.assignee {
            case .me: Text("For: me")
            case .agent: Text("For: an agent")
            case .someone(let n): Text(n.isEmpty ? "For: someone else" : "For: \(n)")
            }
        }
        .menuIndicator(.hidden)
        .chip()
        .fixedSize()
    }

    private var projectMenu: some View {
        let name = store.projects.first { $0.id == store.quickDraft.projectID }?.name ?? "No project"
        return Menu {
            Button("No project") { store.quickDraft.projectID = "" }
            ForEach(store.projects) { p in Button(p.name) { store.quickDraft.projectID = p.id } }
        } label: {
            Label(name, systemImage: "folder").labelStyle(.titleAndIcon).lineLimit(1)
        }
        .menuIndicator(.hidden)
        .chip()
        .fixedSize()
        .accessibilityLabel("Project: \(name)")
    }

    private func save(copy: Bool) {
        guard store.quickDraft.hasTitle, store.quickDraft.problem == nil, !saving else { return }
        saving = true
        error = nil
        Task {
            defer { saving = false }
            do {
                let project = store.quickDraft.projectID
                let item = try await store.add(store.quickDraft)
                lastProject = project
                store.quickDraft = NewDraft()
                if copy { store.copyPrompt(item.id) }
                copied = copy
                added = item
            } catch {
                self.error = error.localizedDescription
            }
        }
    }
}
