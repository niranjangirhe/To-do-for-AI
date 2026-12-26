import AppKit
import Observation
import TodoCore

/// The to-dos, read from the server's REST API and kept current by its live
/// updates. One for the whole app: the windows, the menu-bar panel, Quick
/// Add and notifications all use it.
@MainActor
@Observable
final class ListStore {
    static let shared = ListStore()

    enum Phase: Equatable {
        case loading
        case ready
        case stopped              // the local server isn't running
        case signedOut            // the access token was refused
        case problem(String)
    }

    private(set) var phase: Phase = .loading
    private(set) var projects: [Project] = []
    /// The person's name, from GET /me: who "Me" is.
    private(set) var me = ""
    private(set) var toast: Toast?
    /// How the exchange with the online list is going; nil before it is known.
    private(set) var sync: SyncState?

    /// Every known row, and which lists they are in. Views filter by the
    /// row's status, so a row changes group the moment its status does.
    private var rows: [String: ItemSummary] = [:]
    private var openIDs: [String] = []
    private var doneIDs: [String]?
    private var projectIDs: [String: [String]] = [:]
    private var projectDoneIDs: [String: [String]] = [:]
    private var resultIDs: [String]?
    /// How many of each kind the search on screen found.
    private(set) var searchInfo: SearchInfo?
    /// The badges under the search field.
    private(set) var searchChoices = SearchChoices()
    private var details: [String: Item] = [:]
    /// Items that need the person or are running, with their progress.
    private var live: [String: Item] = [:]
    /// Statuses being saved, shown before the server confirms them.
    private var pending: [String: String] = [:]

    // MARK: What the list window shows

    var scope: ListScope = .overview {
        didSet {
            guard scope != oldValue else { return }
            if !query.isEmpty { query = "" }
            filter = filter.moving(from: oldValue, to: scope)
            viewChanged()
        }
    }
    /// The filter above the list.
    var filter = ListFilter() {
        didSet { if filter != oldValue { viewChanged() } }
    }
    var selection: String? {
        didSet { if let selection, selection != oldValue { load(selection) } }
    }
    var query = "" {
        didSet { if query != oldValue { queryChanged() } }
    }
    private(set) var searching = false
    /// Goes up whenever the lists were fetched again, for other views.
    private(set) var changeCount = 0

    /// Answers being written, kept until they are saved. By question ID; by
    /// to-do ID for a blocked to-do that has no question of its own.
    var replies: [String: String] = [:]
    private(set) var sending: Set<String> = []
    /// The answer box that has the keyboard, so ⌘Return sends it.
    @ObservationIgnored var replyFocus: (item: String, question: String?)?

    /// What was typed in New To-do and Quick Add, kept until it is saved.
    var newDraft = NewDraft()
    var quickDraft = NewDraft()

    /// Undo and redo for changes to to-dos (⌘Z in the list's windows).
    @ObservationIgnored let undoManager = UndoManager()

    @ObservationIgnored private var api: APIClient?
    /// Which database the list on screen is in: the server's address stays
    /// the same when it moves to another one.
    @ObservationIgnored private var database: String?
    @ObservationIgnored private var eventsTask: Task<Void, Never>?
    @ObservationIgnored private var refreshTask: Task<Void, Never>?
    @ObservationIgnored private var refreshAgain = false
    @ObservationIgnored private var refreshSoon: Task<Void, Never>?
    @ObservationIgnored private var searchTask: Task<Void, Never>?
    @ObservationIgnored private var toastTask: Task<Void, Never>?
    /// Counts saves starting and ending: a list fetched across one may be
    /// older than what is on screen, so it is fetched again.
    @ObservationIgnored private var saves = 0
    @ObservationIgnored private var lastSave: [String: Task<Bool, Never>] = [:]
    @ObservationIgnored private var failures = 0
    @ObservationIgnored private var needsYou = NeedsYouTracker()
    @ObservationIgnored private var watched: [String: Int] = [:]

    private init() {}

    // MARK: Reading

    func row(_ id: String) -> ItemSummary? {
        guard var r = rows[id] ?? details[id]?.asSummary else { return nil }
        if let s = pending[id] { r.status = s }
        return r
    }

    /// The full item, once loaded.
    func detail(_ id: String) -> Item? {
        guard var d = details[id] else { return nil }
        if let s = pending[id] { d.status = s }
        return d
    }

