import SwiftUI
import TodoCore

/// A question before something that can't be undone, or a message that needs
/// an answer. The app draws it itself, inside the window it belongs to:
/// macOS's own alerts are not used.
struct Confirmation {
    var title: String
    var text = ""
    /// The button that goes ahead. Nil: only a message, with OK.
    var button: String?
    var cancel = "Cancel"
    /// Return goes ahead. Off for what deletes a whole list.
    var returnConfirms = true
    var onCancel: @MainActor () -> Void = {}
    var action: @MainActor () -> Void = {}
}

extension View {
    /// Shows `item` over this view until it is answered.
    func confirms(_ item: Binding<Confirmation?>) -> some View { modifier(ConfirmOverlay(item: item)) }
}

private struct ConfirmOverlay: ViewModifier {
    @Binding var item: Confirmation?

    func body(content: Content) -> some View {
        content
            .disabled(item != nil)
            .accessibilityHidden(item != nil)
            .overlay {
                if let c = item {
                    ZStack {
                        // Clicks don't reach what is behind.
                        Color.black.opacity(0.32).ignoresSafeArea().contentShape(Rectangle()).onTapGesture {}
                        card(c)
                    }
                    .transition(.opacity)
                }
            }
            .animation(.easeOut(duration: 0.12), value: item != nil)
    }

    private func card(_ c: Confirmation) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(c.title).font(.title3.bold()).fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
            if !c.text.isEmpty {
                Text(c.text).foregroundStyle(Theme.secondary).fixedSize(horizontal: false, vertical: true)
            }
            HStack {
                Spacer()
                if let button = c.button {
                    Button(c.cancel) { item = nil; c.onCancel() }.tint(.primary).keyboardShortcut(.cancelAction)
                    let go = Button(button) { item = nil; c.action() }.prominentButton()
                    if c.returnConfirms { go.keyboardShortcut(.defaultAction) } else { go }
                } else {
                    Button("OK") { item = nil }.keyboardShortcut(.defaultAction).prominentButton()
                }
            }
            .controlSize(.large)
            .padding(.top, 8)
        }
        .padding(22)
        .frame(width: 400)
        .background(Theme.detailBackground, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 16, style: .continuous).strokeBorder(Theme.hairline))
        .shadow(color: .black.opacity(0.28), radius: 24, y: 8)
        .padding(20)
        .accessibilityElement(children: .contain)
        .accessibilityAddTraits(.isModal)
        .tint(Theme.accent)
        .onAppear {
            NSAccessibility.post(element: NSApp as Any, notification: .announcementRequested,
                                 userInfo: [.announcement: c.title + ". " + c.text, .priority: NSAccessibilityPriorityLevel.high.rawValue])
        }
    }
}
