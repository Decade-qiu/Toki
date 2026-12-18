import Foundation
import XCTest
@testable import DecadeGemini

final class CoreTests: XCTestCase {
    func testMatchesLiveProfile() throws {
        let file = URL(fileURLWithPath:#filePath).deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().appendingPathComponent("Fixtures/Gemini.pbprofile")
        let expected = try JSONSerialization.jsonObject(with:Data(contentsOf:file)) as! NSDictionary
        XCTAssertEqual(try JSONSerialization.jsonObject(with:Profile.data()) as? NSDictionary, expected)
    }
    func testReadiness() {
        var a = Activation()
        XCTAssertFalse(a.receive(.ready))
        XCTAssertFalse(a.receive(.rule))
        XCTAssertFalse(a.receive(.ready))
        XCTAssertFalse(a.receive(.dnsOff))
        XCTAssertTrue(a.receive(.ready))
        XCTAssertFalse(a.receive(.stopped))
        XCTAssertEqual(BridgeEvent.parse("DNS proxy: off (host name rules and send hostname do not work)"), .dnsOff)
        XCTAssertEqual(BridgeEvent.parse("Profile \"GeminiProxy-Phase1\": 1 proxies, 1 rules applied"),.rule)
        XCTAssertEqual(BridgeEvent.parse("Redirecting traffic. Press Ctrl+C to stop."),.ready)
    }
    func testScope() {
        let line = "[15:25:46] TCP Gemini -> 172.217.117.4:443 via SOCKS5 127.0.0.1:7890"
        XCTAssertEqual(BridgeEvent.parse(line),.forwarded)
        for change in [("Gemini","Chrome"),(":443",":80"),("TCP","UDP"),("7890","8000")] {
            guard case .failure = BridgeEvent.parse(line.replacingOccurrences(of:change.0,with:change.1)) else { return XCTFail() }
        }
        XCTAssertNil(BridgeEvent.parse("[15:25:46] TCP Chrome -> example.com:443 via Direct (no rule)"))
    }
    func testConflict() {
        guard case .failure = BridgeEvent.parse("ERROR: The tunnel was stopped by something else") else { return XCTFail() }
    }
    func testAuthentication() {
        let lines = """
        20261217-152546.151 [t] [oauth_credential.cc :412] Received access token
        20261217-152546.152 [t] [account_manager.cc :1075] Scheduling access token refresh in 49m52.4s
        """
        let a = AuthSnapshot.parse(lines)
        XCTAssertNotNil(a.received); XCTAssertNotNil(a.next)
        if let t = a.received { XCTAssertEqual(a.next?.timeIntervalSince(t) ?? 0,2992.401,accuracy:0.01) }
        XCTAssertTrue(AuthSnapshot.parse(lines+"\n20261217-161538.123 [t] [oauth_credential.cc :771] Failed to refresh access token").failed)
        XCTAssertNil(AuthSnapshot.parse("20261217-152546.151 [chat] Received access token").received)
    }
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
        }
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

    func testProxyCopyLocalization() {
        XCTAssertEqual(ProxyCopy.forLanguage("zh").title, "Proxy 管理")
        XCTAssertEqual(ProxyCopy.forLanguage("zh-hant").tabConfig, "設定")
        XCTAssertEqual(ProxyCopy.forLanguage("en").title, "Proxy Manager")
        XCTAssertEqual(ProxyCopy.forLanguage("ja").tabLogs, "ログ")
        XCTAssertEqual(ProxyCopy.forLanguage("ko").tabConfig, "설정")
        XCTAssertEqual(ProxyCopy.forLanguage("de").title, "Proxy Manager")
    }
}

extension CoreTests {
    @MainActor
    func testSampleDoesNotStartProxy() async {
        let model = Model(simulated: true)
        model.checkEnvironment()
        model.inspect()
        model.probe(user: true)
        model.start(open: true)
        XCTAssertFalse(model.enabled)
        XCTAssertFalse(model.openWithGemini)
        XCTAssertFalse(model.checkingEnvironment)
        XCTAssertNil(model.child)
        XCTAssertNil(model.envCheck.checkedAt)
    }
}