    func lastStep(_ id: String) -> String? { live[id]?.lastStep }
    func question(_ id: String) -> Question? { live[id]?.question }
    /// Nil when the to-do isn't loaded.
    func isOpen(question: String, of id: String) -> Bool? {
        (live[id] ?? details[id]).map { $0.openQuestions.contains { $0.id == question } }
    }
    /// What a to-do that needs the person is waiting for, in one line.
    func needsLine(_ id: String) -> String? {
        guard let item = live[id] else { return nil }
        return item.openQuestions.isEmpty ? item.question?.text : item.lastStep
    }

    func items(in group: ItemGroup) -> [ItemSummary] {
        (group == .done ? doneIDs ?? [] : openIDs).compactMap(row).filter { $0.group == group }
    }

    var openCount: Int { openIDs.compactMap(row).filter { $0.group != .done }.count }

    /// The status and the project on screen, from the sidebar and the filter.
    var shownGroup: ItemGroup? { filter.group(in: scope) }
    var shownProject: ProjectFilter { filter.project(in: scope) }
    var isFiltered: Bool { filter != ListFilter() }

    /// The rows of a project; of all of them without one.
    private func rows(in project: ProjectFilter, done: Bool) -> [ItemSummary] {
        switch project {
        case .all: (done ? doneIDs ?? [] : openIDs).compactMap(row)
        case .noProject: (done ? doneIDs ?? [] : openIDs).compactMap(row).filter { ($0.project ?? "").isEmpty }
        case .project(let id): ((done ? projectDoneIDs : projectIDs)[id] ?? []).compactMap(row)
        }
    }

    /// How many to-dos choosing this status in the filter would show. Not
    /// for Done, which is only fetched when it is on screen.
    func count(in group: ItemGroup?) -> Int? {
        guard group != .done else { return nil }
        if case .project(let id) = shownProject, projectIDs[id] == nil { return nil }
        return rows(in: shownProject, done: false).filter { group == nil ? $0.group != .done : $0.group == group }.count
    }

    /// The same for a project. Rows only have their project's name, so there
    /// is no count when two projects share it.
    func count(in project: ProjectFilter) -> Int? {
        guard shownGroup != .done else { return nil }
        var name: String?
        if case .project(let id) = project {
            name = projects.first { $0.id == id }?.name
            guard projects.filter({ $0.name == name }).count == 1 else { return nil }
        }
        return openIDs.compactMap(row).filter { r in
            guard shownGroup == nil ? r.group != .done : r.group == shownGroup else { return false }
            return project == .all || (r.project ?? "") == (name ?? "")
        }.count
    }

    /// A view with nothing filtered out, for commands from elsewhere.
    func showAll(_ scope: ListScope) {
        query = ""
        self.scope = scope
        filter = ListFilter()
    }

    private func viewChanged() {
        justChanged = nil
        fixSelection()
        refresh()
    }

    var isSearching: Bool { !trimmedQuery.isEmpty }
    private var trimmedQuery: String { query.trimmingCharacters(in: .whitespacesAndNewlines) }

    /// What the search found, in the server's order: best first.
    var results: [ItemSummary] { (resultIDs ?? []).compactMap(row) }

    /// The groups on screen for the chosen view.
    var visible: [GroupedItems] {
        if scope == .activity { return [] }  // ActivityView has its own rows
        let group = shownGroup
        return GroupedItems.split(rows(in: shownProject, done: group == .done)
            .filter { group == nil ? $0.group != .done : $0.group == group })
    }

    /// False until the chosen view has been fetched once.
    var isLoaded: Bool {
        if isSearching { return resultIDs != nil }
        let done = shownGroup == .done
        if case .project(let id) = shownProject { return (done ? projectDoneIDs : projectIDs)[id] != nil }
        return !done || doneIDs != nil
    }

    /// Nothing open and nothing done: the first-use screen.
    var isEmpty: Bool {
        phase == .ready && !isSearching && doneIDs?.isEmpty == true && openIDs.allSatisfy { row($0) == nil }
    }

    // MARK: Connection. AppState calls these after every status check.

    func statusChanged(_ status: InstallStatus?) {
        guard let status else { return }
        if !status.running {
            disconnect()
            phase = .stopped
            return
        }
        do {
            let endpoint = try ConfigFile.endpoint(dataFolder: status.dataFolder)
            if endpoint != api?.endpoint || status.database != database || phase == .stopped {
                connect(endpoint, database: status.database)
            } else if status.problem != nil, phase == .ready {
                refresh()  // the online database went away
            } else if ![.ready, .loading, .signedOut].contains(phase) {
                refresh()  // it answers again
            }
        } catch {
            disconnect()
            phase = error as? ConfigFile.Problem == .noToken ? .signedOut : .problem(error.localizedDescription)
        }
    }

