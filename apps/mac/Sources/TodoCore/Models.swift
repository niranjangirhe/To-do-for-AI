import Foundation

/// The REST API's records (internal/core/types.go). Statuses, kinds and
/// priorities stay strings, so a newer server's values still decode.
public struct Author: Codable, Sendable, Hashable {
    public var type: String
    public var name: String
    public var sessionName: String?

    public init(type: String, name: String, sessionName: String? = nil) {
        self.type = type
        self.name = name
        self.sessionName = sessionName
    }

    public var isAgent: Bool { type == "agent" }
}

public struct Project: Codable, Sendable, Hashable, Identifiable {
    public var id: String
    public var name: String

    public init(id: String, name: String) {
        self.id = id
        self.name = name
    }
}

public struct ProgressEntry: Codable, Sendable, Hashable {
    public var at: Date
    public var author: Author
    public var step: String
    public var note: String?

    public init(at: Date, author: Author, step: String, note: String? = nil) {
        self.at = at
        self.author = author
        self.step = step
        self.note = note
    }
}

/// What lists return.
public struct ItemSummary: Codable, Sendable, Hashable, Identifiable {
    public var id: String
    public var kind: String
    public var title: String
    public var summary: String?
    public var project: String?
    public var status: String
    public var priority: String
    public var updatedAt: Date
    /// Progress entries about the work itself (the automatic ones left out).
    public var steps: Int?
    /// Questions waiting for the person. With one, the item needs them.
    public var openQuestions: Int?

    public init(id: String, kind: String = "todo", title: String, summary: String? = nil, project: String? = nil,
                status: String = "open", priority: String = "normal", updatedAt: Date, steps: Int? = nil,
                openQuestions: Int? = nil) {
        self.id = id
        self.kind = kind
        self.title = title
        self.summary = summary
        self.project = project
        self.status = status
        self.priority = priority
        self.updatedAt = updatedAt
        self.steps = steps
        self.openQuestions = openQuestions
    }

    public var group: ItemGroup { ItemGroup(status: status, openQuestions: openQuestions ?? 0) }
    public var isHandoff: Bool { kind == "handoff" }
}

/// Something an agent asks the person about one item (core.Question). An
/// item can have several, each answered on its own.
public struct ItemQuestion: Codable, Sendable, Hashable, Identifiable {
    public var id: String
    public var itemId: String
    public var question: String
    /// "open", "answered", or "closed": withdrawn, or the item was finished first.
    public var status: String
    public var askedBy: Author
    public var askedAt: Date
    public var answer: String?
    public var answeredBy: Author?
    public var answeredAt: Date?
    /// An agent gave the answer because the person told it to.
    public var onBehalf: Bool?
    /// When it was closed without an answer.
    public var closedAt: Date?

    public init(id: String, itemId: String, question: String, status: String = "open", askedBy: Author, askedAt: Date,
                answer: String? = nil, answeredBy: Author? = nil, answeredAt: Date? = nil, onBehalf: Bool? = nil,
                closedAt: Date? = nil) {
        self.id = id
        self.itemId = itemId
        self.question = question
        self.status = status
        self.askedBy = askedBy
        self.askedAt = askedAt
        self.answer = answer
        self.answeredBy = answeredBy
        self.answeredAt = answeredAt
        self.onBehalf = onBehalf
        self.closedAt = closedAt
    }

    public var isOpen: Bool { status == "open" }
    public var isAnswered: Bool { status == "answered" }
}

/// A linked item, as seen from the item it is listed on (core.Link).
public struct LinkedItem: Codable, Sendable, Hashable, Identifiable {
    /// "parent", "child", "sibling", "after", "before" or "related".
    public var relation: String
    public var id: String
    public var title: String
    public var kind: String
    public var status: String
    /// Questions waiting for the person. With one, the item needs them.
    public var openQuestions: Int?
    /// Who linked the two, and when. Nil for a sibling: nobody links those.
    public var createdBy: Author?
    public var createdAt: Date?

    public init(relation: String, id: String, title: String, kind: String = "todo", status: String = "open",
                openQuestions: Int? = nil, createdBy: Author? = nil, createdAt: Date? = nil) {
        self.relation = relation
        self.id = id
        self.title = title
        self.kind = kind
        self.status = status
        self.openQuestions = openQuestions
        self.createdBy = createdBy
        self.createdAt = createdAt
    }

    public var group: ItemGroup { ItemGroup(status: status, openQuestions: openQuestions ?? 0) }
}

