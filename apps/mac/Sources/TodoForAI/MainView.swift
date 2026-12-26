import SwiftUI
import TodoCore

/// The main window: the list, with Settings and setup as its other pages.
struct MainView: View {
    @Bindable private var store = ListStore.shared
    @Environment(AppState.self) private var state
    @State private var columns: NavigationSplitViewVisibility = .all

    var body: some View {
        Group {
            switch Pages.shared.page {
            case .list: list
            case .settings: SettingsView()
            case .setup: SetupView()
            }
        }
        .overlay(alignment: .bottom) { ToastView() }
        .sheet(item: Bindable(Sheets.shared).main) { SheetContent(request: $0) }
        .confirms(Bindable(Sheets.shared).mainQuestion)
        .tint(Theme.accent)
    }

    /// Sidebar, list and the selected to-do, or why there is no list.
    private var list: some View {
        Group {
            switch store.phase {
            case .loading:
                ProgressView("Getting your to-dos…")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Theme.detailBackground)
                    .overlay(alignment: .bottomLeading) { settings }
            case .ready where store.isEmpty:
                TryItOut().overlay(alignment: .bottomLeading) { settings }
            case .ready:
                split
            case .stopped:
                StateScreen(symbol: "wifi.slash", title: "The list is stopped",
                            text: "Agents can’t save or read to-dos until you start it again. Nothing was lost.") {
                    Button(state.busy ? "Starting…" : "Start") { Task { await state.startServer() } }
                        .prominentButton()
                        .disabled(state.busy)
                    if let error = state.lastError {
                        Text(error).foregroundStyle(Theme.needs).multilineTextAlignment(.center).textSelection(.enabled)
                    }
                }
                .overlay(alignment: .bottomLeading) { settings }
            case .signedOut:
                StateScreen(symbol: "lock", title: "Can’t sign in to your list",
                            text: "The server didn’t accept this app’s access token. Restart the server, then try again.") {
                    tryAgain
                    connectionSettings
                }
            case .problem(let message):
                StateScreen(symbol: "exclamationmark.triangle", title: "Can’t open your list", text: message) {
                    tryAgain
                    Button("Settings") { Windows.shared.showSettings(tab: state.place == .online ? .list : .general) }
                        .buttonStyle(.link).tint(Theme.link)
                }
            }
        }
    }

    /// Where the sidebar has it, for the screens without one.
    private var settings: some View {
        VStack(alignment: .leading, spacing: 0) {
            SyncLine().fixedSize()
            settingsButton
        }
    }

    private var settingsButton: some View {
        Button { Windows.shared.showSettings() } label: {
            Label("Settings", systemImage: "gearshape")
                .foregroundStyle(Theme.secondary)
                .padding(18)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help("Settings (⌘,)")
    }

    private var tryAgain: some View { Button("Try Again") { store.retry() }.prominentButton() }

    private var connectionSettings: some View {
        Button("List Settings") { Windows.shared.showSettings(tab: .list) }
            .buttonStyle(.plain)
            .fontWeight(.semibold)
            .foregroundStyle(Theme.link)
    }

    private var split: some View {
        NavigationSplitView(columnVisibility: $columns) {
            Sidebar()
                .navigationSplitViewColumnWidth(min: 190, ideal: 224, max: 300)
        } content: {
            Group {
                // A search looks through everything, from here too.
                if store.scope == .activity, !store.isSearching { ActivityPane() } else { ListPane() }
            }
                .navigationSplitViewColumnWidth(min: 280, ideal: 366, max: 520)
        } detail: {
            Group {
                if let id = store.selection, store.row(id) != nil {
                    DetailView(id: id).id(id)
                } else {
                    Text("Nothing selected")
                        .foregroundStyle(Theme.secondary)
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .background(Theme.detailBackground)
                }
            }
            .navigationSplitViewColumnWidth(min: 340, ideal: 600)
            .toolbar { ItemToolbar(id: store.selection) }
        }
        .navigationSplitViewStyle(.balanced)
        .searchable(text: $store.query, placement: .toolbar, prompt: "Search")
    }
}

/// A list without a single to-do: a prompt to give an agent, so that the
/// first one appears here by itself.
private struct TryItOut: View {
    @Environment(AppState.self) private var state

    var body: some View {
        let agents = (state.status?.agents ?? []).filter(\.configured).map(\.name)
        StateScreen(symbol: "checklist", title: "Try it out",
                    text: state.status == nil ? "" : Wording.tryItOut(agents: agents)) {
            if !agents.isEmpty {
                Text(Wording.firstPrompt)
                    .lineSpacing(3)
                    .textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(14)
                    .background(Theme.listBackground, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(Theme.hairline))
                    .frame(maxWidth: 400)
                Button("Copy Prompt") { ListStore.shared.copyFirstPrompt() }.prominentButton()
                Text(Wording.tryItOutHint).font(.callout).foregroundStyle(Theme.secondary)
            } else if state.status != nil {
                Button("Connect an Agent") { Windows.shared.showSettings(tab: .agents) }.prominentButton()
            }
            HStack(spacing: 20) {
                link("New To-do") { Actions.newItem() }
                if state.status != nil, state.place == .thisMac {
                    link("Use an Online List…") { Windows.shared.showSettings(tab: .list, choosing: .online) }
                }
            }
            .padding(.top, 6)
        }
    }

    private func link(_ title: String, action: @escaping () -> Void) -> some View {
        Button(title, action: action)
            .buttonStyle(.plain)
            .fontWeight(.semibold)
            .foregroundStyle(Theme.link)
    }
}

