import Foundation

/// Names as people know them. The one map of agent ids to product names.
public enum Names {
    private static let known: [String: String] = [
        "claude-code": "Claude Code", "claude": "Claude", "claude-desktop": "Claude", "codex": "Codex",
        "antigravity": "Antigravity", "antigravity-ide": "Antigravity IDE",
        "gemini": "Gemini", "gemini-cli": "Gemini CLI", "cursor": "Cursor",
        "chatgpt": "ChatGPT", "copilot": "Copilot", "github-copilot": "GitHub Copilot",
        "opencode": "OpenCode", "windsurf": "Windsurf",
    ]

    public static func friendly(_ name: String) -> String { known[name.lowercased()] ?? name }

    public static func isKnownAgent(_ name: String) -> Bool { known[name.lowercased()] != nil }

    /// "by Claude Code", "by you"
    public static func by(_ a: Author, me: String) -> String {
        let name = author(a, me: me)
        return "by " + (name == "You" ? "you" : name)
    }

    /// Who did something: "You" for the person using this app.
    public static func author(_ a: Author, me: String) -> String {
        if !a.isAgent, !me.isEmpty, a.name.lowercased() == me.lowercased() { return "You" }
        return friendly(a.name)
    }
}

public enum Wording {
    public static func prompt(for id: String) -> String { "Start the to-do \(id)" }
    /// For a first to-do, in any agent and folder: it works in an empty chat.
    public static let firstPrompt = "Add a to-do to my To-do for AI list: plan a weekend trip. Include a short summary and three things to decide."

    /// "Claude Code, Codex or Antigravity"
    public static func anyOf(_ names: [String]) -> String {
        names.count < 2 ? names.first ?? "" : names.dropLast().joined(separator: ", ") + " or " + names.last!
    }

    /// Above firstPrompt; without agents, why it isn't there.
    public static func tryItOut(agents: [String]) -> String {
        agents.isEmpty
            ? "Connect an agent such as Claude Code or Codex. Then it can save to-dos here for you."
            : "Paste this prompt into a new chat in \(anyOf(agents)). Your first to-do then appears here by itself."
    }
    public static let tryItOutHint = "If the agent was open before you connected it, restart it first."

    /// The final note the server asks for when the person ticks an item off.
    public static let doneNote = "Marked as done by the user."

    public static func count(_ n: Int) -> String { n == 1 ? "1 to-do" : "\(n) to-dos" }

    public static func status(_ status: String) -> String {
        status == "cancelled" ? "Cancelled" : ItemGroup(status: status).title
    }

    /// The status of a row or an open item: "Needs you" while a question waits.
    public static func status(_ status: String, group: ItemGroup) -> String {
        status == "cancelled" ? "Cancelled" : group.title
    }

    /// Who answered, for under an answer: "You answered", "Codex answered for you".
    public static func answered(_ q: ItemQuestion, me: String) -> String {
        guard let by = q.answeredBy else { return "Answered" }
        let who = Names.author(by, me: me)
        return q.onBehalf == true ? "\(who) answered for you" : "\(who) answered"
    }

    /// How a linked item belongs to the one it is listed on.
    public static func relation(_ r: String) -> String {
        switch r {
        case "parent": "Parent"
        case "child": "Child"
        case "sibling": "Sibling"
        case "after": "Comes after"
        case "before": "Comes before"
        default: "Related"
        }
    }

    public static func priority(_ p: String) -> String {
        switch p {
        case "high": "High"
        case "low": "Low"
        default: "Normal"
        }
    }

    /// A row's third line. `lastStep` is loaded only for items that need the
    /// person or are running.
    public static func rowStatus(_ item: ItemSummary, lastStep: String?) -> String {
        switch item.group {
        case .needs: lastStep ?? "Needs you"
        case .running: lastStep ?? "Just started"
        case .ready: (item.steps ?? 0) > 0 ? "Ready to continue" : "Not started"
        case .done: status(item.status)
        }
    }

    /// Who an item is for, or who is on it: "Me", an agent, or a name.
    public static func who(_ item: Item, me: String) -> String {
        let f = (item.for ?? "").trimmingCharacters(in: .whitespaces)
        if !f.isEmpty {
            return !me.isEmpty && f.lowercased() == me.lowercased() ? "Me" : Names.friendly(f)
        }
        if item.group != .ready, let agent = item.lastAgent { return Names.friendly(agent.name) }
        return "Any agent"
    }

