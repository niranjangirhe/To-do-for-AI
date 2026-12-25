import Observation
import TodoCore

/// Moving the list to another place: test it, ask, switch, and bring the
/// to-dos along. Used by Settings › Your List and by setup.
@MainActor
@Observable
final class ListMover {
    enum Outcome {
        case good(String)
        case bad(DatabaseProblem)
    }

    var target = DatabaseTarget()
    /// A move that was tested and waits for a yes.
    var confirm: Move?
    /// How the last test or failed move went.
    var result: Outcome?
    /// How the last move went; stays until something else is chosen.
    var moved: Outcome?
    private(set) var working = false
    private(set) var copying = false

    private var state: AppState { .shared }

    /// The user's list that isn't in use: on this Mac, or online if one was
    /// used before.
    static func other(_ state: AppState) -> ListPlace? {
        switch state.place {
        case .online: .thisMac
        case .thisMac: state.status?.onlineAddress == nil ? nil : .online
        }
    }

    /// Tests a place and says how it went. Returns the number of to-dos
    /// there, or nil if it can't be used.
    func test(_ place: ListPlace) async -> Move? {
        working = true
        defer { working = false }
        switch await state.testDatabase(place, place == .online ? target : nil) {
        case .success(let a):
            let n = a.items ?? 0
            if place == .online {
                result = .good(n == 0 ? "Connected. This database has no to-dos yet." : "Connected. This database already has \(Wording.toDos(n)).")
            }
            return Move(to: place, items: n, provider: a.provider, upgrade: a.upgrade ?? false)
        case .failure(let p):
            result = .bad(p)
            return nil
        }
    }

    /// Tests a place, counts what could come along, and asks.
    func ask(_ place: ListPlace) async {
        confirm = await prepare(place)
    }

    /// For setup: asks only if the list in use has to-dos, or can't be read,
    /// so that none are left behind silently, or if other devices with an
    /// older version would lose the new list.
    func askIfNeeded(_ place: ListPlace) async {
        guard let move = await prepare(place) else { return }
        if !move.upgrade, case .success(let a) = move.new, (a.items ?? 0) + (a.skipped ?? 0) == 0 {
            guard await go(move, bring: false) else { return }
            let n = move.items ?? 0
            moved = .good(n == 0 ? "This is a new list, with no to-dos yet." : "This list already has \(Wording.toDos(n)).")
        } else {
            confirm = move
        }
    }

    private func prepare(_ place: ListPlace) async -> Move? {
        moved = nil
        // One after the other: both may start the database on this Mac.
        guard var move = await test(place) else { return nil }
        // The same place with another address: nothing comes along.
        guard place != state.place else { return move }
        working = true
        move.new = await state.countNew(for: place, place == .online ? target : nil)
        working = false
        return move
    }

    /// Returns whether the list was switched.
    @discardableResult
    func go(_ move: Move, bring: Bool, leaveUnsent: Bool = false) async -> Bool {
        working = true
        moved = nil
        defer { working = false }
        switch await state.useDatabase(move.to, move.to == .online ? target : nil, leaveUnsent: leaveUnsent, upgrade: move.upgrade) {
        case .success:
            target = DatabaseTarget(address: state.status?.onlineAddress ?? "")
            result = nil
            if bring { await copyAlong() } else { moved = .good("Switched. Nothing was copied.") }
            return true
        case .failure(let p) where p.isUnsent:
            result = nil
            return await withCheckedContinuation { done in
                unsentAnswer = done
                Sheets.shared.mainQuestion = Confirmation(
                    title: "Switch without syncing?", text: p.message, button: "Switch Anyway", returnConfirms: false,
                    onCancel: { self.answerUnsent(false) },
                    action: { Task { self.answerUnsent(await self.go(move, bring: bring, leaveUnsent: true)) } })
            }
        case .failure(let p):
            result = .bad(p)
            return false
        }
    }

    @ObservationIgnored private var unsentAnswer: CheckedContinuation<Bool, Never>?
    private func answerUnsent(_ switched: Bool) {
        unsentAnswer?.resume(returning: switched)
        unsentAnswer = nil
    }

    /// After a move: brings the to-dos that the list in use doesn't have yet.
    func copyAlong() async {
        guard let from = Self.other(state) else { return }
        copying = true
        defer { copying = false }
        switch await state.copyList(from: from, dryRun: false) {
        case .success(let a): moved = .good("Switched, and copied \(Wording.toDos(a.items ?? 0)).")
        case .failure(let p): moved = .bad(p)
        }
    }
}
