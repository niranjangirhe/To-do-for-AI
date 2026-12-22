import SwiftUI
import TodoCore

/// The middle column: the to-dos of the chosen view, in their groups.
struct ListPane: View {
    @Bindable private var store = ListStore.shared

    var body: some View {
        let groups = store.visible
        let count = groups.reduce(0) { $0 + $1.items.count }
        ZStack {
            List(selection: $store.selection) {
                ForEach(groups) { g in
                    Section {
                        ForEach(g.items) { item in
                            Row(item: item, isSelected: store.selection == item.id)
                                .tag(item.id)
                                .listRowBackground(SelectionBackground(isSelected: store.selection == item.id))
                        }
                    } header: {
                        Text(g.group.title)
                            .font(.callout.weight(.semibold))
                            .foregroundStyle(Theme.secondary)
                    }
                    .listSectionSeparator(.hidden)
                }
            }
            .listStyle(.inset)
            .scrollContentBackground(.hidden)
            .contextMenu(forSelectionType: String.self) { ids in
                if let id = ids.first, store.row(id) != nil { ItemMenu(id: id) }
            } primaryAction: { ids in
                if let id = ids.first, store.row(id) != nil { Windows.shared.showItem(id) }
            }
            if groups.isEmpty {
                if store.searching || !store.isLoaded {
                    ProgressView().controlSize(.small)
                } else {
                    Text(store.isSearching ? "Nothing found for “\(store.query)”." : "Nothing here right now.")
                        .foregroundStyle(Theme.secondary)
                        .multilineTextAlignment(.center)
                        .padding(30)
                }
            }
        }
        .background(Theme.listBackground)
        .navigationTitle(store.isSearching ? "Search" : store.scope.title)
        .navigationSubtitle(Wording.count(count))
        .toolbar {
            ToolbarItem {
                Button { Actions.newItem() } label: { Label("New To-do", systemImage: "plus") }
                    .help("New to-do (⌘N)")
                    .disabled(store.isOffline)
            }
        }
    }
}

/// The selected row is the app's green while its window is in front, whether
/// or not the list has the keyboard, as the to-do beside it stays in use.
private struct SelectionBackground: View {
    let isSelected: Bool
    @Environment(\.controlActiveState) private var active

    var body: some View {
        RoundedRectangle(cornerRadius: 12, style: .continuous)
            .fill(isSelected ? (active == .inactive ? Theme.hairline : Theme.accent) : .clear)
            .padding(.horizontal, 10)
            .background(TableTuning())
    }
}

/// What SwiftUI's List doesn't offer: no system highlight under our own (it
/// follows the system accent colour), and headings that scroll with their
/// rows instead of sticking to the top with a line.
private struct TableTuning: NSViewRepresentable {
    /// Behind a row, so that its table is the one above it in the view tree.
    final class Probe: NSView {
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            tune()
        }

        func tune() {
            var v = superview
            while let up = v, !(up is NSTableView) { v = up.superview }
            guard let table = v as? NSTableView else { return }
            if table.selectionHighlightStyle != .none { table.selectionHighlightStyle = .none }
            if table.floatsGroupRows { table.floatsGroupRows = false }
        }
    }

    func makeNSView(context: Context) -> Probe { Probe() }
    func updateNSView(_ view: Probe, context: Context) {
        // SwiftUI may set both again in the update this is part of.
        DispatchQueue.main.async { [weak view] in view?.tune() }
    }
}

private struct Row: View {
    let item: ItemSummary
    let isSelected: Bool
    @Environment(\.controlActiveState) private var active
    private var store: ListStore { .shared }

    var body: some View {
        let done = item.group == .done
        let isSelected = isSelected && active != .inactive
        HStack(alignment: .top, spacing: 10) {
            Button { store.toggleDone(item.id) } label: {
                CheckCircle(isDone: done, isCancelled: item.status == "cancelled", onAccent: isSelected)
            }
            .buttonStyle(.plain)
            .disabled(store.isOffline)
            .accessibilityLabel(done ? "Mark as not done: \(item.title)" : "Mark as done: \(item.title)")
            .help(done ? "Move back to your list" : "Mark as done")

            VStack(alignment: .leading, spacing: 1) {
                Text(item.title)
                    .fontWeight(.semibold)
                    .strikethrough(done)
                    .lineLimit(2)
                    .foregroundStyle(isSelected ? Color.white : .primary)
                if let s = item.summary, !s.isEmpty {
                    Text(s).lineLimit(1).foregroundStyle(isSelected ? Color.white : Theme.secondary)
                }
                HStack(spacing: 5) {
                    Image(systemName: item.status == "cancelled" ? "xmark.circle" : Theme.symbol(item.group))
                        .accessibilityHidden(true)
                    Text(Wording.rowStatus(item, lastStep: store.lastStep(item.id))).lineLimit(1)
                    if item.isHandoff {
                        Text("Handoff")
                            .font(.caption.weight(.medium))
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1)
                            .background(isSelected ? Color.white.opacity(0.22) : Theme.hairline, in: Capsule())
                            .fixedSize()
                    }
                    Spacer(minLength: 4)
                    Ago(date: item.updatedAt)
                        .foregroundStyle(isSelected ? Color.white : Theme.secondary)
                        .fixedSize()
                }
                .font(.callout)
                .foregroundStyle(isSelected ? Color.white : item.status == "cancelled" ? Theme.secondary : Theme.color(item.group))
                .padding(.top, 2)
            }
        }
        .padding(.vertical, 7)
        .contentShape(Rectangle())
        .help(item.title)
        .listRowSeparator(.hidden)
        .swipeActions(edge: .trailing, allowsFullSwipe: false) {
            Button { store.toggleDone(item.id) } label: {
                Label(done ? "Move Back" : "Done", systemImage: done ? "arrow.uturn.backward" : "checkmark")
            }
            .tint(Theme.accent)
            .disabled(store.isOffline)
            Button { store.copyPrompt(item.id) } label: { Label("Copy", systemImage: "square.on.square") }
                .tint(Color(nsColor: Theme.copyNS))
        }
    }
}

struct CheckCircle: View {
    let isDone: Bool
    var isCancelled = false
    var onAccent = false

    var body: some View {
        ZStack {
            Circle().strokeBorder(onAccent ? .white : isDone && !isCancelled ? Theme.accent : Theme.ring, lineWidth: 1.5)
            if isDone {
                Circle().fill(onAccent ? .white : isCancelled ? Theme.ring : Theme.accent)
                Image(systemName: isCancelled ? "xmark" : "checkmark").font(.system(size: 10, weight: .bold))
                    .foregroundStyle(onAccent ? Theme.accent : .white)
            }
        }
        .frame(width: 20, height: 20)
        .contentShape(Circle().inset(by: -4))
    }
}
