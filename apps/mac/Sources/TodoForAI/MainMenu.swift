import AppKit
import TodoCore

/// The menu bar's menus. The To-do menu acts on the to-do in the key window.
@MainActor
final class MainMenu: NSObject, NSMenuItemValidation {
    static let shared = MainMenu()

    private var store: ListStore { .shared }

    func install() {
        let bar = NSMenu()
        let windowMenu = window(), helpMenu = help(), services = NSMenu(title: "Services")
        for m in [app(services), file(), edit(), view(), todo(), windowMenu, helpMenu] {
            let item = NSMenuItem(title: m.title, action: nil, keyEquivalent: "")
            item.submenu = m
            bar.addItem(item)
        }
        NSApp.mainMenu = bar
        NSApp.servicesMenu = services
        NSApp.windowsMenu = windowMenu
        NSApp.helpMenu = helpMenu
    }

    private func item(_ title: String, _ action: Selector, _ key: String = "", _ mods: NSEvent.ModifierFlags = .command,
                      tag: Int = 0) -> NSMenuItem {
        let i = NSMenuItem(title: title, action: action, keyEquivalent: key)
        i.keyEquivalentModifierMask = mods
        i.target = self
        i.tag = tag
        return i
    }

    /// An item for whatever has the keyboard (text fields, windows).
    private func standard(_ title: String, _ action: Selector, _ key: String = "", _ mods: NSEvent.ModifierFlags = .command) -> NSMenuItem {
        let i = item(title, action, key, mods)
        i.target = nil
        return i
    }

    private func menu(_ title: String, _ items: [NSMenuItem]) -> NSMenu {
        let m = NSMenu(title: title)
        m.items = items
        return m
    }

