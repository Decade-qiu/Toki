// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "TokiKit",
    platforms: [.macOS(.v13)],
    products: [
        .library(name: "TokiCore", targets: ["TokiCore"]),
        .library(name: "TokiData", targets: ["TokiData"]),
    ],
    targets: [
        .target(name: "TokiCore"),
        .target(name: "TokiData", dependencies: ["TokiCore"]),
        .testTarget(name: "TokiKitTests", dependencies: ["TokiData", "TokiCore"]),
    ]
)
