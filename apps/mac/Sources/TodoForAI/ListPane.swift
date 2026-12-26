import SwiftUI
import TodoCore

/// The middle column: the to-dos of the chosen view, in their groups.
struct ListPane: View {
    @Bindable private var store = ListStore.shared

    var body: some View {
        let searching = store.isSearching
        let results = searching ? store.results : []
        let groups = searching ? [] : store.visible
        let count = searching ? results.count : groups.reduce(0) { $0 + $1.items.count }
        ZStack {
            List(selection: $store.selection) {
                // Best match first, whatever its status.
                ForEach(results) { row($0) }
                if !results.isEmpty { MoreFound() }
                ForEach(groups) { g in
                    Section {
                        ForEach(g.items) { row($0) }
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
            if count == 0 {
                if store.searching || !store.isLoaded {
                    ProgressView().controlSize(.small)
                } else {
                    VStack(spacing: 10) {
                        Text(searching ? nothingFound
                             : store.isFiltered ? "Nothing here matches the filter." : "Nothing here right now.")
                            .foregroundStyle(Theme.secondary)
                            .multilineTextAlignment(.center)
                        if searching, isNarrowed {
                            Button("Clear Filters") { store.choose(store.searchChoices.widened) }.linkStyle()
                        } else if store.isFiltered, !searching {
                            Button("Clear Filter") { store.filter = ListFilter() }.linkStyle()
                        }
                        if searching { MoreFound() }
                    }
                    .padding(30)
                }
            }
        }
        .safeAreaInset(edge: .top, spacing: 0) {
            // A search looks through everything, and has badges of its own.
            if searching { SearchBadges() } else if store.scope.isProject || !store.projects.isEmpty { FilterBar() }
        }
        .background(Theme.listBackground)
        .navigationTitle(store.isSearching ? "Search" : store.scope.title)
        .navigationSubtitle(Wording.count(count))
        .toolbar { NewItemButton() }
    }

    private func row(_ item: ItemSummary) -> some View {
        Row(item: item, isSelected: store.selection == item.id)
            .tag(item.id)
            .listRowBackground(SelectionBackground(isSelected: store.selection == item.id))
    }

    /// The badges that leave something out don't count for an ID.
    private var isNarrowed: Bool { store.searchChoices.isNarrowed && store.searchInfo?.id == nil }

    private var nothingFound: String {
        if store.searchInfo?.id != nil {
            return switch store.searchInfo?.match {
            case .linked: "No to-do is linked to it."
            case .mentions: "No to-do mentions this ID."
            default: "No to-do has this ID."
            }
        }
        return "Nothing found for “\(store.query)”" + (isNarrowed ? " with these filters." : ".")
    }
}

private extension Button {
    /// A command in the list, in words.
    @MainActor func linkStyle() -> some View {
        buttonStyle(.plain).fontWeight(.semibold).foregroundStyle(Theme.link)
    }
}

/// After the results: what else the search found.
private struct MoreFound: View {
    private var store: ListStore { .shared }

    var body: some View {
        if let more = store.searchInfo?.more {
            HStack(spacing: 8) {
                Text(more.text).foregroundStyle(Theme.secondary)
                Button("Show") {
                    var c = store.searchChoices
                    c.match = more.match
                    store.choose(c)
                }
                .linkStyle()
                .accessibilityLabel("Show: \(more.text)")
            }
            .font(.callout)
            .padding(.vertical, 8)
            .listRowSeparator(.hidden)
            .selectionDisabled()
        }
    }
}

/// Under the search field while something is typed: which of the to-dos it
/// found are listed.
private struct SearchBadges: View {
    private var store: ListStore { .shared }

    var body: some View {
        if let info = store.searchInfo {
            Flow(spacing: 6) {
                ForEach(info.offered, id: \.self) { m in
                    let n = info.count(m)
                    badge("\(m.title) \(n)", isOn: m == info.match, reads: "\(m.title), \(Wording.count(n))", help: m.help) { $0.match = m }
                }
                // An ID is one to-do: nothing to leave out.
                if info.id == nil {
                    badge("Exact phrase", isOn: store.searchChoices.phrase, help: "Only the words next to each other, in this order") { $0.phrase.toggle() }
                    badge("Not done", isOn: store.searchChoices.notDone, help: "Leave out done and cancelled to-dos") { $0.notDone.toggle() }
                    if !store.projects.isEmpty { projects }
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 7)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.listBackground)
        }
    }

    private func badge(_ title: String, isOn: Bool, reads: String? = nil, help: String,
                       change: @escaping (inout SearchChoices) -> Void) -> some View {
        Button {
            var c = store.searchChoices
            change(&c)
            store.choose(c)
        } label: {
            Text(title).modifier(BadgeLook(isOn: isOn))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(reads ?? title)
        .accessibilityAddTraits(isOn ? .isSelected : [])
        .help(help)
    }

    private var projects: some View {
        let chosen = store.searchChoices.project
        let name = switch chosen {
        case .all: "All"
        case .noProject: "No project"
        case .project(let id): store.projects.first { $0.id == id }?.name ?? ""
        }
        return Menu {
            Picker("Project", selection: Binding(get: { chosen }, set: { p in
                var c = store.searchChoices
                c.project = p
                store.choose(c)
            })) {
                Text("All projects").tag(ProjectFilter.all)
                ForEach(store.projects) { Text($0.name).tag(ProjectFilter.project(id: $0.id)) }
                Text("No project").tag(ProjectFilter.noProject)
            }
            .pickerStyle(.inline)
            .labelsHidden()
        } label: {
            HStack(spacing: 5) {
                Text("Project: \(name)").lineLimit(1).truncationMode(.middle)
                Image(systemName: "chevron.down").font(.caption2.weight(.semibold)).accessibilityHidden(true)
            }
            .modifier(BadgeLook(isOn: chosen != .all))
        }
        .menuStyle(.button)
        .buttonStyle(.plain)
        .menuIndicator(.hidden)
        .accessibilityLabel("Project")
        .accessibilityValue(name)
        .help("Only one project")
    }
}

/// The shape of the filter and the search's badges.
private struct BadgeLook: ViewModifier {
    let isOn: Bool

    func body(content: Content) -> some View {
        content
            .font(.callout.weight(.medium))
            .foregroundStyle(isOn ? Theme.link : Theme.secondary)
            .padding(.horizontal, 10)
            .padding(.vertical, 4)
            .background(isOn ? Theme.accent.opacity(0.14) : Theme.hairline, in: Capsule())
            .contentShape(Capsule())
    }
}

/// One after the other, on as many lines as it takes.
private struct Flow: Layout {
    let spacing: CGFloat

    /// The split view also asks for the size at no width at all, and moves its
    /// columns out of the window to make room for that many lines.
    private let narrowest: CGFloat = 240

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        place(subviews, width: max(proposal.width ?? narrowest, narrowest)).size
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        for (view, frame) in zip(subviews, place(subviews, width: bounds.width).frames) {
            view.place(at: CGPoint(x: bounds.minX + frame.minX, y: bounds.minY + frame.minY), proposal: ProposedViewSize(frame.size))
        }
    }

    private func place(_ views: Subviews, width: CGFloat) -> (frames: [CGRect], size: CGSize) {
        var frames: [CGRect] = []
        var at = CGPoint.zero
        var line: CGFloat = 0, widest: CGFloat = 0
        for v in views {
            var size = v.sizeThatFits(.unspecified)
            // A long project name is cut, not the badge.
            if size.width > width { size = v.sizeThatFits(ProposedViewSize(width: width, height: nil)) }
            if at.x > 0, at.x + size.width > width {
                at = CGPoint(x: 0, y: at.y + line + spacing)
                line = 0
            }
            frames.append(CGRect(origin: at, size: size))
            at.x += size.width + spacing
            line = max(line, size.height)
            widest = max(widest, at.x - spacing)
        }
        return (frames, CGSize(width: widest, height: at.y + line))
    }
}

struct NewItemButton: ToolbarContent {
    var body: some ToolbarContent {
        ToolbarItem {
            Button { Actions.newItem() } label: { Label("New To-do", systemImage: "plus") }
                .help("New to-do (⌘N)")
        }
    }
}

/// Narrows the view down by what the sidebar didn't pick: a status view by
/// project, a project by status.
private struct FilterBar: View {
    @Bindable private var store = ListStore.shared

    var body: some View {
        HStack(spacing: 6) {
            Menu {
                if store.scope.isProject { statuses } else { projects }
            } label: {
                HStack(spacing: 5) {
                    Text("\(kind): \(chosen)").lineLimit(1).truncationMode(.middle)
                    Image(systemName: "chevron.down").font(.caption2.weight(.semibold)).accessibilityHidden(true)
                }
                .modifier(BadgeLook(isOn: store.isFiltered))
            }
            .menuStyle(.button)
            .buttonStyle(.plain)
            .menuIndicator(.hidden)
            .accessibilityLabel("Filter by \(kind.lowercased())")
            .accessibilityValue(chosen)
            .help("Filter by \(kind.lowercased())")
            if store.isFiltered {
                Button { store.filter = ListFilter() } label: {
                    Image(systemName: "xmark.circle.fill").foregroundStyle(Theme.secondary).contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Clear filter")
                .help("Clear filter")
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 7)
        .background(Theme.listBackground)
    }

    private var kind: String { store.scope.isProject ? "Status" : "Project" }

    private var chosen: String {
        if store.scope.isProject { return store.filter.group?.title ?? "All open" }
        return switch store.filter.project {
        case .all: "All"
        case .noProject: "No project"
        case .project(let id): store.projects.first { $0.id == id }?.name ?? ""
        }
    }

    private var statuses: some View {
        Picker("Status", selection: $store.filter.group) {
            Text(label("All open", store.count(in: nil))).tag(ItemGroup?.none)
            ForEach(ItemGroup.allCases, id: \.self) { g in
                Text(label(g.title, store.count(in: g))).tag(ItemGroup?.some(g))
            }
        }
        .pickerStyle(.inline)
        .labelsHidden()
    }

    private var projects: some View {
        Picker("Project", selection: $store.filter.project) {
            Text(label("All projects", store.count(in: .all))).tag(ProjectFilter.all)
            ForEach(store.projects) { p in
                Text(label(p.name, store.count(in: .project(id: p.id)))).tag(ProjectFilter.project(id: p.id))
            }
            Text(label("No project", store.count(in: .noProject))).tag(ProjectFilter.noProject)
        }
        .pickerStyle(.inline)
        .labelsHidden()
    }

    private func label(_ name: String, _ count: Int?) -> String { count.map { "\(name) (\($0))" } ?? name }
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
            .accessibilityLabel(done ? "Mark as not done: \(item.title)" : "Mark as done: \(item.title)")
            .help(done ? "Move back to your list" : "Mark as done")

            VStack(alignment: .leading, spacing: 1) {
                Text(item.title)
                    .fontWeight(.semibold)
                    .strikethrough(done)
                    .lineLimit(2)
                    .foregroundStyle(isSelected ? Color.white : .primary)
                HStack(alignment: .firstTextBaseline, spacing: 7) {
                    Text(item.id).font(.system(size: 11, design: .monospaced)).fixedSize()
                    if let s = item.summary, !s.isEmpty { Text(s).lineLimit(1) }
                }
                .foregroundStyle(isSelected ? Color.white : Theme.secondary)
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
