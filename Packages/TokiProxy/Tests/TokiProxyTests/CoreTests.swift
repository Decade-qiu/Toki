import AppKit
import Foundation
import SwiftUI
import XCTest

@testable import TokiProxy

final class CoreTests: XCTestCase {
    func testForwardSessionOnlyCountsWhileRunning() {
        let start = Date(timeIntervalSince1970: 10_000)
        var session = ForwardSession()
        session.record(at: start)
        XCTAssertEqual(session.count, 0)
        XCTAssertEqual(session.duration(at: start), "—")
        session = ForwardSession(started: start)
        session.record(at: start.addingTimeInterval(42))
        session.finish(at: start.addingTimeInterval(3661))
        session.record(at: start.addingTimeInterval(4000))
        XCTAssertEqual(session.count, 1)
        XCTAssertEqual(session.latest, start.addingTimeInterval(42))
        XCTAssertEqual(session.duration(at: start.addingTimeInterval(5000)), "01:01:01")
        session = ForwardSession(started: start)
        XCTAssertNil(session.latest)
        XCTAssertEqual(session.count, 0)
    }

    func testVisualThemeCatalogResolvesAllBuiltInThemes() {
        let expected = ["default", "cobalt", "amber", "iris", "rose", "forest", "nord", "graphite"]
        XCTAssertEqual(ProxyVisualTheme.allCases.map(\.rawValue), expected)
        for name in expected {
            let resolved = ProxyVisualTheme.resolve(name)
            XCTAssertEqual(resolved.rawValue, name)
            _ = resolved.palette(dark: true)
            _ = resolved.palette(dark: false)
            let dark = resolved.palette(dark: true)
            let grayFromDark = resolved.palette(dark: true, gray: true)
            let grayFromLight = resolved.palette(dark: false, gray: true)
            XCTAssertEqual(grayFromDark.canvas, ProxyVisualTheme.grayCanvas)
            XCTAssertEqual(grayFromLight.canvas, ProxyVisualTheme.grayCanvas)
            XCTAssertEqual(grayFromDark.accent, dark.accent)
            XCTAssertEqual(grayFromLight.textPrimary, dark.textPrimary)
        }
        let canvasComponents = NSColor(ProxyVisualTheme.grayCanvas).usingColorSpace(.sRGB)
        XCTAssertEqual(Int(round((canvasComponents?.redComponent ?? -1) * 255)), 36)
        XCTAssertEqual(Int(round((canvasComponents?.greenComponent ?? -1) * 255)), 38)
        XCTAssertEqual(Int(round((canvasComponents?.blueComponent ?? -1) * 255)), 50)
        XCTAssertEqual(ProxyVisualTheme.resolve("unknown-theme"), .default)
        XCTAssertEqual(ProxyVisualTheme.resolve(nil), .default)
    }

    @MainActor
    func testSampleTabSelection() {
        let proxy = NativeProxy()
        for tab in ProxyTab.allCases {
            proxy.show(tab, sample: true)
            XCTAssertEqual(proxy.status, .off)
            XCTAssertFalse(proxy.enabled)
            proxy.hide()
        }
    }

    @MainActor
    func testProxyConfigureSyncsGlassAndGrayFlags() {
        let model = Model()
        let proxy = NativeProxy(integration: Integration(model: model))
        XCTAssertFalse(model.glassBackground)
        XCTAssertFalse(model.grayAppearance)
        proxy.configure(theme: "cobalt", language: "en", sample: false, gray: true, glass: true)
        XCTAssertEqual(model.visualTheme, .cobalt)
        XCTAssertEqual(model.language, "en")
        XCTAssertTrue(model.grayAppearance)
        XCTAssertTrue(model.glassBackground)
        proxy.configure(theme: "default", language: "zh", sample: false, gray: false, glass: false)
        XCTAssertFalse(model.grayAppearance)
        XCTAssertFalse(model.glassBackground)
    }

    @MainActor
    func testSampleIsInert() async {
        let model = Model(simulated: true)
        model.checkEngine()
        model.inspect()
        model.probe(model.config.endpoints, user: true)
        model.start()
        XCTAssertFalse(model.enabled)
        XCTAssertFalse(model.inspecting)
        XCTAssertTrue(model.probing.isEmpty)
        XCTAssertNil(model.child)
        XCTAssertThrowsError(try model.save(.init()))
        model.language = "zh-hant"
        XCTAssertEqual(model.t("Apps", "应用"), "應用")
        XCTAssertEqual(ProxyLabels.localize("Settings", language: "ko"), "설정")
        XCTAssertEqual(ProxyLabels.localize("Settings", language: "ja"), "設定")
    }

