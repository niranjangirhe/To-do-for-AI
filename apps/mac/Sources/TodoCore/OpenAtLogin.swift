import Foundation

/// The rules for opening the app when the user logs in (LoginItem in the
/// app). On by default, but only the user can turn it on again after it was
/// turned off, here or in System Settings.
public enum OpenAtLogin {
    /// What macOS says about the app's login item.
    public enum State: Equatable, Sendable {
        case on
        /// Registered, but switched off in System Settings. Only the user
        /// can lift that, there.
        case blocked
        case off
    }

    /// At launch: whether to register the login item. The first time, yes.
    /// After that a missing one was removed on purpose.
    public static func shouldRegister(decidedBefore: Bool, state: State) -> Bool {
        !decidedBefore && state == .off
    }

    /// At launch: whether the default was applied, so that it isn't again.
    /// Not when registering failed: the next launch tries once more.
    public static func isDecided(before: Bool, state: State) -> Bool {
        before || state != .off
    }

    /// Whether the Apple event that opened the app came from logging in:
    /// 'oapp' with 'lgit' as its property data (AERegistry.h).
    public static func isLogin(event: UInt32?, propertyData: UInt32?) -> Bool {
        event == fourCharCode("oapp") && propertyData == fourCharCode("lgit")
    }

    static func fourCharCode(_ s: String) -> UInt32 {
        s.utf8.reduce(0) { $0 << 8 | UInt32($1) }
    }
}
