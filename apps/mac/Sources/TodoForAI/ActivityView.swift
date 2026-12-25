import SwiftUI
import TodoCore

/// What happened across all to-dos, newest first: Activity in the sidebar,
/// and the window of Window > Activity.
struct ActivityView: View {
    /// What a click on an entry does.
    let open: (Activity) -> Void
    /// The to-do that is open beside it.
    var selection: String?
    private var store: ListStore { .shared }
    /// The entry that was clicked: marked while its to-do is open.
    @State private var clicked: Activity.ID?
    @State private var entries: [Activity] = []
    @State private var loading = false
    @State private var atEnd = false
    @State private var error: String?

    var body: some View {
        List {
            ForEach(entries) { a in
                Button { clicked = a.id; open(a) } label: { row(a) }
                    .buttonStyle(.plain)
                    .listRowSeparator(.hidden)
                    .listRowBackground(RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .fill(a.id == clicked && a.itemId == selection ? Theme.hairline : .clear)
                        .padding(.horizontal, 10))
                    .onAppear { if a.id == entries.last?.id, !atEnd { Task { await more() } } }
            }
            if let error { FieldProblem(error) }
            if loading { ProgressView().controlSize(.small).frame(maxWidth: .infinity) }
        }
        .overlay {
            if entries.isEmpty, !loading, error == nil { Text("Nothing has happened yet.").foregroundStyle(Theme.secondary) }
        }
        .task(id: store.changeCount) { await reload() }
    }

    private func row(_ a: Activity) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Circle().fill(Theme.ring).frame(width: 8, height: 8).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(a.itemTitle).fontWeight(.semibold).lineLimit(1)
                Text(Wording.activity(a, me: store.me)).foregroundStyle(Theme.secondary).lineLimit(2)
                if let chat = Wording.chat(a.author) {
                    Text(chat).font(.callout).foregroundStyle(Theme.secondary).lineLimit(1)
                }
            }
            Spacer(minLength: 8)
            Ago(date: a.at, timeline: true).foregroundStyle(Theme.secondary).fixedSize()
        }
        .padding(.vertical, 4)
        .contentShape(Rectangle())
    }

    private func reload() async {
        loading = entries.isEmpty
        defer { loading = false }
        do {
            let new = try await store.activity()
            let merged = Activity.merge(newest: new, into: entries)
            // What was loaded before is still there, and so is its end.
            atEnd = new.count < Activity.page || (atEnd && merged.count > new.count)
            entries = merged
            error = nil
        } catch is CancellationError {
        } catch { self.error = error.localizedDescription }
    }

    private func more() async {
        guard !loading, let last = entries.last else { return }
        loading = true
        defer { loading = false }
        guard let older = try? await store.activity(before: last.at),
              entries.last?.id == last.id  // or the list is a new one by now
        else { return }
        let have = Set(entries.map(\.id))
        entries += older.filter { !have.contains($0.id) }
        atEnd = older.count < Activity.page
    }
}

/// Activity as the main window's middle column, with the to-do beside it.
struct ActivityPane: View {
    private var store: ListStore { .shared }

    var body: some View {
        ActivityView(open: { a in Task { await store.open(a) } }, selection: store.selection)
            .listStyle(.inset)
            .scrollContentBackground(.hidden)
            .background(Theme.listBackground)
            .navigationTitle(ListScope.activity.title)
            .navigationSubtitle("")
            .toolbar { NewItemButton() }
    }
}
