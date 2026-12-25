import AppKit
import Observation
import ServiceManagement
import TodoCore

/// Opens the app in the menu bar when the user logs in, without a window
/// (docs/MAC-APP-PLAN.md D2). System Settings › Login Items lists it. The
/// server has a login item of its own (ServerService) and starts without this.
@MainActor
@Observable
final class LoginItem {
    static let shared = LoginItem()

    private(set) var state: OpenAtLogin.State = .off
    /// Why the last click in Settings didn't work.
    private(set) var problem: String?

    @ObservationIgnored private static let decidedKey = "openAtLoginDecided"

    private init() {}

    /// Only the installed app: a test copy, a build folder or the disk image
    /// must not take the login item over.
    static var isAvailable: Bool { !Instance.isSideBySide && Installation.isInstalled }

    /// macOS opened the app because the user logged in. Only right during
    /// applicationDidFinishLaunching, while the launch event is current.
    static var openedApp: Bool {
        let event = NSAppleEventManager.shared().currentAppleEvent
        return OpenAtLogin.isLogin(event: event?.eventID,
                                   propertyData: event?.paramDescriptor(forKeyword: keyAEPropData)?.enumCodeValue)
    }

    /// At launch: turns it on the first time, and otherwise leaves the
    /// user's choice alone.
    func match() {
        // macOS would also open the app again after a restart because it was
        // running ("Reopen windows when logging back in"), with this off too.
        NSApp.disableRelaunchOnLogin()
        guard Self.isAvailable else { return }
        let defaults = UserDefaults.standard
        let before = defaults.bool(forKey: Self.decidedKey)
        check()
        if OpenAtLogin.shouldRegister(decidedBefore: before, state: state) {
            do { try SMAppService.mainApp.register() } catch { NSLog("Open at login: %@", error.localizedDescription) }
            check()
        }
        if OpenAtLogin.isDecided(before: before, state: state) { defaults.set(true, forKey: Self.decidedKey) }
    }

    /// The user may change it in System Settings at any time.
    func check() {
        guard Self.isAvailable else { return }
        let now: OpenAtLogin.State = switch SMAppService.mainApp.status {
        case .enabled: .on
        case .requiresApproval: .blocked
        default: .off  // .notFound too: that is what a new app gets
        }
        if state != now { state = now }
        if now == .on { problem = nil }
    }

    /// The user's choice in Settings. When System Settings blocks it, only
    /// the user can allow it, so that opens.
    func set(_ on: Bool) async {
        guard Self.isAvailable else { return }
        problem = nil
        do {
            if on { try SMAppService.mainApp.register() } else { try await SMAppService.mainApp.unregister() }
        } catch {
            problem = "Couldn't change it: \(error.localizedDescription)"
        }
        check()
        UserDefaults.standard.set(true, forKey: Self.decidedKey)
        if on, state == .blocked {
            problem = nil  // the page says what to do
            ServerService.openLoginItemsSettings()
        } else if (state == .on) == on {
            problem = nil
        }
    }

    /// For uninstalling: nothing stays behind, and the app starts over with
    /// the default if it is kept or installed again.
    func remove() async throws {
        guard !Instance.isSideBySide else { return }
        UserDefaults.standard.removeObject(forKey: Self.decidedKey)
        let status = SMAppService.mainApp.status
        guard status == .enabled || status == .requiresApproval else { return }
        try await SMAppService.mainApp.unregister()
        check()
    }
}