    func statusFailed(_ message: String) {
        if phase != .ready { phase = .problem(message) }
    }

    /// The server is about to move to another list: let go of this one.
    func pause() {
        disconnect()
        phase = .loading
    }

    /// After pause(): shows whichever list is in use now.
    func resume() {
        if api == nil { statusChanged(AppState.shared.status) }
    }

    private func connect(_ endpoint: Endpoint, database: String?) {
        let sameList = endpoint.baseURL == api?.endpoint.baseURL && database == self.database
        self.database = database
        disconnect()
        if !sameList {
            // Another list: nothing here belongs to it.
            rows = [:]; openIDs = []; doneIDs = nil; projectIDs = [:]; projectDoneIDs = [:]; resultIDs = nil; searchInfo = nil
            details = [:]; live = [:]; projects = []; me = ""
            sync = nil
            selection = nil
            searchChoices = SearchChoices()
            scope = .overview
            filter = ListFilter()
            undoManager.removeAllActions()
            needsYou.reset()
        }
        phase = .loading
        let client = APIClient(endpoint: endpoint)
        api = client
        eventsTask = Task { await self.listen(client) }
        refresh()
    }

    private func disconnect() {
        eventsTask?.cancel()
        refreshTask?.cancel()
        refreshSoon?.cancel()
        eventsTask = nil
        refreshTask = nil
        refreshAgain = false
        failures = 0
        api?.close()
        api = nil
    }

    /// Follows the live updates; connects again when they end.
    private func listen(_ client: APIClient) async {
        var backoff = Backoff()
        var before = false
        while !Task.isCancelled {
            do {
                for try await event in client.events() {
                    switch event {
                    case .connected:
                        backoff.reset()
                        if before { refresh() }  // catch up on what was missed
                        loadSync()
                        before = true
                    case .change(let c):
                        if c.type == ChangeEvent.syncChanged { loadSync() } else { changed(c.itemId) }
                    }
                }
            } catch {}
            if Task.isCancelled { return }
            // Has the server stopped, or its address or token changed?
            await AppState.shared.refresh()
            if Task.isCancelled { return }
            try? await Task.sleep(for: .seconds(backoff.next()))
        }
    }

    private func changed(_ id: String?) {
        // An agent often writes several times in a row: one fetch is enough.
        refreshSoon?.cancel()
        refreshSoon = Task {
            try? await Task.sleep(for: .milliseconds(150))
            if !Task.isCancelled { refresh() }
        }
    }

    /// Try Again on the stopped and disconnected screens.
    func retry() {
        if phase != .stopped { phase = .loading }
        failures = 0
        let api = api
        Task {
            await AppState.shared.refresh()
            if phase == .loading, api != nil, self.api != nil { refresh() }
        }
    }

    // MARK: Fetching

    /// Fetches everything on screen again. Calls during a fetch are joined
    /// into one more.
    func refresh() {
        guard api != nil else { return }
        guard refreshTask == nil else { refreshAgain = true; return }
        refreshTask = Task {
            repeat {
                refreshAgain = false
                await fetch()
            } while refreshAgain && !Task.isCancelled
            if !Task.isCancelled { refreshTask = nil }
        }
    }

