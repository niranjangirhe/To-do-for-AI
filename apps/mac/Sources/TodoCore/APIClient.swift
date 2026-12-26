import Foundation

public enum APIError: LocalizedError, Equatable, Sendable {
    /// The access token was refused.
    case signedOut
    case notFound(String)
    /// The server refused the request; `field` names the field at fault.
    case refused(message: String, field: String?)
    /// The server runs but can't open its database.
    case database(String)
    case unreachable(String)

    public var errorDescription: String? {
        switch self {
        case .signedOut: "The server didn't accept the access token."
        case .notFound: "This to-do no longer exists."
        case .refused(let m, _): m.prefix(1).uppercased() + m.dropFirst()
        case .database(let m): m.prefix(1).uppercased() + m.dropFirst()
        case .unreachable(let m): m
        }
    }

    public var field: String? {
        if case .refused(_, let f) = self { return f }
        return nil
    }
}

/// The REST API at /api/v1 (internal/api/api.go).
public struct APIClient: Sendable {
    public let endpoint: Endpoint
    private let session: URLSession
    private let streaming: URLSession

    public init(endpoint: Endpoint) {
        self.endpoint = endpoint
        let c = URLSessionConfiguration.ephemeral
        c.httpCookieStorage = nil
        c.urlCache = nil
        c.timeoutIntervalForRequest = 30
        c.waitsForConnectivity = false
        session = URLSession(configuration: c, delegate: SameHostRedirects(), delegateQueue: nil)
        // The server pings every 25 s; silence for longer is a dead link.
        c.timeoutIntervalForRequest = 60
        c.timeoutIntervalForResource = 7 * 24 * 3600
        streaming = URLSession(configuration: c, delegate: SameHostRedirects(), delegateQueue: nil)
    }

    /// Ends the live connection and frees the sessions.
    public func close() {
        streaming.invalidateAndCancel()
        session.finishTasksAndInvalidate()
    }

    // MARK: Items

    private struct Page: Decodable { var items: [ItemSummary]; var nextCursor: String?; var search: SearchInfo? }

    /// Every matching item, page by page. Without a filter: the open ones.
    public func list(statuses: [String] = [], projectID: String? = nil) async throws -> [ItemSummary] {
        var q = [URLQueryItem(name: "limit", value: "100")]
        if !statuses.isEmpty { q.append(.init(name: "status", value: statuses.joined(separator: ","))) }
        if let projectID { q.append(.init(name: "project_id", value: projectID)) }
        return try await pages(q).items
    }

    /// What a search finds, best first, and how many there are of each kind.
    public func search(_ text: String, _ choices: SearchChoices) async throws -> (items: [ItemSummary], info: SearchInfo?) {
        try await pages([URLQueryItem(name: "limit", value: "100"), .init(name: "q", value: text)] + choices.query)
    }

    private func pages(_ q: [URLQueryItem]) async throws -> (items: [ItemSummary], info: SearchInfo?) {
        var info: SearchInfo?
        var all: [ItemSummary] = []
        var seen: Set<String> = []
        var cursor: String?
        repeat {
            let page: Page = try await get("items", q + (cursor.map { [.init(name: "cursor", value: $0)] } ?? []))
            // Pages are offsets, so an item that moved between two requests
            // can come twice.
            if cursor == nil { info = page.search }
            all += page.items.filter { seen.insert($0.id).inserted }
            guard page.nextCursor != cursor else { break }
            cursor = page.nextCursor
        } while !(cursor ?? "").isEmpty
        return (all, info)
    }

    public func item(_ id: String, progressOnly: Bool = false) async throws -> Item {
        try await get("items/\(escape(id))", progressOnly ? [.init(name: "include", value: "progress")] : [])
    }

    /// The item with everything its page shows. `known` are the versions of
    /// the context loaded before: they never change, so they are
    /// only fetched again when there is a newer one. The first time both are
    /// fetched at once, so that opening a to-do takes no longer.
    public func itemWithHistory(_ id: String, known: [ContextVersion]? = nil) async throws -> Item {
        async let first = known == nil ? contextVersions(id) : nil
        var i = try await item(id)
        let loaded = try await first
        let known = known ?? loaded ?? []
        if i.contextVersion == 0 {
            i.contextVersions = []
        } else if known.contains(where: { $0.version >= i.contextVersion }) {
            i.contextVersions = known
        } else {
            i.contextVersions = try await contextVersions(id)
        }
        return i
    }

