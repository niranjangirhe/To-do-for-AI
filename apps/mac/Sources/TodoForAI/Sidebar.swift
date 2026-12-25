import SwiftUI
import TodoCore

struct Sidebar: View {
    @Bindable private var store = ListStore.shared
    @Environment(AppState.self) private var state

    var body: some View {
        List(selection: Binding(get: { Optional(store.scope) }, set: { if let s = $0 { store.scope = s } })) {
            Section {
                Label { Text("Overview") } icon: {
                    Image(systemName: "checklist").foregroundStyle(Theme.secondary)
                }
                .tag(ListScope.overview)
                ForEach(ItemGroup.allCases, id: \.self) { g in
                    let count = g == .done ? 0 : store.items(in: g).count
                    Label { Text(g.title) } icon: {
                        Image(systemName: Theme.symbol(g)).foregroundStyle(Theme.color(g))
                    }
                    .badge(count)
                    .tag(ListScope.group(g))
                }
                Label { Text(ListScope.activity.title) } icon: {
                    Image(systemName: "clock.arrow.circlepath").foregroundStyle(Theme.secondary)
                }
                .tag(ListScope.activity)
            }
            Section {
                ForEach(store.projects) { p in
                    folder(p.name).tag(ListScope.project(id: p.id, name: p.name))
                }
                folder("No project").tag(ListScope.noProject)
            } header: {
                Text("Projects").foregroundStyle(Theme.secondary)
            }
        }
        .listStyle(.sidebar)
        .safeAreaInset(edge: .bottom, spacing: 0) { footer }
    }

    private func folder(_ name: String) -> some View {
        Label { Text(name).lineLimit(1).truncationMode(.middle) } icon: {
            Image(systemName: "folder").foregroundStyle(Theme.link)
        }
        .help(name)
    }

    private var footer: some View {
        VStack(alignment: .leading, spacing: 0) {
            Button { Windows.shared.showSettings() } label: {
                Label { Text("Settings") } icon: { Image(systemName: "gearshape").foregroundStyle(Theme.secondary) }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 18)
                    .padding(.vertical, 8)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .help("Settings (⌘,)")
            SyncLine()
            agents
        }
    }

    /// Whether agents can use the list; the details are in Settings.
    private var agents: some View {
        Button {
            Windows.shared.showSettings(tab: state.problem == nil ? .agents : .general)
        } label: {
            HStack(spacing: 8) {
                Circle().fill(state.problem == nil ? Color(red: 0.18, green: 0.62, blue: 0.39) : Theme.needs)
                    .frame(width: 8, height: 8)
                    .accessibilityHidden(true)
                Text(state.problem ?? "Agents can connect")
                    .font(.callout)
                    .foregroundStyle(Theme.secondary)
                    .lineLimit(2)
                    .multilineTextAlignment(.leading)
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 18)
            .padding(.top, 6)
            .padding(.bottom, 12)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help(state.statusLine)
    }
}
