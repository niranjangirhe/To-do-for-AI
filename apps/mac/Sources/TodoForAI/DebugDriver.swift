#if DEBUG
import AppKit
import TodoCore

/// Debug builds only, and only for a side-by-side copy: drives the app and
/// takes pictures of its own windows without the Accessibility and Screen
/// Recording permissions. Reads commands, one per line, from debug.cmd in
/// TODO_FOR_AI_HOME and answers in debug.out.
///
///     windows                      lists the windows, by number
///     shot <window> <file.png>     a picture of one of the app's own windows, by
///                                  number, title or key|list|sheet|panel|popup; never of anything else on screen
///     activate                     brings the app to the front
///     click <window> <x> <y> [n]   n clicks, from the content's top left
///     move | rclick <window> <x> <y>
///     key <keycode> <chars|-> [cmd,shift,opt,ctrl]
///     type <text>
///     swipe <window> <x> <y> <dx>  a two-finger swipe
///     scroll <window> <x> <y> <dy>  what is at that place, down by dy
///     scrollx <window> <x> <y> <dx>  the same, sideways
///     menu <Menu>/<Item>           performs it if enabled
///     rowactions <row>             what swiping that row offers
///     size <window> <w> <h>        look <light|dark>
///     filter group <needs|running|ready|done|->   filter project <id|none|->
///     ax <window>                  its controls with their names and values for VoiceOver
///     reopen                       as when the app is opened again from the Finder
///     panel | quickadd | reply <to-do> <question|-> <text>
@MainActor
final class DebugDriver {
    static let shared = DebugDriver()
    private var timer: Timer?
    private let home = ProcessInfo.processInfo.environment["TODO_FOR_AI_HOME"] ?? ""

    func start() {
        guard Instance.isSideBySide else { return }
        timer = Timer(timeInterval: 0.1, repeats: true) { _ in
            Task { @MainActor in await DebugDriver.shared.poll() }
        }
        RunLoop.main.add(timer!, forMode: .common)
    }

    private var busy = false
    private func poll() async {
        let file = home + "/debug.cmd"
        guard !busy, let text = try? String(contentsOfFile: file, encoding: .utf8), text.hasSuffix("END\n") else { return }
        busy = true
        defer { busy = false }
        try? FileManager.default.removeItem(atPath: file)
        var out = ""
        for line in text.split(separator: "\n") where line != "END" { out += "\(line) -> \(await run(String(line)))\n" }
        try? out.write(toFile: home + "/debug.out", atomically: true, encoding: .utf8)
    }

    private func window(_ name: String) -> NSWindow? {
        if name == "key" { return NSApp.keyWindow }
        if name == "list" { return Windows.shared.list }
        if name == "sheet" { return NSApp.windows.first { $0.isSheet && $0.isVisible } }
        if name == "panel" { return NSApp.windows.first { $0 is NSPanel && $0.styleMask.contains(.nonactivatingPanel) && $0.isVisible } }
        if name == "popup" { return NSApp.windows.first { $0.isVisible && $0.level == .popUpMenu } }
        if let n = Int(name) { return NSApp.window(withWindowNumber: n) }
        return NSApp.windows.first { $0.isVisible && $0.title.replacingOccurrences(of: " ", with: "_").hasPrefix(name) }
    }