    private func app(_ services: NSMenu) -> NSMenu {
        var items = [item("About To-do for AI", #selector(about)), .separator(),
                     item("Settings…", #selector(settings), ",")]
        if Updater.shared.isAvailable { items.append(item("Check for Updates…", #selector(updates))) }
        let s = NSMenuItem(title: "Services", action: nil, keyEquivalent: "")
        s.submenu = services
        items += [.separator(), s, .separator(),
                  standard("Hide To-do for AI", #selector(NSApplication.hide(_:)), "h"),
                  standard("Hide Others", #selector(NSApplication.hideOtherApplications(_:)), "h", [.command, .option]),
                  standard("Show All", #selector(NSApplication.unhideAllApplications(_:))), .separator(),
                  standard("Quit To-do for AI", #selector(NSApplication.terminate(_:)), "q")]
        return menu("To-do for AI", items)
    }

    private func file() -> NSMenu {
        menu("File", [
            item("New To-do…", #selector(newItem), "n"),
            item("Quick Add…", #selector(quickAdd), "n", [.command, .shift]), .separator(),
            item("Open List", #selector(openList), "o"),
            item("Open List in Browser", #selector(openListInBrowser)), .separator(),
            standard("Close Window", #selector(NSWindow.performClose(_:)), "w"),
        ])
    }

    private func edit() -> NSMenu {
        let find = item("Find", #selector(search), "f")
        return menu("Edit", [
            item("Undo", #selector(undo), "z"), item("Redo", #selector(redo), "z", [.command, .shift]), .separator(),
            standard("Cut", #selector(NSText.cut(_:)), "x"), standard("Copy", #selector(NSText.copy(_:)), "c"),
            standard("Paste", #selector(NSText.paste(_:)), "v"), standard("Delete", #selector(NSText.delete(_:))),
            standard("Select All", #selector(NSText.selectAll(_:)), "a"), .separator(), find,
        ])
    }

    private func view() -> NSMenu {
        var items = [item("Overview", #selector(showScope), "1", tag: 0)]
        for (n, title) in ["Needs You", "Running", "Ready to Start", "Done"].enumerated() {
            items.append(item(title, #selector(showScope), "\(n + 2)", tag: n + 1))
        }
        items += [.separator(), item("Refresh", #selector(refresh), "r"), .separator(),
                  standard("Toggle Sidebar", #selector(NSSplitViewController.toggleSidebar(_:)), "s", [.command, .control]),
                  standard("Enter Full Screen", #selector(NSWindow.toggleFullScreen(_:)), "f", [.command, .control])]
        return menu("View", items)
    }

    private func todo() -> NSMenu {
        menu("To-do", [
            item("Copy Prompt", #selector(copyPrompt), "c", [.command, .shift]),
            item("Copy ID", #selector(copyID), "c", [.command, .option]), .separator(),
            item("Mark as Done", #selector(toggleDone), "\r"),
            item("Edit…", #selector(editItem), "e"), .separator(),
            item("Open in New Window", #selector(openItem), "o", [.command, .shift]),
            item("Open in Browser", #selector(openItemInBrowser)), .separator(),
            item("Delete…", #selector(deleteItem), "\u{8}"),
        ])
    }

    private func window() -> NSMenu {
        menu("Window", [
            standard("Minimize", #selector(NSWindow.performMiniaturize(_:)), "m"),
            standard("Zoom", #selector(NSWindow.performZoom(_:))), .separator(),
            item("Activity", #selector(activity), "a", [.command, .option]), .separator(),
            standard("Bring All to Front", #selector(NSApplication.arrangeInFront(_:))),
        ])
    }

    private func help() -> NSMenu {
        menu("Help", [item("To-do for AI Help", #selector(openHelp), "?"), item("Set Up To-do for AI…", #selector(setup))])
    }

    // MARK: State

    func validateMenuItem(_ i: NSMenuItem) -> Bool {
        let current = Windows.shared.currentItem
        switch i.action {
        case #selector(toggleDone):
            i.title = current.flatMap { store.row($0) }?.group == .done ? "Move Back to List" : "Mark as Done"
            return current != nil
        case #selector(undo):
            i.title = undoManager?.undoMenuItemTitle ?? "Undo"
            return undoManager?.canUndo ?? false
        case #selector(redo):
            i.title = undoManager?.redoMenuItemTitle ?? "Redo"
            return undoManager?.canRedo ?? false
        case #selector(deleteItem):
            // In a text field ⌘⌫ deletes to the start of the line.
            return current != nil && !isTyping
        case #selector(editItem): return current != nil
        case #selector(copyPrompt), #selector(copyID), #selector(openItem), #selector(openItemInBrowser):
            return current != nil
        case #selector(showScope):
            let scopes = Self.scopes
            i.state = store.scope == scopes[i.tag] && !store.isSearching ? .on : .off
            return store.phase == .ready
        case #selector(newItem): return NSApp.keyWindow?.attachedSheet == nil && NSApp.keyWindow?.sheetParent == nil
        case #selector(search): return store.phase == .ready
        case #selector(openListInBrowser), #selector(refresh): return store.phase != .stopped
        default: return true
        }
    }

    /// Typing is undone first; in the list and to-do windows, then changes to
    /// to-dos.
    private var undoManager: UndoManager? {
        guard let key = NSApp.keyWindow else { return nil }
        if let typing = (key.firstResponder as? NSText)?.undoManager, typing.canUndo || typing.canRedo { return typing }
        return Windows.shared.usesListUndo(key) ? store.undoManager : key.undoManager
    }

    private var isTyping: Bool { NSApp.keyWindow?.firstResponder is NSText }

    private static let scopes: [ListScope] = [.overview] + ItemGroup.allCases.map { .group($0) }

    // MARK: Commands

    @objc private func about() {
        NSApp.activate()
        NSApp.orderFrontStandardAboutPanel(options: [.credits: NSAttributedString(
            string: "A to-do list you share with your AI agents.",
            attributes: [.font: NSFont.systemFont(ofSize: 11), .foregroundColor: NSColor.secondaryLabelColor])])
    }
    @objc private func settings() { Windows.shared.showSettings() }
    @objc private func updates() { Updater.shared.checkForUpdates() }
    @objc private func newItem() { Actions.newItem() }
    @objc private func quickAdd() { QuickAdd.shared.show() }
    @objc private func openList() { Windows.shared.showList() }
    @objc private func openListInBrowser() { store.openInBrowser() }
    @objc private func refresh() { store.refresh() }
    @objc private func activity() { Windows.shared.showActivity() }
    @objc private func setup() { Windows.shared.showSetup() }
    @objc private func openHelp() { NSWorkspace.shared.open(URL(string: "https://github.com/niranjangirhe/To-do-for-AI#readme")!) }

    @objc private func showScope(_ sender: NSMenuItem) {
        Windows.shared.showList()
        store.query = ""
        store.scope = Self.scopes[sender.tag]
    }

    /// Puts the keyboard in the toolbar's search field.
    @objc private func search() {
        Windows.shared.showList()
        Task {
            // Coming from Settings, the list's toolbar takes a moment.
            for _ in 0..<20 {
                for case let item as NSSearchToolbarItem in Windows.shared.list?.toolbar?.items ?? [] {
                    return item.beginSearchInteraction()
                }
                try? await Task.sleep(for: .milliseconds(50))
            }
        }
    }

    @objc private func undo() { undoManager?.undo() }
    @objc private func redo() { undoManager?.redo() }
    @objc private func copyPrompt() { if let id = Windows.shared.currentItem { store.copyPrompt(id) } }
    @objc private func copyID() { if let id = Windows.shared.currentItem { store.copyID(id) } }
    @objc private func editItem() { if let id = Windows.shared.currentItem { Actions.edit(id) } }
    @objc private func openItem() { if let id = Windows.shared.currentItem { Windows.shared.showItem(id) } }
    @objc private func openItemInBrowser() { if let id = Windows.shared.currentItem { store.openInBrowser(item: id) } }
    @objc private func deleteItem() { if let id = Windows.shared.currentItem { Actions.delete(id) } }

    @objc private func toggleDone() {
        guard let id = Windows.shared.currentItem else { return }
        // While an answer is being written, ⌘Return sends it. A click on the
        // menu item does what it says.
        if NSApp.currentEvent?.type == .keyDown, let focus = store.replyFocus, focus.item == id, !(store.replies[focus.question ?? id] ?? "").isEmpty {
            Task { _ = await store.sendAnswer(id, question: focus.question) }
        } else {
            store.toggleDone(id)
        }
    }
}
