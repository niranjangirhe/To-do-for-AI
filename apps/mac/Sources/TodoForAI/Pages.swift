import Observation
import TodoCore

/// What the main window shows. Settings and setup are pages of it, not
/// windows of their own, so they can't get lost behind the list.
@MainActor
@Observable
final class Pages {
    static let shared = Pages()

    enum Page { case list, settings, setup }
    enum SetupStep { case welcomeBack, computer, list }

    private(set) var page: Page = .list
    /// Kept here so that a look at Settings doesn't start setup over.
    var setupStep: SetupStep = .computer
    /// The choice that Settings › Your List opens with, if not the one in use.
    var listChoice: ListPlace?
    /// Where leaving Settings goes: the list, or an unfinished setup.
    private var beforeSettings: Page = .list

    func showList() { page = .list }

    func showSettings() {
        if page != .settings { beforeSettings = page }
        page = .settings
    }

    func leaveSettings() {
        if page == .settings { page = beforeSettings }
    }

    func showSetup(welcomeBack: Bool = false) {
        if welcomeBack { setupStep = .welcomeBack; page = .setup; return }
        if page == .settings, beforeSettings == .setup { return leaveSettings() }
        if page != .setup { setupStep = .computer }
        page = .setup
    }
}