    private func fetch() async {
        guard let api else { return }
        let atSaves = saves
        let project = shownProject, wantsDone = shownGroup == .done, search = isSearching ? trimmedQuery : nil, choices = searchChoices
        do {
            async let open = api.list()
            async let projects = api.projects()
            async let me = api.me()
            var inProject: (String, [ItemSummary])?
            var doneInProject: [ItemSummary]?
            if case .project(let id) = project {
                inProject = (id, try await api.list(projectID: id))
                if wantsDone { doneInProject = try await api.list(statuses: ItemGroup.done.statuses, projectID: id) }
            }
            let found = if let search { try await self.search(search, choices, api) } else { nil as Found? }
            let results = found?.items
            let (o, p, m) = try await (open, projects, me)
            // Finished items pile up, so they are fetched only for their own
            // view, or to tell an empty list from a finished one.
            let d: [ItemSummary]? = (wantsDone && inProject == nil) || o.isEmpty ? try await api.list(statuses: ItemGroup.done.statuses) : nil
            guard !Task.isCancelled else { return }
            guard atSaves == saves else { refreshAgain = true; return }

            let wanted = (o.filter { [.needs, .running].contains($0.group) } + (results ?? []) + (inProject?.1 ?? []))
                .filter { [.needs, .running].contains($0.group) }
            let progress = await self.progress(of: wanted, api)
            var shown: [String: Item?] = [:]
            for id in Set([selection].compactMap { $0 } + watched.keys) { shown[id] = try await loadDetail(id, api) }
            guard !Task.isCancelled else { return }
            guard atSaves == saves else { refreshAgain = true; return }

            var newRows: [String: ItemSummary] = [:]
            for r in o + (d ?? []) + (inProject?.1 ?? []) + (doneInProject ?? []) + (results ?? []) { newRows[r.id] = r }
            // Keep rows this fetch wasn't about.
            let kept = Set((d == nil ? doneIDs ?? [] : []) + watched.keys + [selection].compactMap { $0 })
            for id in kept where newRows[id] == nil { newRows[id] = rows[id] }
            for (id, item) in shown {
                details[id] = item
                guard item == nil else { continue }
                newRows[id] = nil  // deleted elsewhere
                if watched[id] != nil { Windows.shared.closeItem(id); show(Toast("A to-do you had open was deleted")) }
            }
            rows = newRows
            openIDs = o.map(\.id)
            if let d { doneIDs = d.map(\.id) }
            self.projects = p.sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
            self.me = m.name
            if let inProject { projectIDs = [inProject.0: inProject.1.map(\.id)] }
            projectDoneIDs = if let inProject, let doneInProject { [inProject.0: doneInProject.map(\.id)] } else { [:] }
            if let found, search == trimmedQuery, choices == searchChoices { show(found) }
            live = progress
            changeCount += 1
            failures = 0
            phase = .ready
            if case .project(let id, _) = self.scope, !p.contains(where: { $0.id == id }) { self.scope = .overview }
            if case .project(let id) = filter.project, !p.contains(where: { $0.id == id }) { filter.project = .all }
            fixSelection()
            notifyAboutNew()
        } catch is CancellationError {
        } catch let e as APIError {
            await failed(e)
        } catch {
            await failed(.unreachable(error.localizedDescription))
        }
    }

    private func failed(_ error: APIError) async {
        guard !Task.isCancelled else { return }
        searching = false
        switch error {
        case .signedOut:
            // The token may just have changed: read the settings again.
            if let status = AppState.shared.status, let now = try? ConfigFile.endpoint(dataFolder: status.dataFolder),
               now != api?.endpoint {
                statusChanged(status)
            } else {
                phase = .signedOut
            }
        case .notFound:
            refreshAgain = true  // something was deleted between two requests
            failures += 1
            if failures > 3 { refreshAgain = false }
        case .database(let m), .refused(let m, _):
            phase = .problem(m.prefix(1).uppercased() + m.dropFirst())
        case .unreachable(let m):
            failures += 1
            if phase == .ready, failures < 3 {
                // Maybe only a blip; keep the list on screen meanwhile.
                try? await Task.sleep(for: .seconds(1))
                refreshAgain = true
            } else {
                await AppState.shared.refresh()
                if phase != .stopped { phase = .problem(m) }
            }
        }
    }

    /// Progress for the rows that show a last step or a question, fetching
    /// only what changed since the last time.
    private func progress(of items: [ItemSummary], _ api: APIClient) async -> [String: Item] {
        var out: [String: Item] = [:]
        var missing: [String] = []
        for i in items where out[i.id] == nil {
            if let have = live[i.id], have.updatedAt == i.updatedAt, have.status == i.status { out[i.id] = have }
            else if !missing.contains(i.id) { missing.append(i.id) }
        }
        await withTaskGroup(of: Item?.self) { group in
            var next = missing.makeIterator()
            func add() {
                if let id = next.next() { group.addTask { try? await api.item(id, progressOnly: true) } }
            }
            for _ in 0..<6 { add() }
            for await item in group {
                if let item { out[item.id] = item }
                add()
            }
        }
        return out
    }

    private func loadDetail(_ id: String, _ api: APIClient) async throws -> Item? {
        do { return try await api.itemWithHistory(id, known: details[id]?.contextVersions) } catch APIError.notFound { return nil }
    }

    private func load(_ id: String) {
        guard let api else { return }
        Task {
            let at = saves
            guard let item = try? await api.itemWithHistory(id, known: details[id]?.contextVersions), at == saves else { return }
            details[id] = item
            if rows[id] == nil { rows[id] = item.asSummary }
        }
    }

