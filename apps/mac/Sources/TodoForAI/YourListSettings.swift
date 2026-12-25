import SwiftUI
import TodoCore

/// Settings › Your List: where the list is, moving it, and copying from
/// another one (docs/DATABASE-SETTINGS-PLAN.md). `todo` does the work.
struct YourListSettings: View {
    @Environment(AppState.self) private var state
    @State private var choice: ListPlace = .thisMac
    @State private var changing = false  // the saved online address
    @State private var mover = ListMover()
    /// To-dos in the other list, offered when the one in use is empty.
    @State private var offer: Int?
    @State private var showCopy = false

    private var current: ListPlace { state.place }

    var body: some View {
        Form {
            Section { StatusRow() }
            if current == .online { SyncSection() }
            Section("Where to keep your list") {
                ForEach(ListPlace.allCases) { place in
                    PlaceRow(place: place, selected: choice == place, inUse: state.status != nil && current == place) { choice = place }
                }
            }
            .disabled(mover.working)

            switch choice {
            case .thisMac: if current != .thisMac { moveToThisMac }
            case .online: if current == .online && !changing { saved } else { online }
            }

            if choice == current { MovedLine(mover: mover) }
            if let offer, offer > 0, choice == current, !showCopy {
                Section {
                    LabeledContent("This list is empty. \(otherName) has \(Wording.toDos(offer)).") {
                        Button("Copy Them…") { showCopy = true }.prominentButton()
                    }
                }
            }
            if choice == current { CopySection(isOpen: $showCopy) { offer = nil } }
            if let error = state.lastError {
                Label(error, systemImage: "exclamationmark.triangle.fill").foregroundStyle(Theme.needs).textSelection(.enabled)
            }
        }
        .formStyle(.grouped)
        .onAppear {
            choice = Pages.shared.listChoice ?? current
            Pages.shared.listChoice = nil
            mover.target.address = state.status?.onlineAddress ?? ""
        }
        .task(id: current) { await lookForOther() }
        .onChange(of: current) { choice = current }
        .onChange(of: choice) {
            mover.result = nil
            if choice != current { mover.moved = nil }
        }
        .onChange(of: mover.target) { mover.result = nil }
        .sheet(item: $mover.confirm) { move in
            ConfirmMove(move: move, from: current) { bring in Task { await go(move, bring: bring) } }
        }
    }

    // MARK: The two choices

    private var moveToThisMac: some View {
        Section {
            outcome
            HStack {
                Spacer()
                if mover.working { ProgressView().controlSize(.small) }
                Button("Use This List…") { Task { await mover.ask(.thisMac) } }
                    .prominentButton()
                    .disabled(mover.working || state.busy)
            }
        }
    }

    private var saved: some View {
        Section {
            LabeledContent("Address and password are saved on this Mac.") {
                Button("Change…") {
                    mover.target = DatabaseTarget(address: state.status?.onlineAddress ?? "")
                    changing = true
                }
            }
            if state.status?.problem != nil {
                Text("You can switch to the list on this Mac meanwhile. It is a separate list: new to-dos there won’t appear online.")
                    .foregroundStyle(.secondary)
            }
        }
    }

    private var online: some View {
        Section("Your online database") {
            TargetFields(target: $mover.target, savedAddress: state.status?.onlineAddress)
            outcome
            HStack {
                if changing { Button("Cancel") { changing = false } }
                Spacer()
                if mover.working { ProgressView().controlSize(.small) }
                Button("Test Connection") { Task { _ = await mover.test(.online) } }
                Button("Use This List…") { Task { await mover.ask(.online) } }.prominentButton()
            }
            .disabled(mover.working || state.busy || mover.target.isEmpty)
        }
    }

    @ViewBuilder private var outcome: some View {
        if let result = mover.result { OutcomeLine(outcome: result) }
    }

    private var otherName: String { current == .online ? "The list on this Mac" : "Your online list" }

    // MARK: Actions

    private func go(_ move: Move, bring: Bool) async {
        offer = nil
        guard await mover.go(move, bring: bring) else { return }
        changing = false
        if !bring { await lookForOther(isEmpty: move.items == 0) }
    }

