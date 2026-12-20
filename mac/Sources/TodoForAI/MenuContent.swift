import SwiftUI

/// The menu-bar menu: status, open the list, agents, connection, quit.
struct MenuContent: View {
    @Environment(AppState.self) private var state

    var body: some View {
        Text(state.statusLine)
        if let problem = state.problem {
            Text("⚠︎ \(problem)")
        }

        Divider()

        Button("Open List…") {
            ListWindowController.shared.show()
        }
        .keyboardShortcut("o")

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

        if let s = state.status {
            Text("Connection: \(s.mode == "remote" ? "Remote · \(s.serverUrl)" : "Local")")
        }

        Divider()

        Button("Refresh") { Task { await state.refresh() } }
            .keyboardShortcut("r")
        Button("Quit To-do for AI") { NSApp.terminate(nil) }
            .keyboardShortcut("q")
    }

    private func agentLabel(_ a: AgentStatus) -> String {
        if a.problem != nil { return "\(a.name) (needs fixing)" }
        if !a.installed && !a.configured { return "\(a.name) (not installed)" }
        return a.name
    }
}
