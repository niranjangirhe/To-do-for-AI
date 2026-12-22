import SwiftUI
import TodoCore

/// Window > Activity: what happened across all to-dos, newest first.
struct ActivityView: View {
    private var store: ListStore { .shared }
    @State private var entries: [Activity] = []
    @State private var loading = false
    @State private var atEnd = false
    @State private var error: String?

    var body: some View {
        List {
            ForEach(entries) { a in
                Button { Windows.shared.showList(selecting: a.itemId) } label: { row(a) }
                    .buttonStyle(.plain)
                    .listRowSeparator(.hidden)
                    .onAppear { if a.id == entries.last?.id, !atEnd { Task { await more() } } }
            }
            if let error { FieldProblem(error) }
            if loading { ProgressView().controlSize(.small).frame(maxWidth: .infinity) }
        }
        .overlay {
            if entries.isEmpty, !loading, error == nil { Text("Nothing has happened yet.").foregroundStyle(Theme.secondary) }
        }
        .frame(minWidth: 380, minHeight: 300)
        .task(id: store.changeCount) { await reload() }
    }

    private func row(_ a: Activity) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Circle().fill(Theme.ring).frame(width: 8, height: 8).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(a.itemTitle).fontWeight(.semibold).lineLimit(1)
                Text(sentence(a)).foregroundStyle(Theme.secondary).lineLimit(2)
            }
            Spacer(minLength: 8)
            Ago(date: a.at, timeline: true).foregroundStyle(Theme.secondary).fixedSize()
        }
        .padding(.vertical, 4)
        .contentShape(Rectangle())
    }

    private func sentence(_ a: Activity) -> String {
        let what = a.type == "context" ? "Changed the notes for the agent" : Wording.progress(a.entry, kind: a.itemKind).text
        return "\(what) \(Names.by(a.author, me: store.me))"
    }

    private func reload() async {
        loading = entries.isEmpty
        defer { loading = false }
        do {
            let new = try await store.activity()
            entries = new
            atEnd = new.count < 100
            error = nil
        } catch is CancellationError {
        } catch { self.error = error.localizedDescription }
    }

    private func more() async {
        guard !loading, let last = entries.last else { return }
        loading = true
        defer { loading = false }
        guard let older = try? await store.activity(before: last.at) else { return }
        let have = Set(entries.map(\.id))
        entries += older.filter { !have.contains($0.id) }
        atEnd = older.count < 100
    }
}
