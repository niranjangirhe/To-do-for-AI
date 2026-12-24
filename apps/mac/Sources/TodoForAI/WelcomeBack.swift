import SwiftUI
import TodoCore

/// After a reinstall: keep the list that is still here, or start over.
/// Nothing is deleted unless the person says so.
struct WelcomeBackStep: View {
    @Environment(AppState.self) private var state
    private var store: ListStore { .shared }
    @State private var confirming = false
    @State private var problem: String?

    private var place: String {
        guard let s = state.status else { return "Looking for your list…" }
        let count = store.phase == .ready ? ", \(Wording.count(store.openCount)) open" : ""
        return (s.place == .online ? "Online at \(s.provider ?? s.database ?? "your database")" : "On this Mac") + count
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            SetupHeader(title: "Welcome back",
                        text: "To-do for AI was on this Mac before, and your list is still here.")
            Form {
                Section("Your list") { Text(place) }
                if let problem {
                    Section { Label(problem, systemImage: "exclamationmark.triangle.fill").foregroundStyle(Theme.needs).textSelection(.enabled) }
                }
            }
            .formStyle(.grouped)
            .scrollContentBackground(.hidden)

            HStack {
                Button("Start Fresh…") { confirming = true }
                Spacer()
                if state.busy { ProgressView().controlSize(.small) }
                Button("Use My Existing List") { finish() }
                    .keyboardShortcut(.defaultAction)
                    .prominentButton()
            }
            .disabled(state.busy || state.status == nil)
        }
        .confirmationDialog("Start with an empty list?", isPresented: $confirming) {
            Button("Start Fresh", role: .destructive) {
                Task {
                    problem = await state.startFresh()
                    if problem == nil { finish(fresh: true) }
                }
            }
        } message: {
            Text(Self.warning(state.status))
        }
        .onChange(of: nothingToKeep, initial: true) { if nothingToKeep { finish(fresh: true) } }
    }

    /// An empty list on this Mac and no other: there is nothing to ask.
    private var nothingToKeep: Bool {
        guard let s = state.status else { return false }
        return s.place == .thisMac && s.onlineAddress == nil && store.isEmpty
    }

    /// What starting fresh deletes, and what it doesn't.
    static func warning(_ s: InstallStatus?) -> String {
        let local = "The list on this Mac is deleted. This can't be undone."
        guard let s, s.onlineAddress != nil else { return local }
        let online = "This Mac forgets the address of your online list. That list is not deleted: it stays in your database."
        return s.place == .online ? online + " A list on this Mac from before is deleted, which can't be undone." : local + " " + online
    }

    private func finish(fresh: Bool = false) {
        Installation.remember()
        // Setup was finished before and nothing changed: straight to the list.
        if !fresh, UserDefaults.standard.bool(forKey: SetupView.shownKey) { SetupView.finish() }
        else { Pages.shared.setupStep = .computer }
    }
}
