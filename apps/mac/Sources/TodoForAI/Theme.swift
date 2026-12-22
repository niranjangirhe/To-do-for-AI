import AppKit
import SwiftUI
import TodoCore

/// The design's colours, each for light and dark (docs/UI-DESIGN.md).
enum Theme {
    static let accent = dynamic(0x26744A, 0x2A7D50)
    /// Accent-coloured text and small buttons, readable on the window.
    static let link = dynamic(0x1F6A43, 0x86D9AB)
    static let needs = dynamic(0x944C00, 0xFFB866)
    static let running = dynamic(0x1B5FA3, 0x85BFFF)
    static let secondary = dynamic(0x5C5C62, 0xB4B7B5)
    static let done = link
    static let ring = dynamic(0x8B8B91, 0x8F9391)
    static let listBackground = dynamic(0xF7F8F7, 0x262827)
    static let detailBackground = dynamic(0xFFFFFF, 0x1F2120)
    static let askBackground = dynamic(0xFFF3E2, 0x3A2E1E)
    static let askBorder = Color(nsColor: NSColor(name: nil) { a in
        a.isDark ? hex(0xFFB866, 0.32) : hex(0x944C00, 0.22)
    })
    static let field = dynamic(0xFFFFFF, 0x191B1A)
    static let raised = Color(nsColor: NSColor(name: nil) { a in
        a.isDark ? NSColor(white: 1, alpha: 0.10) : NSColor(white: 1, alpha: 0.72)
    })
    static let hairline = Color(nsColor: NSColor(name: nil) { a in
        a.isDark ? NSColor(white: 1, alpha: 0.13) : NSColor(white: 0, alpha: 0.10)
    })
    static let toast = Color(nsColor: NSColor(name: nil) { a in a.isDark ? hex(0xECF0EE, 0.96) : hex(0x282A29, 0.94) })
    static let toastText = dynamic(0xFFFFFF, 0x1D1D1F)
    static let toastAction = dynamic(0x9BE3BB, 0x1F6A43)

    static let accentNS = NSColor(name: nil) { a in a.isDark ? hex(0x2A7D50) : hex(0x26744A) }
    static let copyNS = hex(0x1B5FA3)

    static func color(_ g: ItemGroup) -> Color {
        switch g {
        case .needs: needs
        case .running: running
        case .ready: secondary
        case .done: done
        }
    }

    static func symbol(_ g: ItemGroup) -> String {
        switch g {
        case .needs: "exclamationmark.bubble"
        case .running: "play.circle"
        case .ready: "circle"
        case .done: "checkmark.circle"
        }
    }

    private static func dynamic(_ light: UInt32, _ dark: UInt32) -> Color {
        Color(nsColor: NSColor(name: nil) { a in a.isDark ? hex(dark) : hex(light) })
    }

    private static func hex(_ v: UInt32, _ alpha: CGFloat = 1) -> NSColor {
        NSColor(srgbRed: CGFloat(v >> 16 & 0xFF) / 255, green: CGFloat(v >> 8 & 0xFF) / 255,
                blue: CGFloat(v & 0xFF) / 255, alpha: alpha)
    }
}

extension NSAppearance {
    var isDark: Bool { bestMatch(from: [.aqua, .darkAqua]) == .darkAqua }
}

// MARK: Liquid Glass on macOS 26, system materials before it

extension View {
    /// A floating panel's surface (menu-bar panel, Quick Add).
    @ViewBuilder
    func panelSurface(cornerRadius: CGFloat) -> some View {
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        if #available(macOS 26, *) {
            glassEffect(.regular, in: shape)
        } else {
            background(BehindWindowMaterial().clipShape(shape))
                .overlay(shape.strokeBorder(Theme.hairline))
        }
    }

    /// The main green button.
    func prominentButton() -> some View { modifier(ProminentButton()) }

    /// A secondary button or menu shaped like the drawn chips.
    @ViewBuilder
    func chip() -> some View {
        if #available(macOS 26, *) {
            buttonStyle(.glass).tint(nil as Color?)
        } else {
            buttonStyle(.bordered).tint(nil as Color?)
        }
    }

    @ViewBuilder
    func softScrollEdges() -> some View {
        if #available(macOS 26, *) { scrollEdgeEffectStyle(.soft, for: .top) } else { self }
    }
}

