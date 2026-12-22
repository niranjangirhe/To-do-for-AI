import SwiftUI

/// First run (MAC-APP-PLAN §1): one screen with a check per step. The server
/// starts by itself; steps that change other programs (agent configs) or
/// need a password (the command-line tool) wait for "Set Up".
struct SetupView: View {
    static let shownKey = "setupShown"

    @Environment(AppState.self) private var state

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 4) {
                Text(allDone ? "To-do for AI is set up" : "Set up To-do for AI")
                    .font(.title2.bold())
                Text("A to-do list you share with your AI agents. Each item keeps the context needed to pick the work up later, in any agent.")
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }

            Form {
                Section {
                    Step(done: state.status != nil, title: "Data folder",
                         detail: state.status?.dataFolder ?? "Checking…")
                    Step(done: state.status?.running == true, title: "Server",
                         detail: state.statusLine, warning: state.problem)
                    Step(done: state.status?.cli != nil, title: "todo command",
                         detail: state.status?.cli ?? "Not installed yet (asks for your password)")
                }
                Section("Agents") {
                    if let agents = state.status?.agents {
                        ForEach(agents) { AgentRow(agent: $0) }
                    } else {
                        ProgressView().controlSize(.small)
                    }
                }
                NotificationSetup()
            }
            .formStyle(.grouped)

            ResultLine()

            HStack {
                Button("Open List") { Windows.shared.showList() }
                Spacer()
                if state.busy { ProgressView().controlSize(.small) }
                if allDone {
                    Button("Done") { Windows.shared.close(.setup) }
                        .keyboardShortcut(.defaultAction)
                } else {
                    Button("Later") { Windows.shared.close(.setup) }
                    Button("Set Up") { Task { await setUp() } }
                        .keyboardShortcut(.defaultAction)
                        .disabled(state.busy || state.status == nil || Instance.isSideBySide)
                }
            }
        }
        .padding(20)
        .frame(width: 560)
    }

    private var agentsToSetUp: [AgentStatus] {
        (state.status?.agents ?? []).filter { $0.installed && !$0.configured }
    }

    private var allDone: Bool {
        guard let s = state.status else { return false }
        return s.running && s.cli != nil && agentsToSetUp.isEmpty
    }

    /// Agents first, so the CLI step points them at the link it makes.
    private func setUp() async {
        let settingUpAgents = !agentsToSetUp.isEmpty
        if settingUpAgents { await state.setUpAllAgents() }
        guard state.lastError == nil else { return }
        if state.status?.cli == nil { await state.installCommandLineTool() }
        if settingUpAgents, state.lastError == nil {
            state.note("Restart your agents (Claude Code, Codex, Antigravity) to load To-do for AI.",
                       appending: true)
        }
    }
}

/// Offered here with its reason, instead of asking by surprise later.
private struct NotificationSetup: View {
    private var notifier: Notifier { .shared }

    var body: some View {
        Section("Notifications") {
            HStack {
                Step(done: notifier.permission == .allowed, title: "Tell me when an agent asks something",
                     detail: notifier.permission == .denied ? "Turned off in System Settings" : "Only for questions, and you can answer right there")
                Spacer()
                switch notifier.permission {
                case .notAsked, .unknown: Button("Allow…") { Task { await notifier.ask() } }
                case .denied: Button("Open System Settings") { notifier.openSystemSettings() }
                case .allowed, .unavailable: EmptyView()
                }
            }
        }
        .task { await notifier.check() }
    }
}

private struct Step: View {
    let done: Bool
    let title: String
    let detail: String
    var warning: String?

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Image(systemName: warning != nil ? "exclamationmark.triangle.fill" : done ? "checkmark.circle.fill" : "circle")
                .foregroundStyle(warning != nil ? Theme.needs : done ? Theme.link : Color.secondary)
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                Text(warning ?? detail)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
                    .truncationMode(.middle)
            }
        }
    }
}
