import AppKit
import SwiftUI
import TodoCore

/// The app's windows. Managed with AppKit rather than SwiftUI `Window`
/// scenes so none opens by itself at launch on macOS 14, and so the Dock
/// icon shows exactly while one is open.
@MainActor
final class Windows: NSObject, NSWindowDelegate {
    static let shared = Windows()

    enum ID: Hashable {
        case list, activity, item(String)

        var frameName: String {
            switch self {
            case .list: "Window-list-2"  // 2: not the old web window's size
            case .activity: "Window-activity"
            case .item: "Window-item"
            }
        }
    }

    private var open: [ID: NSWindow] = [:]

    /// The main window with the page it was on, so that opening the app again
    /// doesn't hide an unfinished setup.
    func showMain() {
        show(.list, title: "To-do for AI", size: NSSize(width: 1200, height: 780), minSize: NSSize(width: 820, height: 480),
             style: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView]) {
            MainView().environment(AppState.shared)
        }
    }

    func showList(selecting id: String? = nil) {
        Pages.shared.showList()
        showMain()
        if let id { ListStore.shared.reveal(id) }
    }

    /// A to-do in its own window.
    func showItem(_ id: String) {
        show(.item(id), title: ListStore.shared.row(id)?.title ?? "To-do", size: NSSize(width: 620, height: 640),
             minSize: NSSize(width: 420, height: 360),
             style: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView]) {
            ItemWindowView(id: id).environment(AppState.shared)
        }
    }

    func showActivity() {
        show(.activity, title: "Activity", size: NSSize(width: 480, height: 560), minSize: NSSize(width: 380, height: 300),
             style: [.titled, .closable, .miniaturizable, .resizable]) {
            ActivityView { Windows.shared.showList(selecting: $0.itemId) }
                .frame(minWidth: 380, minHeight: 300)
                .tint(Theme.accent)
        }
    }

    /// Settings, a page of the main window. `choosing` opens Your List with
    /// that place chosen.
    func showSettings(tab: SettingsTab? = nil, choosing place: ListPlace? = nil) {
        if let tab { AppState.shared.settingsTab = tab }
        Pages.shared.listChoice = place
        Pages.shared.showSettings()
        showMain()
    }

    /// First-run setup, a page of the main window.
    func showSetup(welcomeBack: Bool = false) {
        Pages.shared.showSetup(welcomeBack: welcomeBack)
        showMain()
    }

    func close(_ id: ID) { open[id]?.close() }
    func closeItem(_ id: String) { close(.item(id)) }

    /// The to-do the commands in the To-do menu act on: the key window's.
    var currentItem: String? {
        guard let key = NSApp.keyWindow, key.attachedSheet == nil,
              let id = open.first(where: { $0.value === key })?.key else { return nil }
        switch id {
        case .item(let item): return Sheets.shared.itemQuestions[item] == nil ? item : nil
        case .list where Sheets.shared.mainQuestion != nil: return nil
        case .list where Pages.shared.page == .list:
            let store = ListStore.shared
            return store.phase == .ready ? store.selection.flatMap { store.row($0) == nil ? nil : $0 } : nil
        default: return nil
        }
    }

    var hasWindow: Bool { !open.isEmpty }
    func isKey(item id: String) -> Bool { open[.item(id)].map { $0 === NSApp.keyWindow || $0 === NSApp.mainWindow } ?? false }
    var isListKey: Bool { NSApp.isActive && Pages.shared.page == .list && open[.list].map { $0 === NSApp.keyWindow } ?? false }
    var list: NSWindow? { open[.list] }

    private func show<V: View>(_ id: ID, title: String, size: NSSize, minSize: NSSize? = nil,
                               style: NSWindow.StyleMask = [.titled, .closable],
                               content: () -> V) {
        let w: NSWindow
        if let existing = open[id] {
            w = existing
        } else {
            w = TabWindow(contentRect: NSRect(origin: .zero, size: size), styleMask: style,
                         backing: .buffered, defer: false)
            w.title = title
            let host = NSHostingController(rootView: content())
            if style.contains(.fullSizeContentView) {
                // SwiftUI's toolbar, title and search field go in the window's own toolbar.
                host.sceneBridgingOptions = .all
                host.sizingOptions = []
                w.toolbarStyle = .unified
            }
            w.contentViewController = host
            w.setContentSize(size)
            if let minSize { w.contentMinSize = minSize }
            w.isReleasedWhenClosed = false
            w.tabbingMode = .disallowed
            w.collectionBehavior.insert(.fullScreenPrimary)
            let name = id.frameName
            if !w.setFrameUsingName(name) { w.center() }
            // Several to-do windows share one saved frame: the newest takes it.
            if case .item = id, let last = open.values.first(where: { $0.frameAutosaveName == name }) {
                last.setFrameAutosaveName("")
                w.setFrameTopLeftPoint(last.cascadeTopLeft(from: NSPoint(x: last.frame.minX, y: last.frame.maxY)))
            }
            w.setFrameAutosaveName(name)
            w.delegate = self
            open[id] = w
        }
        NSApp.setActivationPolicy(.regular)
        if w.isMiniaturized { w.deminiaturize(nil) }
        w.makeKeyAndOrderFront(nil)
        NSApp.activate()
        Updater.shared.windowOpened()
    }

    func windowDidBecomeKey(_ notification: Notification) {
        if notification.object as? NSWindow === open[.list] { ListStore.shared.refresh() }
    }

    /// The list and to-do windows share one undo history, for ⌘Z on Done.
    func windowWillReturnUndoManager(_ window: NSWindow) -> UndoManager? {
        usesListUndo(window) ? ListStore.shared.undoManager : nil
    }

    func usesListUndo(_ window: NSWindow) -> Bool {
        switch open.first(where: { $0.value === window })?.key {
        case .list: Pages.shared.page == .list
        case .item: true
        default: false
        }
    }

    func windowWillClose(_ notification: Notification) {
        guard let w = notification.object as? NSWindow,
              let id = open.first(where: { $0.value === w })?.key else { return }
        w.contentViewController = nil
        open[id] = nil
        if id == .list { Pages.shared.leaveSettings() }  // opens with the list next time
        if open.isEmpty { NSApp.setActivationPolicy(.accessory) }
    }
}

/// A window where Tab reaches everything. SwiftUI adds its columns and rows
/// after AppKit has worked out the order for Tab, and AppKit doesn't do so
/// again: Tab then left out the sidebar and the open to-do, and stayed on a
/// row of the list for good. So the order is worked out when Tab needs it.
private final class TabWindow: NSWindow {
    override func sendEvent(_ event: NSEvent) {
        if event.type == .keyDown, event.keyCode == 48 { recalculateKeyViewLoop() }  // Tab
        super.sendEvent(event)
    }
}
