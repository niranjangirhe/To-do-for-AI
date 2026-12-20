// swift-tools-version: 6.0
// The To-do for AI Mac app: a thin SwiftUI menu-bar shell over the bundled
// `todo` binary (docs/MAC-APP-PLAN.md). Build the .app with
// scripts/build-mac-app.sh (`make mac-app`), not Xcode.
import PackageDescription

let package = Package(
    name: "TodoForAI",
    platforms: [.macOS(.v14)],
    targets: [
        .executableTarget(name: "TodoForAI", path: "Sources/TodoForAI")
    ]
)
