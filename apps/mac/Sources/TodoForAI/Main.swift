import AppKit
import UserNotifications

/// To-do for AI for macOS: lives in the menu bar; the list opens in a
/// window. The app's menus, status item and windows are AppKit's, with
/// SwiftUI inside.
///
/// It starts as an ordinary app: macOS then brings it to the front with its
/// window. As a menu-bar app (LSUIElement) it wasn't made active when opened,
/// so its window could end up behind the others. With no window open it is
/// only in the menu bar (see Windows).
@main
enum Main {
    @MainActor static let delegate = AppDelegate()

    @MainActor
    static func main() {
        let app = NSApplication.shared
        app.delegate = delegate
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
    /// (also --show-settings, --show-setup, --quick-add, --background).
    /// Opening the app always shows a window: setup the first time, the
    /// question about the old list after a reinstall, else the list. Only a
    /// reply to a notification starts it quietly.
    func applicationDidFinishLaunching(_ notification: Notification) {
        let args = CommandLine.arguments
        let kind = Installation.check()  // before `todo` makes the data folder
        _ = Updater.shared  // starts the scheduled update checks
        AppState.shared.start()
        StatusItem.shared.install()
        HotKey.shared.start()
        let forNotification = notification.userInfo?[NSApplication.launchUserNotificationUserInfoKey] != nil
        let asked = args.contains("--show-list") || args.contains("--show-settings") || args.contains("--quick-add")
        if args.contains("--show-list") { Windows.shared.showList() }
        if kind == .reinstalled { Windows.shared.showSetup(welcomeBack: true) }
        else if kind == .first || args.contains("--show-setup") { Windows.shared.showSetup() }
        else if !asked, !forNotification, !args.contains("--background") { Windows.shared.showMain() }
        if args.contains("--show-settings") { Windows.shared.showSettings() }
        if args.contains("--quick-add") { QuickAdd.shared.show() }
        if !Windows.shared.hasWindow { NSApp.setActivationPolicy(.accessory) }  // started quietly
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