    private func run(_ line: String) async -> String {
        let a = line.split(separator: " ").map(String.init)
        func num(_ i: Int) -> CGFloat { i < a.count ? CGFloat(Double(a[i]) ?? 0) : 0 }
        switch a[0] {
        case "windows":
            return NSApp.windows.filter(\.isVisible).map { "\($0.windowNumber) \($0.title) \($0.frame) key=\($0.isKeyWindow)" }.joined(separator: "; ")
        case "wait": try? await Task.sleep(for: .seconds(Double(num(1)))); return "ok"
        case "shot":
            guard let w = window(a[1]) else { return "no window" }
            return shot(w, a[2])
        case "activate":
            NSApp.activate(ignoringOtherApps: true)
            Windows.shared.list?.makeKeyAndOrderFront(nil)
            try? await Task.sleep(for: .milliseconds(600))
            return "active=\(NSApp.isActive)"
        case "click", "rclick", "move":
            guard let w = window(a[1]) else { return "no window" }
            let p = NSPoint(x: num(2), y: w.frame.height - num(3))
            let n = max(1, Int(num(4)))
            let kinds: [NSEvent.EventType] = a[0] == "move" ? [.mouseMoved] : a[0] == "rclick" ? [.rightMouseDown] : [.leftMouseDown, .leftMouseUp]
            // Pixels from the top left of the whole window, toolbar included.
            for i in 1...n {
                for k in kinds {
                    if let e = NSEvent.mouseEvent(with: k, location: p, modifierFlags: [], timestamp: ProcessInfo.processInfo.systemUptime,
                                                  windowNumber: w.windowNumber, context: nil, eventNumber: 0, clickCount: i, pressure: 1) {
                        NSApp.postEvent(e, atStart: false)
                    }
                }
            }
            try? await Task.sleep(for: .milliseconds(400))
            return "ok"
        case "key":
            var m: NSEvent.ModifierFlags = []
            for f in (a.count > 3 ? a[3] : "").split(separator: ",") {
                m.insert(f == "cmd" ? .command : f == "shift" ? .shift : f == "opt" ? .option : .control)
            }
            press(UInt16(num(1)), a[2] == "-" ? "" : a[2] == "RET" ? "\r" : a[2] == "ESC" ? "\u{1B}" : a[2] == "SP" ? " " : a[2], m)
            try? await Task.sleep(for: .milliseconds(300))
            return "ok"
        case "type":
            for ch in line.dropFirst(5) { press(0, String(ch), []) }
            try? await Task.sleep(for: .milliseconds(300))
            return "ok"
        case "swipe":
            guard let w = window(a[1]) else { return "no window" }
            let steps = 12
            for i in 0...steps + 1 {
                guard let cg = CGEvent(scrollWheelEvent2Source: nil, units: .pixel, wheelCount: 2, wheel1: 0,
                                       wheel2: i > steps ? 0 : Int32(num(4)) / Int32(steps), wheel3: 0) else { return "no event" }
                cg.setIntegerValueField(.scrollWheelEventIsContinuous, value: 1)
                cg.setIntegerValueField(.scrollWheelEventScrollPhase, value: i == 0 ? 1 : i > steps ? 4 : 2)
                cg.setIntegerValueField(.mouseEventWindowUnderMousePointer, value: Int64(w.windowNumber))
                cg.setIntegerValueField(.mouseEventWindowUnderMousePointerThatCanHandleThisEvent, value: Int64(w.windowNumber))
                let screenHeight = NSScreen.screens[0].frame.height
                cg.location = CGPoint(x: w.frame.minX + num(2), y: screenHeight - w.frame.maxY + num(3))
                if let e = NSEvent(cgEvent: cg) { NSApp.postEvent(e, atStart: false) }
                try? await Task.sleep(for: .milliseconds(16))
            }
            try? await Task.sleep(for: .milliseconds(700))
            return "ok"
        case "scroll":
            guard let w = window(a[1]) else { return "no window" }
            let at = NSPoint(x: num(2), y: w.frame.height - num(3))
            func scroller(_ v: NSView) -> NSScrollView? {
                v.subviews.reversed().lazy.compactMap(scroller).first
                    ?? (v as? NSScrollView).flatMap { $0.convert($0.bounds, to: nil).contains(at) && ($0.documentView?.frame.height ?? 0) > $0.frame.height ? $0 : nil }
            }
            guard let s = w.contentView.flatMap(scroller), let doc = s.documentView else { return "nothing to scroll" }
            var to = s.contentView.bounds
            to.origin.y += (doc.isFlipped ? 1 : -1) * num(4)
            s.contentView.scroll(to: s.contentView.constrainBoundsRect(to).origin)
            s.reflectScrolledClipView(s.contentView)
            try? await Task.sleep(for: .milliseconds(300))
            return "at \(Int(s.contentView.bounds.minY)) of \(Int(doc.frame.height))"
        case "scrollx":
            guard let w = window(a[1]) else { return "no window" }
            let at = NSPoint(x: num(2), y: w.frame.height - num(3))
            func wide(_ v: NSView) -> NSScrollView? {
                v.subviews.reversed().lazy.compactMap(wide).first
                    ?? (v as? NSScrollView).flatMap { $0.convert($0.bounds, to: nil).contains(at) && ($0.documentView?.frame.width ?? 0) > $0.frame.width ? $0 : nil }
            }
            guard let s = w.contentView.flatMap(wide), let doc = s.documentView else { return "nothing to scroll" }
            var to = s.contentView.bounds
            to.origin.x += num(4)
            s.contentView.scroll(to: s.contentView.constrainBoundsRect(to).origin)
            s.reflectScrolledClipView(s.contentView)
            try? await Task.sleep(for: .milliseconds(300))
            return "at \(Int(s.contentView.bounds.minX)) of \(Int(doc.frame.width)), \(Int(s.frame.width)) shown"
        case "rowactions":  // <row>: what a swipe on that row offers
            func table(_ v: NSView) -> NSTableView? {
                if let t = v as? NSTableView, t.numberOfRows > Int(num(1)), t.window?.toolbar != nil, t.frame.width > 260 { return t }
                return v.subviews.lazy.compactMap(table).first
            }
            guard let t = Windows.shared.list?.contentView.flatMap(table) else { return "no table" }
            let acts = t.delegate?.tableView?(t, rowActionsForRow: Int(num(1)), edge: .trailing) ?? []
            let left = t.delegate?.tableView?(t, rowActionsForRow: Int(num(1)), edge: .leading) ?? []
            return "\(type(of: t)) highlight=\(t.selectionHighlightStyle.rawValue) floats=\(t.floatsGroupRows) trailing=\(acts.map { "\($0.title) \(String(describing: $0.backgroundColor))" }) leading=\(left.count)"
        case "statusmenu":  // what the menu-bar item's own menu has, without opening it
            func titles(_ m: NSMenu) -> String {
                m.items.filter { !$0.isSeparatorItem }.map { i in
                    i.title + (i.state == .on ? " [on]" : "") + (i.isEnabled ? "" : " [off]") + (i.submenu.map { " (" + titles($0) + ")" } ?? "")
                }.joined(separator: ", ")
            }
            return titles(StatusMenu.build(full: true))
        case "filter":  // group <needs|running|ready|done|-> | project <id|none|->
            let s = ListStore.shared
            if a[1] == "group" { s.filter.group = ItemGroup(rawValue: a[2]) }
            else { s.filter.project = a[2] == "-" ? .all : a[2] == "none" ? .noProject : .project(id: a[2]) }
            try? await Task.sleep(for: .milliseconds(800))
            return "ok"
        case "sheet": Actions.newItem(); return "ok"
        case "menu":
            let path = line.dropFirst(5).components(separatedBy: "/")
            guard let m = NSApp.mainMenu?.items.first(where: { $0.submenu?.title == path[0] })?.submenu else { return "no menu" }
            m.update()
            guard let i = m.items.firstIndex(where: { $0.title == path[1] }) else { return "no item: \(m.items.map(\.title))" }
            guard m.items[i].isEnabled else { return "disabled" }
            m.performActionForItem(at: i)
            try? await Task.sleep(for: .milliseconds(400))
            return "ok"
        case "size":
            window(a[1])?.setContentSize(NSSize(width: num(2), height: num(3)))
            return "\(window(a[1])?.frame ?? .zero)"
        case "look":
            NSApp.appearance = NSAppearance(named: a[1] == "dark" ? .darkAqua : .aqua)
            try? await Task.sleep(for: .milliseconds(500))
            return "ok"
        case "ax":  // <window>: the controls and their names, as VoiceOver gets them
            guard let w = window(a[1]) else { return "no window" }
            // SwiftUI builds its elements only once something asks for them.
            NSApp.perform(Selector(("accessibilitySetValue:forAttribute:")), with: true as NSNumber, with: "AXEnhancedUserInterface")
            try? await Task.sleep(for: .milliseconds(500))
            var found: [String] = []
            // SwiftUI's elements answer the messages without declaring the protocol.
            func get(_ e: NSObject, _ name: String) -> Any? {
                e.responds(to: Selector(name)) ? e.perform(Selector(name))?.takeUnretainedValue() : nil
            }
            func walk(_ e: NSObject, _ depth: Int) {
                guard depth < 60 else { return }
                let role = get(e, "accessibilityRole") as? String ?? ""
                if ["AXCheckBox", "AXButton", "AXTextField", "AXTextArea", "AXPopUpButton", "AXRadioButton"].contains(role) {
                    let name = [get(e, "accessibilityLabel"), get(e, "accessibilityTitle"), (get(e, "accessibilityTitleUIElement") as? NSObject).flatMap { get($0, "accessibilityValue") }]
                        .compactMap { $0 as? String }.first { !$0.isEmpty }
                    let value = get(e, "accessibilityValue") as? String ?? ""
                    found.append("\(role) \(name ?? "NO NAME")\(value.isEmpty ? "" : " = \(value)") (\(type(of: e)))")
                }
                for c in get(e, "accessibilityChildren") as? [NSObject] ?? [] { walk(c, depth + 1) }
            }
            walk(w, 0)
            return "\n  " + found.joined(separator: "\n  ")
        case "focus":  // where the keyboard is
            guard let w = NSApp.keyWindow else { return "no key window" }
            guard let v = w.firstResponder as? NSView else { return "\(type(of: w.firstResponder as Any)) (window)" }
            let f = v.convert(v.bounds, to: nil)
            return "\(type(of: v)) x=\(Int(f.minX)) y=\(Int(w.frame.height - f.maxY)) \(Int(f.width))x\(Int(f.height)) \((v as? NSControl)?.accessibilityLabel() ?? "")"
        case "panel": StatusItem.shared.show(); return "ok"
        case "reopen": return "\(NSApp.delegate?.applicationShouldHandleReopen?(NSApp, hasVisibleWindows: true) ?? true)"
        case "quickadd": QuickAdd.shared.show(); return "ok"
        case "reply":  // <to-do> <question|-> <text>
            return "\(await ListStore.shared.answer(a[1], question: a[2] == "-" ? nil : a[2], a[3...].joined(separator: " ")))"
        case "state":
            let s = ListStore.shared
            return "sync=\(s.sync.map { "\($0.state) \($0.shortLine ?? "-")" } ?? "nil") keyboardNavigation=\(NSApp.isFullKeyboardAccessEnabled) page=\(Pages.shared.page) phase=\(s.phase) scope=\(s.scope) filter=\(s.filter) sel=\(s.selection ?? "-") toast=\(s.toast?.text ?? "-") permission=\(Notifier.shared.permission) hotkey=\(HotKey.shared.active?.label ?? "-") \(HotKey.shared.problem ?? "") first=\(NSApp.keyWindow?.firstResponder.map { String(describing: type(of: $0)) } ?? "-") clipboard=\(ListStore.pasteboard.string(forType: .string) ?? "-") undo=\(s.undoManager.undoActionName) rows=\(s.isSearching ? "\(s.results.map(\.title))" : "\(s.visible.map { "\($0.group.rawValue):\($0.items.map(\.title))" })") search=\(s.searchInfo.map { i in "\(i.match) \(i.offered.map { "\($0.title) \(i.count($0))" }) more=\(i.more?.text ?? "-") \(s.searchChoices)" } ?? "-")"
        default: return "unknown command"
        }
    }

