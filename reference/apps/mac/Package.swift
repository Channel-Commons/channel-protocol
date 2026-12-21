// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "ChannelPlayer",
    platforms: [.macOS(.v14)],
    targets: [
        .target(name: "ChannelKit"),
        .executableTarget(name: "ChannelPlayer", dependencies: ["ChannelKit"]),
        .testTarget(name: "ChannelKitTests", dependencies: ["ChannelKit"], resources: [.copy("Fixtures")]),
    ]
)
