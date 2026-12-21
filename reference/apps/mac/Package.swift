// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "ChannelPlayer",
    platforms: [.macOS(.v14), .iOS(.v17)],
    products: [.library(name: "ChannelKit", targets: ["ChannelKit"]), .executable(name: "ChannelPlayer", targets: ["ChannelPlayer"])],
    targets: [
        .target(name: "ChannelKit"),
        .executableTarget(name: "ChannelPlayer", dependencies: ["ChannelKit"]),
        .testTarget(name: "ChannelKitTests", dependencies: ["ChannelKit"], resources: [.copy("Fixtures")]),
    ]
)