    /// A progress entry as a plain sentence, plus its note when that adds
    /// something.
    public static func progress(_ e: ProgressEntry, kind: String = "todo") -> (text: String, note: String?) {
        let note = e.note?.trimmingCharacters(in: .whitespacesAndNewlines)
        let kept = (note ?? "").isEmpty ? nil : note
        switch e.step {
        case "created": return (kind == "handoff" ? "Created this handoff" : "Created this to-do", nil)
        case "pulled": return ("Started", nil)
        case "picked up": return ("Picked up", nil)
        case "synced": return ("Synced", kept)
        case "done": return ("Marked as done", kept == doneNote ? nil : kept)
        case "answer": return ("Answered", kept)
        case "question": return ("Asked a question", kept)
        case "question withdrawn": return ("Withdrew a question", kept)
        case "converted": return ((note ?? "").hasSuffix("handoff") ? "Turned into a handoff" : "Turned into a to-do", nil)
        case "status":
            let parts = (note ?? "").components(separatedBy: " → ")
            guard parts.count == 2 else { return ("Changed the status", kept) }
            return (statusChange(to: parts[1]), nil)
        default: return (e.step, kept)
        }
    }

    private static func statusChange(to: String) -> String {
        switch to {
        case "blocked": "Asked for you"
        case "in_progress": "Started"
        case "picked_up": "Picked up"
        case "cancelled": "Cancelled"
        case "done": "Marked as done"
        case "open": "Moved to ready to start"
        default: "Changed the status"
        }
    }

    /// One line of the Progress section: a step, or a change to the context.
    public static func progress(_ e: TimelineEntry, kind: String = "todo") -> (text: String, note: String?) {
        e.isContext ? (contextChanged, nil) : progress(e.entry, kind: kind)
    }

    public static let contextChanged = "Changed the context"

    /// One line of the activity of all to-dos: "Started by Claude Code".
    public static func activity(_ a: Activity, me: String) -> String {
        let what = a.type == "context" ? contextChanged : progress(a.entry, kind: a.itemKind).text
        return "\(what) \(Names.by(a.author, me: me))"
    }

    /// The chat something was done in; nil when it isn't known.
    public static func chat(_ a: Author) -> String? {
        let name = (a.sessionName ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        return name.isEmpty ? nil : "Chat: \(name)"
    }

    /// Beside the ID: "High priority · Tags: a, b".
    public static func facts(priority p: String, tags: [String]) -> String {
        "\(priority(p)) priority" + (tags.isEmpty ? "" : " · Tags: " + tags.joined(separator: ", "))
    }

    // MARK: Long text. The same limits as on Windows (Core/Wording.cs).

    /// Progress shows this many entries until asked for more.
    public static let progressShown = 10

    /// Too long to show in full unasked: it is cut to five lines.
    public static func isLong(_ s: String) -> Bool {
        s.unicodeScalars.count > 400 || s.unicodeScalars.filter { $0 == "\n" }.count > 6
    }

    public static func more(_ expanded: Bool) -> String { expanded ? "Show less" : "Show more" }

    // MARK: Times

    /// "Just now", "5 min ago", "1 h ago", "Yesterday", "2 days ago", "3 Dec".
    public static func ago(_ date: Date, now: Date = .now, calendar: Calendar = .current) -> String {
        let s = now.timeIntervalSince(date)
        if s < 60 { return "Just now" }
        if s < 3600 { return "\(Int(s / 60)) min ago" }
        let days = dayDifference(date, now, calendar)
        if days == 0 || s < 6 * 3600 { return "\(Int(s / 3600)) h ago" }
        return older(date, days: days, now: now, calendar: calendar)
    }

    /// The timeline: like `ago`, but the clock time for earlier today.
    public static func timeline(_ date: Date, now: Date = .now, calendar: Calendar = .current) -> String {
        let s = now.timeIntervalSince(date)
        if s < 3600 { return ago(date, now: now, calendar: calendar) }
        let days = dayDifference(date, now, calendar)
        if days == 0 { return date.formatted(clock(calendar)) }
        return older(date, days: days, now: now, calendar: calendar)
    }

    /// Date and time in full, for tooltips.
    public static func full(_ date: Date) -> String { date.formatted(date: .abbreviated, time: .shortened) }

    private static func older(_ date: Date, days: Int, now: Date, calendar: Calendar) -> String {
        if days == 1 { return "Yesterday" }
        if days < 7 { return "\(days) days ago" }
        var style = Date.FormatStyle(timeZone: calendar.timeZone).day().month(.abbreviated)
        if !calendar.isDate(date, equalTo: now, toGranularity: .year) { style = style.year() }
        return date.formatted(style)
    }

    private static func dayDifference(_ a: Date, _ b: Date, _ c: Calendar) -> Int {
        c.dateComponents([.day], from: c.startOfDay(for: a), to: c.startOfDay(for: b)).day ?? 0
    }

    private static func clock(_ c: Calendar) -> Date.FormatStyle {
        Date.FormatStyle(date: .omitted, time: .shortened, timeZone: c.timeZone)
    }
}
