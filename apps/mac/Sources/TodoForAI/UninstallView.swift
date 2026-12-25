import SwiftUI

/// Settings > General > Uninstall… (docs/MAC-APP-PLAN.md B4): confirm,
/// undo everything the app set up, then move the app to the Trash and quit.
struct UninstallSheet: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    @State private var deleteData = false
    @State private var running = false
    /// What would be lost, once that was checked and isn't nothing.
    @State private var unsent: String?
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
                Text("• the server, and both entries in Login Items")
                Text("• To-do for AI from Claude Code, Codex and Antigravity")
                Text("• the todo command (an admin password may be needed)")
                Text("• the app, which goes to the Trash")
            }
            .foregroundStyle(.secondary)

            Picker("Your list", selection: $deleteData) {
                Text("Keep my list").tag(false)
                Text("Delete everything").tag(true)
            }
            .pickerStyle(.radioGroup)
            .labelsHidden()
            .disabled(running)
            .onChange(of: deleteData) { unsent = nil }
            Text(consequence)
                .font(.caption)
                .foregroundStyle(deleteData ? .red : .secondary)
                .fixedSize(horizontal: false, vertical: true)

            if let unsent {
                Label(unsent, systemImage: "exclamationmark.triangle.fill")
                    .foregroundStyle(Theme.needs)
                    .fixedSize(horizontal: false, vertical: true)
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
                Button(unsent != nil ? "Delete Everything Anyway" : deleteData ? "Uninstall and Delete Everything" : "Uninstall", role: .destructive) {
                    Task {
                        running = true
                        defer { running = false }
                        let agreed = unsent != nil
                        if deleteData, !agreed {
                            unsent = await state.unsentWarning()
                            if unsent != nil { return }
                        }
                        result = await state.uninstall(deleteData: deleteData, discardUnsent: agreed)
                    }
                }
                .disabled(running)
            }
        }
    }

    private var consequence: String {
        let online = state.status?.onlineAddress != nil
        if !deleteData {
            return "Your list and settings stay in \(state.status?.dataFolder ?? "the data folder"). If you install the app again, it asks whether to use them."
        }
        let local = "Deletes the list on this Mac, settings and logs. This can't be undone."
        return online ? local + " Your online list is not deleted: it stays in your database." : local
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