    private struct Created: Decodable { var item: Item }

    public func create(_ new: NewItem) async throws -> Item {
        let c: Created = try await send("POST", "items", new)
        return c.item
    }

    @discardableResult
    public func update(_ id: String, _ changes: ItemChanges) async throws -> Item {
        try await send("PATCH", "items/\(escape(id))", changes)
    }

    @discardableResult
    public func complete(_ id: String, note: String = Wording.doneNote) async throws -> Item {
        try await send("POST", "items/\(escape(id))/complete", ["note": note])
    }

    @discardableResult
    public func addProgress(_ id: String, step: String, note: String) async throws -> Item {
        try await send("POST", "items/\(escape(id))/progress", ["step": step, "note": note])
    }

    private struct AnswerBody: Encodable { var answer: String }
    /// Answers one question, or changes its answer.
    @discardableResult
    public func answer(question id: String, _ text: String) async throws -> ItemQuestion {
        try await send("POST", "questions/\(escape(id))/answer", AnswerBody(answer: text))
    }

    @discardableResult

    public func replaceContext(_ id: String, _ text: String) async throws -> Item {
        try await send("PUT", "items/\(escape(id))/context", ["context": text, "mode": "replace"])
    }

    public func delete(_ id: String) async throws { _ = try await data("DELETE", "items/\(escape(id))") }

    private struct Versions: Decodable { var versions: [ContextVersion] }
    public func contextVersions(_ id: String) async throws -> [ContextVersion] {
        let v: Versions = try await get("items/\(escape(id))/context/versions")
        return v.versions
    }

    private struct VersionBody: Decodable { var context: String }
    public func context(_ id: String, version: Int) async throws -> String {
        let b: VersionBody = try await get("items/\(escape(id))/context/versions/\(version)")
        return b.context
    }

    // MARK: Projects, activity, me

    private struct Projects: Decodable { var projects: [Project] }
    public func projects() async throws -> [Project] {
        let p: Projects = try await get("projects")
        return p.projects
    }

    private struct Activities: Decodable { var activity: [Activity] }
    public func activity(before: Date? = nil, limit: Int = 100) async throws -> [Activity] {
        var q = [URLQueryItem(name: "limit", value: "\(limit)")]
        if let before {
            q.append(.init(name: "before", value: before.addingTimeInterval(0.001).formatted(.iso8601.year().month().day()
                .time(includingFractionalSeconds: true).timeZone(separator: .omitted))))
        }
        let a: Activities = try await get("activity", q)
        return a.activity
    }

    private struct Me: Decodable { var author: Author }
    public func me() async throws -> Author {
        let m: Me = try await get("me")
        return m.author
    }

    private struct Link: Decodable { var url: URL }
    /// A one-time link that signs a browser in and lands on `path`.
    public func signInLink(path: String = "/") async throws -> URL {
        let d = try await data("POST", "auth/link", query: [.init(name: "next", value: path)])
        return try decode(Link.self, d).url
    }

    // MARK: Sync

    /// Nil from a server that doesn't know it yet.
    public func sync() async throws -> SyncState? {
        do { return try await get("sync") } catch APIError.notFound { return nil }
    }

    public func syncNow() async throws -> SyncState { try decode(SyncState.self, await data("POST", "sync")) }
    public func downloadAgain() async throws -> SyncState { try decode(SyncState.self, await data("POST", "sync/download")) }
    /// Brings back a to-do that was deleted on another device.
    public func restore(change id: String) async throws -> Item {
        try decode(Item.self, await data("POST", "sync/changes/\(escape(id))/restore"))
    }
    public func retry(change id: String) async throws -> SyncState {
        try decode(SyncState.self, await data("POST", "sync/changes/\(escape(id))/retry"))
    }
    public func discard(change id: String) async throws -> SyncState {
        try decode(SyncState.self, await data("POST", "sync/changes/\(escape(id))/discard"))
    }

    // MARK: Live updates

    public enum LiveEvent: Sendable, Equatable {
        case connected
        case change(ChangeEvent)
    }

