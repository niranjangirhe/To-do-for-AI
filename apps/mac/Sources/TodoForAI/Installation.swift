import Foundation
import TodoCore

/// Whether this launch follows a reinstall (see LaunchKind).
@MainActor
enum Installation {
    private static let copyKey = "installedCopy"
    private static let updatingKey = "updateBeingInstalled"

    /// Where `todo` keeps its data, before the first `todo status` tells.
    private static var dataFolder: URL {
        if let home = ProcessInfo.processInfo.environment["TODO_FOR_AI_HOME"], !home.isEmpty { return URL(fileURLWithPath: home) }
        return FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("todo-for-ai")
    }

    /// Call once at launch, before `todo` runs: it makes the data folder.
    static func check() -> LaunchKind {
        let defaults = UserDefaults.standard
        #if DEBUG
        // A test copy shares the real app's settings, so it is told instead.
        if Instance.isSideBySide { return CommandLine.arguments.contains("--as-reinstall") ? .reinstalled : .ordinary }
        #else
        if Instance.isSideBySide { return .ordinary }
        #endif
        let folder = Bundle.main.bundleURL.deletingLastPathComponent().standardizedFileURL.path
        let kind = LaunchKind.decide(
            setupShown: defaults.bool(forKey: SetupView.shownKey),
            hadData: FileManager.default.fileExists(atPath: dataFolder.appendingPathComponent("config.toml").path),
            recorded: defaults.string(forKey: copyKey), current: LaunchKind.copyID(of: Bundle.main.bundleURL),
            updating: defaults.bool(forKey: updatingKey),
            isInstalled: folder == "/Applications" || folder == NSHomeDirectory() + "/Applications")
        // Until the question is answered, the next launch asks again.
        if kind != .reinstalled { remember() }
        return kind
    }

    /// This copy is known from now on.
    static func remember() {
        guard !Instance.isSideBySide else { return }
        UserDefaults.standard.set(LaunchKind.copyID(of: Bundle.main.bundleURL), forKey: copyKey)
        UserDefaults.standard.removeObject(forKey: updatingKey)
    }

    /// The updater is about to replace the app: the new copy isn't a reinstall.
    static func updateStarts() { UserDefaults.standard.set(true, forKey: updatingKey) }
}