/// Copy Prompt, Edit, Done and More, for the list window and a to-do's own.
struct ItemToolbar: ToolbarContent {
    let id: String?
    private var store: ListStore { .shared }

    var body: some ToolbarContent {
        ToolbarItem(placement: .primaryAction) {
            Button { if let id { store.copyPrompt(id) } } label: {
                Label("Copy Prompt", systemImage: "square.on.square")
                    .labelStyle(.titleAndIcon)
                    .fontWeight(.semibold)
            }
            .prominentButton()
            .disabled(id == nil)
            .help("Copy the words that start this in an agent (⇧⌘C)")
        }
        if #available(macOS 26, *) { ToolbarSpacer(.fixed, placement: .primaryAction) }
        ToolbarItemGroup(placement: .primaryAction) {
            Button { if let id { Actions.edit(id) } } label: { Label("Edit", systemImage: "pencil") }
                .help("Edit (⌘E)")
                .disabled(id == nil)
            Button { if let id { store.toggleDone(id) } } label: {
                Label(isDone ? "Move Back to List" : "Mark as Done", systemImage: isDone ? "arrow.uturn.backward" : "checkmark")
            }
            .help(isDone ? "Move back to your list (⌘Return)" : "Mark as done (⌘Return)")
            .disabled(id == nil)
            Menu {
                if let id { ItemMenu(id: id, inDetail: true) }
            } label: {
                Label("More", systemImage: "ellipsis")
            }
            .tint(.primary)
            .menuIndicator(.hidden)
            .help("More")
            .disabled(id == nil)
        }
        if #available(macOS 26, *) { ToolbarSpacer(.flexible, placement: .primaryAction) }
    }

    private var isDone: Bool { id.flatMap { store.row($0) }?.group == .done }
}

/// The commands for one to-do: a row's context menu and the toolbar's More.
struct ItemMenu: View {
    let id: String
    var inDetail = false
    private var store: ListStore { .shared }

    var body: some View {
        if !inDetail {
            Button("Copy Prompt") { store.copyPrompt(id) }
        }
        Button("Copy ID") { store.copyID(id) }
        Divider()
        if !inDetail {
            Button(store.row(id)?.group == .done ? "Move Back to List" : "Mark as Done") { store.toggleDone(id) }
            Button("Edit…") { Actions.edit(id) }
        }
        Button("Open in New Window") { Windows.shared.showItem(id) }
        Button("Open in Browser") { store.openInBrowser(item: id) }
        Divider()
        Button("Delete…", role: .destructive) { Actions.delete(id) }
    }
}

/// Commands that open something, shared by the menus, toolbar and panel.
@MainActor
enum Actions {
    static func newItem() {
        Windows.shared.showList()
        Sheets.shared.main = .new
    }

    static func edit(_ id: String) { Sheets.shared.present(.edit(id)) }
    static func history(_ id: String) { Sheets.shared.present(.history(id)) }

    static func delete(_ id: String) {
        guard let row = ListStore.shared.row(id) else { return }
        Sheets.shared.ask(Confirmation(
            title: "Delete “\(row.title)”?", text: "Its progress and notes are deleted too. This can’t be undone.",
            button: "Delete", action: { Task { await ListStore.shared.delete(id) } }), about: id)
    }
}

enum SheetRequest: Identifiable, Hashable {
    case new, edit(String), history(String)
    var id: Self { self }
    var itemID: String? {
        switch self {
        case .new: nil
        case .edit(let id), .history(let id): id
        }
    }
}

/// Which sheet is open: one for the list window, one for each to-do window.
@MainActor
@Observable
final class Sheets {
    static let shared = Sheets()
    var main: SheetRequest?
    var item: SheetRequest?
    /// Questions over the main window, and over one to-do's own window.
    var mainQuestion: Confirmation?
    var itemQuestions: [String: Confirmation] = [:]

    /// On the window the command came from, as `present`.
    func ask(_ c: Confirmation, about id: String? = nil) {
        if let id, Windows.shared.isKey(item: id) {
            itemQuestions[id] = c
        } else {
            Windows.shared.showMain()
            mainQuestion = c
        }
    }

    /// On the window the command came from.
    func present(_ r: SheetRequest) {
        if let id = r.itemID, Windows.shared.isKey(item: id) {
            item = r
        } else {
            Windows.shared.showList()
            main = r
        }
    }
}

struct SheetContent: View {
    let request: SheetRequest

    var body: some View {
        Group {
            switch request {
            case .new: NewItemView()
            case .edit(let id): EditView(id: id)
            case .history(let id): HistoryView(id: id)
            }
        }
        .tint(Theme.accent)
    }
}

/// A to-do in its own window (double-click a row).
struct ItemWindowView: View {
    let id: String
    private var store: ListStore { .shared }
    @Bindable private var sheets = Sheets.shared

    var body: some View {
        Group {
            if let row = store.row(id) {
                NavigationStack {
                    DetailView(id: id, ownWindow: true)
                        .navigationTitle(row.title)
                        .toolbar { ItemToolbar(id: id) }
                }
            } else {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .overlay(alignment: .bottom) { ToastView() }
        .sheet(item: Binding(get: { sheets.item?.itemID == id ? sheets.item : nil }, set: { sheets.item = $0 })) {
            SheetContent(request: $0)
        }
        .confirms(Binding(get: { sheets.itemQuestions[id] }, set: { sheets.itemQuestions[id] = $0 }))
        .tint(Theme.accent)
        .onAppear { store.watch(id) }
        .onDisappear { store.unwatch(id); sheets.itemQuestions[id] = nil }
    }
}
