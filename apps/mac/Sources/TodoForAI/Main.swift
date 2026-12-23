import AppKit

/// To-do for AI for macOS: lives in the menu bar; the list opens in a
/// window. The app's menus, status item and windows are AppKit's, with
/// SwiftUI inside, so that nothing opens by itself at launch.
@main
enum Main {
    @MainActor static let delegate = AppDelegate()

    @MainActor
    static func main() {
        let app = NSApplication.shared
        app.delegate = delegate
        app.setActivationPolicy(.accessory)
        app.run()
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    func applicationWillFinishLaunching(_ notification: Notification) {
        MainMenu.shared.install()
        Notifier.shared.start()  // before launch ends, for a reply that opened the app
    }

    /// `open -a "To-do for AI" --args --show-list` opens the list at launch
    /// (also --show-settings, --show-setup, --quick-add). The first launch
    /// shows the setup screen.
    func applicationDidFinishLaunching(_ notification: Notification) {
        let args = CommandLine.arguments
        _ = Updater.shared  // starts the scheduled update checks
        AppState.shared.start()
        StatusItem.shared.install()
        HotKey.shared.start()
        let firstLaunch = !UserDefaults.standard.bool(forKey: SetupView.shownKey) && !Instance.isSideBySide
        if args.contains("--show-list") { Windows.shared.showList() }
        if args.contains("--show-setup") || firstLaunch { Windows.shared.showSetup() }
        if args.contains("--show-settings") { Windows.shared.showSettings() }
        if args.contains("--quick-add") { QuickAdd.shared.show() }
        #if DEBUG
        DebugDriver.shared.start()
        #endif
    }

    /// Opening the app again (Finder, Spotlight) while it runs shows its window.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        Windows.shared.showMain()
        return false
    }

    /// Changes made on another device to a shared online database raise no
    /// event here, so look again when the app comes to the front.
    func applicationDidBecomeActive(_ notification: Notification) {
        ListStore.shared.refresh()
    }

    func applicationSupportsSecureRestorableState(_ app: NSApplication) -> Bool { true }
}