    func configuration() -> ProxyConfiguration {
        var config = ProxyConfiguration()
        let a = Endpoint(id: UUID(uuidString: "BCBD0411-70A7-43AF-AEFE-93FBF95799BA")!, name: "A", host: "127.0.0.1", port: 1080)
        let b = Endpoint(id: UUID(uuidString: "F4C8FD34-D454-446C-85D1-EC2499E1AE4B")!, name: "B", kind: .http, host: "proxy.example.org", port: 8080)
        config.put(a, preferred: true)
        config.put(b, preferred: false)
        config.applications = [
            .init(
                bundleID: "org.test.app0", name: "Test App", executable: "Test App", path: "/A.app", endpointID: a.id,
                rules: [.init(ports: "80,443,8000-8100"), .init(enabled: false, ports: "22")]),
            .init(
                bundleID: "org.test.app1", name: "Example", executable: "Example", path: "/B.app", endpointID: b.id,
                rules: [.init(ports: "*")]),
            .init(
                bundleID: "org.test.app2", name: "Third", executable: "Third", path: "/C.app", endpointID: b.id,
                rules: [.init(ports: "443", hosts: "192.0.2.4,192.0.2.6", endpointID: a.id)]),
        ]
        return config
    }

    func testDynamicProfile() throws {
        var config = configuration()
        let profile = try Profile(config)
        let data = try profile.data(credentials: Keychain())
        let json = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
        let fixture = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().appending(path: "Fixtures/MultipleApps.pbprofile")
        let expected = try JSONSerialization.jsonObject(with: Data(contentsOf: fixture)) as? NSDictionary
        XCTAssertEqual(json as NSDictionary, expected)
        let rules = try XCTUnwrap(json["proxyRules"] as? [[String: Any]])
        XCTAssertEqual(rules.count, 3)
        XCTAssertEqual(rules[2]["targetHosts"] as? String, "192.0.2.4;192.0.2.6")
        XCTAssertEqual(rules[2]["action"] as? String, config.endpoints[0].id.uuidString)
        XCTAssertEqual(json["dnsEnabled"] as? Bool, false)
        XCTAssertTrue(rules.allSatisfy { $0["includeLocalhost"] as? Bool == false })
        XCTAssertTrue(rules.allSatisfy { $0["protocol"] as? String == "TCP" })
        XCTAssertEqual((json["proxyConfigs"] as? [[String: Any]])?.count, 2)
        config.endpoints[0].name = "New display name"
        XCTAssertTrue(try profile.sameRouting(as: Profile(config)))
        config.applications[1].enabled = false
        XCTAssertEqual(try Profile(config).endpoints.count, 1)
        XCTAssertThrowsError(try config.remove(config.endpoints[1].id))
        config.applications.removeAll()
        XCTAssertThrowsError(try Profile(config))
        try config.remove(config.endpoints[0].id)
        XCTAssertEqual(config.defaultEndpointID, config.endpoints[0].id)
    }

    func testActivationValidatesCountsAndDNS() throws {
        let p = try Profile(configuration())
        var state = Activation()
        state.receive(.ready)
        XCTAssertFalse(state.ready)
        XCTAssertEqual(p.parse("Profile \"Toki\": 2 proxies, 1 rules applied"), .failure(.bridge))
        XCTAssertEqual(p.parse("DNS proxy: on"), .failure(.bridge))
        state.receive(try XCTUnwrap(p.parse("DNS proxy: off (host name rules and send hostname do not work)")))
        state.receive(try XCTUnwrap(p.parse("Profile \"Toki\": 2 proxies, 3 rules applied")))
        state.receive(try XCTUnwrap(p.parse("Redirecting traffic. Press Ctrl+C to stop.")))
        XCTAssertTrue(state.ready)
        state.receive(.stopped)
        state.receive(.ready)
        XCTAssertFalse(state.ready)
        XCTAssertEqual(p.parse("ERROR: app is running"), .failure(.conflict))
    }