    /// A to-do's own window keeps its item loaded while open.
    func watch(_ id: String) {
        watched[id, default: 0] += 1
        load(id)
    }

    func unwatch(_ id: String) {
        watched[id, default: 1] -= 1
        if watched[id] == 0 { watched[id] = nil }
    }

    // MARK: Search

    private func queryChanged() {
        searchTask?.cancel()
        guard isSearching else {
            resultIDs = nil
            searchInfo = nil
            searchChoices = SearchChoices()
            searching = false
            fixSelection()
            return
        }
        searchSoon(after: .milliseconds(200))  // while typing
    }

    /// A badge was clicked.
    func choose(_ choices: SearchChoices) {
        guard choices != searchChoices, isSearching else { return }
        searchChoices = choices
        searchTask?.cancel()
        searchSoon(after: .zero)
    }

    private func searchSoon(after pause: Duration) {
        searching = true
        let text = trimmedQuery, choices = searchChoices
        searchTask = Task {
            try? await Task.sleep(for: pause)
            guard !Task.isCancelled, let api else { return }
            guard let found = try? await search(text, choices, api), !Task.isCancelled,
                  text == trimmedQuery, choices == searchChoices else {
                if !Task.isCancelled { searching = false; refresh() }
                return
            }
            for r in found.items { rows[r.id] = r }
            let best = resultIDs?.first
            show(found)
            // The best match is the one to read, not what an earlier letter found.
            if let first = resultIDs?.first, first != best { selection = first }
            fixSelection()
            refresh()  // for the last steps of rows seen here first
        }
    }

    private typealias Found = (items: [ItemSummary], info: SearchInfo?)

    private func show(_ found: Found) {
        // From words to an ID, or back, the badges start over.
        if let was = searchInfo, let now = found.info, (was.id == nil) != (now.id == nil) { searchChoices = SearchChoices() }
        searchInfo = found.info
        resultIDs = found.items.map(\.id)
        searching = false
    }

    private func search(_ text: String, _ choices: SearchChoices, _ api: APIClient) async throws -> Found {
        do { return try await api.search(text, choices) } catch APIError.refused(_, "project_id") {
            // The chosen project was deleted.
            searchChoices.project = .all
            return try await api.search(text, searchChoices)
        }
    }

    /// Something is always selected when the list has rows.
    private func fixSelection() {
        guard phase == .ready, isLoaded else { return }
        if scope == .activity, !isSearching {
            // The to-do beside it stays until another is chosen.
            if let selection, row(selection) == nil { self.selection = nil }
            return
        }
        let ids = (isSearching ? results : visible.flatMap(\.items)).map(\.id)
        if let selection, row(selection) != nil {
            // A finished item stays on screen until another is chosen.
            if ids.contains(selection) || justChanged == selection { return }
        }
        selection = ids.first
    }

    /// The item last changed here; it stays selected although it left the view.
    @ObservationIgnored private var justChanged: String?

    // MARK: Changing

    func toggleDone(_ id: String) {
        guard let r = row(id) else { return }
        setStatus(id, to: r.group == .done ? "open" : "done")
    }

    /// Marks done (or moves back), at once on screen, with Undo for six
    /// seconds and through ⌘Z. `undoable` is false when undoing by the toast.
    func setStatus(_ id: String, to target: String, undoable: Bool = true) {
        guard let from = row(id)?.status, from != target else { return }
        justChanged = id
        pending[id] = target
        if ItemGroup(status: target) == .needs { needsYou.remember(id) }
        if target != "done", !openIDs.contains(id), rows[id] != nil { openIDs.insert(id, at: 0) }
        if target == "done", doneIDs?.contains(id) == false { doneIDs?.insert(id, at: 0) }

        let undo = UndoToken()
        if undoable {
            undoManager.registerUndo(withTarget: undo) { _ in
                MainActor.assumeIsolated { ListStore.shared.setStatus(id, to: from) }
            }
            undoTokens.append(undo)
            if !undoManager.isUndoing, !undoManager.isRedoing {
                undoManager.setActionName(target == "done" ? "Mark as Done" : "Move Back to List")
            }
            let text = target == "done" ? "Marked as done" : from == "done" || from == "cancelled" ? "Moved back to your list" : "Changed back"
            show(Toast(text, action: "Undo") { [undoManager] in
                undoManager.removeAllActions(withTarget: undo)
                ListStore.shared.setStatus(id, to: from, undoable: false)
            })
        } else {
            hideToast()
        }

        save(id) { api in
            _ = target == "done" ? try await api.complete(id) : try await api.update(id, ItemChanges(status: target))
        } failed: { [undoManager] error in
            undoManager.removeAllActions(withTarget: undo)
            self.show(Toast(target == "done" ? "Couldn't mark it as done. \(error)" : "Couldn't move it back. \(error)"))
        }
    }

