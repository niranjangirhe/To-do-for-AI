import AppKit
import SwiftUI

/// The app's windows (list, settings, quick add, setup). Managed with AppKit
/// rather than SwiftUI `Window` scenes so none opens by itself at launch on
/// macOS 14, and so the Dock icon shows exactly while one is open.
@MainActor
final class Windows: NSObject, NSWindowDelegate {
    static let shared = Windows()

    enum ID: String {
        case list, settings, quickAdd, setup
    }

    private var open: [ID: NSWindow] = [:]

    func showList() {
        show(.list, title: "To-do for AI", size: NSSize(width: 1100, height: 720),
             style: [.titled, .closable, .miniaturizable, .resizable]) { ListWindow() }
    }

    func showSettings(tab: SettingsTab? = nil) {
        if let tab { AppState.shared.settingsTab = tab }
        show(.settings, title: "To-do for AI Settings", size: NSSize(width: 560, height: 420)) {
            SettingsView().environment(AppState.shared)
        }
    }

    func showQuickAdd() {
        show(.quickAdd, title: "Quick Add", size: NSSize(width: 460, height: 260)) {
            QuickAddView().environment(AppState.shared)
        }
    }

    func showSetup() {
        show(.setup, title: "Welcome to To-do for AI", size: NSSize(width: 560, height: 620)) {
            SetupView().environment(AppState.shared)
        }
    }

    func close(_ id: ID) {
        open[id]?.close()
    }

    private func show<V: View>(_ id: ID, title: String, size: NSSize,
                               style: NSWindow.StyleMask = [.titled, .closable],
                               content: () -> V) {
        let w: NSWindow
        if let existing = open[id] {
            w = existing
        } else {
            w = NSWindow(contentRect: NSRect(origin: .zero, size: size), styleMask: style,
                         backing: .buffered, defer: false)
            w.title = title
            w.contentViewController = NSHostingController(rootView: content())
            w.setContentSize(size)
            w.isReleasedWhenClosed = false
            let name = "Window-\(id.rawValue)"
            w.setFrameAutosaveName(name)
            if !w.setFrameUsingName(name) { w.center() }
            w.delegate = self
            open[id] = w
        }
        NSApp.setActivationPolicy(.regular)
        w.makeKeyAndOrderFront(nil)
        NSApp.activate()
    }

    func windowWillClose(_ notification: Notification) {
        guard let w = notification.object as? NSWindow,
              let id = open.first(where: { $0.value === w })?.key else { return }
        // Drop the content (for the list: the web view and its live-update
        // connection) when closed.
        w.contentViewController = nil
        open[id] = nil
        if id == .setup { UserDefaults.standard.set(true, forKey: SetupView.shownKey) }
        if open.isEmpty { NSApp.setActivationPolicy(.accessory) }
    }
}
