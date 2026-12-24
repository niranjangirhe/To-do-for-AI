import AppKit
import Observation
import TodoCore
import UserNotifications

/// Notifications: only when an agent starts to need the person, with a
/// reply box. Can be turned off in Settings.
@MainActor
@Observable
final class Notifier: NSObject, UNUserNotificationCenterDelegate {
    static let shared = Notifier()

    enum Permission { case unknown, notAsked, allowed, denied, unavailable }

    private(set) var permission: Permission = .unknown
    var isOn: Bool {
        didSet {
            UserDefaults.standard.set(isOn, forKey: Self.key)
            if isOn { Task { await ask() } }
        }
    }

    private static let key = "notifyNeedsYou"
    private static let category = "NEEDS_YOU"

    private override init() {
        isOn = UserDefaults.standard.object(forKey: Self.key) as? Bool ?? true
        super.init()
    }

    /// Nil outside a built .app, where the notification center would crash.
    private var center: UNUserNotificationCenter? {
        Bundle.main.bundleURL.pathExtension == "app" && Bundle.main.bundleIdentifier != nil ? .current() : nil
    }

    func start() {
        guard let center else { permission = .unavailable; return }
        center.delegate = self
        let reply = UNTextInputNotificationAction(identifier: "REPLY", title: "Reply", options: [],
                                                  textInputButtonTitle: "Send", textInputPlaceholder: "Write an answer")
        let open = UNNotificationAction(identifier: "OPEN", title: "Open", options: [.foreground])
        center.setNotificationCategories([UNNotificationCategory(identifier: Self.category, actions: [reply, open], intentIdentifiers: [])])
        Task { await check() }
    }

    func check() async {
        guard let center else { return }
        permission = switch await center.notificationSettings().authorizationStatus {
        case .notDetermined: .notAsked
        case .denied: .denied
        default: .allowed
        }
    }

    /// Asks the first time there is something to notify about, or from
    /// Settings; never at launch.
    @discardableResult
    func ask() async -> Bool {
        guard let center else { return false }
        await check()
        if permission == .notAsked {
            _ = try? await center.requestAuthorization(options: [.alert, .sound])
            await check()
        }
        return permission == .allowed
    }

    func openSystemSettings() {
        let id = Bundle.main.bundleIdentifier ?? ""
        NSWorkspace.shared.open(URL(string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=\(id)")!)
    }

    func needsYou(_ item: ItemSummary, question: Question?) {
        // Already looking at it.
        guard isOn, !(Windows.shared.isListKey && ListStore.shared.phase == .ready) else { return }
        let c = UNMutableNotificationContent()
        c.title = question.map { $0.isAsked ? "\($0.asker) is asking" : $0.text } ?? "A to-do needs you"
        c.body = question.map { $0.isAsked ? "\(item.title): \($0.text)" : item.title } ?? item.title
        c.sound = .default
        c.categoryIdentifier = Self.category
        // The reply answers this question, not whichever is first by then.
        c.userInfo = ["item": item.id, "question": question?.id ?? ""]
        post(c, id: question?.id ?? item.id)
    }

    private func post(_ content: UNMutableNotificationContent, id: String) {
        Task {
            guard await ask(), let center else { return }
            try? await center.add(UNNotificationRequest(identifier: id, content: content, trigger: nil))
        }
    }

    // MARK: UNUserNotificationCenterDelegate

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter,
                                            willPresent notification: UNNotification) async -> UNNotificationPresentationOptions {
        [.banner, .list, .sound]
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter,
                                            didReceive response: UNNotificationResponse) async {
        let info = response.notification.request.content.userInfo
        guard let id = info["item"] as? String else { return }
        let question = (info["question"] as? String).flatMap { $0.isEmpty ? nil : $0 }
        let text = (response as? UNTextInputNotificationResponse)?.userText
        await handle(id, question: question, action: response.actionIdentifier, text: text)
    }

    private func handle(_ id: String, question: String?, action: String, text: String?) async {
        if action == "REPLY", let text, !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            if await ListStore.shared.answer(id, question: question, text) { return }
            // The answer stays in the to-do's reply box.
            let c = UNMutableNotificationContent()
            c.title = "Your answer wasn’t saved"
            // A question closed meanwhile has no reply box any more.
            let hasBox = question.flatMap { ListStore.shared.isOpen(question: $0, of: id) } ?? true
            c.body = hasBox ? "It is still in the reply box. Open the to-do to send it again."
                : "The question was closed meanwhile. You wrote: \(text)"
            c.userInfo = ["item": id]
            post(c, id: id + "-failed")
        } else if action != UNNotificationDismissActionIdentifier {
            Windows.shared.showList(selecting: id)
        }
    }
}
