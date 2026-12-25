import Sparkle

/// Sparkle updates (docs/MAC-APP-PLAN.md D8). The feed is appcast.xml on the
/// project's GitHub Pages site (SUFeedURL in Info.plist); each update is
/// signed with the EdDSA key whose public half is SUPublicEDKey.
///
/// After an update the app relaunches with a new code signature, and
/// ServerService registers the server again (see its fingerprint).
@MainActor
final class Updater: NSObject, SPUUpdaterDelegate, SPUStandardUserDriverDelegate {
    static let shared = Updater()

    /// Nil when not running from a built .app (e.g. `swift run`), which has
    /// no feed URL or key, and for a side-by-side copy.
    private var controller: SPUStandardUpdaterController?

    private override init() {
        super.init()
        if !Instance.isSideBySide, Bundle.main.object(forInfoDictionaryKey: "SUFeedURL") != nil {
            controller = SPUStandardUpdaterController(startingUpdater: false, updaterDelegate: self, userDriverDelegate: self)
        } else {
            controller = nil
        }
    }

    // Both ways an update gets installed: now, or when the app quits.
    // Installation then knows that the new copy isn't a reinstall.
    nonisolated func updater(_ updater: SPUUpdater, willInstallUpdate item: SUAppcastItem) {
        MainActor.assumeIsolated { Installation.updateStarts() }
    }
    nonisolated func updater(_ updater: SPUUpdater, willInstallUpdateOnQuit item: SUAppcastItem,
                             immediateInstallationBlock immediateInstallHandler: @escaping () -> Void) -> Bool {
        MainActor.assumeIsolated { Installation.updateStarts() }
        return false  // Sparkle goes on as usual
    }

    var isAvailable: Bool { controller != nil }

    private var started = false

    /// Starts the scheduled checks. After logging in only a minute later:
    /// the network may not be there yet, and a failed check waits a day.
    func start(atLogin: Bool) {
        guard atLogin else { return startNow() }
        Task {
            try? await Task.sleep(for: .seconds(60))
            startNow()
        }
    }

    private func startNow() {
        guard !started, let controller else { return }
        started = true
        controller.startUpdater()
    }

    // Sparkle puts an update it finds right after its start in front of
    // whatever the user does. Started without a window, as at login, the app
    // keeps it until its window is opened.

    private var hasWaitingUpdate = false

    nonisolated var supportsGentleScheduledUpdateReminders: Bool { true }
    nonisolated func standardUserDriverShouldHandleShowingScheduledUpdate(_ update: SUAppcastItem, andInImmediateFocus immediateFocus: Bool) -> Bool {
        MainActor.assumeIsolated { !immediateFocus || Windows.shared.hasWindow }
    }
    nonisolated func standardUserDriverWillHandleShowingUpdate(_ handleShowingUpdate: Bool, forUpdate update: SUAppcastItem,
                                                               state: SPUUserUpdateState) {
        MainActor.assumeIsolated { hasWaitingUpdate = !handleShowingUpdate }
    }

    /// The app got its window: now is the time for the question.
    func windowOpened() {
        guard hasWaitingUpdate else { return }
        hasWaitingUpdate = false
        checkForUpdates()  // brings up the one already found
    }

    func checkForUpdates() {
        startNow()
        controller?.checkForUpdates(nil)
    }

    /// Daily background checks; Sparkle asks the user once on the second
    /// launch, and this setting follows their answer.
    var checksAutomatically: Bool {
        get { controller?.updater.automaticallyChecksForUpdates ?? false }
        set { controller?.updater.automaticallyChecksForUpdates = newValue }
    }
}
