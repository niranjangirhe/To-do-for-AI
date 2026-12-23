import SwiftUI

/// Settings > General > Uninstall… (docs/MAC-APP-PLAN.md B4): confirm,
/// undo everything the app set up, then move the app to the Trash and quit.
struct UninstallSheet: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    @State private var deleteData = false
    @State private var running = false
    @State private var result: AppState.UninstallResult?

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            if let result {
                finished(result)
            } else {
                confirm
            }
        }
        .padding(24)
        .frame(width: 460)
        .interactiveDismissDisabled(running || result != nil)
    }

    private var confirm: some View {
        Group {
            Text("Uninstall To-do for AI?").font(.headline)
            VStack(alignment: .leading, spacing: 4) {
                Text("This removes:")
                Text("• the server and its Login Items entry")
                Text("• To-do for AI from Claude Code, Codex and Antigravity")
                Text("• the todo command (an admin password may be needed)")
                Text("• the app, which goes to the Trash")
            }
            .foregroundStyle(.secondary)

            Toggle(isOn: $deleteData) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Also delete all my items, settings and logs")
                    Text(deleteData ? "This can't be undone." : "Kept in \(state.status?.dataFolder ?? "the data folder"), so reinstalling brings them back.")
                        .font(.caption)
                        .foregroundStyle(deleteData ? .red : .secondary)
                }
            }

            HStack {
                if running {
                    ProgressView().controlSize(.small)
                    Text("Uninstalling…").foregroundStyle(.secondary)
                }
                Spacer()
                Button("Cancel") { dismiss() }
                    .keyboardShortcut(.cancelAction)
                    .disabled(running)
                Button(deleteData ? "Uninstall and Delete Items" : "Uninstall", role: .destructive) {
                    Task {
                        running = true
                        result = await state.uninstall(deleteData: deleteData)
                        running = false
                    }
                }
                .disabled(running)
            }
        }
    }

    @ViewBuilder
    private func finished(_ r: AppState.UninstallResult) -> some View {
        Text(r.problems.isEmpty ? "To-do for AI was removed" : "Uninstall finished with problems")
            .font(.headline)
        if !r.done.isEmpty {
            VStack(alignment: .leading, spacing: 3) {
                ForEach(r.done, id: \.self) { line in
                    Label(line, systemImage: "checkmark.circle.fill")
                        .foregroundStyle(.secondary)
                }
            }
            .font(.callout)
        }
        if !r.problems.isEmpty {
            VStack(alignment: .leading, spacing: 3) {
                ForEach(r.problems, id: \.self) { line in
                    Label(line, systemImage: "exclamationmark.triangle.fill")
                        .foregroundStyle(Theme.needs)
                        .textSelection(.enabled)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .font(.callout)
        }
        HStack {
            Spacer()
            if !r.problems.isEmpty {
                // The server is already unregistered: keeping the app means
                // it registers it again on its next refresh, like a reinstall.
                Button("Keep App and Quit") { AppState.quitFromSheet() }
            }
            Button(r.problems.isEmpty ? "Move App to Trash and Quit" : "Move to Trash Anyway") {
                Task { await state.finishUninstall() }
            }
            .keyboardShortcut(.defaultAction)
        }
    }
}
