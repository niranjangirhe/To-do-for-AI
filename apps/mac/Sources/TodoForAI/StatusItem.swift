import AppKit
import Observation
import SwiftUI
import TodoCore

/// The menu-bar item: how many to-dos need the person, and the panel.
@MainActor
final class StatusItem: NSObject, NSMenuDelegate {
    static let shared = StatusItem()

    private var item: NSStatusItem?
    private lazy var panel = FloatingPanel { MenuPanel() }
    /// When the panel last closed: a click on the item while it is open first
    /// closes it, and must not open it again.
    private var closedAt = Date.distantPast

    func install() {
        let i = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        i.button?.target = self
        i.button?.action = #selector(clicked)
        i.button?.sendAction(on: [.leftMouseDown, .rightMouseDown])
        i.button?.imagePosition = .imageLeading
        item = i
        panel.onClose = { [weak self] in
            self?.closedAt = Date()
            self?.item?.button?.highlight(false)
        }
        update()
    }

    private func update() {
        withObservationTracking {
            let state = AppState.shared, store = ListStore.shared
            let count = store.phase == .ready ? store.items(in: .needs).count : 0
            let problem = state.problem ?? (store.phase == .signedOut ? "Can’t sign in to your list" : nil)
            let label = problem.map { "To-do for AI: \($0)" }
                ?? (count == 0 ? "To-do for AI" : "To-do for AI: \(Wording.count(count)) \(count == 1 ? "needs" : "need") you")
            let image = NSImage(systemSymbolName: problem == nil ? "checklist" : "exclamationmark.triangle", accessibilityDescription: label)
            image?.isTemplate = true
            guard let button = item?.button else { return }
            button.image = image
            button.title = count > 0 ? " \(count)" : ""
            button.setAccessibilityLabel(label)
            button.toolTip = label
        } onChange: { [weak self] in
            Task { @MainActor in self?.update() }
        }
    }

    @objc private func clicked() {
        guard let button = item?.button else { return }
        if NSApp.currentEvent?.type == .rightMouseDown || NSApp.currentEvent?.modifierFlags.contains(.control) == true {
            panel.close()
            let menu = StatusMenu.build(full: true)
            item?.menu = menu
            button.performClick(nil)
            item?.menu = nil
            return
        }
        if panel.isVisible { return panel.close() }
        if -closedAt.timeIntervalSinceNow < 0.2 { return }
        show()
    }

    func show() {
        guard let button = item?.button, let window = button.window else { return }
        let r = window.convertToScreen(button.convert(button.bounds, to: nil))
        button.highlight(true)
        panel.show(width: 350, below: r, on: window.screen)
        ListStore.shared.refresh()
    }

    func close() { panel.close() }
    var panelFrame: NSRect? { panel.frame }
}

/// Everything the old menu-bar menu had: status, agents, connection, server.
/// Shown from the panel's "Agents and Server" row, and in full by a
/// right-click on the menu-bar item.
@MainActor
enum StatusMenu {
    private final class Item: NSMenuItem {
        private let run: () -> Void
        init(_ title: String, on: Bool = false, enabled: Bool = true, key: String = "", _ run: @escaping () -> Void) {
            self.run = run
            super.init(title: title, action: #selector(chosen), keyEquivalent: key)
            target = self
            state = on ? .on : .off
            isEnabled = enabled
        }
        required init(coder: NSCoder) { fatalError("not used") }
        @objc private func chosen() { run() }
    }

    private static func text(_ s: String) -> NSMenuItem {
        let i = NSMenuItem(title: s, action: nil, keyEquivalent: "")
        i.isEnabled = false
        return i
    }

    static func build(full: Bool) -> NSMenu {
        let state = AppState.shared
        let menu = NSMenu()
        menu.autoenablesItems = false
        menu.addItem(text(state.statusLine))
        if let p = state.problem { menu.addItem(text("⚠︎ \(p)")) }
        if state.service == .needsApproval { menu.addItem(Item("Allow in Login Items…") { state.allowInLoginItems() }) }
        menu.addItem(.separator())
        if full {
            menu.addItem(Item("Open To-do for AI", key: "o") { Windows.shared.showList() })
            menu.addItem(Item("Quick Add…") { QuickAdd.shared.show() })
            menu.addItem(.separator())
        }

        let agents = NSMenu()
        agents.autoenablesItems = false
        for a in state.status?.agents ?? [] {
            agents.addItem(Item(label(a), on: a.configured,
                                enabled: !Instance.isSideBySide && !state.busy && (a.installed || a.configured)) {
                Task {
                    await state.setAgent(a, enabled: !a.configured)
                    if let e = state.lastError { problem("Couldn’t change \(a.name)", e) }
                }
            })
        }
        if agents.items.isEmpty { agents.addItem(text("Checking…")) }
        menu.addItem(submenu("Agents", agents))

        let connection = NSMenu()
        connection.autoenablesItems = false
        connection.addItem(Item("Local", on: state.isLocal, enabled: !state.busy) {
            if !state.isLocal { Task { await state.useLocal() } }
        })
        connection.addItem(Item(state.isLocal ? "Remote…" : "Remote: \(state.status?.serverUrl ?? "")", on: !state.isLocal) {
            Windows.shared.showSettings(tab: .connection)
        })
        menu.addItem(submenu("Connection", connection))

        if state.isLocal, let s = state.status {
            // Q4: Quit leaves the server running for agents; this stops it.
            menu.addItem(s.running
                ? Item("Stop Server", enabled: !state.busy) { Task { await state.stopServer() } }
                : Item("Start Server", enabled: !state.busy) { Task { await state.startServer() } })
        }
        menu.addItem(.separator())
        if Updater.shared.isAvailable { menu.addItem(Item("Check for Updates…") { Updater.shared.checkForUpdates() }) }
        if full {
            menu.addItem(Item("Settings…", key: ",") { Windows.shared.showSettings() })
            menu.addItem(Item("Quit To-do for AI", key: "q") { NSApp.terminate(nil) })
        } else {
            menu.addItem(Item("Server Settings…") { Windows.shared.showSettings(tab: .general) })
        }
        return menu
    }

