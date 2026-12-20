// swift-tools-version: 6.0
// The To-do for AI Mac app: a thin SwiftUI menu-bar shell over the bundled
// `todo` binary (docs/MAC-APP-PLAN.md). Build the .app with
// scripts/build-mac-app.sh (`make mac-app`), not Xcode.
import PackageDescription

let package = Package(
    name: "TodoForAI",
    platforms: [.macOS(.v14)],
    dependencies: [
        // Updates (MAC-APP-PLAN D8). The build script embeds Sparkle.framework.
        .package(url: "https://github.com/sparkle-project/Sparkle", exact: "2.11.0")
    ],
    targets: [
        .executableTarget(
            name: "TodoForAI",
            dependencies: [.product(name: "Sparkle", package: "Sparkle")],
            path: "Sources/TodoForAI",
            linkerSettings: [
                // Sparkle.framework sits in Contents/Frameworks of the .app.
                .unsafeFlags(["-Xlinker", "-rpath", "-Xlinker", "@executable_path/../Frameworks"])
            ]
        )
    ]
)
