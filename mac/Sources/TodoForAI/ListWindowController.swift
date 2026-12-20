import AppKit
import SwiftUI

/// Opens the list window. Managed with AppKit rather than a SwiftUI
/// `Window` scene so it never opens by itself at launch on macOS 14, and so
/// the Dock icon shows exactly while it is open.
@MainActor
final class ListWindowController: NSObject, NSWindowDelegate {
    static let shared = ListWindowController()

    private var window: NSWindow?

    func show() {
        if window == nil {
            let w = NSWindow(
                contentRect: NSRect(x: 0, y: 0, width: 1100, height: 720),
                styleMask: [.titled, .closable, .miniaturizable, .resizable],
                backing: .buffered, defer: false)
            w.title = "To-do for AI"
            w.contentViewController = NSHostingController(rootView: ListWindow())
            w.setContentSize(NSSize(width: 1100, height: 720))
            w.isReleasedWhenClosed = false
            w.setFrameAutosaveName("ListWindow")
            if !w.setFrameUsingName("ListWindow") { w.center() }
            w.delegate = self
            window = w
        }
        NSApp.setActivationPolicy(.regular)
        window?.makeKeyAndOrderFront(nil)
        NSApp.activate()
    }

    func windowWillClose(_ notification: Notification) {
        // Drop the web view (and its live-update connection) when closed.
        window?.contentViewController = nil
        window = nil
        NSApp.setActivationPolicy(.accessory)
    }
}