private struct ProminentButton: ViewModifier {
    func body(content: Content) -> some View {
        if #available(macOS 26, *) {
            content.buttonStyle(WhiteLabel(style: .glassProminent)).buttonBorderShape(.capsule).tint(Theme.accent)
        } else {
            content.buttonStyle(.borderedProminent).tint(Theme.accent)
        }
    }

    /// Glass tints the label green; it is drawn white. The colour has to be set
    /// on the label itself, inside the style.
    private struct WhiteLabel<Style: PrimitiveButtonStyle>: PrimitiveButtonStyle {
        let style: Style
        @Environment(\.isEnabled) private var isEnabled
        @Environment(\.controlActiveState) private var active

        func makeBody(configuration: Configuration) -> some View {
            Button(role: configuration.role, action: configuration.trigger) {
                // Behind another window, or disabled, the button is pale.
                configuration.label.foregroundStyle(isEnabled && active != .inactive ? Color.white : Theme.secondary)
            }
            .buttonStyle(style)
        }
    }
}

struct BehindWindowMaterial: NSViewRepresentable {
    func makeNSView(context: Context) -> NSVisualEffectView {
        let v = NSVisualEffectView()
        v.material = .popover
        v.blendingMode = .behindWindow
        v.state = .active
        return v
    }
    func updateNSView(_ view: NSVisualEffectView, context: Context) {}
}

// MARK: Small shared pieces

/// Relative times that keep up with the clock.
struct Ago: View {
    let date: Date
    var timeline = false

    var body: some View {
        TimelineView(.everyMinute) { _ in
            Text(timeline ? Wording.timeline(date) : Wording.ago(date))
        }
        .help(Wording.full(date))
    }
}

struct ToastView: View {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    private var store: ListStore { .shared }

    var body: some View {
        ZStack {
            if let t = store.toast {
                HStack(spacing: 14) {
                    Text(t.text).lineLimit(3).fixedSize(horizontal: false, vertical: true)
                    if let action = t.action {
                        Button(action) {
                            store.hideToast()
                            t.perform?()
                        }
                        .buttonStyle(.plain)
                        .fontWeight(.semibold)
                        .foregroundStyle(Theme.toastAction)
                    }
                }
                .foregroundStyle(Theme.toastText)
                .padding(.horizontal, 18)
                .padding(.vertical, 10)
                .background(Theme.toast, in: RoundedRectangle(cornerRadius: 20, style: .continuous))
                .shadow(color: .black.opacity(0.3), radius: 13, y: 8)
                .padding(.horizontal, 24)
                .padding(.bottom, 22)
                .accessibilityElement(children: .contain)
                .id(t.id)
                .transition(reduceMotion ? .opacity : .move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.snappy(duration: 0.25), value: store.toast?.id)
    }
}

/// A centred message with its actions: the empty, stopped and disconnected screens.
struct StateScreen<Actions: View>: View {
    let symbol: String
    let title: String
    let text: String
    @ViewBuilder var actions: Actions

    var body: some View {
        VStack(spacing: 0) {
            Image(systemName: symbol)
                .font(.system(size: 34, weight: .medium))
                .foregroundStyle(Theme.secondary)
                .frame(height: 44)
                .accessibilityHidden(true)
            Text(title)
                .font(.system(size: 18, weight: .bold))
                .multilineTextAlignment(.center)
                .padding(.top, 18)
                .accessibilityAddTraits(.isHeader)
            Text(text)
                .lineSpacing(3)
                .foregroundStyle(Theme.secondary)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
                .frame(maxWidth: 330)
                .padding(.top, 8)
            VStack(spacing: 12) { actions }
                .controlSize(.large)
                .padding(.top, 18)
        }
        .padding(30)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.detailBackground)
        .navigationTitle("To-do for AI")
        .onAppear { Windows.shared.list?.titlebarSeparatorStyle = .none }
        .onDisappear { Windows.shared.list?.titlebarSeparatorStyle = .automatic }
    }
}
