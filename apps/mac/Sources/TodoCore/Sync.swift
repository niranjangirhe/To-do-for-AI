import Foundation

/// How the exchange between the online list and its copy on this Mac is
/// going (GET /api/v1/sync). The server writes the sentences, so all apps
/// say the same.
public struct SyncState: Decodable, Sendable, Equatable {
    /// False for a list that is only on this Mac.
    public var on: Bool
    public var state: String
    public var waiting: Int
    public var line: String?
    public var problem: String?
    public var problemDetail: String?
    public var syncedAt: Date?
    public var needsYou: [SyncChange]

    /// Something the user has to deal with, not only wait for.
    public var isTrouble: Bool { !needsYou.isEmpty || ["update", "problem", "direct"].contains(state) }

    /// For the list window: nil when there is nothing to say.
    public var shortLine: String? {
        guard on else { return nil }
        return needsYou.isEmpty ? line : Self.needsYouLine(needsYou.count)
    }

    public static func needsYouLine(_ n: Int) -> String { n == 1 ? "1 change needs you" : "\(n) changes need you" }

    /// For Settings: how it is going, also when all is well.
    public func heading(now: Date = .now) -> String {
        if let line, !line.isEmpty { return line }
        guard let syncedAt else { return "Syncing…" }
        return "Synced " + Wording.ago(syncedAt, now: now).lowercasedFirst
    }

    /// The whole list can only be fetched again when nothing waits here.
    public var canDownload: Bool { waiting == 0 && ["synced", "problem"].contains(state) }
}

/// One or more changes that couldn't be made in the online list.
public struct SyncChange: Decodable, Sendable, Equatable, Identifiable {
    public struct Made: Decodable, Sendable, Equatable {
        public var what: String
        public var text: String?
        public var author: Author
        public var at: Date
    }

    public var id: String
    public var reason: String
    public var itemId: String?
    public var title: String?
    public var message: String
    public var changes: [Made]
    public var canRestore: Bool
    public var canTryAgain: Bool

    /// All that was written, for copying.
    public var allText: String { changes.compactMap(\.text).filter { !$0.isEmpty }.joined(separator: "\n\n") }
}

private extension String {
    /// "Just now" within a sentence, but "3 Dec" as it is.
    var lowercasedFirst: String { prefix(1).lowercased() + dropFirst() }
}