    func testDynamicScope() throws {
        let p = try Profile(configuration())
        let line = "[15:25:46] TCP Test App -> 192.0.2.4:8002 via SOCKS5 127.0.0.1:1080"
        XCTAssertEqual(
            p.parse(line),
            .forwarded(
                .init(
                    appID: "org.test.app0", process: "Test App", host: "192.0.2.4",
                    port: 8002, proxyKind: .socks5, endpointID: p.endpoints[0].id)))
        for host in ["2001:db8::1", "[2001:db8::1]"] {
            let ipv6 = "[14] TCP org.test.app1 -> \(host):81 via HTTP proxy.example.org:8080"
            guard case .forwarded(let details) = p.parse(ipv6) else { return XCTFail("IPv6 target lost") }
            XCTAssertEqual(details.appID, "org.test.app1")
            XCTAssertEqual(details.destination, "[2001:db8::1]:81")
            XCTAssertEqual(details.proxyKind, .http)
            XCTAssertEqual(details.endpointID, p.endpoints[1].id)
        }
        let domain = line.replacingOccurrences(of: "192.0.2.4", with: "api.example.org")
        guard case .forwarded(let named) = p.parse(domain) else { return XCTFail("Hostname lost") }
        XCTAssertEqual(named.destination, "api.example.org:8002")
        let invalid = line.replacingOccurrences(of: "192.0.2.4", with: "user@host.invalid/path?secret")
        guard case .forwarded(let hidden) = p.parse(invalid) else { return XCTFail("Wildcard mismatch") }
        XCTAssertNil(hidden.host)
        XCTAssertEqual(
            p.parse(
                domain.replacingOccurrences(of: "Test App", with: "Third")
                    .replacingOccurrences(of: "8002", with: "443")), .failure(.scope))
        XCTAssertEqual(p.parse("[14] TCP Third -> 192.0.2.5:443 via SOCKS5 127.0.0.1:1080"), .failure(.scope))
        for (from, to) in [
            ("Test App", "Browser"), ("8002", "22"), ("TCP", "UDP"), ("1080", "7890"),
            ("192.0.2.4", "127.0.0.1"), ("SOCKS5", "HTTP"),
        ] {
            XCTAssertEqual(p.parse(line.replacingOccurrences(of: from, with: to)), .failure(.scope))
        }
        XCTAssertNil(p.parse("[14] TCP Other -> example.org:443 via Direct (no rule)"))
    }

    func testConnectionDoesNotGuessAmbiguousRoute() throws {
        var config = configuration()
        let line = "[14] TCP Test App -> api.example.org:443 via SOCKS5 127.0.0.1:1080"
        config.applications[1].executable = "Test App"
        config.applications[1].endpointID = config.endpoints[0].id
        guard case .forwarded(let shared) = try Profile(config).parse(line) else { return XCTFail("Missing event") }
        XCTAssertNil(shared.appID)
        XCTAssertEqual(shared.endpointID, config.endpoints[0].id)

        var duplicate = config.endpoints[0]
        duplicate.id = UUID()
        duplicate.name = "Other"
        config.put(duplicate, preferred: false)
        config.applications[1].endpointID = duplicate.id
        guard case .forwarded(let ambiguous) = try Profile(config).parse(line) else { return XCTFail("Missing event") }
        XCTAssertNil(ambiguous.appID)
        XCTAssertNil(ambiguous.endpointID)
        XCTAssertEqual(ambiguous.destination, "api.example.org:443")
    }

    func testRejectUnsafeOrAmbiguousRules() {
        for ports in ["", "0", "-1", "22,", "*,443", "65536", "3-1", "4--5"] {
            XCTAssertThrowsError(try ForwardRule(ports: ports).ranges())
        }
        for host in ["", "0.0.0.300", "http://host", "*", "host:333", "example.org/path", "a\r\nb"] {
            XCTAssertFalse(Endpoint.validHost(host), host)
        }
        XCTAssertTrue(Endpoint.validHost("::1"))
        var c = configuration()
        c.applications[0].rules.append(.init(ports: "8080"))
        XCTAssertThrowsError(try c.validate())
        c.applications[0].rules.removeLast()
        c.applications[0].bundleID = "org.test;*"
        XCTAssertThrowsError(try c.validate())
        c = configuration()
        c.applications[0].rules[0].hosts = "example.org"
        XCTAssertThrowsError(try c.validate())
        c = configuration()
        c.applications[0].rules[0].endpointID = UUID()
        XCTAssertThrowsError(try c.validate())
    }

