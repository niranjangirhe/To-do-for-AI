// swift-tools-version: 6.0
// The To-do for AI Mac app (docs/MAC-APP-PLAN.md): native SwiftUI windows
// over the server's REST API, and a shell over the bundled `todo` binary for
// setup. Build the .app with scripts/build-mac-app.sh (`make mac-app`), not
// Xcode.
import PackageDescription

let package = Package(
    name: "TodoForAI",
    platforms: [.macOS(.v14)],
    dependencies: [
        // Updates (MAC-APP-PLAN D8). The build script embeds Sparkle.framework.
        .package(url: "https://github.com/sparkle-project/Sparkle", exact: "2.11.0")
    ],
    targets: [
        // Everything that needs no UI: the API client, grouping, wording,
        // Markdown, config.toml.
        .target(name: "TodoCore", path: "Sources/TodoCore"),
        .executableTarget(
            name: "TodoForAI",
            dependencies: ["TodoCore", .product(name: "Sparkle", package: "Sparkle")],
            path: "Sources/TodoForAI",
            linkerSettings: [
                // Sparkle.framework sits in Contents/Frameworks of the .app.
                .unsafeFlags(["-Xlinker", "-rpath", "-Xlinker", "@executable_path/../Frameworks"])
            ]
        ),
        // Run with scripts/test-mac-app.sh.
        .testTarget(name: "TodoCoreTests", dependencies: ["TodoCore"], path: "Tests/TodoCoreTests"),
    ]
)
