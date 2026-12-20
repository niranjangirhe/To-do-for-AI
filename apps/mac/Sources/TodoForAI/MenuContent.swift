import SwiftUI

/// The menu-bar menu (MAC-APP-PLAN §1).
struct MenuContent: View {
    @Environment(AppState.self) private var state

    var body: some View {
        Text(state.statusLine)
        if let problem = state.problem {
            Text("⚠︎ \(problem)")
        }
        if state.service == .needsApproval {
            Button("Allow in Login Items…") { state.allowInLoginItems() }
        }

        Divider()

        Button("Open List…") { Windows.shared.showList() }
            .keyboardShortcut("o")
        Button("Quick Add…") { Windows.shared.showQuickAdd() }
            .keyboardShortcut("n")

        Divider()

        Menu("Agents") {
            ForEach(state.status?.agents ?? []) { agent in
                Toggle(isOn: Binding(
                    get: { agent.configured },
                    set: { on in Task { await state.setAgent(agent, enabled: on) } }
                )) {
                    Text(agentLabel(agent))
                }
                .disabled(state.busy || (!agent.installed && !agent.configured))
            }
        }

        Menu("Connection") {
            Toggle(isOn: Binding(
                get: { state.isLocal },
                set: { on in if on { Task { await state.useLocal() } } }
            )) { Text("Local") }
            .disabled(state.busy)
            Toggle(isOn: Binding(
                get: { !state.isLocal },
                set: { _ in Windows.shared.showSettings(tab: .connection) }
            )) {
                Text(state.isLocal ? "Remote…" : "Remote · \(state.status?.serverUrl ?? "")")
            }
        }

        if state.isLocal, let s = state.status {
            // Q4: Quit leaves the server running for agents; this stops it.
            if s.running {
                Button("Stop Server") { Task { await state.stopServer() } }
                    .disabled(state.busy)
            } else {
                Button("Start Server") { Task { await state.startServer() } }
                    .disabled(state.busy)
            }
        }

        Divider()

        Button("Settings…") { Windows.shared.showSettings() }
            .keyboardShortcut(",")
        if Updater.shared.isAvailable {
            Button("Check for Updates…") { Updater.shared.checkForUpdates() }
        }
        Button("Quit To-do for AI") { NSApp.terminate(nil) }
            .keyboardShortcut("q")
    }

    private func agentLabel(_ a: AgentStatus) -> String {
        if a.problem != nil { return "\(a.name) (needs fixing)" }
        if !a.installed && !a.configured { return "\(a.name) (not installed)" }
        return a.name
    }
}