    private static func submenu(_ title: String, _ m: NSMenu) -> NSMenuItem {
        let i = NSMenuItem(title: title, action: nil, keyEquivalent: "")
        i.submenu = m
        return i
    }

    private static func problem(_ title: String, _ text: String) {
        let a = NSAlert()
        a.messageText = title
        a.informativeText = text
        NSApp.activate()
        a.runModal()
    }

    private static func label(_ a: AgentStatus) -> String {
        if a.problem != nil { return "\(a.name) (needs fixing)" }
        if !a.installed && !a.configured { return "\(a.name) (not installed)" }
        return a.name
    }
}

// MARK: The panel's content

private struct MenuPanel: View {
    private var store: ListStore { .shared }
    private var state: AppState { .shared }
    @State private var highlighted: Int?
    @FocusState private var focused: Bool

    private struct Command {
        var title: String
        var keys: String
        var shortcut: KeyboardShortcut?
        var run: () -> Void
    }

    private static let most = 4

    var body: some View {
        let needs = store.phase == .ready ? store.items(in: .needs) : []
        let running = store.phase == .ready ? store.items(in: .running) : []
        let cards = Array(needs.prefix(Self.most)) + Array(running.prefix(Self.most))
        let commands = commands
        VStack(alignment: .leading, spacing: 0) {
            if let notice { noticeRow(notice) }
            if store.phase == .ready {
                if needs.isEmpty && running.isEmpty {
                    Text("Nothing needs you right now.")
                        .foregroundStyle(Theme.secondary)
                        .padding(EdgeInsets(top: 10, leading: 10, bottom: 4, trailing: 10))
                }
                section(.needs, needs, offset: 0)
                section(.running, running, offset: min(needs.count, Self.most))
            }
            Divider().padding(EdgeInsets(top: 12, leading: 10, bottom: 6, trailing: 10))
            ForEach(Array(commands.enumerated()), id: \.offset) { n, c in
                commandRow(c, isOn: highlighted == cards.count + n) { highlighted = $0 ? cards.count + n : nil }
            }
        }
        .padding(10)
        .frame(width: 350)
        .fixedSize(horizontal: false, vertical: true)
        .panelSurface(cornerRadius: 24)
        .focusable()
        .focusEffectDisabled()
        .focused($focused)
        .onAppear { focused = true }
        .onKeyPress(.downArrow) { move(1, of: cards.count + commands.count) }
        .onKeyPress(.upArrow) { move(-1, of: cards.count + commands.count) }
        .onKeyPress(.return) {
            guard let h = highlighted else { return .ignored }
            if h < cards.count { open(cards[h].id) } else if h - cards.count < commands.count { commands[h - cards.count].run() }
            return .handled
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("To-do for AI")
    }

    private var commands: [Command] {
        [
            Command(title: "Open To-do for AI", keys: "⌘O", shortcut: .init("o")) { StatusItem.shared.close(); Windows.shared.showList() },
            Command(title: "Quick Add", keys: HotKey.shared.active?.label ?? "", shortcut: nil) { StatusItem.shared.close(); QuickAdd.shared.show() },
            Command(title: "Agents and Server", keys: "", shortcut: nil) { showServerMenu() },
            Command(title: "Settings", keys: "⌘,", shortcut: .init(",")) { StatusItem.shared.close(); Windows.shared.showSettings() },
            Command(title: "Quit", keys: "⌘Q", shortcut: .init("q")) { NSApp.terminate(nil) },
        ]
    }

    private func move(_ by: Int, of count: Int) -> KeyPress.Result {
        highlighted = highlighted.map { ($0 + by + count) % count } ?? (by > 0 ? 0 : count - 1)
        return .handled
    }

    private func open(_ id: String) {
        StatusItem.shared.close()
        Windows.shared.showList(selecting: id)
    }

    private func showServerMenu() {
        let menu = StatusMenu.build(full: false)
        // At the pointer, or beside the panel when chosen with the keyboard.
        var at = NSEvent.mouseLocation
        if let f = StatusItem.shared.panelFrame, !f.contains(at) { at = NSPoint(x: f.midX, y: f.minY + 120) }
        menu.popUp(positioning: nil, at: at, in: nil)
        StatusItem.shared.close()
    }

    /// What is wrong, and the one thing that helps.
    private var notice: (text: String, button: String?, run: () -> Void)? {
        if state.service == .needsApproval {
            return ("The server is turned off in Login Items", "Allow…", { state.allowInLoginItems() })
        }
        switch store.phase {
        case .stopped:
            return (state.busy ? "Starting the list…" : state.lastError ?? "The list is stopped", state.busy ? nil : "Start",
                    { Task { await state.startServer() } })
        case .unreachable: return ("Can’t reach your shared list", "Try Again", { store.retry() })
        case .signedOut: return ("Can’t sign in to your list", "Settings", { StatusItem.shared.close(); Windows.shared.showSettings(tab: .connection) })
        case .problem(let m): return (m, "Try Again", { store.retry() })
        case .loading: return state.problem.map { ($0, nil, {}) } ?? ("Getting your to-dos…", nil, {})
        case .ready: return state.problem.map { ($0, nil, {}) }
        }
    }

    private func noticeRow(_ n: (text: String, button: String?, run: () -> Void)) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Text(n.text).lineLimit(4).fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 4)
            if let b = n.button { Button(b, action: n.run).prominentButton() }
        }
        .padding(EdgeInsets(top: 9, leading: 11, bottom: 9, trailing: 11))
        .background(Theme.raised, in: RoundedRectangle(cornerRadius: 13, style: .continuous))
    }

    @ViewBuilder
    private func section(_ g: ItemGroup, _ items: [ItemSummary], offset: Int) -> some View {
        if !items.isEmpty {
            Text(g.title)
                .font(.callout.weight(.semibold))
                .foregroundStyle(Theme.secondary)
                .padding(EdgeInsets(top: offset > 0 ? 14 : 8, leading: 10, bottom: 5, trailing: 10))
                .accessibilityAddTraits(.isHeader)
            VStack(spacing: 6) {
                ForEach(Array(items.prefix(Self.most).enumerated()), id: \.element.id) { n, item in
                    card(item, isOn: highlighted == offset + n) { highlighted = $0 ? offset + n : nil }
                }
            }
            if items.count > Self.most {
                Button("\(items.count - Self.most) more") {
                    StatusItem.shared.close()
                    ListStore.shared.scope = .group(g)
                    Windows.shared.showList()
                }
                .buttonStyle(.plain)
                .fontWeight(.semibold)
                .foregroundStyle(Theme.link)
                .padding(EdgeInsets(top: 7, leading: 11, bottom: 0, trailing: 10))
            }
        }
    }

    private func card(_ item: ItemSummary, isOn: Bool, hover: @escaping (Bool) -> Void) -> some View {
        Button { open(item.id) } label: {
            HStack(alignment: .top, spacing: 10) {
                Image(systemName: Theme.symbol(item.group))
                    .foregroundStyle(Theme.color(item.group))
                    .padding(.top, 1)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 1) {
                    Text(item.title).fontWeight(.semibold).lineLimit(2)
                    TimelineView(.everyMinute) { _ in
                        Text(second(item)).foregroundStyle(Theme.secondary).lineLimit(3)
                    }
                }
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 0)
            }
            .padding(EdgeInsets(top: 9, leading: 11, bottom: 9, trailing: 11))
            .background(Theme.raised, in: RoundedRectangle(cornerRadius: 13, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 13, style: .continuous).strokeBorder(Theme.accent, lineWidth: isOn ? 1.5 : 0))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover(perform: hover)
        .contextMenu { Button("Copy Prompt") { store.copyPrompt(item.id) } }
    }

    private func second(_ item: ItemSummary) -> String {
        if item.group == .needs, let q = store.question(item.id) { return q.text }
        return "\(Wording.rowStatus(item, lastStep: store.lastStep(item.id))), \(Wording.ago(item.updatedAt).lowercasedFirst)"
    }

    private func commandRow(_ c: Command, isOn: Bool, hover: @escaping (Bool) -> Void) -> some View {
        Button(action: c.run) {
            HStack(spacing: 9) {
                Text(c.title)
                Spacer()
                if c.title == "Agents and Server" {
                    Image(systemName: "chevron.right").font(.caption.weight(.semibold)).foregroundStyle(Theme.secondary)
                } else {
                    Text(c.keys).foregroundStyle(Theme.secondary)
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(isOn ? Theme.hairline : .clear, in: RoundedRectangle(cornerRadius: 9, style: .continuous))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .keyboardShortcut(c.shortcut)
        .onHover(perform: hover)
    }
}

extension String {
    var lowercasedFirst: String { prefix(1).lowercased() + dropFirst() }
}