    func testSystemProxyImport() {
        let nodes = SystemProxy.endpoints([
            "HTTPEnable": 1, "HTTPProxy": "proxy.example.com", "HTTPPort": 80,
            "HTTPSEnable": 1, "HTTPSProxy": "proxy.example.com", "HTTPSPort": 80,
            "SOCKSEnable": 1, "SOCKSProxy": "::1", "SOCKSPort": 1081,
            "ProxyAutoConfigEnable": 1, "ProxyAutoConfigURLString": "https://example.org/proxy.pac",
        ])
        XCTAssertEqual(nodes.map(\.address), ["[::1]:1081", "proxy.example.com:80"])
        XCTAssertEqual(nodes.map(\.kind), [.socks5, .http])
        XCTAssertTrue(SystemProxy.endpoints(["HTTPEnable": 0, "HTTPProxy": "localhost", "HTTPPort": 3128]).isEmpty)
    }

    func testFreshInstallAndExplicitLegacyOptOut() throws {
        let name = UUID().uuidString
        let defaults = try XCTUnwrap(UserDefaults(suiteName: name))
        let dir = FileManager.default.temporaryDirectory.appending(path: name)
        defer {
            defaults.removePersistentDomain(forName: name)
            try? FileManager.default.removeItem(at: dir)
        }
        let store = ConfigurationStore(file: dir.appending(path: "proxy.json"), defaults: defaults)
        XCTAssertEqual(try store.load(), ProxyConfiguration())
        XCTAssertFalse(FileManager.default.fileExists(atPath: store.file.path))
        defaults.set(false, forKey: "GeminiProxy.follow")
        let migrated = try store.load()
        XCTAssertEqual(migrated.active.count, 1)
        XCTAssertEqual(migrated.active.first?.follow, false)
        XCTAssertEqual(migrated.active.first?.rules.first?.ports, "443")
        XCTAssertEqual(migrated.used.first?.address, "127.0.0.1:7890")
        XCTAssertNil(defaults.object(forKey: "GeminiProxy.follow"))
        XCTAssertEqual(try store.load(), migrated)
    }

    func testMigrationAndNoSilentOverwrite() throws {
        let name = UUID().uuidString
        let defaults = try XCTUnwrap(UserDefaults(suiteName: name))
        let dir = FileManager.default.temporaryDirectory.appending(path: name)
        defer {
            defaults.removePersistentDomain(forName: name)
            try? FileManager.default.removeItem(at: dir)
        }
        let store = ConfigurationStore(file: dir.appending(path: "proxy.json"), defaults: defaults)
        XCTAssertTrue(try store.load().applications.isEmpty)
        defaults.set(true, forKey: "GeminiProxy.follow")
        var config = try store.load()
        XCTAssertEqual(config.applications.first?.bundleID, "com.google.GeminiMacOS")
        XCTAssertEqual(config.applications.first?.follow, true)
        XCTAssertEqual(config.applications.first?.expectedTeam, "EQHXZ8M8AV")
        let attributes = try FileManager.default.attributesOfItem(atPath: store.file.path)
        XCTAssertEqual(attributes[.posixPermissions] as? Int, 0o600)
        XCTAssertEqual(config.endpoints.first?.port, 7890)
        XCTAssertNil(defaults.object(forKey: "GeminiProxy.follow"))
        config.applications.removeAll()
        try store.save(config)
        XCTAssertEqual(try store.load(), config)
        try Data("broken".utf8).write(to: store.file)
        XCTAssertThrowsError(try store.load())
        XCTAssertEqual(try String(contentsOf: store.file), "broken")
    }

    final class MemoryCredentials: Credentials {
        var secrets = [UUID: String]()
        func read(_ id: UUID) throws -> String { try XCTUnwrap(secrets[id]) }
        func add(_ password: String, id: UUID) throws { secrets[id] = password }
        func delete(_ id: UUID) { secrets[id] = nil }
    }

    func testCredentialsAndWriteRollback() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        let secrets = MemoryCredentials()
        var store = ConfigurationStore(file: dir.appending(path: "proxy.json"), credentials: secrets)
        var config = configuration()
        let key = UUID()
        config.endpoints[0].credentialID = key
        config.endpoints[0].username = "user"
        try store.save(config, newSecret: (key, "fake-secret"))
        XCTAssertFalse(try String(contentsOf: store.file).contains("fake-secret"))
        XCTAssertTrue(try String(decoding: Profile(config).data(credentials: secrets), as: UTF8.self).contains("fake-secret"))
        try store.save(.init(), replacing: config)
        XCTAssertTrue(secrets.secrets.isEmpty)
        store.file = store.file.appending(path: "impossible")
        XCTAssertThrowsError(try store.save(config, newSecret: (key, "fake-secret")))
        XCTAssertTrue(secrets.secrets.isEmpty)
    }
}

