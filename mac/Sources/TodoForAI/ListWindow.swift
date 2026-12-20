import SwiftUI
import WebKit

/// The list: the server's web viewer in a web view, signed in with a
/// one-time link from `todo open --print` (docs/MAC-APP-PLAN.md D5).
struct ListWindow: View {
    @State private var url: URL?
    @State private var error: String?

    var body: some View {
        Group {
            if let url {
                WebView(url: url)
            } else if let error {
                VStack(spacing: 12) {
                    Image(systemName: "exclamationmark.triangle")
                        .font(.largeTitle)
                        .foregroundStyle(.secondary)
                    Text("Can't open the list").font(.headline)
                    Text(error)
                        .multilineTextAlignment(.center)
                        .foregroundStyle(.secondary)
                        .textSelection(.enabled)
                    Button("Try Again") { Task { await load() } }
                }
                .padding(40)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ProgressView("Starting…")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .frame(minWidth: 760, minHeight: 480)
        .task { await load() }
    }

    /// Deletes the web view's cookies and caches (the viewer's sign-in
    /// session), used by Uninstall.
    @MainActor
    static func removeWebData() async {
        let store = WKWebsiteDataStore.default()
        await store.removeData(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes(), modifiedSince: .distantPast)
    }

    private func load() async {
        error = nil
        do {
            url = try await TodoCLI.signInLink()
        } catch {
            self.error = error.localizedDescription
        }
    }
}

/// A WKWebView that stays on the server's own pages; any other link opens
/// in the default browser.
struct WebView: NSViewRepresentable {
    let url: URL

    func makeCoordinator() -> Coordinator { Coordinator(origin: url) }

    func makeNSView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .default()
        let view = WKWebView(frame: .zero, configuration: config)
        view.navigationDelegate = context.coordinator
        view.uiDelegate = context.coordinator
        view.allowsBackForwardNavigationGestures = true
        view.load(URLRequest(url: url))
        return view
    }

    func updateNSView(_ view: WKWebView, context: Context) {}

    @MainActor
    final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate {
        private let origin: URL

        init(origin: URL) { self.origin = origin }

        private func isOwnPage(_ u: URL?) -> Bool {
            guard let u else { return false }
            if u.scheme == "about" || u.scheme == "blob" || u.scheme == "data" { return true }
            return u.scheme == origin.scheme && u.host == origin.host && u.port == origin.port
        }

        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
            if isOwnPage(action.request.url) { return .allow }
            if let u = action.request.url { NSWorkspace.shared.open(u) }
            return .cancel
        }

        // target="_blank" links: open in the browser, or here if they're ours.
        func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                     for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
            if let u = action.request.url {
                if isOwnPage(u) { webView.load(action.request) } else { NSWorkspace.shared.open(u) }
            }
            return nil
        }
    }
}
