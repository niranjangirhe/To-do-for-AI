import SwiftUI
import TodoCore

/// The list window: sidebar, list and the selected to-do.
struct MainView: View {
    @Bindable private var store = ListStore.shared
    @Environment(AppState.self) private var state
    @State private var columns: NavigationSplitViewVisibility = .all

    var body: some View {
        Group {
            switch store.phase {
            case .loading:
                ProgressView("Getting your to-dos…")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Theme.detailBackground)
            case .ready where store.isEmpty:
                StateScreen(symbol: "checklist", title: "No to-dos yet",
                            text: "Add one yourself, or tell an agent:\n“save this as a to-do for later.”") {
                    Button("New To-do") { Actions.newItem() }.prominentButton()
                }
            case _ where store.showsList:
                split
            case .ready:
                EmptyView()  // covered above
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
            case .unreachable:
                StateScreen(symbol: "info.circle", title: "Can’t reach your shared list",
                            text: "Check your internet connection, or the address in Settings. Nothing was lost.") {
                    tryAgain
                    connectionSettings
                }
            case .signedOut:
                StateScreen(symbol: "lock", title: "Can’t sign in to your list",
                            text: state.isLocal
                                ? "The server didn’t accept this app’s access token. Restart the server, then try again."
                                : "The server didn’t accept the access token. Enter it again in Settings.") {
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
        .overlay(alignment: .bottom) { ToastView() }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            if store.isOffline { OfflineBar(date: store.loadedAt) }
        }
        .sheet(item: Bindable(Sheets.shared).main) { SheetContent(request: $0) }
        .tint(Theme.accent)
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
            ListPane()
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
                .disabled(id == nil || store.isOffline)
            Button { if let id { store.toggleDone(id) } } label: {
                Label(isDone ? "Move Back to List" : "Mark as Done", systemImage: isDone ? "arrow.uturn.backward" : "checkmark")
            }
            .help(isDone ? "Move back to your list (⌘Return)" : "Mark as done (⌘Return)")
            .disabled(id == nil || store.isOffline)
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

/// Under the last copy of a shared list that can't be reached now.
private struct OfflineBar: View {
    let date: Date?

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: "info.circle").foregroundStyle(Theme.needs).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text("Can’t reach your shared list").fontWeight(.semibold)
                Text("You’re seeing the last copy from \(date?.formatted(date: .omitted, time: .shortened) ?? "before"). Changes are off until it reconnects.")
                    .foregroundStyle(Theme.secondary)
            }
            Spacer(minLength: 8)
            Button("List Settings") { Windows.shared.showSettings(tab: .list) }
                .buttonStyle(.plain).fontWeight(.semibold).foregroundStyle(Theme.link)
            Button("Try Again") { ListStore.shared.retry() }.prominentButton()
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 10)
        .background(Theme.askBackground)
        .overlay(alignment: .top) { Divider() }
        .accessibilityElement(children: .contain)
    }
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
                .disabled(store.isOffline)
            Button("Edit…") { Actions.edit(id) }
                .disabled(store.isOffline)
        }
        Button("Open in New Window") { Windows.shared.showItem(id) }
        Button("Open in Browser") { store.openInBrowser(item: id) }
        Divider()
        Button("Delete…", role: .destructive) { Actions.delete(id) }
            .disabled(store.isOffline)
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
        let alert = NSAlert()
        alert.messageText = "Delete “\(row.title)”?"
        alert.informativeText = "Its progress and notes are deleted too. This can’t be undone."
        alert.alertStyle = .warning
        alert.addButton(withTitle: "Delete").hasDestructiveAction = true
        alert.addButton(withTitle: "Cancel")
        guard let window = NSApp.keyWindow ?? NSApp.mainWindow else { return }
        alert.beginSheetModal(for: window) { answer in
            if answer == .alertFirstButtonReturn { Task { await ListStore.shared.delete(id) } }
        }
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
                    DetailView(id: id)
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
        .tint(Theme.accent)
        .onAppear { store.watch(id) }
        .onDisappear { store.unwatch(id) }
    }
}