extension CoreTests {
    func testOptInHelpersAreScopedToExactExecutables() throws {
        let helper = "Contents/Helpers/Example Agent"
        var config = configuration()
        let line = "[12:00:00] TCP Example Agent -> 192.0.2.4:443 via SOCKS5 127.0.0.1:1080"
        XCTAssertEqual(try Profile(config).parse(line), .failure(.scope))
        config.applications[0].helperPaths = [helper]
        let profile = try Profile(config)
        XCTAssertEqual(profile.routes[0].processes, "org.test.app0;/A.app/Contents/Helpers/Example Agent")
        XCTAssertEqual(
            profile.parse(line),
            .forwarded(
                .init(
                    appID: "org.test.app0", process: "Example Agent",
                    host: "192.0.2.4", port: 443, proxyKind: .socks5, endpointID: profile.endpoints[0].id)))
        for unsafe in ["*", "Contents/Helpers/*", "Contents/Helpers/../tool", "Contents/A;B", "/bin/tool"] {
            config.applications[0].helperPaths = [unsafe]
            XCTAssertThrowsError(try config.validate())
        }
    }

    func testExtensionState() {
        let target = "L4HJT32Z59 com.interceptsuite.ProxyBridge.extension (4.3.0/12) extension "
        XCTAssertEqual(ExtensionState.parse("2 extension(s)\n" + target + "[activated enabled]"), .active)
        XCTAssertEqual(ExtensionState.parse(target + "[activated waiting for user]"), .approval)
        XCTAssertEqual(ExtensionState.parse(target + "[terminated disabled]"), .inactive)
        XCTAssertEqual(ExtensionState.parse("0 extension(s)"), .missing)
        XCTAssertEqual(ExtensionState.parse("unavailable"), .unknown)
    }

    func testProxyLanguages() {
        for lang in ProxyLabels.languages {
            for key in ["Settings", "Apps", "Default", "Import from Clash", "Connect & fetch nodes"] {
                let localized = ProxyLabels.localize(key, language: lang)
                XCTAssertFalse(localized.isEmpty, "\(lang): \(key)")
                if key == "Settings" || key == "Import from Clash" || key == "Connect & fetch nodes" {
                    XCTAssertNotEqual(localized, key, "\(lang): \(key)")
                }
            }
        }
        // Explicit Traditional Chinese translations (not mechanical Hans-Hant conversion).
        XCTAssertEqual(ProxyLabels.localize("Default", language: "zh-hant"), "預設")
        XCTAssertEqual(ProxyLabels.localize("Network extension", language: "zh-hant"), "網路擴充功能")
        XCTAssertEqual(ProxyLabels.localize("Import from Clash", language: "zh-hant"), "從 Clash 匯入節點")
        XCTAssertEqual(ProxyLabels.localize("Settings", language: "zh-hant"), "引擎")
        // Unknown dynamic values fall back cleanly to the provided default.
        XCTAssertEqual(ProxyLabels.localize("12 ms", language: "ja", fallback: "12 ms"), "12 ms")
    }