    /// Is the list in use empty while the other one has to-dos?
    private func lookForOther(isEmpty: Bool? = nil) async {
        offer = nil
        guard isEmpty ?? ListStore.shared.isEmpty, let from = ListMover.other(state) else { return }
        if case .success(let a) = await state.copyList(from: from, dryRun: true) { offer = a.items }
    }
}

/// A move that was tested and waits for a yes.
struct Move: Identifiable {
    let to: ListPlace
    var items: Int?
    var provider: String?
    /// An older version made that list; using it here changes it.
    var upgrade = false
    /// How many to-dos could come along. nil: it is the same
    /// place, with another address.
    var new: Result<DatabaseAnswer, DatabaseProblem>?
    var id: String { to.rawValue }
}

/// How the last move went, with another try at the copy if that failed.
struct MovedLine: View {
    @Environment(AppState.self) private var state
    let mover: ListMover

    var body: some View {
        if mover.copying {
            Section { HStack(spacing: 8) { ProgressView().controlSize(.small); Text("Copying your to-dos…") } }
        } else if let moved = mover.moved {
            Section {
                switch moved {
                case .good(let text):
                    Label(text, systemImage: "checkmark.circle.fill").foregroundStyle(Theme.link)
                case .bad(let p):
                    HStack(alignment: .firstTextBaseline) {
                        Label("The list was switched, but your to-dos weren’t copied. They are safe in \(state.place == .online ? "the list on this Mac" : "your online list"). \(p.message)",
                              systemImage: "exclamationmark.triangle.fill").foregroundStyle(Theme.needs)
                        Spacer(minLength: 8)
                        if let d = p.detail, !d.isEmpty { DetailsButton(text: d) }
                        Button("Try Again") { Task { await mover.copyAlong() } }.disabled(state.busy)
                    }
                }
            }
        }
    }
}

/// How a test went. The technical message stays behind Details.
struct OutcomeLine: View {
    let outcome: ListMover.Outcome
    @State private var showDetail = false

    var body: some View {
        switch outcome {
        case .good(let text):
            Label(text, systemImage: "checkmark.circle.fill").foregroundStyle(Theme.link)
        case .bad(let p):
            VStack(alignment: .leading, spacing: 6) {
                Label(p.message, systemImage: "exclamationmark.triangle.fill").foregroundStyle(Theme.needs)
                HStack(spacing: 6) {
                    Text("Nothing changed; you are still using the same list.").foregroundStyle(.secondary)
                    if let d = p.detail, !d.isEmpty { DetailsButton(text: d) }
                }
            }
            .fixedSize(horizontal: false, vertical: true)
        }
    }
}

struct DetailsButton: View {
    let text: String
    @State private var isShown = false

    var body: some View {
        Button("Details") { isShown = true }
            .buttonStyle(.plain).foregroundStyle(Theme.link)
            .popover(isPresented: $isShown) {
                Text(text)
                    .font(.system(.callout, design: .monospaced))
                    .textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(width: 360, alignment: .leading)
                    .padding(14)
            }
    }
}

/// One sentence on where the list is now, and whether it works.
struct StatusRow: View {
    @Environment(AppState.self) private var state

    var body: some View {
        if let s = state.status {
            let isFine = s.running && s.problem == nil
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Image(systemName: isFine ? "checkmark.circle.fill" : "exclamationmark.triangle.fill")
                    .foregroundStyle(isFine ? Theme.link : Theme.needs)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 3) {
                    Text(headline(s, isFine)).font(.headline)
                    Text(explanation(s, isFine)).foregroundStyle(.secondary).textSelection(.enabled)
                }
                .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 8)
                if !isFine {
                    if let d = s.problemDetail { DetailsButton(text: d) }
                    Button(s.running ? "Try Again" : "Start") {
                        Task { if s.running { await state.restartServer() } else { await state.startServer() } }
                    }
                    .disabled(state.busy)
                }
            }
        } else {
            Text("Checking…").foregroundStyle(.secondary)
        }
    }

    private func headline(_ s: InstallStatus, _ isFine: Bool) -> String {
        if !s.running { return "Your list is stopped." }
        switch s.place {
        case .thisMac: return isFine ? "Your list is on this Mac." : "Can’t open the list on this Mac."
        case .online: return isFine ? "Your list is online\(s.provider.map { ", in \($0)" } ?? "")." : "Can’t open your online list."
        }
    }

    private func explanation(_ s: InstallStatus, _ isFine: Bool) -> String {
        if !s.running { return "Agents can’t save or read to-dos until you start it again. Nothing was lost." }
        if let p = s.problem { return p + (s.place == .online ? " It keeps trying, and nothing was lost." : "") }
        switch s.place {
        case .thisMac: return "Only this computer can use it."
        case .online:
            // With a copy it works without a connection too.
            let on = ListStore.shared.sync?.on == true
            return on ? "It is kept at \(s.database ?? "")." : "Connected to \(s.database ?? "")."
        }
    }
}

