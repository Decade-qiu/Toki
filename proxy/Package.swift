// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "TokiProxy", platforms: [.macOS(.v13)],
    products: [.library(name: "TokiProxy", targets: ["TokiProxy"])],
    targets: [
        .target(name: "TokiProxy"),
        .testTarget(name: "TokiProxyTests", dependencies: ["TokiProxy"])
    ])