/// The full record.
public struct Item: Codable, Sendable, Hashable, Identifiable {
    public var id: String
    public var kind: String
    public var title: String
    public var notes: String?
    public var summary: String?
    public var status: String
    public var priority: String
    public var project: Project?
    public var tags: [String]?
    public var `for`: String?
    public var createdBy: Author
    /// Who made the last change.
    public var updatedBy: Author?
    public var createdAt: Date
    public var updatedAt: Date
    public var contextVersion: Int
    public var context: String?
    public var progress: [ProgressEntry]?
    public var questions: [ItemQuestion]?
    public var links: [LinkedItem]?
    /// Who changed the notes for the agent, and when. From a request of its
    /// own (APIClient.itemWithHistory); nil until then.
    public var contextVersions: [ContextVersion]?

    /// The questions that wait for the person, oldest first.
    public var openQuestions: [ItemQuestion] { (questions ?? []).filter(\.isOpen) }
    public var group: ItemGroup { ItemGroup(status: status, openQuestions: openQuestions.count) }
    public var isHandoff: Bool { kind == "handoff" }

    /// The row for this item, for lists that don't have it yet.
    public var asSummary: ItemSummary {
        ItemSummary(id: id, kind: kind, title: title, summary: summary, project: project?.name, status: status,
                    priority: priority, updatedAt: updatedAt,
                    steps: (progress ?? []).filter { !$0.isAutomatic }.count, openQuestions: openQuestions.count)
    }
}

public struct ContextVersion: Codable, Sendable, Hashable, Identifiable {
    public var version: Int
    public var author: Author
    public var createdAt: Date
    public var id: Int { version }

    public init(version: Int, author: Author, createdAt: Date) {
        self.version = version
        self.author = author
        self.createdAt = createdAt
    }
}

/// One line of the activity feed.
public struct Activity: Codable, Sendable, Hashable, Identifiable {
    public var at: Date
    public var author: Author
    public var itemId: String
    public var itemTitle: String
    public var itemKind: String
    public var type: String  // "progress" or "context"
    public var step: String?
    public var note: String?
    public var version: Int?

    public var id: String { "\(itemId)|\(at.timeIntervalSince1970)|\(type)|\(step ?? "")|\(version ?? 0)" }

    public var entry: ProgressEntry { ProgressEntry(at: at, author: author, step: step ?? "", note: note) }
}

/// A `change` event from GET /events.
public struct ChangeEvent: Codable, Sendable, Hashable {
    public var type: String
    public var itemId: String?
    public var questionId: String?

    /// Not the list, but how it is synced: see SyncState.
    public static let syncChanged = "sync.changed"
}

// MARK: Requests. The server refuses unknown fields; nil ones are left out.

public struct NewItem: Encodable, Sendable, Equatable {
    public var title: String
    public var summary: String?
    public var priority: String?
    public var `for`: String?
    public var projectId: String?

    public init(title: String, summary: String? = nil, priority: String? = nil, for who: String? = nil, projectId: String? = nil) {
        self.title = title
        self.summary = summary
        self.priority = priority
        self.for = who
        self.projectId = projectId
    }
}

public struct ItemChanges: Encodable, Sendable, Equatable {
    public var title: String?
    public var notes: String?
    public var summary: String?
    public var priority: String?
    public var status: String?
    public var tags: [String]?
    public var `for`: String?
    /// "" removes the project.
    public var projectId: String?

    public init(status: String? = nil) { self.status = status }

    public var isEmpty: Bool { self == ItemChanges() }
}

// MARK: JSON

public enum TodoJSON {
    public static let decoder: JSONDecoder = {
        let d = JSONDecoder()
        d.keyDecodingStrategy = .convertFromSnakeCase
        d.dateDecodingStrategy = .custom { dec in
            let c = try dec.singleValueContainer()
            let s = try c.decode(String.self)
            guard let date = parseDate(s) else {
                throw DecodingError.dataCorruptedError(in: c, debugDescription: "not an RFC 3339 time")
            }
            return date
        }
        return d
    }()

    public static let encoder: JSONEncoder = {
        let e = JSONEncoder()
        e.keyEncodingStrategy = .convertToSnakeCase
        return e
    }()

    /// RFC 3339 with any number of fraction digits, as Go writes it.
    /// (Foundation's parsers accept none or exactly three.)
    public static func parseDate(_ s: String) -> Date? {
        var whole = s
        var fraction = 0.0
        if let dot = s.firstIndex(of: ".") {
            let digits = s[s.index(after: dot)...].prefix { $0.isNumber }
            whole = String(s[..<dot]) + s[digits.endIndex...]
            fraction = Double("0." + digits) ?? 0
        }
        guard let d = try? Date(whole, strategy: .iso8601) else { return nil }
        return d.addingTimeInterval(fraction)
    }
}