/// A form row that is one button, clickable up to its edges. The form's own
/// space around a row takes no clicks, so the button reaches out over it.
private struct RowButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(10)
            .contentShape(Rectangle())
            .opacity(configuration.isPressed ? 0.6 : 1)
    }
}

private extension View {
    func rowButton() -> some View { buttonStyle(RowButtonStyle()).padding(-10) }
}

struct PlaceRow: View {
    let place: ListPlace
    let selected: Bool
    let inUse: Bool
    let choose: () -> Void

    var body: some View {
        Button(action: choose) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Image(systemName: selected ? "largecircle.fill.circle" : "circle")
                    .foregroundStyle(selected ? Theme.link : Theme.ring)
                VStack(alignment: .leading, spacing: 2) {
                    Text(place.title).fontWeight(.semibold)
                    Text(place.explanation).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }
                Spacer(minLength: 8)
                if inUse { Text("In use now").font(.caption.weight(.semibold)).foregroundStyle(Theme.link) }
            }
        }
        .rowButton()
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

/// The address of an online database, pasted whole or in parts.
struct TargetFields: View {
    @Binding var target: DatabaseTarget
    let savedAddress: String?

    var body: some View {
        Picker("Address", selection: $target.usesParts) {
            Text("Paste the address").tag(false)
            Text("Fill in the parts").tag(true)
        }
        .pickerStyle(.segmented)
        .labelsHidden()
        if target.usesParts {
            TextField("Host", text: $target.host, prompt: Text("db.example.com"))
            TextField("Port", text: $target.port, prompt: Text("5432"))
            TextField("Database", text: $target.database, prompt: Text("postgres"))
            TextField("User", text: $target.user)
        } else {
            TextField("Address", text: $target.address, prompt: Text("postgresql://user@host/database"))
                .onChange(of: target.address) { target.hidePassword() }
        }
        SecureField("Password", text: $target.password, prompt: Text(keepsPassword ? "Saved (leave empty to keep)" : "Moves here when you paste the address"))
        Text("Where to find it: open your project in [Neon](https://console.neon.tech) or [Supabase](https://supabase.com/dashboard) and click **Connect**. In Supabase, pick **Session pooler**; it works on every network.")
            .foregroundStyle(.secondary)
            .tint(Theme.link)
            .fixedSize(horizontal: false, vertical: true)
    }

    private var keepsPassword: Bool { !target.usesParts && !target.isEmpty && target.address == savedAddress }
}

/// Says what a move does before it happens, and asks whether the to-dos
/// that the other list doesn't have should come along.
struct ConfirmMove: View {
    let move: Move
    let from: ListPlace
    let go: (_ bring: Bool) -> Void
    @State private var bring: Bool
    @Environment(\.dismiss) private var dismiss

    init(move: Move, from: ListPlace, go: @escaping (Bool) -> Void) {
        self.move = move
        self.from = from
        self.go = go
        // Chosen beforehand for a list that is new or already shares to-dos
        // with this one, but not for an unrelated one.
        var bring = false
        if case .success(let a) = move.new, (a.items ?? 0) > 0 { bring = move.items == 0 || (a.skipped ?? 0) > 0 }
        _bring = State(initialValue: bring)
    }

