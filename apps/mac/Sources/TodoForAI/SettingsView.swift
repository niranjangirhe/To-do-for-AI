import AppKit
import SwiftUI

enum SettingsTab: Hashable {
    case general, agents, list
}

/// Settings: server and command-line tool, agents, where the list is kept.
/// A page of the main window that doesn't need the list, so it can also be
/// reached when the list doesn't open.
struct SettingsView: View {
    @Environment(AppState.self) private var state

    var body: some View {
        NavigationSplitView {
            List(selection: Binding(get: { Optional(state.settingsTab) }, set: { if let t = $0 { state.settingsTab = t } })) {
                Label("General", systemImage: "gearshape").tag(SettingsTab.general)
                Label("Agents", systemImage: "sparkles").tag(SettingsTab.agents)
                Label("Your List", systemImage: "checklist").tag(SettingsTab.list)
            }
            .listStyle(.sidebar)
            .toolbar(removing: .sidebarToggle)
            .navigationSplitViewColumnWidth(min: 190, ideal: 224, max: 300)
        } detail: {
            Group {
                switch state.settingsTab {
                case .general: GeneralSettings()
                case .agents: AgentSettings()
                case .list: YourListSettings()
                }
            }
            .scrollContentBackground(.hidden)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Theme.detailBackground)
            .navigationTitle("Settings")
            .toolbar {
                ToolbarItem(placement: .navigation) {
                    Button { Pages.shared.leaveSettings() } label: { Label("Back", systemImage: "chevron.left") }
                        .keyboardShortcut("[")
                        .help("Back (⌘[)")
                }
            }
        }
        .navigationSplitViewStyle(.balanced)
        .onDisappear { state.clearMessage() }
    }
}

/// The last action's message or error, under a settings page.
struct ResultLine: View {
    @Environment(AppState.self) private var state

    var body: some View {
        if let error = state.lastError {
            Label(error, systemImage: "exclamationmark.triangle.fill")
                .foregroundStyle(Theme.needs)
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
        } else if let message = state.message {
            Label(message, systemImage: "checkmark.circle.fill")
                .foregroundStyle(Theme.link)
                .fixedSize(horizontal: false, vertical: true)
        }
    }
}

private struct GeneralSettings: View {
    @Environment(AppState.self) private var state

    var body: some View {
        Form {
            if Instance.isSideBySide {
                Text(Instance.explanation).foregroundStyle(.secondary)
            }
            LoginSettings()
            NotificationSettings()
            QuickAddSettings()
            Section("Server") {
                LabeledContent("Status", value: state.statusLine)
                LabeledContent("Server starts at login") {
                    HStack {
                        Text(loginText)
                        Button("Login Items…") { state.allowInLoginItems() }
                            .disabled(Instance.isSideBySide)
                    }
                }
                HStack {
                    if state.status?.running == true {
                        Button("Stop Server") { Task { await state.stopServer() } }
                        Button("Restart") { Task { await state.restartServer() } }
                    } else {
                        Button("Start Server") { Task { await state.startServer() } }
                    }
                }
                .disabled(state.busy)
            }
            Section("Command-line tool") {
                if let cli = state.status?.cli {
                    LabeledContent("Installed at", value: cli)
                } else {
                    LabeledContent("Not installed") {
                        Button("Install…") { Task { await state.installCommandLineTool() } }
                            .disabled(state.busy || Instance.isSideBySide)
                    }
                }
            }
            Section("Data") {
                if let folder = state.status?.dataFolder {
                    LabeledContent("Folder") {
                        HStack {
                            Text(folder).lineLimit(1).truncationMode(.middle)
                            Button("Show") {
                                NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: folder)])
                            }
                        }
                    }
                }
            }
            if Updater.shared.isAvailable { UpdateSettings() }
            LicenseSettings()
            Section {
                LabeledContent("Remove To-do for AI from this Mac") {
                    Button("Uninstall…", role: .destructive) { showUninstall = true }
                        .disabled(state.busy || Instance.isSideBySide)
                }
            }
            ResultLine()
        }
        .formStyle(.grouped)
        .sheet(isPresented: $showUninstall) { UninstallSheet() }
    }

    @State private var showUninstall = false

    private var loginText: String {
        switch state.service {
        case .on: "On"
        case .needsApproval: "Turned off"
        case .off: "Off"
        case .unavailable: Instance.isSideBySide ? "Not for this copy" : "Only in the built app"
        }
    }
}

private struct UpdateSettings: View {
    @State private var automatic = Updater.shared.checksAutomatically

    var body: some View {
        Section("Updates") {
            Toggle("Check for updates every day", isOn: $automatic)
                .onChange(of: automatic) { Updater.shared.checksAutomatically = automatic }
            LabeledContent("Version", value: Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "")
            Button("Check Now") { Updater.shared.checkForUpdates() }
        }
    }
}

/// The app's own license and those of the software inside it. The build
/// script adds both files; `swift run` has none.
private struct LicenseSettings: View {
    private let license = Bundle.main.url(forResource: "LICENSE", withExtension: "txt")
    private let notices = Bundle.main.url(forResource: "THIRD-PARTY-NOTICES", withExtension: "txt")

