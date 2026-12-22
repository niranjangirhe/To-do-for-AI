import AppKit
import Carbon.HIToolbox
import Observation

/// The Quick Add shortcut that works in every app. RegisterEventHotKey is
/// old but needs no permission, unlike watching the keyboard.
@MainActor
@Observable
final class HotKey {
    static let shared = HotKey()

    enum Choice: String, CaseIterable, Identifiable {
        case controlOptionSpace, controlOptionN, optionShiftSpace, off
        var id: Self { self }

        var label: String {
            switch self {
            case .controlOptionSpace: "⌃⌥Space"
            case .controlOptionN: "⌃⌥N"
            case .optionShiftSpace: "⌥⇧Space"
            case .off: "Off"
            }
        }

        fileprivate var code: UInt32 { UInt32(self == .controlOptionN ? kVK_ANSI_N : kVK_Space) }
        fileprivate var modifiers: UInt32 {
            UInt32(self == .optionShiftSpace ? optionKey | shiftKey : controlKey | optionKey)
        }
    }

    private(set) var choice: Choice
    /// Why the chosen shortcut may not work; nil when all is well.
    private(set) var problem: String?
    /// The shortcut in use now, for the menus.
    var active: Choice? { ref == nil ? nil : choice }

    private var ref: EventHotKeyRef?
    @ObservationIgnored private var handler: EventHandlerRef?
    private static let key = "quickAddShortcut"

    private init() {
        // A side-by-side copy would answer the installed app's shortcut.
        choice = UserDefaults.standard.string(forKey: Self.key).flatMap(Choice.init) ?? (Instance.isSideBySide ? .off : .controlOptionSpace)
    }

    func start() {
        var type = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
        InstallEventHandler(GetApplicationEventTarget(), { _, _, _ in
            Task { @MainActor in QuickAdd.shared.toggle() }
            return noErr
        }, 1, &type, nil, &handler)
        register()
    }

    func choose(_ c: Choice) {
        choice = c
        UserDefaults.standard.set(c.rawValue, forKey: Self.key)
        register()
    }

    private func register() {
        if let ref { UnregisterEventHotKey(ref) }
        ref = nil
        problem = nil
        guard choice != .off else { return }
        var new: EventHotKeyRef?
        let id = EventHotKeyID(signature: OSType(0x5444_4149), id: 1)  // "TDAI"
        let status = RegisterEventHotKey(choice.code, choice.modifiers, id, GetApplicationEventTarget(), 0, &new)
        if status == noErr, let new {
            ref = new
            if usedBySystem(choice) {
                problem = "macOS also uses \(choice.label), usually to switch keyboard languages. If Quick Add doesn’t open, choose another one."
            }
        } else {
            problem = "Another app already uses \(choice.label). Choose another one."
        }
    }

    /// One of the shortcuts turned on in System Settings > Keyboard.
    private func usedBySystem(_ c: Choice) -> Bool {
        var list: Unmanaged<CFArray>?
        guard CopySymbolicHotKeys(&list) == noErr, let all = list?.takeRetainedValue() as? [[String: Any]] else { return false }
        return all.contains {
            ($0[kHISymbolicHotKeyEnabled as String] as? Bool) == true
                && ($0[kHISymbolicHotKeyCode as String] as? Int) == Int(c.code)
                && ($0[kHISymbolicHotKeyModifiers as String] as? Int) == Int(c.modifiers)
        }
    }
}
