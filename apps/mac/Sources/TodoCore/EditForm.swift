import Foundation

/// Who a to-do is for, as the New and Edit forms ask it.
public enum Assignee: Sendable, Equatable, Hashable {
    case me, agent, someone(String)

    /// The server's `for` field: the person's name, nothing, or a name.
    public init(for value: String?, me: String) {
        let v = (value ?? "").trimmingCharacters(in: .whitespaces)
        if v.isEmpty { self = .agent }
        else if !me.isEmpty, v.lowercased() == me.lowercased() { self = .me }
        else { self = .someone(v) }
    }

    public func value(me: String) -> String {
        switch self {
        case .me: me
        case .agent: ""
        case .someone(let n): n.trimmingCharacters(in: .whitespacesAndNewlines)
        }
    }
}

public enum Limits {
    public static let title = 200, summary = 400, notes = 4000, tags = 20, tag = 40, who = 40, note = 4000
}

/// What the Edit form holds, and the changes to send for it.
public struct ItemDraft: Sendable, Equatable {
    public var title: String
    public var summary: String
    public var priority: String
    public var assignee: Assignee
    public var projectID: String
    public var tags: String
    public var notes: String
    public var context: String

    public init(_ item: Item, me: String) {
        title = item.title
        summary = item.summary ?? ""
        priority = item.priority
        assignee = Assignee(for: item.for, me: me)
        projectID = item.project?.id ?? ""
        tags = (item.tags ?? []).joined(separator: ", ")
        notes = item.notes ?? ""
        context = item.context ?? ""
    }

    public static func tagList(_ s: String) -> [String] {
        var seen: Set<String> = []
        return s.split(whereSeparator: { ",\n".contains($0) })
            .map { $0.trimmingCharacters(in: .whitespaces).lowercased() }
            .filter { !$0.isEmpty && seen.insert($0).inserted }
    }

    /// Only the fields that differ from `original`, so an agent's change to
    /// another field in the meantime isn't undone.
    public func changes(from original: ItemDraft, me: String) -> ItemChanges {
        var c = ItemChanges()
        func diff(_ a: String, _ b: String) -> String? { a == b ? nil : a }
        c.title = diff(title.trimmingCharacters(in: .whitespacesAndNewlines), original.title)
        c.summary = diff(summary.trimmingCharacters(in: .whitespacesAndNewlines), original.summary)
        c.priority = diff(priority, original.priority)
        c.for = diff(assignee.value(me: me), original.assignee.value(me: me))
        c.projectId = diff(projectID, original.projectID)
        c.notes = diff(notes, original.notes)
        let t = Self.tagList(tags)
        if t != Self.tagList(original.tags) { c.tags = t }
        return c
    }

    /// The first field that is empty or too long, with what to do about it.
    public func problem(me: String) -> (field: String, message: String)? {
        let t = title.trimmingCharacters(in: .whitespacesAndNewlines)
        if t.isEmpty { return ("title", "Give it a title.") }
        if t.unicodeScalars.count > Limits.title { return ("title", "Keep the title under \(Limits.title) characters.") }
        if summary.unicodeScalars.count > Limits.summary { return ("summary", "Keep the summary under \(Limits.summary) characters.") }
        if case .someone(let n) = assignee {
            if n.trimmingCharacters(in: .whitespaces).isEmpty { return ("for", "Type a name.") }
            if n.unicodeScalars.count > Limits.who { return ("for", "Keep the name under \(Limits.who) characters.") }
        }
        let list = Self.tagList(tags)
        if list.count > Limits.tags { return ("tags", "Use at most \(Limits.tags) tags.") }
        if list.contains(where: { $0.unicodeScalars.count > Limits.tag }) { return ("tags", "Keep each tag under \(Limits.tag) characters.") }
        if notes.unicodeScalars.count > Limits.notes { return ("notes", "Keep the notes under \(Limits.notes) characters.") }
        return nil
    }
}

/// Which items to notify about: ones that began to need the person since
/// the last look. The first look only remembers what is there.
public struct NeedsYouTracker: Sendable {
    private var known: Set<String>?
    public init() {}

    public mutating func update(_ ids: [String]) -> [String] {
        defer { known = Set(ids) }
        guard let known else { return [] }
        return ids.filter { !known.contains($0) }
    }
    /// Began to need the person by their own doing (Undo): nothing new.
    public mutating func remember(_ id: String) { known?.insert(id) }
    /// Another list (the connection changed): start over.
    public mutating func reset() { known = nil }
}
