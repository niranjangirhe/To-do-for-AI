import AppKit
import SwiftUI

/// The app's windows. Managed with AppKit rather than SwiftUI `Window`
/// scenes so none opens by itself at launch on macOS 14, and so the Dock
/// icon shows exactly while one is open.
@MainActor
final class Windows: NSObject, NSWindowDelegate {
    static let shared = Windows()

    enum ID: Hashable {
        case list, settings, setup, activity, item(String)

        var frameName: String {
            switch self {
            case .list: "Window-list-2"  // 2: not the old web window's size
            case .settings: "Window-settings"
            case .setup: "Window-setup"
            case .activity: "Window-activity"
            case .item: "Window-item"
            }
        }
    }

    private var open: [ID: NSWindow] = [:]

    func showList(selecting id: String? = nil) {
        show(.list, title: "To-do for AI", size: NSSize(width: 1200, height: 780), minSize: NSSize(width: 820, height: 480),
             style: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView]) {
            MainView().environment(AppState.shared)
        }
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
            ActivityView().tint(Theme.accent)
        }
    }

    func showSettings(tab: SettingsTab? = nil) {
        if let tab { AppState.shared.settingsTab = tab }
        show(.settings, title: "To-do for AI Settings", size: NSSize(width: 580, height: 560)) {
            SettingsView().environment(AppState.shared).tint(Theme.accent)
        }
    }

    func showSetup() {
        show(.setup, title: "Welcome to To-do for AI", size: NSSize(width: 560, height: 700)) {
            SetupView().environment(AppState.shared).tint(Theme.accent)
        }
    }

    func close(_ id: ID) { open[id]?.close() }
    func closeItem(_ id: String) { close(.item(id)) }

    /// The to-do the commands in the To-do menu act on: the key window's.
    var currentItem: String? {
        guard let key = NSApp.keyWindow, key.attachedSheet == nil,
              let id = open.first(where: { $0.value === key })?.key else { return nil }
        switch id {
        case .item(let item): return item
        case .list:
            let store = ListStore.shared
            return store.phase == .ready ? store.selection.flatMap { store.row($0) == nil ? nil : $0 } : nil
        default: return nil
        }
    }

    func isKey(item id: String) -> Bool { open[.item(id)].map { $0 === NSApp.keyWindow || $0 === NSApp.mainWindow } ?? false }
    var isListKey: Bool { NSApp.isActive && open[.list].map { $0 === NSApp.keyWindow } ?? false }
    var list: NSWindow? { open[.list] }

    private func show<V: View>(_ id: ID, title: String, size: NSSize, minSize: NSSize? = nil,
                               style: NSWindow.StyleMask = [.titled, .closable],
                               content: () -> V) {
        let w: NSWindow
        if let existing = open[id] {
            w = existing
        } else {
            w = NSWindow(contentRect: NSRect(origin: .zero, size: size), styleMask: style,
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
        case .list, .item: true
        default: false
        }
    }

    func windowWillClose(_ notification: Notification) {
        guard let w = notification.object as? NSWindow,
              let id = open.first(where: { $0.value === w })?.key else { return }
        w.contentViewController = nil
        open[id] = nil
        if id == .setup { UserDefaults.standard.set(true, forKey: SetupView.shownKey) }
        if open.isEmpty { NSApp.setActivationPolicy(.accessory) }
    }
}