    var body: some View {
        if let license, let notices {
            Section("Licenses") {
                LabeledContent("To-do for AI is open source (MIT)") {
                    Button("License") { NSWorkspace.shared.open(license) }
                }
                LabeledContent("Software made by others") {
                    Button("Third-Party Notices") { NSWorkspace.shared.open(notices) }
                }
            }
        }
    }
}

/// The app's own login item. The server's is under Server.
private struct LoginSettings: View {
    private var item: LoginItem { .shared }

    var body: some View {
        Section("When you log in") {
            Toggle(isOn: Binding(get: { item.state == .on }, set: { on in Task { await item.set(on) } })) {
                Text("Open To-do for AI in the menu bar")
                Text(LoginItem.isAvailable || Instance.isSideBySide ? "Without a window. The server doesn’t need this to start."
                     : "Move To-do for AI to the Applications folder to use this.")
            }
            .disabled(!LoginItem.isAvailable)
            if item.state == .blocked {
                LabeledContent {
                    Button("Login Items…") { ServerService.openLoginItemsSettings() }
                } label: {
                    Label("Turned off for this app in System Settings", systemImage: "exclamationmark.triangle.fill")
                        .foregroundStyle(Theme.needs)
                }
            } else if let problem = item.problem {
                Label(problem, systemImage: "exclamationmark.triangle.fill")
                    .foregroundStyle(Theme.needs)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .task { item.check() }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in item.check() }
    }
}

private struct NotificationSettings: View {
    @Bindable private var notifier = Notifier.shared

    var body: some View {
        Section("Notifications") {
            Toggle(isOn: $notifier.isOn) {
                Text("When an agent asks something")
                Text("You can answer from the notification. Finished work never sends one.")
            }
            .disabled(notifier.permission == .unavailable)
            if notifier.isOn, notifier.permission == .denied {
                LabeledContent {
                    Button("Open System Settings") { notifier.openSystemSettings() }
                } label: {
                    Label("Turned off for this app in System Settings", systemImage: "exclamationmark.triangle.fill")
                        .foregroundStyle(Theme.needs)
                }
            }
        }
        .task { await notifier.check() }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            Task { await notifier.check() }
        }
    }
}

private struct QuickAddSettings: View {
    private var hotKey: HotKey { .shared }

    var body: some View {
        Section("Quick Add") {
            Picker("Shortcut that works in every app", selection: Binding(get: { hotKey.choice }, set: { hotKey.choose($0) })) {
                ForEach(HotKey.Choice.allCases) { Text($0.label).tag($0) }
            }
            if let problem = hotKey.problem {
                Label(problem, systemImage: "exclamationmark.triangle.fill")
                    .foregroundStyle(Theme.needs)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}

private struct AgentSettings: View {
    @Environment(AppState.self) private var state

    var body: some View {
        Form {
            Section {
                ForEach(state.status?.agents ?? []) { agent in
                    AgentRow(agent: agent)
                }
            } footer: {
                Text("Each agent runs `todo mcp`, which follows the Your List setting, so moving your list needs no change here. Restart an agent after turning it on.")
                    .foregroundStyle(.secondary)
            }
            ResultLine()
        }
        .formStyle(.grouped)
    }
}

/// One agent with an on/off switch; shared by Settings and the setup screen.
struct AgentRow: View {
    @Environment(AppState.self) private var state
    let agent: AgentStatus
    /// During setup, the box of an agent that isn't connected yet only
    /// chooses, and "Set Up" connects. Otherwise a click acts at once.
    var isSetup = false

    var body: some View {
        HStack {
            toggle
            if agent.needsGuide == true, !Instance.isSideBySide {
                Button("Add Guide") { Task { await state.setAgent(agent, enabled: true) } }
                    .disabled(state.busy)
                    .help("Installs a short guide that teaches \(agent.name) to use the list well")
            }
        }
    }

    private var toggle: some View {
        Toggle(isOn: Binding(
            get: { isOn },
            set: { on in choose(on) }
        )) {
            VStack(alignment: .leading, spacing: 2) {
                Text(agent.name)
                Text(detail)
                    .font(.caption)
                    .foregroundStyle(agent.problem == nil ? Color.secondary : Theme.needs)
                    .lineLimit(2)
            }
        }
        .disabled(state.busy || Instance.isSideBySide || (!agent.installed && !agent.configured))
    }

    private var isOn: Bool {
        isSetup ? agent.isTicked(leavingOut: Pages.shared.agentsLeftOut) : agent.configured
    }

    private func choose(_ on: Bool) {
        if isSetup {
            if on { Pages.shared.agentsLeftOut.remove(agent.agent) } else { Pages.shared.agentsLeftOut.insert(agent.agent) }
            guard agent.configured else { return }
        }
        Task { await state.setAgent(agent, enabled: on) }
    }

    private var detail: String {
        if let p = agent.problem { return p }
        if !agent.installed && !agent.configured { return "Not installed" }
        if isSetup, !agent.configured { return isOn ? "Will be connected" : "Won't be connected" }
        if agent.needsGuide == true { return "Works, but doesn't have the guide for agents yet" }
        return agent.configPath
    }
}
