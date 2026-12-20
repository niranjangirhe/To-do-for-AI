import SwiftUI

/// To-do for AI for macOS: lives in the menu bar; the list opens in a window.
@main
struct TodoForAIApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @State private var state = AppState()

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
    /// `open -a "To-do for AI" --args --show-list` opens the list at launch.
    func applicationDidFinishLaunching(_ notification: Notification) {
        if CommandLine.arguments.contains("--show-list") {
            MainActor.assumeIsolated { ListWindowController.shared.show() }
        }
    }

    /// Opening the app again (Finder, Spotlight) while it runs shows the list.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        MainActor.assumeIsolated { ListWindowController.shared.show() }
        return false
    }
}
