import Foundation
import Network
import XCTest

@testable import TokiProxy

final class ClashClientTests: XCTestCase {
    private func mockTransport(status: Int, body: String) -> ClashClient.Transport {
        return { request in
            let response = HTTPURLResponse(
                url: request.url!,
                statusCode: status,
                httpVersion: "HTTP/1.1",
                headerFields: nil
            )!
            return (Data(body.utf8), response)
        }
    }

    func testFetchProxiesFiltersBuiltInsAndSortsGroupsFirst() async throws {
        let json = """
            {
              "proxies": {
                "DIRECT": { "name": "DIRECT", "type": "Direct" },
                "REJECT": { "name": "REJECT", "type": "Reject" },
                "REJECT-DROP": { "name": "REJECT-DROP", "type": "RejectDrop" },
                "COMPATIBLE": { "name": "COMPATIBLE", "type": "Compatible" },
                "PASS": { "name": "PASS", "type": "Pass" },
                "GLOBAL": { "name": "GLOBAL", "type": "Selector" },
                "🇺🇸 美国 01": {
                  "name": "🇺🇸 美国 01",
                  "type": "Vmess",
                  "history": [{"delay": 0}, {"delay": 142}]
                },
                "🇸🇬 新加坡 01": {
                  "name": "🇸🇬 新加坡 01",
                  "type": "Shadowsocks",
                  "history": [{"delay": 58}]
                },
                "🇺🇸 美国节点": {
                  "name": "🇺🇸 美国节点",
                  "type": "URLTest",
                  "now": "🇺🇸 美国 01"
                },
                "自动选择": {
                  "name": "自动选择",
                  "type": "Fallback",
                  "now": "🇸🇬 新加坡 01"
                }
              }
            }
            """

        var capturedAuth: String?
        let transport: ClashClient.Transport = { request in
            capturedAuth = request.value(forHTTPHeaderField: "Authorization")
            let response = HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil, headerFields: nil)!
            return (Data(json.utf8), response)
        }

        let items = try await ClashClient.fetchProxies(host: "127.0.0.1", port: 9097, secret: "topsecret", transport: transport)
        XCTAssertEqual(capturedAuth, "Bearer topsecret")
        XCTAssertEqual(items.count, 4)

        // Groups appear before concrete nodes
        XCTAssertTrue(items[0].isGroup)
        XCTAssertTrue(items[1].isGroup)
        XCTAssertFalse(items[2].isGroup)
        XCTAssertFalse(items[3].isGroup)

        let usNode = try XCTUnwrap(items.first(where: { $0.name == "🇺🇸 美国 01" }))
        XCTAssertEqual(usNode.delay, 142)
        let usGroup = try XCTUnwrap(items.first(where: { $0.name == "🇺🇸 美国节点" }))
        XCTAssertEqual(usGroup.now, "🇺🇸 美国 01")
    }

    func testFetchProxiesUnauthorizedThrowsAuthIssue() async {
        do {
            _ = try await ClashClient.fetchProxies(
                host: "127.0.0.1",
                port: 9097,
                secret: "wrong",
                transport: mockTransport(status: 401, body: #"{"message":"Unauthorized"}"#)
            )
            XCTFail("Expected auth error")
        } catch let issue as ProxyIssue {
            XCTAssertEqual(issue, ClashClient.authIssue)
        } catch {
            XCTFail("Unexpected error: \(error)")
        }
    }

    func testRejectsNonLoopbackControllerHost() async {
        XCTAssertTrue(ClashClient.isLoopbackHost("127.0.0.1"))
        XCTAssertTrue(ClashClient.isLoopbackHost("localhost"))
        XCTAssertTrue(ClashClient.isLoopbackHost("::1"))
        XCTAssertFalse(ClashClient.isLoopbackHost("192.168.1.2"))
        XCTAssertFalse(ClashClient.isLoopbackHost("example.com"))

        do {
            _ = try await ClashClient.fetchProxies(
                host: "192.168.1.5",
                port: 9097,
                secret: nil,
                transport: mockTransport(status: 200, body: "{}")
            )
            XCTFail("Expected loopback restriction error")
        } catch let issue as ProxyIssue {
            XCTAssertEqual(issue, ClashClient.loopbackOnlyIssue)
        } catch {
            XCTFail("Unexpected error: \(error)")
        }
    }

    func testDelayPercentEncodesSpecialCharacters() async throws {
        var capturedURL: URL?
        let transport: ClashClient.Transport = { request in
            capturedURL = request.url
            let response = HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil, headerFields: nil)!
            return (Data(#"{"delay":88}"#.utf8), response)
        }

        let ms = try await ClashClient.testDelay(
            proxyName: "US / Node #1 🇺🇸",
            host: "127.0.0.1",
            port: 9097,
            secret: nil,
            transport: transport
        )
        XCTAssertEqual(ms, 88)
        let abs = try XCTUnwrap(capturedURL?.absoluteString)
        XCTAssertTrue(abs.contains("/proxies/US%20%2F%20Node%20%231%20"))
        XCTAssertTrue(abs.contains("/delay?"))
    }

    func testAllocatePortSkipsExcludedAndBusyPorts() async throws {
        let port = ClashClient.allocatePort(excluding: [17891, 17892]) { candidate in
            candidate != 17893
        }
        XCTAssertEqual(port, 17894)

        // Verify real socket busy check with a loopback NWListener
        let params = NWParameters.tcp
        params.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        let listener = try NWListener(using: params)
        let ready = expectation(description: "Listener ready")
        listener.stateUpdateHandler = { state in
            if case .ready = state { ready.fulfill() }
            if case .failed = state { ready.fulfill() }
        }
        listener.start(queue: DispatchQueue(label: "ClashClientTests.port"))
        defer { listener.cancel() }
        await fulfillment(of: [ready], timeout: 3)
        let busyPort = Int(try XCTUnwrap(listener.port).rawValue)
        XCTAssertFalse(ClashClient.isLocalTCPPortFree(busyPort))

        // Listener name uniqueness
        let generated = ClashClient.makeListenerName(existing: ["toki-12345678"])
        XCTAssertTrue(ClashBinding.validListenerName(generated))
        XCTAssertNotEqual(generated, "toki-12345678")
    }
}
