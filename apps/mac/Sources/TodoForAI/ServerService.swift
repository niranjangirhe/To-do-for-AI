import Foundation
import Security
import ServiceManagement

/// The launchd agent that runs the local server (docs/MAC-APP-PLAN.md D2):
/// Contents/Library/LaunchAgents/ai.todo-for-ai.server.plist, registered
/// with SMAppService. Once registered it runs at login without the app, and
/// launchd restarts it if it crashes.
@MainActor
enum ServerService {
    static let plistName = "ai.todo-for-ai.server.plist"

    enum State: Equatable {
        case on
        case needsApproval  // turned off in System Settings > Login Items
        case off
        case unavailable    // not running from a built .app (e.g. `swift run`), or side by side
    }

    private static var plistURL: URL {
        Bundle.main.bundleURL.appendingPathComponent("Contents/Library/LaunchAgents/\(plistName)")
    }

    private static var agent: SMAppService { .agent(plistName: plistName) }

    static var state: State {
        // The service always serves the default data folder.
        guard !Instance.isSideBySide else { return .unavailable }
        guard FileManager.default.fileExists(atPath: plistURL.path) else { return .unavailable }
        switch agent.status {
        case .enabled: return .on
        case .requiresApproval: return .needsApproval
        default: return .off
        }
    }

    /// Registers the agent; launchd starts the server right away (RunAtLoad).
    static func register() throws {
        guard state != .unavailable else { return }
        try agent.register()
        UserDefaults.standard.set(fingerprint, forKey: fingerprintKey)
    }

    /// Unregisters the agent; launchd stops the server it runs.
    static func unregister() async throws {
        guard state == .on || state == .needsApproval else { return }
        try await agent.unregister()
        UserDefaults.standard.removeObject(forKey: fingerprintKey)
    }

    // A registration is tied to the code signature of the app that made it.
    // After a rebuild or an update (new signature) launchd refuses to start
    // the old one ("needs LWCR update", exit 78) while SMAppService still
    // reports it enabled, so the app registers it again.

    private static let fingerprintKey = "serviceFingerprint"

    /// The app's path and code directory hash: changes whenever the app is
    /// moved, rebuilt or updated.
    private static var fingerprint: String {
        var hash = "unsigned"
        var code: SecStaticCode?
        var info: CFDictionary?
        if SecStaticCodeCreateWithPath(Bundle.main.bundleURL as CFURL, [], &code) == errSecSuccess,
           let code,
           SecCodeCopySigningInformation(code, [], &info) == errSecSuccess,
           let dict = info as? [String: Any],
           let unique = dict[kSecCodeInfoUnique as String] as? Data {
            hash = unique.map { String(format: "%02x", $0) }.joined()
        }
        return "\(Bundle.main.bundleURL.path)#\(hash)"
    }

    /// Registered by another build of the app (or before fingerprints were
    /// recorded).
    static var isStale: Bool {
        state == .on && UserDefaults.standard.string(forKey: fingerprintKey) != fingerprint
    }

    static func openLoginItemsSettings() {
        guard !Instance.isSideBySide else { return }
        SMAppService.openSystemSettingsLoginItems()
    }
}
