import Foundation

/// The four groups, in the order they are shown.
public enum ItemGroup: String, CaseIterable, Sendable {
    case needs, running, ready, done

    /// A to-do with an open question needs the person, whatever its status:
    /// the agent may go on with the rest meanwhile.
    public init(status: String, openQuestions: Int) {
        let byStatus = ItemGroup(status: status)
        self = openQuestions > 0 && byStatus != .done ? .needs : byStatus
    }

    public init(status: String) {
        switch status {
        case "blocked": self = .needs
        case "in_progress", "picked_up": self = .running
        case "done", "cancelled": self = .done
        default: self = .ready
        }
    }

    public var title: String {
        switch self {
        case .needs: "Needs you"
        case .running: "Running"
        case .ready: "Ready to start"
        case .done: "Done"
        }
    }

    /// The statuses to ask the server for.
    public var statuses: [String] {
        switch self {
        case .needs: ["blocked"]
        case .running: ["in_progress", "picked_up"]
        case .ready: ["open"]
        case .done: ["done", "cancelled"]
        }
    }
}

public struct GroupedItems: Identifiable, Sendable, Equatable {
    public var group: ItemGroup
    public var items: [ItemSummary]
    public var id: String { group.rawValue }

    /// Splits a list into its groups, keeping the server's order (newest
    /// change first) and leaving out empty groups.
    public static func split(_ items: [ItemSummary]) -> [GroupedItems] {
        let by = Dictionary(grouping: items, by: \.group)
        return ItemGroup.allCases.compactMap { g in by[g].map { GroupedItems(group: g, items: $0) } }
    }
}

/// What the sidebar can show.
public enum ListScope: Hashable, Sendable {
    case overview
    case group(ItemGroup)
    case project(id: String, name: String)
    case noProject
    /// What happened to all to-dos, instead of a list of them.
    case activity

    public var title: String {
        switch self {
        case .overview: "Overview"
        case .activity: "Activity"
        case .group(let g): g.title
        case .project(_, let name): name
        case .noProject: "No project"
        }
    }

    /// A project rather than a status: the filter then offers statuses.
    public var isProject: Bool {
        switch self {
        case .project, .noProject: true
        case .overview, .group, .activity: false
        }
    }
}

public enum ProjectFilter: Hashable, Sendable {
    case all
    case project(id: String)
    case noProject
}

/// The filter above the list. The sidebar picks a status or a project; this
/// narrows it down by the other one.
public struct ListFilter: Hashable, Sendable {
    /// In a project; nil is everything open.
    public var group: ItemGroup?
    /// In Overview and the statuses.
    public var project = ProjectFilter.all

    public init(group: ItemGroup? = nil, project: ProjectFilter = .all) {
        self.group = group
        self.project = project
    }

    /// The status on screen; nil is everything open.
    public func group(in scope: ListScope) -> ItemGroup? {
        switch scope {
        case .overview, .activity: nil
        case .group(let g): g
        case .project, .noProject: group
        }
    }

    /// The project on screen.
    public func project(in scope: ListScope) -> ProjectFilter {
        switch scope {
        case .overview, .group, .activity: project
        case .project(let id, _): .project(id: id)
        case .noProject: .noProject
        }
    }

    /// From one project to the next the status stays, and the other way
    /// round. Between the two kinds of view it starts over.
    public func moving(from old: ListScope, to new: ListScope) -> ListFilter {
        old.isProject == new.isProject ? self : ListFilter()
    }
}

// MARK: Last step and question

extension ProgressEntry {
    /// Steps the server writes on its own (core.AutomaticSteps).
    static let automaticSteps: Set<String> = ["created", "pulled", "picked up", "status", "converted", "done", "synced"]

    public var isAutomatic: Bool { Self.automaticSteps.contains(step) }
    /// What the person wrote back to an agent; not a question.
    var isAnswer: Bool { step == "answer" && !author.isAgent }
}

/// What an agent is waiting for on an item that needs the person.
public struct Question: Sendable, Equatable {
    public var text: String
    public var asker: String
    /// False when no agent wrote anything: `text` is then a plain fallback.
    public var isAsked: Bool
    /// The question's own id. Nil for a blocked item without a question of
    /// its own (asked before 0.6, or by an agent that only set the status):
    /// the answer then goes into the item's progress.
    public var id: String?

    public init(text: String, asker: String, isAsked: Bool, id: String? = nil) {
        self.text = text
        self.asker = asker
        self.isAsked = isAsked
        self.id = id
    }

    public init(_ q: ItemQuestion) {
        self.init(text: q.question, asker: Names.friendly(q.askedBy.name), isAsked: true, id: q.id)
    }
}

extension Item {
    /// The newest entry that isn't automatic. When an agent blocks an item
    /// the server adds a `status` entry after its question, so the very last
    /// entry is the wrong one.
    public var lastWorkEntry: ProgressEntry? { progress?.last { !$0.isAutomatic } }

    private var lastAgentEntry: ProgressEntry? { progress?.last { !$0.isAutomatic && $0.author.isAgent } }

    /// The newest agent that touched the item, automatic entries included.
    public var lastAgent: Author? { progress?.last { $0.author.isAgent }?.author }

    /// Everything to answer: one for each open question, or the one guessed
    /// from the progress of a blocked item that has none of its own.
    public var asking: [Question] {
        let open = openQuestions
        if !open.isEmpty { return group == .needs ? open.map(Question.init) : [] }
        return blockedQuestion.map { [$0] } ?? []
    }

    /// The first thing to answer; nil unless the item needs the person.
    public var question: Question? { asking.first }

    private var blockedQuestion: Question? {
        guard status == "blocked" else { return nil }
        let entry = lastWorkEntry.flatMap { $0.isAnswer ? lastAgentEntry : $0 }
        if let entry {
            let note = entry.note?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            return Question(text: note.isEmpty ? entry.step : note, asker: Names.friendly(entry.author.name), isAsked: true)
        }
        let agent = lastAgent.map { Names.friendly($0.name) } ?? (createdBy.isAgent ? Names.friendly(createdBy.name) : "An agent")
        return Question(text: "\(agent) needs you", asker: agent, isAsked: false)
    }

    /// The last step in words, for a row. With open questions: the first
    /// one, and how many there are.
    public var lastStep: String? {
        let open = openQuestions
        if group == .needs, let first = open.first {
            return open.count > 1 ? "\(open.count) questions: \(first.question)" : first.question
        }
        guard let e = lastWorkEntry else { return nil }
        if group == .needs, e.isAnswer { return lastAgentEntry?.step }
        switch e.step {
        case "question": return "Asked a question"
        case "question withdrawn": return "Withdrew a question"
        case "answer": return "Answered"  // also an agent's, given for the person
        default: return e.step
        }
    }
}
