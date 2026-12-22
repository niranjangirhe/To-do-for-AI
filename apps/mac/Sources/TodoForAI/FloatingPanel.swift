import AppKit
import SwiftUI

/// A borderless panel that takes the keyboard without bringing the app to
/// the front, for the menu-bar panel and Quick Add. It closes on Escape and
/// when the person clicks somewhere else.
@MainActor
final class FloatingPanel: NSObject, NSWindowDelegate {
    private final class Panel: NSPanel {
        override var canBecomeKey: Bool { true }
        override func cancelOperation(_ sender: Any?) { close() }
        // The clear margin may reach over the menu bar.
        override func constrainFrameRect(_ frameRect: NSRect, to screen: NSScreen?) -> NSRect { frameRect }
    }

    var onClose: (() -> Void)?
    private var panel: Panel?
    private var topLeft = NSPoint.zero
    private let makeContent: () -> AnyView
    private var clicks: Any?

    private static let margin: CGFloat = 40

    init(@ViewBuilder content: @escaping () -> some View) {
        // Clear room around the surface, so its glass and shadow aren't cut off.
        makeContent = { AnyView(content().padding(Self.margin)) }
    }

    var isVisible: Bool { panel?.isVisible ?? false }
    /// The surface, without the clear margin.
    var frame: NSRect? { panel?.frame.insetBy(dx: Self.margin, dy: Self.margin) }

    /// Under a menu-bar item, kept on the screen.
    func show(width: CGFloat, below anchor: NSRect, on screen: NSScreen?) {
        let visible = (screen ?? NSScreen.main)?.visibleFrame ?? .zero
        let x = min(max(anchor.midX - width / 2, visible.minX + 8), visible.maxX - width - 8)
        open(NSPoint(x: x, y: anchor.minY - 6))
    }

    /// In the upper part of the screen with the pointer, like Spotlight.
    func showCentred(width: CGFloat) {
        let mouse = NSEvent.mouseLocation
        let screen = NSScreen.screens.first { NSMouseInRect(mouse, $0.frame, false) } ?? NSScreen.main
        let visible = screen?.visibleFrame ?? .zero
        open(NSPoint(x: visible.midX - width / 2, y: visible.maxY - visible.height * 0.22))
    }

    private func open(_ point: NSPoint) {
        topLeft = NSPoint(x: point.x - Self.margin, y: point.y + Self.margin)
        let p = Panel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        p.isOpaque = false
        p.backgroundColor = .clear
        p.hasShadow = true
        p.level = .popUpMenu
        p.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .transient]
        p.isReleasedWhenClosed = false
        p.animationBehavior = .utilityWindow
        p.delegate = self
        let host = NSHostingView(rootView: makeContent().onGeometryChange(for: CGSize.self, of: \.size) { [weak self] in
            self?.resize(to: $0)
        })
        host.sizingOptions = [.intrinsicContentSize]
        host.setFrameSize(host.fittingSize)
        p.contentView = host
        p.setContentSize(host.fittingSize)
        p.setFrameTopLeftPoint(topLeft)
        panel?.close()
        panel = p
        p.makeKeyAndOrderFront(nil)
        clicks = NSEvent.addGlobalMonitorForEvents(matching: [.leftMouseDown, .rightMouseDown]) { [weak self] _ in
            Task { @MainActor in self?.close() }
        }
    }

    /// The content grows and shrinks downwards.
    private func resize(to size: CGSize) {
        guard let p = panel, size.height > 0, p.frame.size != size else { return }
        p.setFrame(NSRect(x: topLeft.x, y: topLeft.y - size.height, width: size.width, height: size.height), display: true)
        p.invalidateShadow()
    }

    func windowDidResignKey(_ notification: Notification) {
        // A menu opened from the panel takes the keyboard for a moment.
        guard RunLoop.current.currentMode != .eventTracking else { return }
        // Later: closing while another window takes over would pass the
        // keyboard on to a third.
        let p = notification.object as? NSWindow
        Task { if let p, p === panel, !p.isKeyWindow { close() } }
    }

    func close() { panel?.close() }

    func windowWillClose(_ notification: Notification) {
        guard notification.object as? NSWindow === panel else { return }
        if let clicks { NSEvent.removeMonitor(clicks) }
        clicks = nil
        panel?.contentView = nil
        panel = nil
        onClose?()
    }
}