    private func press(_ code: UInt16, _ chars: String, _ mods: NSEvent.ModifierFlags) {
        for t in [NSEvent.EventType.keyDown, .keyUp] {
            guard let w = NSApp.keyWindow ?? Windows.shared.list,  // also while another app is in front
                  let e = NSEvent.keyEvent(with: t, location: .zero, modifierFlags: mods, timestamp: ProcessInfo.processInfo.systemUptime,
                                           windowNumber: w.windowNumber, context: nil, characters: chars,
                                           charactersIgnoringModifiers: chars, isARepeat: false, keyCode: code) else { continue }
            NSApp.postEvent(e, atStart: false)
        }
    }

    /// An app may read its own windows without permission. Only the one
    /// window (option 1 << 3, "including window"): what is behind it belongs
    /// to other apps and is private. The function left
    /// the SDK's headers in macOS 15, but not the system.
    private func shot(_ w: NSWindow, _ path: String) -> String {
        typealias Create = @convention(c) (CGRect, UInt32, UInt32, UInt32) -> Unmanaged<CGImage>?
        guard let symbol = dlsym(UnsafeMutableRawPointer(bitPattern: -2), "CGWindowListCreateImage") else { return "no function" }
        let create = unsafeBitCast(symbol, to: Create.self)
        guard let image = create(.null, 1 << 3, UInt32(w.windowNumber), 1 << 0)?.takeRetainedValue() else { return "no image" }
        let rep = NSBitmapImageRep(cgImage: image)
        guard let png = rep.representation(using: .png, properties: [:]) else { return "no png" }
        do { try png.write(to: URL(fileURLWithPath: path)) } catch { return "\(error)" }
        return "\(image.width)x\(image.height)"
    }
}
#endif
