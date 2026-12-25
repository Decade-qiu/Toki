// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "TokiProxy",
    defaultLocalization: "en",
    platforms: [.macOS(.v13)],
    products: [.library(name: "TokiProxy", targets: ["TokiProxy"])],
    targets: [
        .target(
            name: "TokiProxy",
            resources: [.process("Resources")]
        ),
        .testTarget(name: "TokiProxyTests", dependencies: ["TokiProxy"]),
    ]
)