    /// NSUndoManager doesn't keep its targets alive.
    @ObservationIgnored private var undoTokens: [UndoToken] = [] {
        didSet { if undoTokens.count > 100 { undoTokens.removeFirst() } }
    }

    /// Runs one change after the item's earlier ones, so a quick Undo can't
    /// reach the server before the Done it takes back.
    private func save(_ id: String, _ change: @escaping (APIClient) async throws -> Void, failed: @escaping (String) -> Void) {
        guard let api else {
            pending[id] = nil
            return failed("The list isn't connected.")
        }
        let earlier = lastSave[id]
        let mine = pending[id]
        saves += 1
        let task = Task {
            _ = await earlier?.value
            var ok = true
            do { try await change(api) } catch {
                ok = false
                failed(error.localizedDescription)
            }
            if ok, let mine {
                rows[id]?.status = mine
                details[id]?.status = mine
            }
            if pending[id] == mine { pending[id] = nil }
            saves += 1
            refresh()
            return ok
        }
        lastSave[id] = task
    }

    /// Answers one question of a to-do. Without `question`, the to-do is
    /// blocked and has no question of its own: the answer is then saved as a
    /// progress step and the to-do becomes ready to start again
    /// (UI-DESIGN "Answering an agent").
    func sendAnswer(_ id: String, question: String? = nil) async -> Bool {
        let key = question ?? id
        let text = (replies[key] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, !sending.contains(key) else { return false }
        guard text.unicodeScalars.count <= Limits.note else {
            show(Toast("Keep the answer under \(Limits.note) characters."))
            return false
        }
        guard let api else {
            show(Toast("Your answer wasn't saved. The list isn't connected."))
            return false
        }
        sending.insert(key)
        defer { sending.remove(key) }
        justChanged = id
        do {
            if let question {
                let saved = try await api.answer(question: question, text)
                // On screen at once; the fetch that follows brings the rest.
                func put(_ item: inout Item?) {
                    if let n = item?.questions?.firstIndex(where: { $0.id == question }) { item?.questions?[n] = saved }
                }
                put(&details[id])
                put(&live[id])
                if let open = details[id]?.openQuestions.count ?? live[id]?.openQuestions.count { rows[id]?.openQuestions = open }
            } else {
                // If only the second step failed last time, don't answer twice.
                if answered[id] != text {
                    try await api.addProgress(id, step: "answer", note: text)
                    answered[id] = text
                }
                let item = try await api.update(id, ItemChanges(status: "open"))
                answered[id] = nil
                rows[id]?.status = item.status
                details[id]?.status = item.status
            }
            if replies[key]?.trimmingCharacters(in: .whitespacesAndNewlines) == text { replies[key] = nil }
            saves += 1
            show(Toast("Answer saved for the agent", action: "Copy prompt") { ListStore.shared.copyPrompt(id) })
            refresh()
            return true
        } catch {
            show(Toast("Your answer wasn't saved. \(error.localizedDescription)"))
            return false
        }
    }

    /// A linked to-do, shown in the list window whatever view that is on.
    func open(_ linked: LinkedItem) {
        if rows[linked.id] == nil, details[linked.id] == nil {
            rows[linked.id] = ItemSummary(id: linked.id, kind: linked.kind, title: linked.title, status: linked.status, updatedAt: .now,
                                          openQuestions: linked.openQuestions)
        }
        justChanged = linked.id
        selection = linked.id
    }

    /// A to-do from the Activity view, shown beside it. It may be in none of
    /// the lists, such as a finished one.
    func open(_ activity: Activity) async {
        let id = activity.itemId
        if row(id) == nil {
            guard let api else { return show(Toast(notConnected)) }
            do {
                guard let item = try await loadDetail(id, api) else { return show(Toast("This to-do no longer exists.")) }
                details[id] = item
                rows[id] = item.asSummary
            } catch {
                return show(Toast("Couldn't open it. \(error.localizedDescription)"))
            }
        }
        justChanged = id
        selection = id
    }

    @ObservationIgnored private var answered: [String: String] = [:]

    /// Adds a to-do. Throws so the form can keep the text and say why.
    func add(_ draft: NewDraft) async throws -> Item {
        guard let api else { throw TodoCLI.Failure(message: notConnected) }
        let who = draft.assignee.value(me: me)
        let summary = draft.summary.trimmingCharacters(in: .whitespacesAndNewlines)
        let item = try await api.create(NewItem(
            title: draft.title.trimmingCharacters(in: .whitespacesAndNewlines),
            summary: summary.isEmpty ? nil : summary, priority: draft.priority,
            for: who.isEmpty ? nil : who, projectId: draft.projectID.isEmpty ? nil : draft.projectID))
        saves += 1
        rows[item.id] = item.asSummary
        details[item.id] = item
        openIDs.insert(item.id, at: 0)
        refresh()
        return item
    }

    /// After New To-do: show it, wherever the list was.
    func reveal(_ id: String) {
        if case .project(let p, _) = scope, details[id]?.project?.id == p { showAll(scope) } else { showAll(.overview) }
        justChanged = id
        selection = id
    }

    func toastAdded(_ item: Item) {
        if (item.for ?? "").isEmpty || Names.isKnownAgent(item.for ?? "") {
            show(Toast("Added", action: "Copy prompt") { ListStore.shared.copyPrompt(item.id) })
        } else {
            show(Toast("Added"))
        }
    }

    /// The newest version of an item, for the Edit form.
    func fresh(_ id: String) async throws -> Item {
        guard let api else { throw TodoCLI.Failure(message: notConnected) }
        let item = try await api.itemWithHistory(id, known: details[id]?.contextVersions)
        details[id] = item
        return item
    }

    func update(_ id: String, _ changes: ItemChanges, context: String?) async throws {
        guard let api else { throw TodoCLI.Failure(message: notConnected) }
        defer { saves += 1; refresh() }
        if !changes.isEmpty {
            var item = try await api.update(id, changes)
            item.contextVersions = details[id]?.contextVersions
            details[id] = item
        }
        if let context { try await api.replaceContext(id, context) }
    }

    func delete(_ id: String) async {
        guard let api else { return }
        do {
            try await api.delete(id)
            saves += 1
            rows[id] = nil
            for q in details[id]?.questions ?? [] { replies[q.id] = nil }
            details[id] = nil
            replies[id] = nil
            fixSelection()
            Windows.shared.closeItem(id)
            show(Toast("Deleted"))
        } catch {
            show(Toast("Couldn't delete it. \(error.localizedDescription)"))
        }
        refresh()
    }

    // MARK: Sync

    @ObservationIgnored private var syncTask: Task<Void, Never>?

    private func loadSync() {
        guard let api else { return }
        syncTask?.cancel()
        syncTask = Task {
            guard let now = try? await api.sync(), !Task.isCancelled else { return }
            sync = now
        }
    }

    func syncNow() async { await syncing { try await $0.syncNow() } }
    func downloadAgain() async { await syncing { try await $0.downloadAgain() } }
    func retryChange(_ id: String) async { await syncing { try await $0.retry(change: id) } }
    func discardChange(_ id: String) async { await syncing { try await $0.discard(change: id) } }

    func restoreChange(_ id: String) async {
        guard let api else { return }
        do {
            let item = try await api.restore(change: id)
            show(Toast("Restored", action: "Open") { [weak self] in
                self?.showAll(.overview)
                self?.selection = item.id
                Windows.shared.showList()
            })
        } catch {
            show(Toast("Couldn't restore it. \(error.localizedDescription)"))
        }
        loadSync()
        refresh()
    }

    private func syncing(_ work: (APIClient) async throws -> SyncState) async {
        guard let api else { return }
        do {
            let now = try await work(api)
            syncTask?.cancel()
            sync = now
        } catch is CancellationError {
        } catch {
            show(Toast(error.localizedDescription))
            loadSync()
        }
    }

    private var notConnected: String {
        phase == .stopped ? "The list is stopped. Start it, then try again." : "The list isn't connected. Try again in a moment."
    }

    // MARK: Copying

    func copyPrompt(_ id: String) { copy(Wording.prompt(for: id)) }
    func copyFirstPrompt() { copy(Wording.firstPrompt) }
    func copyID(_ id: String) { copy(id) }
    /// All of the context as it was written, in Markdown. It can be too long
    /// to show in a message.
    func copyContext(_ context: String) { copy(context, orSay: "Couldn't copy the context. Try again.") }

    /// A driven test copy must not replace what the person has copied.
    #if DEBUG
    static let pasteboard = Instance.isSideBySide ? NSPasteboard(name: .init("ai.todo-for-ai.test")) : .general
    #else
    static let pasteboard = NSPasteboard.general
    #endif

    private func copy(_ text: String, orSay problem: String? = nil) {
        let pasteboard = Self.pasteboard
        pasteboard.clearContents()
        if pasteboard.setString(text, forType: .string) { show(Toast("Copied")) }
        else { show(Toast(problem ?? "Couldn't copy. The text is: \(text)")) }
    }

    // MARK: Other reads, for their own views

    func versions(_ id: String) async throws -> [ContextVersion] {
        guard let api else { throw TodoCLI.Failure(message: notConnected) }
        return try await api.contextVersions(id).sorted { $0.version > $1.version }
    }

    func context(_ id: String, version: Int) async throws -> String {
        guard let api else { throw TodoCLI.Failure(message: notConnected) }
        return try await api.context(id, version: version)
    }

    func activity(before: Date? = nil) async throws -> [Activity] {
        guard let api else { throw TodoCLI.Failure(message: notConnected) }
        return try await api.activity(before: before)
    }

    /// The web viewer, signed in, in the default browser.
    func openInBrowser(item: String? = nil) {
        guard let api else { return show(Toast(notConnected)) }
        Task {
            do { NSWorkspace.shared.open(try await api.signInLink(path: item.map { "/items/\($0)" } ?? "/")) }
            catch { show(Toast("Couldn't open the browser. \(error.localizedDescription)")) }
        }
    }

    // MARK: Toast

    func show(_ t: Toast) {
        toastTask?.cancel()
        toast = t
        NSAccessibility.post(element: NSApp as Any, notification: .announcementRequested,
                             userInfo: [.announcement: t.text, .priority: NSAccessibilityPriorityLevel.high.rawValue])
        toastTask = Task {
            try? await Task.sleep(for: .seconds(6))
            if !Task.isCancelled { toast = nil }
        }
    }

    func hideToast() {
        toastTask?.cancel()
        toast = nil
    }

    // MARK: Notifications

    /// One notification for each new question. A blocked to-do without a
    /// question of its own gets one for itself.
    private func notifyAboutNew() {
        var asks: [(key: String, row: ItemSummary, question: Question?)] = []
        for id in openIDs {
            guard let r = rows[id], r.group == .needs else { continue }
            let asking = live[id]?.asking ?? []
            if asking.contains(where: { $0.id != nil }) {
                for q in asking { asks.append((q.id ?? id, r, q)) }
            } else {
                asks.append((id, r, asking.first))
            }
        }
        let new = Set(needsYou.update(asks.map(\.key)))
        for a in asks where new.contains(a.key) { Notifier.shared.needsYou(a.row, question: a.question) }
    }

    /// A notification's reply, possibly before the list is connected.
    func answer(_ id: String, question: String?, _ text: String) async -> Bool {
        replies[question ?? id] = text
        for _ in 0..<40 where api == nil { try? await Task.sleep(for: .milliseconds(250)) }
        return await sendAnswer(id, question: question)
    }
}

private final class UndoToken {}

/// A short message at the bottom of the window, with one action.
struct Toast: Identifiable {
    let id = UUID()
    let text: String
    let action: String?
    let perform: (@MainActor () -> Void)?

    init(_ text: String, action: String? = nil, perform: (@MainActor () -> Void)? = nil) {
        self.text = text
        self.action = action
        self.perform = perform
    }
}

/// What New To-do and Quick Add hold while being filled in.
struct NewDraft: Equatable {
    var title = ""
    var assignee: Assignee = .agent
    var summary = ""
    var priority = "normal"
    var projectID = ""

    var hasTitle: Bool { !title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    /// Why it can't be saved yet, once there is a title.
    var problem: String? {
        if title.unicodeScalars.count > Limits.title { return "Keep the title under \(Limits.title) characters." }
        if summary.unicodeScalars.count > Limits.summary { return "Keep the summary under \(Limits.summary) characters." }
        if case .someone(let n) = assignee {
            if n.trimmingCharacters(in: .whitespaces).isEmpty { return "Type who it is for." }
            if n.unicodeScalars.count > Limits.who { return "Keep the name under \(Limits.who) characters." }
        }
        return nil
    }
}
