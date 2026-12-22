import Foundation

/// What changed between two versions of an agent's notes, line by line.
public struct DiffLine: Sendable, Equatable {
    public enum Kind: Sendable { case same, added, removed }
    public var kind: Kind
    public var text: String

    public static func between(_ old: String, _ new: String) -> [DiffLine] {
        let a = old.isEmpty ? [] : old.components(separatedBy: "\n")
        let b = new.isEmpty ? [] : new.components(separatedBy: "\n")
        var removed: Set<Int> = [], added: Set<Int> = []
        for change in b.difference(from: a) {
            switch change {
            case .remove(let offset, _, _): removed.insert(offset)
            case .insert(let offset, _, _): added.insert(offset)
            }
        }
        var out: [DiffLine] = []
        var i = 0, j = 0
        while i < a.count || j < b.count {
            if i < a.count, removed.contains(i) {
                out.append(.init(kind: .removed, text: a[i])); i += 1
            } else if j < b.count, added.contains(j) {
                out.append(.init(kind: .added, text: b[j])); j += 1
            } else {
                guard j < b.count else { break }
                out.append(.init(kind: .same, text: b[j])); i += 1; j += 1
            }
        }
        return out
    }
}