    private var newCount: Int {
        if case .success(let a) = move.new { a.items ?? 0 } else { 0 }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(title).font(.title3.bold())
            text(there)
            if move.upgrade {
                Label("An older version of To-do for AI made this list. Using it here updates it, and older versions can’t open it after that: update the app on your other devices too. A backup is saved on this Mac first.",
                      systemImage: "exclamationmark.triangle.fill")
                    .foregroundStyle(Theme.needs)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if newCount > 0 {
                VStack(spacing: 8) {
                    option(true, bringTitle, bringText)
                    option(false, (move.items ?? 0) == 0 ? "Start with an empty list" : "Only switch",
                           "Your to-dos stay in \(fromPhrase). You can copy them later.")
                }
            } else {
                text(nothingToBring)
            }
            text("Your agents follow by themselves, and you can switch back at any time.")
            HStack {
                Spacer()
                Button("Cancel") { dismiss() }.keyboardShortcut(.cancelAction)
                Button(bring ? "Switch and Copy" : "Switch") { dismiss(); go(bring) }.keyboardShortcut(.defaultAction).prominentButton()
            }
            .padding(.top, 4)
        }
        .padding(22)
        .frame(width: 440)
    }

    private func text(_ s: String) -> some View {
        Text(s).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
    }

    private func option(_ value: Bool, _ title: String, _ explanation: String) -> some View {
        Button { bring = value } label: {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Image(systemName: bring == value ? "largecircle.fill.circle" : "circle")
                    .foregroundStyle(bring == value ? Theme.link : Theme.ring)
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).fontWeight(.semibold)
                    Text(explanation).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .buttonStyle(RowButtonStyle())
        .background(RoundedRectangle(cornerRadius: 10).fill(.quaternary.opacity(0.5)))
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(bring == value ? .isSelected : [])
    }

    private var title: String {
        switch move.to {
        case .thisMac: "Switch to the list on this Mac?"
        case .online: "Switch to the online list?"
        }
    }

    private var fromPhrase: String { from == .online ? "your online list" : "the list on this Mac" }

    private var there: String {
        let n = move.items ?? 0
        return switch move.to {
        case .thisMac: n == 0 ? "The list on this Mac is empty." : "The list on this Mac has \(Wording.toDos(n))."
        case .online: n == 0 ? "The online list is empty." : "The online list has \(Wording.toDos(n))."
        }
    }

    /// To-dos that both lists have already.
    private var skipped: Int {
        if case .success(let a) = move.new { a.skipped ?? 0 } else { 0 }
    }

    private var bringTitle: String {
        let new = skipped > 0 ? "new " : ""
        return newCount == 1 ? "Bring my \(new)to-do along" : "Bring my \(newCount) \(new)to-dos along"
    }

    private var bringText: String {
        (newCount == 1 ? "It is copied, and also stays in \(fromPhrase)." : "They are copied, and also stay in \(fromPhrase).")
            + (skipped == 0 ? "" : skipped == 1 ? " 1 more is already there and isn’t copied again." : " \(skipped) more are already there and aren’t copied again.")
    }

    private var nothingToBring: String {
        switch move.new {
        case nil: "Nothing is copied by switching. The list you use now stays as it is."
        case .success(let a): (a.skipped ?? 0) > 0 ? "Everything in \(fromPhrase) is already there, so there is nothing to copy." : "Your current list has no to-dos to bring along."
        // Lists can only be compared once both are up to date.
        case .failure where move.upgrade: "Your to-dos stay in \(fromPhrase). To bring them along, switch first, then use Advanced: copy to-dos from another list."
        case .failure: "Your to-dos in \(fromPhrase) can’t be read right now, so they can’t come along. They stay there, and you can copy them later."
        }
    }
}

/// Advanced: a one-time copy into the list in use.
private struct CopySection: View {
    @Environment(AppState.self) private var state
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Binding var isOpen: Bool
    let finished: () -> Void

    private enum Source: Hashable { case mine, another }
    @State private var source: Source = .mine
    @State private var target = DatabaseTarget()
    @State private var count: DatabaseAnswer?
    @State private var done: DatabaseAnswer?
    @State private var problem: DatabaseProblem?
    @State private var working = false

