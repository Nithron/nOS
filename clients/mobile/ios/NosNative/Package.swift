// swift-tools-version:5.9
// The phone's sync logic without UIKit or React Native, so it builds and is
// tested on any Swift toolchain (docker swift:6.0 in CI and locally). The
// app's pod (NosNative.podspec) compiles the same sources.
import PackageDescription

let package = Package(
    name: "NosOffline",
    platforms: [.iOS(.v15), .macOS(.v12)],
    products: [.library(name: "NosOffline", targets: ["NosOffline"])],
    targets: [
        .target(name: "NosOffline", path: "Sources/NosOffline"),
        .testTarget(name: "NosOfflineTests", dependencies: ["NosOffline"], path: "Tests/NosOfflineTests"),
    ]
)
