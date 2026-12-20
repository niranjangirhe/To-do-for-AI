import AppKit
import SwiftUI

enum SettingsTab: Hashable {
    case general, agents, connection
}

/// Settings: server and command-line tool, agents, connection mode.
struct SettingsView: View {
    @Environment(AppState.self) private var state

    var body: some View {
        @Bindable var state = state
        TabView(selection: $state.settingsTab) {
            GeneralSettings()
                .tabItem { Label("General", systemImage: "gearshape") }
                .tag(SettingsTab.general)
            AgentSettings()
                .tabItem { Label("Agents", systemImage: "sparkles") }
                .tag(SettingsTab.agents)
            ConnectionSettings()
                .tabItem { Label("Connection", systemImage: "network") }
                .tag(SettingsTab.connection)
        }
        .padding(20)
        .frame(width: 560, height: 500)
        .onDisappear { state.clearMessage() }
    }
}

/// The last action's message or error, under a settings page.
struct ResultLine: View {
    @Environment(AppState.self) private var state

    var body: some View {
        if let error = state.lastError {
            Label(error, systemImage: "exclamationmark.triangle.fill")
                .foregroundStyle(.orange)
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
        } else if let message = state.message {
            Label(message, systemImage: "checkmark.circle.fill")
                .foregroundStyle(.green)
                .fixedSize(horizontal: false, vertical: true)
        }
    }
}

private struct GeneralSettings: View {
    @Environment(AppState.self) private var state

    var body: some View {
        Form {
            Section("Server") {
                LabeledContent("Status", value: state.statusLine)
                if state.isLocal {
                    LabeledContent("Starts at login") {
                        HStack {
                            Text(loginText)
                            Button("Login Items…") { state.allowInLoginItems() }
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
            }
            Section("Command-line tool") {
                if let cli = state.status?.cli {
                    LabeledContent("Installed at", value: cli)
                } else {
                    LabeledContent("Not installed") {
                        Button("Install…") { Task { await state.installCommandLineTool() } }
                            .disabled(state.busy)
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
            Section {
                LabeledContent("Remove To-do for AI from this Mac") {
                    Button("Uninstall…", role: .destructive) { showUninstall = true }
                        .disabled(state.busy)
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
        case .unavailable: "Only in the built app"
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
                Text("Each agent runs `todo mcp`, which follows the connection mode, so switching to a remote server needs no change here. Restart an agent after turning it on.")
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

    var body: some View {
        Toggle(isOn: Binding(
            get: { agent.configured },
            set: { on in Task { await state.setAgent(agent, enabled: on) } }
        )) {
            VStack(alignment: .leading, spacing: 2) {
                Text(agent.name)
                Text(detail)
                    .font(.caption)
                    .foregroundStyle(agent.problem == nil ? Color.secondary : Color.orange)
                    .lineLimit(2)
            }
        }
        .disabled(state.busy || (!agent.installed && !agent.configured))
    }

    private var detail: String {
        if let p = agent.problem { return p }
        if !agent.installed && !agent.configured { return "Not installed" }
        return agent.configPath
    }
}

private struct ConnectionSettings: View {
    @Environment(AppState.self) private var state
    @State private var remote = false
    @State private var url = ""
    @State private var token = ""
    @State private var test: (ok: Bool, text: String)?
    @State private var testing = false

    var body: some View {
        Form {
            Section {
                Picker("Server", selection: $remote) {
                    Text("Local: this Mac runs it").tag(false)
                    Text("Remote: a shared server").tag(true)
                }
                .pickerStyle(.radioGroup)
            } footer: {
                Text("Agents and the todo command follow this setting on their next request.")
                    .foregroundStyle(.secondary)
            }

            if remote {
                Section("Remote server") {
                    TextField("URL", text: $url, prompt: Text("https://todo.example.com"))
                    SecureField("Token", text: $token, prompt: Text(hasSavedToken ? "Saved (leave empty to keep)" : "Access token"))
                    HStack {
                        Button("Test Connection") { Task { await runTest() } }
                            .disabled(url.isEmpty || testing)
                        if testing { ProgressView().controlSize(.small) }
                        if let test {
                            Label(test.text, systemImage: test.ok ? "checkmark.circle.fill" : "xmark.circle.fill")
                                .foregroundStyle(test.ok ? .green : .red)
                                .lineLimit(3)
                                .textSelection(.enabled)
                        }
                    }
                    HStack {
                        Spacer()
                        Button("Use This Server") {
                            Task {
                                if await state.useRemote(url: url, token: token) { token = "" }
                            }
                        }
                        .keyboardShortcut(.defaultAction)
                        .disabled(url.isEmpty || !hasToken || state.busy)
                    }
                }
            } else if !state.isLocal {
                HStack {
                    Spacer()
                    Button("Use Local Server") { Task { await state.useLocal() } }
                        .keyboardShortcut(.defaultAction)
                        .disabled(state.busy)
                }
            }
            ResultLine()
        }
        .formStyle(.grouped)
        .onAppear(perform: load)
        .onChange(of: url) { test = nil }
        .onChange(of: token) { test = nil }
    }

    private var hasSavedToken: Bool { !state.isLocal }

    private func load() {
        remote = !state.isLocal
        if remote, let u = state.status?.serverUrl { url = u }
    }

    /// A token typed here, or one saved from an earlier remote setup.
    private var hasToken: Bool { !token.isEmpty || hasSavedToken }

    private func runTest() async {
        guard hasToken else {
            test = (false, "Enter the server's access token.")
            return
        }
        testing = true
        defer { testing = false }
        switch await state.testRemote(url: url, token: token) {
        case .success(let text): test = (true, text)
        case .failure(let error): test = (false, error.localizedDescription)
        }
    }
}
