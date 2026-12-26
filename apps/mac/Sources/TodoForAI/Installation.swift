import Foundation
import TodoCore

/// Whether this launch follows a reinstall (see LaunchKind).
@MainActor
enum Installation {
    private static let copyKey = "installedCopy"
    private static let updatingKey = "updateBeingInstalled"

    /// Where `todo` keeps its data, before the first `todo status` tells.
    private static var dataFolder: URL {
        if Instance.isSideBySide { return URL(fileURLWithPath: Instance.home) }
        let support = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        let folder = support.appendingPathComponent("fetchup")
        // Its name before 0.6; the server moves it (internal/config/config.go).
        let old = support.appendingPathComponent("todo-for-ai")
        let exists = FileManager.default.fileExists(atPath:)
        return !exists(folder.path) && exists(old.path) ? old : folder
    }

    /// In an Applications folder, not a download, a disk image or a build.
    static var isInstalled: Bool {
        let app = Bundle.main.bundleURL
        let folder = app.deletingLastPathComponent().standardizedFileURL.path
        return app.pathExtension == "app" && (folder == "/Applications" || folder == NSHomeDirectory() + "/Applications")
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
        let kind = LaunchKind.decide(
            setupShown: defaults.bool(forKey: SetupView.shownKey),
            hadData: FileManager.default.fileExists(atPath: dataFolder.appendingPathComponent("config.toml").path),
            recorded: defaults.string(forKey: copyKey), current: LaunchKind.copyID(of: Bundle.main.bundleURL),
            updating: defaults.bool(forKey: updatingKey),
            isInstalled: isInstalled)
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
