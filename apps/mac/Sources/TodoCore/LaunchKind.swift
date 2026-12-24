import Foundation

/// Tells a first launch, a reinstall and an ordinary launch (also the one
/// after an update) apart.
///
/// Dragging the app to the Trash leaves its settings and the list behind, so
/// "was here before" alone says nothing. What a new copy of the app does have
/// is a new folder on disk: its file number and creation date differ. An
/// update makes a new folder too, but then the updater says so first. A newer
/// version dragged over the old one can't be told from a reinstall; asking
/// is harmless then, because nothing is deleted without an answer. The same
/// goes for the first launch after 0.5, which left no trace of its copy.
public enum LaunchKind: Equatable, Sendable {
    /// Never set up on this Mac.
    case first
    /// Installed again, and a list from before is still there: ask about it.
    case reinstalled
    case ordinary

    /// - Parameters:
    ///   - setupShown: setup was finished once, by this app's settings.
    ///   - hadData: the data folder was there before this launch.
    ///   - recorded: the copy of the app that ran last. Nil: that was before
    ///     0.6, which wrote nothing down, so it counts as another copy.
    ///   - current: this copy; nil if unknown.
    ///   - updating: the updater was about to replace the app.
    ///   - isInstalled: in an Applications folder, not a download or a build.
    public static func decide(setupShown: Bool, hadData: Bool, recorded: String?, current: String?,
                              updating: Bool, isInstalled: Bool) -> LaunchKind {
        guard setupShown else { return hadData ? .reinstalled : .first }
        guard hadData, isInstalled, !updating, let current, recorded != current else { return .ordinary }
        return .reinstalled
    }

    /// Names one copy of the app on disk: a copy made later has another
    /// file number or date, even of the same version.
    public static func copyID(of bundle: URL) -> String? {
        guard let a = try? FileManager.default.attributesOfItem(atPath: bundle.path),
              let number = a[.systemFileNumber] as? Int else { return nil }
        let made = (a[.creationDate] as? Date)?.timeIntervalSince1970 ?? 0
        return "\(number)-\(Int(made))"
    }
}
