import SwiftUI

/// To-do for AI for macOS: lives in the menu bar; the list opens in a window.
@main
struct TodoForAIApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @State private var state = AppState.shared

    var body: some Scene {
        MenuBarExtra {
            MenuContent()
                .environment(state)
        } label: {
            Image(systemName: state.problem == nil ? "checklist" : "exclamationmark.triangle")
        }
    }
}

final class AppDelegate: NSObject, NSApplicationDelegate {
    /// `open -a "To-do for AI" --args --show-list` opens the list at launch
    /// (also --show-settings, --show-setup, --quick-add). The first launch
    /// shows the setup screen.
    func applicationDidFinishLaunching(_ notification: Notification) {
        let args = CommandLine.arguments
        MainActor.assumeIsolated {
            _ = Updater.shared  // starts the scheduled update checks
            if args.contains("--show-setup") || !UserDefaults.standard.bool(forKey: SetupView.shownKey) {
                Windows.shared.showSetup()
            }
            if args.contains("--show-list") { Windows.shared.showList() }
            if args.contains("--show-settings") { Windows.shared.showSettings() }
            if args.contains("--quick-add") { Windows.shared.showQuickAdd() }
        }
    }

    /// Opening the app again (Finder, Spotlight) while it runs shows the list.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        MainActor.assumeIsolated { Windows.shared.showList() }
        return false
    }
}
