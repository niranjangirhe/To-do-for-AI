import Foundation

/// Which of the to-dos a search found are listed (core.Match): one of the
/// first three for words, one of the others for an ID.
public enum SearchMatch: String, Codable, Sendable, CaseIterable {
    case best, context, all
    case id, linked, mentions

    public var title: String {
        switch self {
        case .best: "Best matches"
        case .context: "Context"
        case .all: "All"
        case .id: "This to-do"
        case .linked: "Linked"
        case .mentions: "Mentions"
        }
    }

    public var help: String {
        switch self {
        case .best: "Every word is in the title, summary or notes"
        case .context: "Some of the words are only in the context"
        case .all: "Best matches first, then those found in the context"
        case .id: "The to-do with this ID"
        case .linked: "To-dos linked to it"
        case .mentions: "To-dos with this ID in their text"
        }
    }
}

/// What the server says about a search, beside the to-dos.
public struct SearchInfo: Codable, Sendable, Equatable {
    /// The ID that was searched for; nil for words.
    public var id: String?
    /// What the list holds. Not always what was asked for: for an ID, "best"
    /// is the to-do itself.
    public var match: SearchMatch
    private var counts: [String: Int]

    public init(id: String? = nil, match: SearchMatch, counts: [SearchMatch: Int]) {
        self.id = id
        self.match = match
        self.counts = Dictionary(uniqueKeysWithValues: counts.map { ($0.rawValue, $1) })
    }

    public func count(_ m: SearchMatch) -> Int { counts[m.rawValue] ?? 0 }

    /// The badges to choose from: those with to-dos, and the chosen one.
    public var offered: [SearchMatch] {
        (id == nil ? [.best, .context, .all] : [.id, .linked, .mentions]).filter { $0 == match || count($0) > 0 }
    }

    /// Below the results: what else there is, and the badge that shows it.
    public var more: (text: String, match: SearchMatch)? {
        if id == nil {
            let n = count(.context)
            return match == .best && n > 0 ? ("\(n) more in the context", .context) : nil
        }
        let n = count(.mentions)
        guard match == .id, n > 0 else { return nil }
        let other = count(.id) > 0 ? "other " : ""
        return ("Mentioned in \(n) \(other)\(n == 1 ? "to-do" : "to-dos")", .mentions)
    }
}

/// The badges under the search field. The default is right for most searches.
public struct SearchChoices: Hashable, Sendable {
    public var match = SearchMatch.best
    /// Only the words next to each other, in the typed order.
    public var phrase = false
    public var notDone = false
    public var project = ProjectFilter.all

    public init() {}

    /// Something is left out that the search would find.
    public var isNarrowed: Bool { phrase || notDone || project != .all }

    /// With everything found again, but the same badge.
    public var widened: SearchChoices {
        var c = SearchChoices()
        c.match = match
        return c
    }

    var query: [URLQueryItem] {
        var q = [URLQueryItem(name: "match", value: match.rawValue)]
        if phrase { q.append(.init(name: "phrase", value: "true")) }
        if !notDone { q.append(.init(name: "include_done", value: "true")) }
        switch project {
        case .all: break
        case .noProject: q.append(.init(name: "project_id", value: "none"))
        case .project(let id): q.append(.init(name: "project_id", value: id))
        }
        return q
    }
}
