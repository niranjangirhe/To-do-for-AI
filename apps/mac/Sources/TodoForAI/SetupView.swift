import SwiftUI
import TodoCore

/// First run (MAC-APP-PLAN §1), a page of the main window in two steps: this
/// computer and its agents, then where the list is kept. The server starts by
/// itself; what changes other programs (agent configs) or needs a password
/// (the command-line tool) waits for "Set Up".
struct SetupView: View {
    static let shownKey = "setupShown"

    var body: some View {
        Group {
            switch Pages.shared.setupStep {
            case .welcomeBack: WelcomeBackStep()
            case .computer: ComputerStep()
            case .list: ListStep()
            }
        }
        .padding(20)
        .frame(maxWidth: 640)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.detailBackground)
        .navigationTitle("Welcome to To-do for AI")
    }

    static func finish() {
        UserDefaults.standard.set(true, forKey: shownKey)
        AppState.shared.clearMessage()
        Pages.shared.showList()
    }
}

struct SetupHeader: View {
    let title: String
    let text: String

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title).font(.title2.bold()).accessibilityAddTraits(.isHeader)
            Text(text)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
    }
}

/// The last step: on this Mac, or in an online database, connected right here.
private struct ListStep: View {
    @Environment(AppState.self) private var state
    @State private var mover = ListMover()
    @State private var choice: ListPlace = .thisMac

    private var current: ListPlace { state.place }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            SetupHeader(title: "Where should your list be kept?",
                        text: "You can change this later in Settings › Your List.")
            Form {
                Section {
                    ForEach(ListPlace.allCases) { place in
                        PlaceRow(place: place, selected: choice == place, inUse: state.status != nil && current == place) { choice = place }
                    }
                }
                .disabled(mover.working)

                if choice == current {
                    if current == .online { Section { StatusRow() } }
                    MovedLine(mover: mover)
                } else {
                    if choice == .online {
                        Section("Your online database") {
                            TargetFields(target: $mover.target, savedAddress: state.status?.onlineAddress)
                        }
                        .disabled(mover.working)
                    }
                    if let result = mover.result { Section { OutcomeLine(outcome: result) } }
                }
            }
            .formStyle(.grouped)
            .scrollContentBackground(.hidden)

            HStack {
                Button("Back") { Pages.shared.setupStep = .computer }
                Spacer()
                if mover.working { ProgressView().controlSize(.small) }
                if choice == current {
                    Button("Open My List") { SetupView.finish() }
                        .keyboardShortcut(.defaultAction)
                        .prominentButton()
                } else {
                    if choice == .online {
                        Button("Test Connection") { Task { _ = await mover.test(.online) } }
                            .disabled(mover.target.isEmpty)
                    }
                    Button("Use This List") { Task { await mover.askIfNeeded(choice) } }
                        .keyboardShortcut(.defaultAction)
                        .prominentButton()
                        .disabled(state.status == nil || (choice == .online && mover.target.isEmpty))
                }
            }
            .disabled(mover.working || state.busy)
        }
        .onAppear {
            choice = current
            mover.target.address = state.status?.onlineAddress ?? ""
        }
        .onChange(of: current) { choice = current }
        .onChange(of: choice) {
            mover.result = nil
            if choice != current { mover.moved = nil }
        }
        .onChange(of: mover.target) { mover.result = nil }
        .sheet(item: $mover.confirm) { move in
            ConfirmMove(move: move, from: current) { bring in Task { await mover.go(move, bring: bring) } }
        }
    }
}

/// The first step: a check per part, agents and notifications.
private struct ComputerStep: View {
    @Environment(AppState.self) private var state

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            SetupHeader(title: allDone ? "To-do for AI is set up" : "Set up To-do for AI",
                        text: "A to-do list you share with your AI agents. Each item keeps the context needed to pick the work up later, in any agent.")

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
                        ForEach(agents) { AgentRow(agent: $0, isSetup: true) }
                    } else {
                        ProgressView().controlSize(.small)
                    }
                }
                NotificationSetup()
            }
            .formStyle(.grouped)
            .scrollContentBackground(.hidden)

            ResultLine()

            HStack {
                Spacer()
                if state.busy { ProgressView().controlSize(.small) }
                if allDone {
                    Button("Continue") { next() }
                        .keyboardShortcut(.defaultAction)
                        .prominentButton()
                } else {
                    Button("Skip for Now") { next() }
                    Button("Set Up") { Task { await setUp() } }
                        .keyboardShortcut(.defaultAction)
                        .prominentButton()
                        .disabled(state.busy || state.status == nil || Instance.isSideBySide)
                }
            }
        }
    }

    private func next() { Pages.shared.setupStep = .list }

    private var agentsToSetUp: [AgentStatus] {
        (state.status?.agents ?? []).filter { $0.wantsSetup && $0.isTicked(leavingOut: Pages.shared.agentsLeftOut) }
    }

    private var allDone: Bool {
        guard let s = state.status else { return false }
        return s.running && s.cli != nil && agentsToSetUp.isEmpty
    }

    /// Agents first, so the CLI step points them at the link it makes.
    private func setUp() async {
        let settingUpAgents = !agentsToSetUp.isEmpty
        if settingUpAgents { await state.setUp(agentsToSetUp) }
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