    var body: some View {
        Section {
            // Not a DisclosureGroup: in a form only its small arrow can be clicked.
            Button { withAnimation(reduceMotion ? nil : .snappy(duration: 0.2)) { isOpen.toggle() } } label: {
                HStack(spacing: 8) {
                    Image(systemName: "chevron.right")
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(.secondary)
                        .rotationEffect(.degrees(isOpen ? 90 : 0))
                        .accessibilityHidden(true)
                    Text("Advanced: copy to-dos from another list")
                    Spacer(minLength: 0)
                }
            }
            .rowButton()
            .accessibilityValue(isOpen ? "expanded" : "collapsed")
            if isOpen {
                Text("A one-time copy into the list you are using now, \(state.place == .online ? "your online list" : "the one on this Mac"). To copy the other way, switch lists above: your to-dos can come along.")
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Picker("Copy from", selection: $source) {
                    if let o = ListMover.other(state) {
                        Text(o == .thisMac ? "The list on this Mac" : "Your online list").tag(Source.mine)
                    }
                    Text("Another online database").tag(Source.another)
                }
                if source == .another { TargetFields(target: $target, savedAddress: nil) }
                if done != nil || problem != nil || count != nil {
                    VStack(alignment: .leading, spacing: 4) { summary }
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                if working || hasAction {
                    HStack {
                        Spacer()
                        if working { ProgressView().controlSize(.small) }
                        if done == nil {
                            if let n = count?.items, n > 0 {
                                Button(n == 1 ? "Copy 1 To-do" : "Copy \(n) To-dos") { Task { await run(dryRun: false) } }.prominentButton()
                            } else if source == .another || problem != nil {
                                Button("Check") { Task { await run(dryRun: true) } }
                                    .disabled(source == .another && target.isEmpty)
                            }
                        }
                    }
                    .disabled(working || state.busy)
                }
            }
        }
        .task(id: Key(isOpen: isOpen, source: source, place: state.place)) {
            if ListMover.other(state) == nil { source = .another }
            clear()
            if isOpen, source == .mine { await run(dryRun: true) }
        }
        .onChange(of: target) { old, new in
            var emptied = old
            emptied.password = ""
            if done == nil || new != emptied { clear() }  // run() empties the password when it is done
        }
    }

    private var hasAction: Bool {
        done == nil && ((count?.items ?? 0) > 0 || source == .another || problem != nil)
    }

    private struct Key: Equatable { let isOpen: Bool, source: Source, place: ListPlace }

    @ViewBuilder private var summary: some View {
        if let done {
            Label("Copied \(Wording.toDos(done.items ?? 0)).\(skipped(done))", systemImage: "checkmark.circle.fill")
                .foregroundStyle(Theme.link)
        } else if let problem {
            HStack(alignment: .firstTextBaseline) {
                Label(problem.message, systemImage: "exclamationmark.triangle.fill").foregroundStyle(Theme.needs)
                if let d = problem.detail, !d.isEmpty { DetailsButton(text: d) }
            }
        } else if let count {
            let n = count.items ?? 0, projects = count.projects ?? 0
            Text(n == 0
                ? ((count.skipped ?? 0) == 0 ? "That list has no to-dos." : "There is nothing new to copy.\(skipped(count))")
                : "\(Wording.toDos(n))\(projects == 0 ? "" : projects == 1 ? " in 1 project" : " in \(projects) projects") will be added.\(skipped(count))")
            if n > 0 { Text("The other list is only read.").foregroundStyle(.secondary) }
        }
    }

    private func skipped(_ a: DatabaseAnswer) -> String {
        let n = a.skipped ?? 0
        return n == 0 ? "" : n == 1 ? " 1 is already here and stays as it is." : " \(n) are already here and stay as they are."
    }

    private func clear() { count = nil; done = nil; problem = nil }

    private func run(dryRun: Bool) async {
        let from: ListPlace = source == .another ? .online : ListMover.other(state) ?? .online
        working = true
        defer { working = false }
        let result = await state.copyList(from: from, source == .another ? target : nil, dryRun: dryRun)
        if Task.isCancelled { return }
        problem = nil
        switch result {
        case .success(let a):
            if dryRun { count = a } else { done = a; target.password = ""; finished() }
        case .failure(let p):
            problem = p
        }
    }
}