    /// GET /events, until the connection ends (the stream then finishes or
    /// throws; the caller connects again).
    public func events() -> AsyncThrowingStream<LiveEvent, Error> {
        AsyncThrowingStream { out in
            let task = Task {
                do {
                    let (bytes, response) = try await streaming.bytes(for: request("GET", "events"))
                    guard let http = response as? HTTPURLResponse, http.statusCode == 200 else {
                        let code = (response as? HTTPURLResponse)?.statusCode ?? 0
                        throw code == 401 ? APIError.signedOut : APIError.unreachable("The server answered \(code).")
                    }
                    out.yield(.connected)
                    var parser = SSEParser()
                    for try await byte in bytes {
                        guard let e = parser.feed(byte), e.name == "change" else { continue }
                        let change = try? TodoJSON.decoder.decode(ChangeEvent.self, from: Data(e.data.utf8))
                        out.yield(.change(change ?? ChangeEvent(type: "unknown", itemId: nil)))
                    }
                    out.finish()
                } catch {
                    out.finish(throwing: error)
                }
            }
            out.onTermination = { _ in task.cancel() }
        }
    }

    // MARK: Requests

    private func escape(_ part: String) -> String {
        part.addingPercentEncoding(withAllowedCharacters: .alphanumerics.union(.init(charactersIn: "_-"))) ?? part
    }

    private func request(_ method: String, _ path: String, query: [URLQueryItem] = [], body: Data? = nil) -> URLRequest {
        var parts = URLComponents(string: endpoint.baseURL.absoluteString + "/api/v1/" + path)!
        if !query.isEmpty {
            parts.queryItems = query
            // URLComponents leaves "+" alone, but servers read it as a space.
            parts.percentEncodedQuery = parts.percentEncodedQuery?.replacingOccurrences(of: "+", with: "%2B")
        }
        var r = URLRequest(url: parts.url!)
        r.httpMethod = method
        r.setValue("Bearer \(endpoint.token)", forHTTPHeaderField: "Authorization")
        if let body {
            r.httpBody = body
            r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        return r
    }

    private func get<T: Decodable>(_ path: String, _ query: [URLQueryItem] = []) async throws -> T {
        try decode(T.self, await data("GET", path, query: query))
    }

    private func send<T: Decodable>(_ method: String, _ path: String, _ body: some Encodable) async throws -> T {
        try decode(T.self, await data(method, path, body: TodoJSON.encoder.encode(body)))
    }

    private func decode<T: Decodable>(_ type: T.Type, _ d: Data) throws -> T {
        do { return try TodoJSON.decoder.decode(type, from: d) } catch {
            throw APIError.unreachable("The server sent an answer this app doesn't understand.")
        }
    }

    private struct ErrorBody: Decodable {
        struct Inner: Decodable { var code: String; var field: String?; var message: String }
        var error: Inner
    }

    private func data(_ method: String, _ path: String, query: [URLQueryItem] = [], body: Data? = nil) async throws -> Data {
        let d: Data, response: URLResponse
        do {
            (d, response) = try await session.data(for: request(method, path, query: query, body: body))
        } catch let e as URLError where e.code == .cancelled {
            throw CancellationError()
        } catch let e as URLError {
            throw APIError.unreachable(e.localizedDescription)
        }
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        if (200..<300).contains(status) { return d }
        let e = try? TodoJSON.decoder.decode(ErrorBody.self, from: d).error
        switch status {
        case 401: throw APIError.signedOut
        case 404: throw APIError.notFound(e?.message ?? "not found")
        case 503: throw APIError.database(e?.message ?? "the database can't be reached right now")
        case 400..<500: throw APIError.refused(message: e?.message ?? "the server refused this", field: e?.field)
        default: throw APIError.unreachable("The server answered with an error (\(status)).")
        }
    }
}

/// Follows a redirect only on the same host and never down to plain http,
/// so the access token can't be sent somewhere else.
private final class SameHostRedirects: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest) async -> URLRequest? {
        let from = task.originalRequest?.url, to = request.url
        guard let from, let to, from.host == to.host, !(from.scheme == "https" && to.scheme != "https") else { return nil }
        var r = request
        r.setValue(task.originalRequest?.value(forHTTPHeaderField: "Authorization"), forHTTPHeaderField: "Authorization")
        return r
    }
}
