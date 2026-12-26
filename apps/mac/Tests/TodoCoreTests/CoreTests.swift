import Foundation
import Testing
@testable import TodoCore

private let claude = Author(type: "agent", name: "claude-code")
private let me = Author(type: "human", name: "niranjan")
private let t0 = Date(timeIntervalSince1970: 1_800_000_000)

private func entry(_ step: String, _ note: String? = nil, by a: Author = claude) -> ProgressEntry {
    ProgressEntry(at: t0, author: a, step: step, note: note)
}

private func item(_ status: String, _ progress: [ProgressEntry], for who: String? = nil, kind: String = "todo") -> Item {
    Item(id: "td_abc123", kind: kind, title: "T", status: status, priority: "normal", for: who,
         createdBy: claude, createdAt: t0, updatedAt: t0, contextVersion: 0, progress: progress)
}

@Suite struct Groups {
    @Test func statuses() {
        #expect(ItemGroup(status: "blocked") == .needs)
        #expect(ItemGroup(status: "in_progress") == .running)
        #expect(ItemGroup(status: "picked_up") == .running)
        #expect(ItemGroup(status: "open") == .ready)
        #expect(ItemGroup(status: "done") == .done)
        #expect(ItemGroup(status: "cancelled") == .done)
        #expect(ItemGroup(status: "something new") == .ready)
    }

    @Test func splitKeepsOrderAndDropsEmpty() {
        let rows = ["open", "blocked", "open"].enumerated().map {
            ItemSummary(id: "\($0.offset)", title: "", status: $0.element, updatedAt: t0)
        }
        let g = GroupedItems.split(rows)
        #expect(g.map(\.group) == [.needs, .ready])
        #expect(g[1].items.map(\.id) == ["0", "2"])
    }

    @Test func filterAddsWhatTheSidebarDidNotPick() {
        let a = ListScope.project(id: "pr_a", name: "A"), b = ListScope.project(id: "pr_b", name: "B")
        let byProject = ListFilter(project: .project(id: "pr_a"))
        #expect(byProject.group(in: .group(.needs)) == .needs)
        #expect(byProject.project(in: .group(.needs)) == .project(id: "pr_a"))
        #expect(byProject.group(in: .overview) == nil)
        let byStatus = ListFilter(group: .done)
        #expect(byStatus.group(in: a) == .done)
        #expect(byStatus.project(in: a) == .project(id: "pr_a"))
        #expect(byStatus.project(in: .noProject) == .noProject)
        // Kept between views of one kind, gone between the two.
        #expect(byStatus.moving(from: a, to: b) == byStatus)
        #expect(byProject.moving(from: .overview, to: .group(.done)) == byProject)
        #expect(byProject.moving(from: .group(.needs), to: b) == ListFilter())
        #expect(byStatus.moving(from: .noProject, to: .overview) == ListFilter())
    }
}

@Suite struct Questions {
    /// The server adds a `status` entry after the question when an agent blocks an item.
    @Test func skipsAutomaticEntries() {
        let i = item("blocked", [entry("created"), entry("Shared designs", "Are these right?"), entry("status", "in_progress → blocked")])
        #expect(i.question == Question(text: "Are these right?", asker: "Claude Code", isAsked: true))
        #expect(i.lastStep == "Shared designs")
    }

    @Test func stepWhenThereIsNoNote() {
        #expect(item("blocked", [entry("Which account?", "  ")]).question?.text == "Which account?")
    }

    @Test func anAnswerIsNotAQuestion() {
        let i = item("blocked", [entry("Asked", "Which one?"), entry("answer", "The first", by: me), entry("status", "open → blocked")])
        #expect(i.question?.text == "Which one?")
        #expect(i.lastStep == "Asked")
    }

    @Test func noAgentEntry() {
        let i = item("blocked", [entry("created"), entry("status", "open → blocked")])
        #expect(i.question == Question(text: "Claude Code needs you", asker: "Claude Code", isAsked: false))
    }

    @Test func onlyWhenBlocked() { #expect(item("open", [entry("Asked", "Which?")]).question == nil) }

    @Test func answeredAndRunningAgain() {
        #expect(item("in_progress", [entry("answer", "Yes", by: me), entry("pulled")]).lastStep == "Answered")
    }
}

private func asked(_ id: String, _ text: String, _ status: String = "open", answer: String? = nil, by: Author? = nil,
                   onBehalf: Bool? = nil) -> ItemQuestion {
    ItemQuestion(id: id, itemId: "td_abc123", question: text, status: status, askedBy: claude, askedAt: t0,
                 answer: answer, answeredBy: by, answeredAt: by == nil ? nil : t0, onBehalf: onBehalf)
}

/// Questions as records of their own (0.6): several on one to-do.
@Suite struct QuestionRecords {
    @Test func anOpenQuestionNeedsYouWhateverTheStatus() {
        #expect(ItemGroup(status: "in_progress", openQuestions: 1) == .needs)
        #expect(ItemGroup(status: "open", openQuestions: 2) == .needs)
        #expect(ItemGroup(status: "in_progress", openQuestions: 0) == .running)
        #expect(ItemGroup(status: "done", openQuestions: 1) == .done)
        #expect(ItemSummary(id: "1", title: "", status: "in_progress", updatedAt: t0, openQuestions: 1).group == .needs)
        #expect(ItemSummary(id: "1", title: "", status: "in_progress", updatedAt: t0).group == .running)
        #expect(Wording.status("in_progress", group: .needs) == "Needs you")
        #expect(Wording.status("cancelled", group: .done) == "Cancelled")
    }

