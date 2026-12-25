import Foundation

/// One line of a to-do's Progress section.
public struct TimelineEntry: Sendable, Hashable, Identifiable {
    public var entry: ProgressEntry
    /// A change to the notes for the agent, rather than a step.
    public var isContext: Bool
    /// Stays the same when newer entries come, so that an entry that was
    /// opened stays open.
    public var id: String
}

extension Item {
    /// Everything recorded about the item, newest first: its steps, and the
    /// changes to the notes for the agent. Notes that came with the item are
    /// part of creating it. As in the server's activity feed, a step comes
    /// before a change of the same moment.
    public var timeline: [TimelineEntry] {
        let steps = (progress ?? []).map { ($0, false) }
        let changes = (contextVersions ?? []).filter { $0.version > 1 || $0.createdAt != createdAt }
            .sorted { $0.version < $1.version }
            .map { (ProgressEntry(at: $0.createdAt, author: $0.author, step: ""), true) }
        var seen: [String: Int] = [:]
        // Oldest first; the sort keeps the order of equal ones.
        return (changes + steps).enumerated()
            .sorted { ($0.element.0.at, $0.offset) < ($1.element.0.at, $1.offset) }
            .map { _, e in
                let key = "\(e.0.at.timeIntervalSince1970)|\(e.1)|\(e.0.step)"
                seen[key, default: 0] += 1
                return TimelineEntry(entry: e.0, isContext: e.1, id: "\(key)|\(seen[key]!)")
            }
            .reversed()
    }
}

extension Activity {
    /// How many entries one request brings.
    public static let page = 100

    /// The newest page, with the older entries that were loaded before still
    /// after it. Without an overlap something could be missing in between,
    /// so then only the new page stays.
    public static func merge(newest: [Activity], into have: [Activity]) -> [Activity] {
        guard newest.count >= page, let last = newest.last, let at = have.firstIndex(where: { $0.id == last.id }) else { return newest }
        let new = Set(newest.map(\.id))
        return newest + have[(at + 1)...].filter { !new.contains($0.id) }
    }
}
