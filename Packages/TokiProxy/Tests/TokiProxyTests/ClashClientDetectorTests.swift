import Foundation
import XCTest

@testable import TokiProxy

final class ClashClientDetectorTests: XCTestCase {
    private func makeEnv(
        home: URL = URL(fileURLWithPath: "/Users/tester"),
        running: [ClashClientDetector.RunningAppInfo] = [],
        directories: Set<String> = [],
        files: [String: String] = [:],
        clashXSelected: String? = nil
    ) -> ClashClientDetector.Environment {
        ClashClientDetector.Environment(
            homeDirectory: home,
            runningApps: { running },
            fileExists: { url in files[url.path] != nil || directories.contains(url.path) },
            isDirectory: { url in directories.contains(url.path) },
            readText: { url in files[url.path] },
            listDirectory: { dir in
                let prefix = dir.path.hasSuffix("/") ? dir.path : dir.path + "/"
                return files.keys
                    .filter { $0.hasPrefix(prefix) && !String($0.dropFirst(prefix.count)).contains("/") }
                    .map { URL(fileURLWithPath: $0) }
            },
            clashXSelectedConfig: { clashXSelected }
        )
    }

    func testDetectsVergeRevWithJSPriorityAndParsesConfig() {
        let root = "/Users/tester/Library/Application Support/io.github.clash-verge-rev.clash-verge-rev"
        let env = makeEnv(
            running: [.init(bundleIdentifier: "io.github.clash-verge-rev.clash-verge-rev", localizedName: "Clash Verge")],
            directories: [root, "\(root)/profiles"],
            files: [
                "\(root)/config.yaml": """
                mixed-port: 7897
                external-controller: '127.0.0.1:9097' # comment
                secret: "my-secret-123"
                """,
                "\(root)/profiles.yaml": """
                chain:
                  - customScript
                items:
                  - uid: default
                    type: remote
                    file: sub.yaml
                  - uid: customScript
                    type: script
                    file: global_override.js
                """,
                "\(root)/profiles/global_override.js": "function main(config) { return config; }\n",
            ]
        )

        let detected = ClashClientDetector.detect(environment: env)
        XCTAssertEqual(detected.count, 1)
        let verge = detected[0]
        XCTAssertEqual(verge.kind, .clashVergeRev)
        XCTAssertEqual(verge.syncFormat, .javascript)
        XCTAssertEqual(verge.controllerHost, "127.0.0.1")
        XCTAssertEqual(verge.controllerPort, 9097)
        XCTAssertEqual(verge.controllerSecret, "my-secret-123")
        XCTAssertTrue(verge.controllerDetectedFromConfig)
        XCTAssertTrue(verge.isRunning)
        XCTAssertEqual(verge.targetFile.path, "\(root)/profiles/global_override.js")
        XCTAssertTrue(verge.targetFileExists)
    }

    func testDetectsClashXMetaWithYAMLStrategy() {
        let root = "/Users/tester/.config/clash"
        let env = makeEnv(
            running: [.init(bundleIdentifier: "com.metacubex.ClashX.meta", localizedName: "ClashX Meta")],
            directories: [root],
            files: [
                "\(root)/Airport.yaml": """
                port: 7890
                external-controller: 0.0.0.0:9090
                secret: clashx-key
                """
            ],
            clashXSelected: "Airport"
        )

        let detected = ClashClientDetector.detect(environment: env)
        XCTAssertEqual(detected.count, 1)
        let client = detected[0]
        XCTAssertEqual(client.kind, .clashXMeta)
        XCTAssertEqual(client.syncFormat, .yaml)
        XCTAssertEqual(client.controllerHost, "127.0.0.1")
        XCTAssertEqual(client.controllerPort, 9090)
        XCTAssertEqual(client.controllerSecret, "clashx-key")
        XCTAssertEqual(client.targetFile.path, "\(root)/Airport.yaml")
    }

    func testDetectsClashPartyGlobalJSOverride() {
        let root = "/Users/tester/Library/Application Support/mihomo-party"
        let env = makeEnv(
            directories: [root, "\(root)/override"],
            files: [
                "\(root)/override.yaml": """
                items:
                  - id: local1
                    ext: yaml
                    global: true
                  - id: js_global
                    ext: js
                    global: true
                """,
                "\(root)/override/js_global.js": "function main(config) { return config; }\n",
            ]
        )

        let detected = ClashClientDetector.detect(environment: env)
        XCTAssertEqual(detected.count, 1)
        XCTAssertEqual(detected[0].kind, .clashParty)
        XCTAssertEqual(detected[0].syncFormat, .javascript)
        XCTAssertEqual(detected[0].targetFile.path, "\(root)/override/js_global.js")
    }

    func testMultiClientPriorityPrefersRunningAndReachable() {
        let vergeRoot = "/Users/tester/Library/Application Support/io.github.clash-verge-rev.clash-verge-rev"
        let partyRoot = "/Users/tester/Library/Application Support/mihomo-party"
        let nyanRoot = "/Users/tester/Library/Application Support/io.github.keiko233.clash-nyanpasu"
        let clashXRoot = "/Users/tester/.config/clash"

        let env = makeEnv(
            running: [.init(bundleIdentifier: "party.mihomo.app", localizedName: "Clash Party")],
            directories: [vergeRoot, partyRoot, nyanRoot, clashXRoot],
            files: ["\(clashXRoot)/config.yaml": "external-controller: :9090\n"]
        )

        var detected = ClashClientDetector.detect(environment: env)
        XCTAssertEqual(detected.map(\.kind), [.clashParty, .clashVergeRev, .clashNyanpasu, .clashXMeta])
        XCTAssertEqual(detected.first(where: { $0.kind == .clashXMeta })?.syncFormat, .yaml)
        XCTAssertEqual(detected.first(where: { $0.kind == .clashNyanpasu })?.syncFormat, .javascript)

        // If ClashX Meta becomes reachable while not running, it still ranks behind running Clash Party,
        // but ahead of non-running unreachable Verge Rev.
        if let idx = detected.firstIndex(where: { $0.kind == .clashXMeta }) {
            detected[idx].controllerReachable = true
        }
        let resorted = ClashClientDetector.sort(detected)
        XCTAssertEqual(resorted.map(\.kind), [.clashParty, .clashXMeta, .clashVergeRev, .clashNyanpasu])
    }

    func testParseHostPortAndExtensionFormat() {
        XCTAssertEqual(ClashClientDetector.parseHostPort(":9090")?.host, "127.0.0.1")
        XCTAssertEqual(ClashClientDetector.parseHostPort(":9090")?.port, 9090)
        XCTAssertEqual(ClashClientDetector.parseHostPort("0.0.0.0:9097")?.host, "127.0.0.1")
        XCTAssertEqual(ClashClientDetector.parseHostPort("http://localhost:9097/api")?.host, "localhost")
        XCTAssertEqual(ClashClientDetector.parseHostPort("[::1]:9097")?.host, "::1")
        XCTAssertEqual(ClashClientDetector.parseHostPort("[::]:9097")?.host, "::1")

        XCTAssertEqual(ClashClientDetector.format(for: URL(fileURLWithPath: "/tmp/Script.js")), .javascript)
        XCTAssertEqual(ClashClientDetector.format(for: URL(fileURLWithPath: "/tmp/config.yaml")), .yaml)
        XCTAssertEqual(ClashClientDetector.format(for: URL(fileURLWithPath: "/tmp/config.yml")), .yaml)
    }
}
