import SwiftUI

/// Quick add (⌘N from the menu): title, optional summary, priority.
struct QuickAddView: View {
    @State private var title = ""
    @State private var summary = ""
    @State private var priority = "normal"
    @State private var saving = false
    @State private var error: String?
    @FocusState private var titleFocused: Bool

    var body: some View {
        Form {
            TextField("Title", text: $title, prompt: Text("What needs doing?"))
                .focused($titleFocused)
            TextField("Summary", text: $summary, prompt: Text("Optional: what and why"), axis: .vertical)
                .lineLimit(2...4)
            Picker("Priority", selection: $priority) {
                Text("Low").tag("low")
                Text("Normal").tag("normal")
                Text("High").tag("high")
            }
            .pickerStyle(.segmented)
            if let error {
                Label(error, systemImage: "exclamationmark.triangle.fill")
                    .foregroundStyle(.orange)
                    .textSelection(.enabled)
            }
            HStack {
                Spacer()
                if saving { ProgressView().controlSize(.small) }
                Button("Cancel") { Windows.shared.close(.quickAdd) }
                    .keyboardShortcut(.cancelAction)
                Button("Add") { Task { await save() } }
                    .keyboardShortcut(.defaultAction)
                    .disabled(title.trimmingCharacters(in: .whitespaces).isEmpty || saving)
            }
        }
        .formStyle(.grouped)
        .frame(width: 460)
        .onAppear { titleFocused = true }
    }

    private func save() async {
        saving = true
        error = nil
        defer { saving = false }
        do {
            _ = try await TodoCLI.add(
                title: title.trimmingCharacters(in: .whitespacesAndNewlines),
                summary: summary.trimmingCharacters(in: .whitespacesAndNewlines),
                priority: priority)
            Windows.shared.close(.quickAdd)
        } catch {
            self.error = error.localizedDescription
        }
    }
}
