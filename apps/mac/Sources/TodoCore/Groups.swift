import Foundation

/// The four groups, in the order they are shown.
public enum ItemGroup: String, CaseIterable, Sendable {
    case needs, running, ready, done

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

    public var title: String {
        switch self {
        case .overview: "Overview"
        case .group(let g): g.title
        case .project(_, let name): name
        case .noProject: "No project"
        }
    }

    /// A project rather than a status: the filter then offers statuses.
    public var isProject: Bool {
        switch self {
        case .project, .noProject: true
        case .overview, .group: false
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
        case .overview: nil
        case .group(let g): g
        case .project, .noProject: group
        }
    }

    /// The project on screen.
    public func project(in scope: ListScope) -> ProjectFilter {
        switch scope {
        case .overview, .group: project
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
    static let automaticSteps: Set<String> = ["created", "pulled", "picked up", "status", "converted", "done"]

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
}

extension Item {
    /// The newest entry that isn't automatic. When an agent blocks an item
    /// the server adds a `status` entry after its question, so the very last
    /// entry is the wrong one.
    public var lastWorkEntry: ProgressEntry? { progress?.last { !$0.isAutomatic } }

    private var lastAgentEntry: ProgressEntry? { progress?.last { !$0.isAutomatic && $0.author.isAgent } }

    /// The newest agent that touched the item, automatic entries included.
    public var lastAgent: Author? { progress?.last { $0.author.isAgent }?.author }

    /// The question to answer; nil unless the item needs the person.
    public var question: Question? {
        guard group == .needs else { return nil }
        let entry = lastWorkEntry.flatMap { $0.isAnswer ? lastAgentEntry : $0 }
        if let entry {
            let note = entry.note?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            return Question(text: note.isEmpty ? entry.step : note, asker: Names.friendly(entry.author.name), isAsked: true)
        }
        let agent = lastAgent.map { Names.friendly($0.name) } ?? (createdBy.isAgent ? Names.friendly(createdBy.name) : "An agent")
        return Question(text: "\(agent) needs you", asker: agent, isAsked: false)
    }

    /// The last step in words, for a row.
    public var lastStep: String? {
        guard let e = lastWorkEntry else { return nil }
        if group == .needs, e.isAnswer { return lastAgentEntry?.step }
        return e.isAnswer ? "Answered" : e.step
    }
}
