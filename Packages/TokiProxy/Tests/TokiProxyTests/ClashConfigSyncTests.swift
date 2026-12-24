import Foundation
import XCTest

@testable import TokiProxy

final class ClashConfigSyncTests: XCTestCase {
    private func makeEndpoint(
        listener: String,
        proxy: String,
        port: Int,
        isGroup: Bool = true
    ) -> Endpoint {
        Endpoint(
            name: proxy,
            kind: .socks5,
            host: "127.0.0.1",
            port: port,
            clashBinding: ClashBinding(listenerName: listener, proxyName: proxy, isGroup: isGroup)
        )
    }

    // MARK: - JavaScript Tests

    func testJSInitializesEmptyScript() throws {
        let ep = makeEndpoint(listener: "toki-a1b2c3d4", proxy: "🇺🇸 美国节点", port: 17891)
        let output = try ClashConfigSync.applyJS(to: nil, endpoints: [ep]).get()

        XCTAssertTrue(output.contains("function main(config, profileName) {"))
        XCTAssertTrue(output.contains(ClashConfigSync.jsStartMarker))
        XCTAssertTrue(output.contains(ClashConfigSync.jsEndMarker))
        XCTAssertTrue(output.contains(#"name: "toki-a1b2c3d4""#))
        XCTAssertTrue(output.contains(#"port: 17891"#))
        XCTAssertTrue(output.contains(#"proxy: "🇺🇸 美国节点""#))
        XCTAssertTrue(output.contains("return config;"))
    }

    func testJSInsertsBeforeReturnInStandardMainWithNestedCallbacks() throws {
        let existing = """
            function main(config, profileName) {
              config.rules = (config.rules || []).filter((r) => {
                return !r.includes("ADS");
              });
              config.proxies = (config.proxies || []).map(p => p);
              return config;
            }
            """
        let ep1 = makeEndpoint(listener: "toki-11111111", proxy: #"US "Special" \ Node"#, port: 17891)
        let ep2 = makeEndpoint(listener: "toki-22222222", proxy: "🇸🇬 新加坡", port: 17892)

        let updated = try ClashConfigSync.applyJS(to: existing, endpoints: [ep2, ep1]).get()
        XCTAssertTrue(updated.contains("config.rules = (config.rules || []).filter"))
        XCTAssertTrue(updated.contains(#"proxy: "US \"Special\" \\ Node""#))
        XCTAssertTrue(updated.contains(#"proxy: "🇸🇬 新加坡""#))

        // Idempotent replacement
        let ep3 = makeEndpoint(listener: "toki-33333333", proxy: "🇯🇵 日本节点", port: 17893)
        let second = try ClashConfigSync.applyJS(to: updated, endpoints: [ep3]).get()
        XCTAssertFalse(second.contains("toki-11111111"))
        XCTAssertTrue(second.contains("toki-33333333"))
        XCTAssertEqual(second.components(separatedBy: ClashConfigSync.jsStartMarker).count, 2)

        // Clearing all Clash nodes restores original script cleanly
        let cleared = try ClashConfigSync.applyJS(to: second, endpoints: []).get()
        XCTAssertFalse(cleared.contains(ClashConfigSync.jsStartMarker))
        XCTAssertFalse(cleared.contains("toki-33333333"))
        XCTAssertEqual(cleared, existing)
    }

    func testJSComplexMultiReturnTriggersManualFallbackWithoutModifyingFile() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let scriptURL = dir.appending(path: "Script.js")

        let complexScript = """
            function main(config) {
              if (!config.proxies) {
                return config;
              }
              return config;
            }
            """
        try Data(complexScript.utf8).write(to: scriptURL)

        let ep = makeEndpoint(listener: "toki-a1b2c3d4", proxy: "🇺🇸 美国节点", port: 17891)
        let outcome = ClashConfigSync.sync(endpoints: [ep], targetURL: scriptURL, format: .javascript)

        guard case .manualFallback(let format, let snippet, let issue) = outcome else {
            return XCTFail("Expected manual fallback for multi-return JS script")
        }
        XCTAssertEqual(format, .javascript)
        XCTAssertEqual(issue, ClashConfigSync.complexJSStructureIssue)
        XCTAssertTrue(snippet.contains("toki-a1b2c3d4"))
        // Original file untouched
        XCTAssertEqual(try String(contentsOf: scriptURL), complexScript)
    }

    func testJSSyncCreatesBackupAndAtomicWrite() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let scriptURL = dir.appending(path: "Script.js")
        let original = "function main(config) {\n  return config;\n}\n"
        try Data(original.utf8).write(to: scriptURL)

        let ep = makeEndpoint(listener: "toki-abcd1234", proxy: "🇭🇰 香港节点", port: 17891)
        let outcome = ClashConfigSync.sync(endpoints: [ep], targetURL: scriptURL, format: .javascript)

        guard case .applied(let backupURL, let skipped) = outcome else {
            return XCTFail("Expected sync to apply cleanly")
        }
        XCTAssertTrue(skipped.isEmpty)
        let backup = try XCTUnwrap(backupURL)
        XCTAssertEqual(backup.lastPathComponent, "Script.js.toki.bak")
        XCTAssertEqual(try String(contentsOf: backup), original)
        XCTAssertTrue(try String(contentsOf: scriptURL).contains("toki-abcd1234"))
    }

    // MARK: - YAML Tests

    func testYAMLAppendsListenersWhenMissingAndCleansEmptyKey() throws {
        let original = """
            mixed-port: 7890
            mode: rule
            """
        let ep = makeEndpoint(listener: "toki-a1b2c3d4", proxy: "🇺🇸 美国节点", port: 17891)
        let updated = try ClashConfigSync.applyYAML(to: original, endpoints: [ep]).get()

        XCTAssertTrue(updated.contains("listeners:\n"))
        XCTAssertTrue(updated.contains(ClashConfigSync.yamlStartMarker))
        XCTAssertTrue(updated.contains("  - name: toki-a1b2c3d4"))
        XCTAssertTrue(updated.contains(#"    proxy: "🇺🇸 美国节点""#))

        // Clearing removes both block and empty listeners key
        let cleared = try ClashConfigSync.applyYAML(to: updated, endpoints: []).get()
        XCTAssertFalse(cleared.contains("listeners:"))
        XCTAssertFalse(cleared.contains("toki-a1b2c3d4"))
        XCTAssertTrue(cleared.contains("mixed-port: 7890"))
    }

    func testYAMLAppendsToExistingListenersAndPreservesUserEntries() throws {
        let original = """
            mixed-port: 7890
            listeners:
              - name: user-socks
                type: socks
                port: 10808
            rules:
              - MATCH,DIRECT
            """
        let ep1 = makeEndpoint(listener: "toki-11111111", proxy: "🇺🇸 美国节点", port: 17891)
        let updated = try ClashConfigSync.applyYAML(to: original, endpoints: [ep1]).get()

        XCTAssertTrue(updated.contains("  - name: user-socks"))
        XCTAssertTrue(updated.contains("  - name: toki-11111111"))
        XCTAssertTrue(updated.contains("rules:\n  - MATCH,DIRECT"))

        // Update block idempotently
        let ep2 = makeEndpoint(listener: "toki-22222222", proxy: "🇸🇬 新加坡", port: 17892)
        let updated2 = try ClashConfigSync.applyYAML(to: updated, endpoints: [ep2]).get()
        XCTAssertFalse(updated2.contains("toki-11111111"))
        XCTAssertTrue(updated2.contains("toki-22222222"))
        XCTAssertTrue(updated2.contains("  - name: user-socks"))

        // Clearing preserves listeners: key because user-socks still exists
        let cleared = try ClashConfigSync.applyYAML(to: updated2, endpoints: []).get()
        XCTAssertTrue(cleared.contains("listeners:"))
        XCTAssertTrue(cleared.contains("  - name: user-socks"))
        XCTAssertFalse(cleared.contains("toki-22222222"))
    }

    func testYAMLReplacesInlineEmptyArray() throws {
        let original = """
            mixed-port: 7890
            listeners: []
            mode: rule
            """
        let ep = makeEndpoint(listener: "toki-a1b2c3d4", proxy: "🇯🇵 日本", port: 17891)
        let updated = try ClashConfigSync.applyYAML(to: original, endpoints: [ep]).get()

        XCTAssertFalse(updated.contains("listeners: []"))
        XCTAssertTrue(updated.contains("listeners:\n# >>> TOKI-PROXY-LISTENERS START"))
        XCTAssertTrue(updated.contains("mode: rule"))
    }

    func testYAMLComplexAnchorTriggersManualFallback() throws {
        let original = """
            mixed-port: 7890
            listeners: *shared_listeners
            """
        let ep = makeEndpoint(listener: "toki-a1b2c3d4", proxy: "🇺🇸 美国节点", port: 17891)
        let result = ClashConfigSync.applyYAML(to: original, endpoints: [ep])
        guard case .failure(let issue) = result else {
            return XCTFail("Expected YAML anchor syntax to fail safely")
        }
        XCTAssertEqual(issue, ClashConfigSync.complexYAMLStructureIssue)
    }

    func testYAMLSkipsInvalidProxiesDuringSync() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let yamlURL = dir.appending(path: "config.yaml")
        try Data("mixed-port: 7890\n".utf8).write(to: yamlURL)

        let alive = makeEndpoint(listener: "toki-11111111", proxy: "🇺🇸 美国节点", port: 17891)
        let missing = makeEndpoint(listener: "toki-22222222", proxy: "已失效节点", port: 17892)

        let outcome = ClashConfigSync.sync(
            endpoints: [alive, missing],
            targetURL: yamlURL,
            format: .yaml,
            validProxyNames: ["🇺🇸 美国节点"]
        )
        guard case .applied(_, let skipped) = outcome else {
            return XCTFail("Expected YAML sync to apply with skipped list")
        }
        XCTAssertEqual(skipped, ["已失效节点"])
        let written = try String(contentsOf: yamlURL)
        XCTAssertTrue(written.contains("toki-11111111"))
        XCTAssertFalse(written.contains("toki-22222222"))
    }

    // MARK: - PROCESS-NAME Dual-Insurance Routing Tests

    func testJSOutputsListenersAndTopProcessNameRulesWithFindProcessMode() throws {
        let us = makeEndpoint(listener: "toki-a1b2c3d4", proxy: #"🇺🇸 美国 "Auto" \ 01"#, port: 17891)
        let manual = Endpoint(name: "Manual", host: "127.0.0.1", port: 1080)
        let chrome = ProxyApplication(
            bundleID: "com.google.Chrome",
            name: "Google Chrome",
            executable: "Google Chrome",
            path: "/Applications/Google Chrome.app",
            endpointID: us.id,
            enabled: true,
            rules: [ForwardRule(ports: "443")],
            helperPaths: [
                "Contents/Frameworks/Google Chrome Framework.framework/Versions/131.0/Helpers/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper"
            ]
        )
        let manualApp = ProxyApplication(
            bundleID: "com.example.Manual",
            name: "ManualApp",
            executable: "ManualApp",
            path: "/Applications/ManualApp.app",
            endpointID: manual.id,
            enabled: true,
            rules: [ForwardRule(ports: "443")]
        )

        let output = try ClashConfigSync.applyJS(
            to: "function main(config) {\n  return config;\n}\n",
            endpoints: [us, manual],
            applications: [chrome, manualApp]
        ).get()

        XCTAssertTrue(output.contains("const tokiListeners = ["))
        XCTAssertTrue(output.contains("const tokiRuleSpecs = ["))
        XCTAssertTrue(output.contains(#"{ process: "Google Chrome", proxy: "🇺🇸 美国 \"Auto\" \\ 01" }"#))
        XCTAssertTrue(output.contains(#"{ process: "Google Chrome Helper", proxy: "🇺🇸 美国 \"Auto\" \\ 01" }"#))
        XCTAssertFalse(output.contains("ManualApp"))
        XCTAssertTrue(output.contains(".filter((r) => validTargets.has(r.proxy))"))
        XCTAssertTrue(output.contains(#"config["find-process-mode"] = "strict";"#))
        XCTAssertTrue(output.contains("config.rules = ["))
        XCTAssertTrue(output.contains("...tokiRules,"))
    }

    func testDisablingOrRemovingAppRemovesProcessNameRulesFromJS() throws {
        let original = "function main(config) {\n  return config;\n}\n"
        let us = makeEndpoint(listener: "toki-11111111", proxy: "🇺🇸 美国自动选择", port: 17891)
        var chrome = ProxyApplication(
            bundleID: "com.google.Chrome",
            name: "Google Chrome",
            executable: "Google Chrome",
            path: "/Applications/Google Chrome.app",
            endpointID: us.id,
            enabled: true,
            rules: [ForwardRule(ports: "443")],
            helperPaths: ["Contents/Helpers/Google Chrome Helper"]
        )

        let enabledJS = try ClashConfigSync.applyJS(to: original, endpoints: [us], applications: [chrome]).get()
        XCTAssertTrue(enabledJS.contains("tokiRuleSpecs"))
        XCTAssertTrue(enabledJS.contains("Google Chrome Helper"))

        // Disabling the app removes its PROCESS-NAME rules while keeping listeners
        chrome.enabled = false
        let disabledJS = try ClashConfigSync.applyJS(to: enabledJS, endpoints: [us], applications: [chrome]).get()
        XCTAssertTrue(disabledJS.contains("toki-11111111"))
        XCTAssertFalse(disabledJS.contains("tokiRuleSpecs"))
        XCTAssertFalse(disabledJS.contains("Google Chrome"))

        // Clearing both endpoints and apps removes the entire marker block
        let clearedJS = try ClashConfigSync.applyJS(to: disabledJS, endpoints: [], applications: []).get()
        XCTAssertEqual(clearedJS, original)
    }

    func testYAMLPrependsProcessNameRulesUpdatesAndRestores() throws {
        let original = """
            mixed-port: 7890
            rules:
              - DOMAIN-SUFFIX,google.com,Proxy
              - MATCH,DIRECT
            """
        let us = makeEndpoint(listener: "toki-11111111", proxy: "🇺🇸 美国自动选择", port: 17891)
        let sg = makeEndpoint(listener: "toki-22222222", proxy: "🇸🇬 新加坡", port: 17892)
        var chrome = ProxyApplication(
            bundleID: "com.google.Chrome",
            name: "Google Chrome",
            executable: "Google Chrome",
            path: "/Applications/Google Chrome.app",
            endpointID: us.id,
            enabled: true,
            rules: [ForwardRule(ports: "443")],
            helperPaths: ["Contents/Helpers/Google Chrome Helper"]
        )

        let updated = try ClashConfigSync.applyYAML(to: original, endpoints: [us, sg], applications: [chrome]).get()
        let rulesKeyRange = try XCTUnwrap(updated.range(of: "rules:\n"))
        let tokiRulesRange = try XCTUnwrap(updated.range(of: ClashConfigSync.yamlRulesStartMarker))
        let existingRuleRange = try XCTUnwrap(updated.range(of: "- DOMAIN-SUFFIX,google.com,Proxy"))

        // PROCESS-NAME block MUST appear immediately under rules: and BEFORE user rules
        XCTAssertTrue(rulesKeyRange.upperBound <= tokiRulesRange.lowerBound)
        XCTAssertTrue(tokiRulesRange.upperBound < existingRuleRange.lowerBound)
        XCTAssertTrue(updated.contains(#"  - "PROCESS-NAME,Google Chrome,🇺🇸 美国自动选择""#))
        XCTAssertTrue(updated.contains(#"  - "PROCESS-NAME,Google Chrome Helper,🇺🇸 美国自动选择""#))

        // Re-binding Chrome to SG updates rules idempotently
        chrome.endpointID = sg.id
        let rebound = try ClashConfigSync.applyYAML(to: updated, endpoints: [us, sg], applications: [chrome]).get()
        XCTAssertFalse(rebound.contains(#"PROCESS-NAME,Google Chrome,🇺🇸 美国自动选择"#))
        XCTAssertTrue(rebound.contains(#"  - "PROCESS-NAME,Google Chrome,🇸🇬 新加坡""#))
        XCTAssertEqual(rebound.components(separatedBy: ClashConfigSync.yamlRulesStartMarker).count, 2)

        // Disabling Chrome removes rules marker block while preserving user rules
        chrome.enabled = false
        let disabled = try ClashConfigSync.applyYAML(to: rebound, endpoints: [us, sg], applications: [chrome]).get()
        XCTAssertFalse(disabled.contains(ClashConfigSync.yamlRulesStartMarker))
        XCTAssertFalse(disabled.contains("PROCESS-NAME"))
        XCTAssertTrue(disabled.contains("rules:\n  - DOMAIN-SUFFIX,google.com,Proxy"))
    }

    func testYAMLAppendsRulesWhenMissingAndCleansEmptyRulesKey() throws {
        let original = "mixed-port: 7890\n"
        let us = makeEndpoint(listener: "toki-11111111", proxy: "🇺🇸 美国", port: 17891)
        let chrome = ProxyApplication(
            bundleID: "com.google.Chrome",
            name: "Google Chrome",
            executable: "Google Chrome",
            path: "/Applications/Google Chrome.app",
            endpointID: us.id,
            enabled: true,
            rules: [ForwardRule(ports: "443")]
        )

        let updated = try ClashConfigSync.applyYAML(to: original, endpoints: [us], applications: [chrome]).get()
        XCTAssertTrue(updated.contains("rules:\n" + ClashConfigSync.yamlRulesStartMarker))

        let cleared = try ClashConfigSync.applyYAML(to: updated, endpoints: [us], applications: []).get()
        XCTAssertFalse(cleared.contains("rules:"))
        XCTAssertFalse(cleared.contains(ClashConfigSync.yamlRulesStartMarker))
        XCTAssertTrue(cleared.contains("listeners:"))
    }

    @MainActor
    func testModelSaveAutomaticallySyncsClashOnAppChanges() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)

        let scriptURL = dir.appending(path: "Script.js")
        try Data("function main(config) {\n  return config;\n}\n".utf8).write(to: scriptURL)

        let store = ConfigurationStore(file: dir.appending(path: "proxy.json"))
        let model = Model(store: store)
        model.load()

        let us = makeEndpoint(listener: "toki-a1b2c3d4", proxy: "🇺🇸 美国自动选择", port: 17891)
        var config = ProxyConfiguration()
        config.put(us, preferred: true)
        config.clash = ClashIntegrationConfig(
            clientKind: .clashVergeRev,
            host: "127.0.0.1",
            port: 9097,
            secretCredentialID: nil,
            targetFilePath: scriptURL.path,
            syncFormat: .javascript
        )
        config.applications = [
            ProxyApplication(
                bundleID: "com.google.Chrome",
                name: "Google Chrome",
                executable: "Google Chrome",
                path: "/Applications/Google Chrome.app",
                endpointID: us.id,
                enabled: true,
                rules: [ForwardRule(ports: "443")]
            )
        ]

        // 1. Adding enabled Clash-bound app automatically writes listener + PROCESS-NAME
        try model.save(config)
        var content = try String(contentsOf: scriptURL)
        XCTAssertTrue(content.contains("toki-a1b2c3d4"))
        XCTAssertTrue(content.contains(#"{ process: "Google Chrome", proxy: "🇺🇸 美国自动选择" }"#))

        // 2. Selecting Helper automatically updates PROCESS-NAME rules
        config.applications[0].helperPaths = ["Contents/Helpers/Google Chrome Helper"]
        try model.save(config)
        content = try String(contentsOf: scriptURL)
        XCTAssertTrue(content.contains(#"{ process: "Google Chrome Helper", proxy: "🇺🇸 美国自动选择" }"#))

        // 3. Toggling single app switch off automatically removes PROCESS-NAME rules
        config.applications[0].enabled = false
        try model.save(config)
        content = try String(contentsOf: scriptURL)
        XCTAssertFalse(content.contains("Google Chrome"))
        XCTAssertTrue(content.contains("toki-a1b2c3d4"))
        XCTAssertNil(model.clashFallback)

        // 4. Fallback sheet triggers if script becomes non-trivial
        try Data("function main(config) { if (a) { return config; } return config; }\n".utf8).write(to: scriptURL)
        config.applications[0].enabled = true
        try model.save(config)
        XCTAssertNotNil(model.clashFallback)
        XCTAssertEqual(model.clashFallback?.format, .javascript)
        XCTAssertTrue(model.clashFallback?.snippet.contains("Google Chrome Helper") == true)
    }
}