    @Test func eachOpenQuestionIsAsked() {
        var i = item("in_progress", [entry("question", "Stripe or Paddle?"), entry("question", "Which currency?")])
        i.questions = [asked("q_1", "Stripe or Paddle?"), asked("q_2", "Which currency?"),
                       asked("q_3", "Dark mode?", "answered", answer: "No", by: me), asked("q_4", "Old?", "closed")]
        #expect(i.group == .needs)
        #expect(i.asking == [Question(text: "Stripe or Paddle?", asker: "Claude Code", isAsked: true, id: "q_1"),
                             Question(text: "Which currency?", asker: "Claude Code", isAsked: true, id: "q_2")])
        #expect(i.question?.id == "q_1")
        #expect(i.lastStep == "2 questions: Stripe or Paddle?")
        #expect(i.asSummary.openQuestions == 2 && i.asSummary.group == .needs)
        i.questions?[0].status = "answered"
        #expect(i.lastStep == "Which currency?")
        i.questions?[1].status = "answered"
        #expect(i.group == .running && i.asking.isEmpty && i.lastStep == "Asked a question")
    }

    /// Blocked without a question record: the agent's last note, as before 0.6.
    @Test func aBlockedItemWithoutARecordIsStillAsked() {
        var i = item("blocked", [entry("Shared designs", "Are these right?"), entry("status", "in_progress → blocked")])
        i.questions = [asked("q_1", "Earlier?", "answered", answer: "Yes", by: me)]
        #expect(i.asking == [Question(text: "Are these right?", asker: "Claude Code", isAsked: true)])
        #expect(i.asking[0].id == nil)
    }

    @Test func whoAnswered() {
        let codex = Author(type: "agent", name: "codex")
        #expect(Wording.answered(asked("q", "?", "answered", answer: "a", by: me), me: "niranjan") == "You answered")
        #expect(Wording.answered(asked("q", "?", "answered", answer: "a", by: codex, onBehalf: true), me: "niranjan") == "Codex answered for you")
        #expect(Wording.answered(asked("q", "?", "answered", answer: "a"), me: "niranjan") == "Answered")
        #expect(Wording.progress(entry("question", "Which?")).text == "Asked a question")
        #expect(Wording.progress(entry("question withdrawn", "Which?")).text == "Withdrew a question")
    }

    @Test func relations() {
        #expect(["parent", "child", "sibling", "after", "before", "related"].map(Wording.relation)
            == ["Parent", "Child", "Sibling", "Comes after", "Comes before", "Related"])
    }

    @Test func decodesWhatTheServerSends() throws {
        let json = #"""
        {"id":"td_1","kind":"todo","title":"T","status":"in_progress","priority":"normal",
         "created_by":{"type":"agent","name":"claude-code"},"updated_by":{"type":"human","name":"n"},
         "created_at":"2026-12-24T10:00:00Z","updated_at":"2026-12-24T10:00:01.5Z","context_version":0,
         "links":[{"relation":"parent","id":"td_2","title":"Shop","kind":"todo","status":"open",
                   "created_by":{"type":"agent","name":"codex"},"created_at":"2026-12-24T10:00:00Z"},
                  {"relation":"after","id":"td_3","title":"API","kind":"todo","status":"in_progress","open_questions":1}],
         "questions":[
           {"id":"q_1","item_id":"td_1","question":"Which?","status":"open","asked_by":{"type":"agent","name":"codex"},"asked_at":"2026-12-24T10:00:00Z"},
           {"id":"q_2","item_id":"td_1","question":"When?","status":"answered","asked_by":{"type":"agent","name":"codex"},"asked_at":"2026-12-24T10:00:00Z",
            "answer":"Now","answered_by":{"type":"agent","name":"codex"},"answered_at":"2026-12-24T10:00:02Z","on_behalf":true},
           {"id":"q_3","item_id":"td_1","question":"Old?","status":"closed","asked_by":{"type":"agent","name":"codex"},"asked_at":"2026-12-24T10:00:00Z",
            "closed_at":"2026-12-24T10:00:03Z"}]}
        """#
        let i = try TodoJSON.decoder.decode(Item.self, from: Data(json.utf8))
        let codex = Author(type: "agent", name: "codex"), ten = TodoJSON.parseDate("2026-12-24T10:00:00Z")
        #expect(i.updatedBy?.name == "n" && i.questions?.last?.closedAt == ten?.addingTimeInterval(3))
        #expect(i.links == [LinkedItem(relation: "parent", id: "td_2", title: "Shop", createdBy: codex, createdAt: ten),
                            LinkedItem(relation: "after", id: "td_3", title: "API", status: "in_progress", openQuestions: 1)])
        #expect(i.links?.map(\.group) == [.ready, .needs])
        #expect(i.questions?.count == 3 && i.openQuestions.map(\.id) == ["q_1"])
        #expect(i.questions?[1].onBehalf == true && i.questions?[1].answer == "Now")
        let row = try TodoJSON.decoder.decode(ItemSummary.self, from: Data(
            #"{"id":"td_1","kind":"todo","title":"T","status":"open","priority":"normal","updated_at":"2026-12-24T10:00:00Z","open_questions":2}"#.utf8))
        #expect(row.openQuestions == 2 && row.group == .needs)
        let event = try TodoJSON.decoder.decode(ChangeEvent.self, from: Data(#"{"type":"question.asked","item_id":"td_1","question_id":"q_1"}"#.utf8))
        #expect(event.itemId == "td_1" && event.questionId == "q_1")
    }
}

@Suite struct Words {
    @Test func progress() {
        #expect(Wording.progress(entry("created")).text == "Created this to-do")
        #expect(Wording.progress(entry("created"), kind: "handoff").text == "Created this handoff")
        #expect(Wording.progress(entry("pulled", "was already in_progress")) == ("Started", nil))
        #expect(Wording.progress(entry("picked up")).text == "Picked up")
        #expect(Wording.progress(entry("synced")).text == "Synced")
        #expect(entry("synced").isAutomatic)
        #expect(Wording.progress(entry("done", Wording.doneNote)) == ("Marked as done", nil))
        #expect(Wording.progress(entry("done", "Commit abc.")) == ("Marked as done", "Commit abc."))
        #expect(Wording.progress(entry("answer", "Yes")) == ("Answered", "Yes"))
        #expect(Wording.progress(entry("status", "done → open")) == ("Moved to ready to start", nil))
        #expect(Wording.progress(entry("status", "open → cancelled")).text == "Cancelled")
        #expect(Wording.progress(entry("converted", "todo → handoff")).text == "Turned into a handoff")
        #expect(Wording.progress(entry("Tests pass", "All 40")) == ("Tests pass", "All 40"))
    }

    @Test func rowStatus() {
        func row(_ s: String, _ steps: Int? = nil) -> ItemSummary { .init(id: "a", title: "", status: s, updatedAt: t0, steps: steps) }
        #expect(Wording.rowStatus(row("open"), lastStep: nil) == "Not started")
        #expect(Wording.rowStatus(row("open", 2), lastStep: nil) == "Ready to continue")
        #expect(Wording.rowStatus(row("in_progress"), lastStep: nil) == "Just started")
        #expect(Wording.rowStatus(row("in_progress"), lastStep: "Building") == "Building")
        #expect(Wording.rowStatus(row("cancelled"), lastStep: nil) == "Cancelled")
    }

    @Test func who() {
        #expect(Wording.who(item("open", []), me: "niranjan") == "Any agent")
        #expect(Wording.who(item("open", [], for: "Niranjan"), me: "niranjan") == "Me")
        #expect(Wording.who(item("open", [], for: "codex"), me: "niranjan") == "Codex")
        #expect(Wording.who(item("blocked", [entry("pulled")]), me: "niranjan") == "Claude Code")
        #expect(Names.author(me, me: "niranjan") == "You")
        #expect(Names.friendly("some-new-agent") == "some-new-agent")
    }

    @Test func times() throws {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = try #require(TimeZone(identifier: "UTC"))
        let now = try #require(TodoJSON.parseDate("2026-12-22T14:00:00Z"))
        func ago(_ s: String) throws -> String { Wording.ago(try #require(TodoJSON.parseDate(s)), now: now, calendar: c) }
        #expect(try ago("2026-12-22T13:59:30Z") == "Just now")
        #expect(try ago("2026-12-22T13:55:00Z") == "5 min ago")
        #expect(try ago("2026-12-22T09:00:00Z") == "5 h ago")
        #expect(try ago("2026-12-21T09:00:00Z") == "Yesterday")
        #expect(try ago("2026-12-20T23:00:00Z") == "2 days ago")
        #expect(try ago("2026-12-01T23:00:00Z").contains("Dec"))
        #expect(try ago("2025-12-01T23:00:00Z").contains("2025"))
        // A clock slightly behind the server's.
        #expect(try ago("2026-12-22T14:00:20Z") == "Just now")
        let morning = try #require(TodoJSON.parseDate("2026-12-22T10:58:00Z"))
        #expect(Wording.timeline(morning, now: now, calendar: c).contains("10:58"))
    }
}

/// The Progress section. The same cases as in the Windows app's LogicTests.
@Suite struct Timeline {
    private func at(_ s: Double) -> Date { t0.addingTimeInterval(s) }
    private func step(_ s: Double, _ name: String) -> ProgressEntry { ProgressEntry(at: at(s), author: claude, step: name) }

    @Test func changesToTheNotesAreSortedIn() {
        var i = item("open", [step(0, "created"), step(10, "pulled"), step(20, "Built"), step(20, "Built"), step(30, "done")])
        i.contextVersions = [.init(version: 1, author: claude, createdAt: t0), .init(version: 2, author: me, createdAt: at(15)),
                             .init(version: 3, author: claude, createdAt: at(30))]
        #expect(i.timeline.map { Wording.progress($0).text }
            == ["Marked as done", "Changed the context", "Built", "Built", "Changed the context", "Started", "Created this to-do"])
        #expect(Set(i.timeline.map(\.id)).count == 7)
        // An entry keeps its id when newer ones come, also a repeated one.
        let before = i.timeline.map(\.id)
        i.progress?.append(step(40, "Built"))
        #expect(Array(i.timeline.map(\.id).dropFirst()) == before)
    }

    @Test func firstNotesWrittenLaterAreAChange() {
        var i = item("open", [step(0, "created")])
        #expect(i.timeline.count == 1)
        i.contextVersions = [.init(version: 1, author: claude, createdAt: t0)]
        #expect(i.timeline.count == 1)
        i.contextVersions = [.init(version: 1, author: claude, createdAt: at(5))]
        #expect(i.timeline.map(\.isContext) == [true, false])
    }

    @Test func words() {
        #expect(Wording.chat(claude) == nil)
        #expect(Wording.chat(Author(type: "agent", name: "codex", sessionName: " Fix sync ")) == "Chat: Fix sync")
        #expect(Wording.facts(priority: "high", tags: []) == "High priority")
        #expect(Wording.facts(priority: "normal", tags: ["a", "b"]) == "Normal priority · Tags: a, b")
        #expect(!Wording.isLong(String(repeating: "x", count: 400)) && Wording.isLong(String(repeating: "x", count: 401)))
        #expect(!Wording.isLong(String(repeating: "x\r\n", count: 6)) && Wording.isLong(String(repeating: "x\r\n", count: 7)))
        #expect([Wording.more(false), Wording.more(true)] == ["Show more", "Show less"])
        func a(_ type: String, _ step: String?) -> Activity {
            Activity(at: t0, author: claude, itemId: "td_1", itemTitle: "T", itemKind: "handoff", type: type, step: step)
        }
        #expect(Wording.activity(a("context", nil), me: "") == "Changed the context by Claude Code")
        #expect(Wording.activity(a("progress", "created"), me: "") == "Created this handoff by Claude Code")
    }

    @Test func activityKeepsOlderPages() {
        func a(_ range: Range<Int>) -> [Activity] {
            range.reversed().map { Activity(at: at(Double($0)), author: claude, itemId: "td_1", itemTitle: "T", itemKind: "todo", type: "progress", step: "\($0)") }
        }
        #expect(Activity.merge(newest: a(150..<250), into: a(0..<248)) == a(0..<250))
        // More than a page is new: what lies between isn't known.
        #expect(Activity.merge(newest: a(150..<250), into: a(0..<120)) == a(150..<250))
        // Less than a page is everything there is.
        #expect(Activity.merge(newest: a(0..<5), into: a(0..<9)) == a(0..<5))
    }
}

@Suite struct Decoding {
    @Test func goTimes() {
        #expect(TodoJSON.parseDate("2026-12-22T13:19:11Z") != nil)
        let a = TodoJSON.parseDate("2026-12-22T13:19:11.5Z"), b = TodoJSON.parseDate("2026-12-22T13:19:11.500000001Z")
        #expect(a != nil && abs(a!.timeIntervalSince(b!)) < 0.001)
        #expect(TodoJSON.parseDate("2026-12-22T13:19:11.898462+05:30") != nil)
        #expect(TodoJSON.parseDate("yesterday") == nil)
    }

    @Test func requestsLeaveOutNil() throws {
        var c = ItemChanges()
        #expect(c.isEmpty)
        c.projectId = ""
        #expect(String(decoding: try TodoJSON.encoder.encode(c), as: UTF8.self) == #"{"project_id":""}"#)
    }
}

@Suite struct Config {
    @Test func ownServer() throws {
        // Up to 0.2.0 the file could name a shared server; that is ignored.
        let c = try ConfigFile.endpoint(toml: """
        # comment
        mode = "remote"
        port = 48101 # test
        token = 'it\\'
        server_url = "https://todo.example.com/base/"
        remote_token = "r"
        """)
        #expect(c.baseURL.absoluteString == "http://127.0.0.1:48101" && c.token == #"it\"#)
        #expect(!"\(c)".contains(c.token))
    }

    @Test func strings() {
        let v = TopLevelTOML.parse("\u{FEFF}a = \"q\\\"\\\\ \\u00e9 # not a comment\" # c\r\n\"b c\" = '''\nx\ny'''\nd = true\nbad = \"open\n[t]\na = \"no\"\n")
        #expect(v["a"] == "q\"\\ é # not a comment")
        #expect(v["b c"] == "x\ny")
        #expect(v["d"] == "true")
        #expect(v["bad"] == nil)
    }

    @Test func problems() {
        #expect(throws: ConfigFile.Problem.noToken) { try ConfigFile.endpoint(toml: "port = 47821") }
    }
}

@Suite struct Events {
    @Test func parsesStream() {
        var p = SSEParser()
        let text = "retry: 2000\n: connected\n\nevent: change\ndata: {\"type\":\"item_updated\",\"item_id\":\"td_1\"}\n\n: ping\n\nevent: change\r\ndata: a\r\ndata: b\r\n\r\n"
        // One byte at a time, as the network may split it anywhere.
        let events = p.feed(Array(text.utf8))
        #expect(events.count == 2)
        #expect(events[0].name == "change" && events[0].data.contains("td_1"))
        #expect(events[1].data == "a\nb")
        #expect(p.feed(Array("data: half".utf8)).isEmpty)
    }

    @Test func backoffGrowsAndStops() {
        var b = Backoff()
        #expect((0..<7).map { _ in b.next() } == [1, 2, 4, 8, 16, 30, 30])
        b.reset()
        #expect(b.next() == 1)
    }

    @Test func notifiesOnlyAboutNewOnes() {
        var t = NeedsYouTracker()
        #expect(t.update(["a"]) == [])
        #expect(t.update(["a", "b"]) == ["b"])
        #expect(t.update(["b"]) == [])
        #expect(t.update(["a", "b"]) == ["a"])
        t.reset()
        #expect(t.update(["x"]) == [])
    }
}

@Suite struct MarkdownText {
    @Test func blocks() {
        let b = Markdown.parse("""
        # Goal ##
        One line
        and more

        - a
          - nested
        - [x] done

        1. first
        ```sh
        todo # not a heading
        ```
        > quoted
        ---
        | A | B |
        |---|:-:|
        | 1 | x \\| y |
        """)
        #expect(b[0] == .heading(1, "Goal"))
        #expect(b[1] == .paragraph("One line\nand more"))
        #expect(b[2] == .list([.init(marker: .bullet, level: 0, text: "a"), .init(marker: .bullet, level: 1, text: "nested"),
                               .init(marker: .task(true), level: 0, text: "done"), .init(marker: .number(1), level: 0, text: "first")]))
        #expect(b[3] == .code("todo # not a heading"))
        #expect(b[4] == .quote([.paragraph("quoted")]))
        #expect(b[5] == .rule)
        #expect(b[6] == .table(header: ["A", "B"], rows: [["1", "x | y"]], align: [.leading, .center]))
        #expect(b.count == 7)
    }

    @Test func tables() {
        // No outer pipes, a short and a long row, a line break, `<br>` as code.
        let b = Markdown.parse("Name | Count | Note\n:-- | --: | :-:\na | 1\nb<br/>c | 2 | `<br>` | extra\n\nafter | that")
        #expect(b == [.table(header: ["Name", "Count", "Note"], rows: [["a", "1", ""], ["b\nc", "2", "`<br>`"]], align: [.leading, .trailing, .center]),
                      .paragraph("after | that")])
        #expect(Markdown.parse("a | b\n- | x") == [.paragraph("a | b"), .list([.init(marker: .bullet, level: 0, text: "| x")])])
    }

    @Test func columnWidths() {
        // Room for all: as wide as the text. Too little: the long one wraps.
        #expect(TableWidths.fit(least: [40, 90], ideal: [40, 300], available: 400) == [40, 300])
        #expect(TableWidths.fit(least: [40, 90], ideal: [40, 300], available: 200) == [40, 160])
        // Not even that: wider than the room, so it scrolls.
        #expect(TableWidths.fit(least: [90, 90, 90], ideal: [200, 200, 200], available: 200) == [90, 90, 90])
        #expect(TableWidths.fit(least: [90], ideal: [5000], available: 300) == [300])
        #expect(TableWidths.least(ideal: 30, longestWord: 30) == 30)
        #expect(TableWidths.least(ideal: 900, longestWord: 700) == 160)
    }

    @Test func codeInLists() {
        let b = Markdown.parse("1. one\n\n   ```sh\n   ls\n     -l\n   ```\n   more\n   - sub\n2. two\n```\nx\n```\ntext")
        #expect(b == [.list([.init(marker: .number(1), level: 0, text: "one"), .init(marker: .none, level: 0, text: "ls\n  -l", isCode: true),
                             .init(marker: .none, level: 0, text: "more"), .init(marker: .bullet, level: 1, text: "sub"),
                             .init(marker: .number(2), level: 0, text: "two")]),
                      .code("x"), .paragraph("text")])
        #expect(Markdown.parse("- a\n  ```\n  x\n  ```\ntext").last == .paragraph("text"))
        #expect(Markdown.parse("- a\n  - b\n\n  ```\n  x\n  ```") == [.list([.init(marker: .bullet, level: 0, text: "a"), .init(marker: .bullet, level: 1, text: "b"),
                                                                              .init(marker: .none, level: 0, text: "x", isCode: true)])])
        #expect(Markdown.parse("````md\n```\nx\n```\n````") == [.code("```\nx\n```")])
    }

    /// The same text is parsed by the Windows app's tests, and is for looking
    /// at both apps.
    @Test func sample() throws {
        let file = URL(filePath: #filePath).deletingLastPathComponent().appending(path: "../../../shared/markdown-sample.md")
        let b = Markdown.parse(try String(contentsOf: file, encoding: .utf8))
        let kinds = b.map { block in
            switch block {
            case .heading: "h"; case .paragraph: "p"; case .code: "c"; case .quote: "q"; case .list: "l"; case .table: "t"; case .rule: "r"
            }
        }
        #expect(kinds.joined() == "hphlhqhchththththtrprp")
        guard case .quote(let inner) = b[5] else { Issue.record("no quote"); return }
        #expect(inner.count == 5)
    }

    @Test func untrustedText() {
        let s = Markdown.inline("<script>alert(1)</script> [x](javascript:alert(1)) [y](https://a.example) ![pic](https://b.example/i.png) [f](file:///etc/passwd)")
        #expect(String(s.characters).contains("<script>alert(1)</script>"))
        #expect(s.runs.compactMap(\.link).map(\.absoluteString) == ["https://a.example"])
        #expect(s.runs.allSatisfy { $0.imageURL == nil })
    }

    @Test func unclosedFenceAndDeepQuotesEnd() {
        #expect(Markdown.parse("```\nabc") == [.code("abc")])
        #expect(!Markdown.parse(String(repeating: ">", count: 5000) + " x").isEmpty)
    }

    @Test func diff() {
        let d = DiffLine.between("a\nb\nc", "a\nx\nc")
        #expect(d.map(\.kind) == [.same, .removed, .added, .same])
    }
}

@Suite struct Editing {
    @Test func sendsOnlyChanges() {
        var i = item("open", [], for: "niranjan")
        i.tags = ["ui"]
        let original = ItemDraft(i, me: "niranjan")
        #expect(original.assignee == .me)
        var d = original
        #expect(d.changes(from: original, me: "niranjan").isEmpty)
        d.assignee = .agent
        d.tags = "UI, new, new"
        let c = d.changes(from: original, me: "niranjan")
        #expect(c.for == "" && c.tags == ["ui", "new"] && c.title == nil)
    }

    @Test func limits() {
        var d = ItemDraft(item("open", []), me: "")
        d.title = " "
        #expect(d.problem(me: "")?.field == "title")
        d.title = "ok"
        d.assignee = .someone(String(repeating: "x", count: 41))
        #expect(d.problem(me: "")?.field == "for")
        d.assignee = .agent
        #expect(d.problem(me: "") == nil)
    }
}

/// Against a running test server: set TODO_TEST_HOME to its data folder.
@Suite(.enabled(if: ProcessInfo.processInfo.environment["TODO_TEST_HOME"] != nil))
struct Server {
    @Test func wholeRound() async throws {
        let home = try #require(ProcessInfo.processInfo.environment["TODO_TEST_HOME"])
        let api = APIClient(endpoint: try ConfigFile.endpoint(dataFolder: home))
        let name = try await api.me().name
        let events = Task { () -> String? in
            for try await e in api.events() { if case .change(let c) = e { return c.itemId } }
            return nil
        }
        try await Task.sleep(for: .milliseconds(300))
        let made = try await api.create(NewItem(title: "Test a+b & ü", for: name))
        #expect(made.for == name)
        #expect(try await events.value == made.id)
        #expect(try await api.search("a+b", SearchChoices()).items.contains { $0.id == made.id })
        let byID = try await api.search("Start the to-do \(made.id)", SearchChoices())
        #expect(byID.items.map(\.id) == [made.id] && byID.info?.match == .id && byID.info?.id == made.id)

        try await api.addProgress(made.id, step: "Asked", note: "Which?")
        let blocked = try await api.update(made.id, ItemChanges(status: "blocked"))
        #expect(try await api.item(blocked.id, progressOnly: true).lastWorkEntry?.note == "Which?")
        try await api.complete(made.id)
        #expect(try await api.item(made.id).status == "done")
        try await api.update(made.id, ItemChanges(status: "blocked"))
        #expect(try await api.item(made.id).status == "blocked")
        try await api.replaceContext(made.id, "one")
        try await api.replaceContext(made.id, "two")
        #expect(try await api.contextVersions(made.id).count >= 2)
        #expect(try await !api.activity(before: .now).isEmpty)
        await #expect(throws: APIError.self) { try await api.create(NewItem(title: String(repeating: "x", count: 201))) }
        try await api.delete(made.id)
        await #expect(throws: APIError.self) { try await api.item(made.id) }

        var wrong = api.endpoint
        wrong.token = "nope"
        await #expect(throws: APIError.signedOut) { try await APIClient(endpoint: wrong).projects() }
        wrong.baseURL = URL(string: "http://127.0.0.1:9")!
        do { _ = try await APIClient(endpoint: wrong).projects(); Issue.record("should fail") } catch let e as APIError {
            guard case .unreachable = e else { Issue.record("\(e)"); return }
        }
    }
}

@Suite struct Searching {
    private func info(_ json: String) throws -> SearchInfo { try TodoJSON.decoder.decode(SearchInfo.self, from: Data(json.utf8)) }

    @Test func badgesForWords() throws {
        let i = try info(#"{"match":"best","counts":{"best":2,"context":11,"all":13}}"#)
        #expect(i.offered == [.best, .context, .all] && i.count(.context) == 11)
        #expect(i.more?.text == "11 more in the context" && i.more?.match == .context)
        // Nothing in the context: no badge for it, and nothing more to show.
        let few = SearchInfo(match: .best, counts: [.best: 2, .all: 2])
        #expect(few.offered == [.best, .all] && few.more == nil)
        // The chosen one stays, also without results.
        #expect(SearchInfo(match: .best, counts: [:]).offered == [.best])
        #expect(SearchInfo(match: .context, counts: [.context: 1, .all: 1]).more == nil)
    }

    @Test func badgesForAnID() throws {
        let i = try info(#"{"id":"td_dwx17n","match":"id","counts":{"id":1,"linked":0,"mentions":9}}"#)
        #expect(i.offered == [.id, .mentions] && i.more?.text == "Mentioned in 9 other to-dos")
        #expect(SearchInfo(id: "td_x", match: .id, counts: [.mentions: 1]).more?.text == "Mentioned in 1 to-do")
        #expect(SearchInfo(id: "td_x", match: .mentions, counts: [.id: 1, .mentions: 1]).more == nil)
    }

    @Test func choices() {
        var c = SearchChoices()
        #expect(!c.isNarrowed)
        c.match = .all
        #expect(!c.isNarrowed)
        c.phrase = true
        c.project = .noProject
        #expect(c.isNarrowed && c.widened.match == .all && !c.widened.isNarrowed)
    }

    @Test func firstPrompt() {
        #expect(Wording.anyOf(["Codex"]) == "Codex")
        #expect(Wording.anyOf(["Claude Code", "Codex"]) == "Claude Code or Codex")
        #expect(Wording.anyOf(["A", "B", "C"]) == "A, B or C")
        #expect(Wording.tryItOut(agents: ["Codex"]).contains("a new chat in Codex."))
        #expect(Wording.tryItOut(agents: []).hasPrefix("Connect an agent"))
    }
}

@Suite struct Launches {
    private func kind(shown: Bool = true, data: Bool = true, recorded: String? = "1", current: String? = "1",
                      updating: Bool = false, installed: Bool = true) -> LaunchKind {
        .decide(setupShown: shown, hadData: data, recorded: recorded, current: current, updating: updating, isInstalled: installed)
    }

    @Test func tellsAReinstallFromAnUpdate() {
        #expect(kind(shown: false, data: false, recorded: nil) == .first)
        #expect(kind() == .ordinary)
        // Uninstalled in Settings, the list kept: the app's settings are gone.
        #expect(kind(shown: false, recorded: nil) == .reinstalled)
        // Dragged to the Trash and installed again: only the copy is new.
        #expect(kind(current: "2") == .reinstalled)
        #expect(kind(current: "2", updating: true) == .ordinary)
        // Everything deleted: nothing to ask about.
        #expect(kind(data: false, current: "2") == .ordinary)
        // 0.5 recorded nothing: deleted and installed again, it must ask.
        #expect(kind(recorded: nil, current: "2") == .reinstalled)
        // A build folder or the disk image.
        #expect(kind(current: "2", installed: false) == .ordinary)
        #expect(kind(current: nil) == .ordinary)
    }

    @Test func aNewCopyHasAnotherID() throws {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        let a = dir.appendingPathComponent("A.app"), b = dir.appendingPathComponent("B.app"), moved = dir.appendingPathComponent("C.app")
        try FileManager.default.createDirectory(at: a, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }
        try FileManager.default.copyItem(at: a, to: b)
        let id = LaunchKind.copyID(of: a)
        #expect(id != nil && id != LaunchKind.copyID(of: b))
        try FileManager.default.moveItem(at: a, to: moved)
        #expect(LaunchKind.copyID(of: moved) == id)
        #expect(LaunchKind.copyID(of: a) == nil)
    }
}

@Suite struct ListPlaces {
    @Test func fromStatus() {
        #expect(ListPlace(database: "local") == .thisMac)
        #expect(ListPlace(database: nil) == .thisMac)
        #expect(ListPlace(database: "ep-1.neon.tech") == .online)
    }

    @Test func pastedPasswordMoves() {
        var t = DatabaseTarget(address: "postgresql://me:p%40ss@ep-1.neon.tech/neondb?sslmode=require")
        t.hidePassword()
        #expect(t.address == "postgresql://me@ep-1.neon.tech/neondb?sslmode=require")
        #expect(t.password == "p@ss")
        t.hidePassword()  // nothing left to move
        #expect(t.password == "p@ss")

        t = DatabaseTarget(address: "psql 'postgres://me:a@b:c@h.example.com/db'")
        t.hidePassword()
        #expect(t.address == "psql 'postgres://me@h.example.com/db'")
        #expect(t.password == "a@b:c")

        t = DatabaseTarget(address: "postgresql://me:[YOUR-PASSWORD]@h.example.com:5432/db")
        t.hidePassword()
        #expect(t.address == "postgresql://me@h.example.com:5432/db" && t.password.isEmpty)
    }

    @Test func sentToTodo() throws {
        func object(_ t: DatabaseTarget) throws -> NSDictionary {
            try #require(JSONSerialization.jsonObject(with: Data(t.json.utf8)) as? NSDictionary)
        }
        #expect(try object(DatabaseTarget(address: "a\"b")) == ["address": "a\"b"])
        var t = DatabaseTarget(address: "ignored")
        t.usesParts = true
        t.host = "h"; t.user = "u"; t.password = "p"; t.port = "6543"
        #expect(try object(t) == ["host": "h", "user": "u", "database": "", "password": "p", "port": 6543])
    }
}

@Suite struct OpenAtLoginRules {
    @Test func onByDefaultOnce() {
        #expect(OpenAtLogin.shouldRegister(decidedBefore: false, state: .off))
        // Removed in Settings or in System Settings: it stays off.
        #expect(!OpenAtLogin.shouldRegister(decidedBefore: true, state: .off))
        for before in [true, false] {
            #expect(!OpenAtLogin.shouldRegister(decidedBefore: before, state: .on))
            #expect(!OpenAtLogin.shouldRegister(decidedBefore: before, state: .blocked))
        }
    }

    @Test func triesAgainOnlyIfItFailed() {
        #expect(!OpenAtLogin.isDecided(before: false, state: .off))
        #expect(OpenAtLogin.isDecided(before: false, state: .on))
        #expect(OpenAtLogin.isDecided(before: false, state: .blocked))
        #expect(OpenAtLogin.isDecided(before: true, state: .off))
    }

    @Test func onlyALoginOpensQuietly() {
        let oapp = OpenAtLogin.fourCharCode("oapp"), lgit = OpenAtLogin.fourCharCode("lgit")
        #expect(oapp == 0x6F61_7070)
        #expect(OpenAtLogin.isLogin(event: oapp, propertyData: lgit))
        #expect(!OpenAtLogin.isLogin(event: oapp, propertyData: nil))
        #expect(!OpenAtLogin.isLogin(event: OpenAtLogin.fourCharCode("rapp"), propertyData: lgit))
        #expect(!OpenAtLogin.isLogin(event: nil, propertyData: nil))
    }
}

@Suite struct Sync {
    private func state(_ json: String) throws -> SyncState { try TodoJSON.decoder.decode(SyncState.self, from: Data(json.utf8)) }

    @Test func words() throws {
        let off = try state(#"{"on":false,"state":"synced","waiting":0,"needs_you":[]}"#)
        #expect(off.shortLine == nil)
        let now = Date.now
        let fine = try state(#"{"on":true,"state":"synced","waiting":0,"synced_at":"\#(now.formatted(.iso8601))","needs_you":[]}"#)
        #expect(fine.shortLine == nil && fine.heading(now: now) == "Synced just now" && !fine.isTrouble && fine.canDownload)
        let offline = try state(#"{"on":true,"state":"offline","waiting":3,"line":"Offline. 3 changes will sync later.","problem":"No answer","needs_you":[]}"#)
        #expect(offline.shortLine == "Offline. 3 changes will sync later." && offline.heading() == offline.line && !offline.isTrouble && !offline.canDownload)
        let old = try state(#"{"on":true,"state":"update","waiting":0,"line":"Update To-do for AI to sync.","needs_you":[]}"#)
        #expect(old.isTrouble && !old.canDownload)
    }

    @Test func whatNeedsYou() throws {
        let s = try state(#"""
        {"on":true,"state":"synced","waiting":0,"needs_you":[{"id":"td_1","reason":"deleted","item_id":"td_1","title":"Book","message":"It was deleted.",
         "changes":[{"what":"Changed the title","text":"Book","author":{"type":"human","name":"sam"},"at":"2026-12-25T10:00:00.123456Z"},
                    {"what":"Started it","author":{"type":"agent","name":"codex"},"at":"2026-12-25T10:01:00Z"}],
         "can_restore":true,"can_try_again":false}]}
        """#)
        #expect(s.shortLine == "1 change needs you" && s.isTrouble)
        #expect(s.needsYou[0].allText == "Book" && s.needsYou[0].canRestore && s.needsYou[0].changes.count == 2)
        #expect(SyncState.needsYouLine(2) == "2 changes need you")
    }
}
