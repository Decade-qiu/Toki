// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "DecadeGemini", platforms: [.macOS(.v13)],
    products: [.library(name: "DecadeGemini", targets: ["DecadeGemini"])],
    targets: [
        .target(name: "DecadeGemini"),
        .testTarget(name: "DecadeGeminiTests", dependencies: ["DecadeGemini"])
    ])