    func testBackwardCompatibleLegacyProxyJSONAndClashValidation() throws {
        // Legacy proxy.json without `clash` or `clashBinding` fields
        let legacyJSON = """
            {
              "schemaVersion": 1,
              "endpoints": [
                {
                  "id": "BCBD0411-70A7-43AF-AEFE-93FBF95799BA",
                  "name": "Local",
                  "kind": "socks5",
                  "host": "127.0.0.1",
                  "port": 7890
                }
              ],
              "defaultEndpointID": "BCBD0411-70A7-43AF-AEFE-93FBF95799BA",
              "applications": [],
              "timeout": 3,
              "interval": 180,
              "defaultPorts": "443"
            }
            """
        let decoded = try JSONDecoder().decode(ProxyConfiguration.self, from: Data(legacyJSON.utf8))
        try decoded.validate()
        XCTAssertNil(decoded.clash)
        XCTAssertNil(decoded.endpoints.first?.clashBinding)

        // Clash validation: invalid listenerName prefix
        var config = decoded
        config.endpoints.append(
            Endpoint(
                name: "US",
                host: "127.0.0.1",
                port: 17891,
                clashBinding: ClashBinding(listenerName: "bad-prefix", proxyName: "US", isGroup: true)
            ))
        XCTAssertThrowsError(try config.validate())

        // Duplicate listenerName
        config.endpoints[1].clashBinding?.listenerName = "toki-11111111"
        try config.validate()
        config.endpoints.append(
            Endpoint(
                name: "SG",
                host: "127.0.0.1",
                port: 17892,
                clashBinding: ClashBinding(listenerName: "toki-11111111", proxyName: "SG", isGroup: true)
            ))
        XCTAssertThrowsError(try config.validate())
        config.endpoints[2].clashBinding?.listenerName = "toki-22222222"

        // Clash secretCredentialID must not collide with endpoint credentialID
        let sharedID = UUID()
        config.endpoints[0].username = "u"
        config.endpoints[0].credentialID = sharedID
        config.clash = ClashIntegrationConfig(
            clientKind: .clashVergeRev,
            host: "127.0.0.1",
            port: 9097,
            secretCredentialID: sharedID,
            targetFilePath: "/tmp/Script.js",
            syncFormat: .javascript
        )
        XCTAssertThrowsError(try config.validate())

        // Distinct secretCredentialID passes validation and manages Keychain lifecycle
        let clashSecretID = UUID()
        config.clash?.secretCredentialID = clashSecretID
        try config.validate()

        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        let secrets = MemoryCredentials()
        let store = ConfigurationStore(file: dir.appending(path: "proxy.json"), credentials: secrets)
        var initial = config
        initial.endpoints[0].username = nil
        initial.endpoints[0].credentialID = nil
        try store.save(initial, newSecret: (clashSecretID, "clash-api-secret"))
        XCTAssertEqual(try secrets.read(clashSecretID), "clash-api-secret")
        XCTAssertFalse(try String(contentsOf: store.file).contains("clash-api-secret"))

        // Clearing clash secret removes it from Keychain
        var cleared = initial
        cleared.clash?.secretCredentialID = nil
        try store.save(cleared, replacing: initial)
        XCTAssertNil(secrets.secrets[clashSecretID])
    }

    func testEmbeddedToolsScansNestedFrameworkHelpers() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        let fm = FileManager.default

        let appURL = dir.appending(path: "Google Chrome.app")
        let frameworkURL = appURL.appending(path: "Contents/Frameworks/Google Chrome Framework.framework")
        let versionDir = frameworkURL.appending(path: "Versions/131.0.6778.86")
        let helperApp = versionDir.appending(path: "Helpers/Google Chrome Helper.app")
        let helperMacOS = helperApp.appending(path: "Contents/MacOS")
        try fm.createDirectory(at: helperMacOS, withIntermediateDirectories: true)

        let infoPlist = """
            <?xml version="1.0" encoding="UTF-8"?>
            <!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
            <plist version="1.0"><dict>
                <key>CFBundleExecutable</key><string>Google Chrome Helper</string>
                <key>CFBundleIdentifier</key><string>com.google.Chrome.helper</string>
            </dict></plist>
            """
        try Data(infoPlist.utf8).write(to: helperApp.appending(path: "Contents/Info.plist"))

        let helperExec = helperMacOS.appending(path: "Google Chrome Helper")
        try Data("#!/bin/sh\n".utf8).write(to: helperExec)
        try fm.setAttributes([.posixPermissions: 0o755], ofItemAtPath: helperExec.path)

        // Create relative Versions/Current symlink just like Chromium/Chrome bundles
        try fm.createSymbolicLink(
            atPath: frameworkURL.appending(path: "Versions/Current").path,
            withDestinationPath: "131.0.6778.86"
        )

        let found = EmbeddedTools.candidates(in: appURL.path)
        XCTAssertEqual(
            found,
            [
                "Contents/Frameworks/Google Chrome Framework.framework/Versions/131.0.6778.86/Helpers/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper"
            ]
        )

        // Ensure discovered path passes ProxyConfiguration.validate()
        var config = ProxyConfiguration()
        let ep = Endpoint(name: "US", host: "127.0.0.1", port: 17891)
        config.put(ep, preferred: true)
        config.applications = [
            ProxyApplication(
                bundleID: "com.google.Chrome",
                name: "Google Chrome",
                executable: "Google Chrome",
                path: appURL.path,
                endpointID: ep.id,
                helperPaths: found
            )
        ]
        try config.validate()
    }
}
