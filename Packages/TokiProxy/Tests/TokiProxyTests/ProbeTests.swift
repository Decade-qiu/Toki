import Network
import XCTest

@testable import TokiProxy

final class ProbeTests: XCTestCase {
    /// Loopback-only fixture with no upstream connection.
    private func probe(_ kind: EndpointKind, reply: Data, auth: Bool = false) async throws -> ProbeResult {
        let params = NWParameters.tcp
        params.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        let server = try NWListener(using: params)
        let queue = DispatchQueue(label: "TokiProxyTests")
        let ready = expectation(description: "Listening")
        server.stateUpdateHandler = { state in
            if case .ready = state { ready.fulfill() }
            if case .failed = state { ready.fulfill() }
        }
        server.newConnectionHandler = { client in
            client.start(queue: queue)
            client.receive(minimumIncompleteLength: kind == .http ? 9 : 3, maximumLength: 512) { data, _, _, _ in
                if kind == .http {
                    XCTAssertTrue(data?.starts(with: Data("OPTIONS *".utf8)) == true)
                } else {
                    XCTAssertEqual(data, Data([5, 1, auth ? 2 : 0]))
                }
                if auth {
                    client.send(
                        content: Data([5, 2]),
                        completion: .contentProcessed { _ in
                            client.receive(minimumIncompleteLength: 5, maximumLength: 5) { data, _, _, _ in
                                XCTAssertEqual(data, Data([1, 1, 97, 1, 98]))
                                client.send(content: reply, completion: .contentProcessed { _ in client.cancel() })
                            }
                        })
                } else if !reply.isEmpty {
                    client.send(content: reply, completion: .contentProcessed { _ in client.cancel() })
                } else {
                    queue.asyncAfter(deadline: .now() + 1.5) { client.cancel() }
                }
            }
        }
        server.start(queue: queue)
        defer { server.cancel() }
        await fulfillment(of: [ready], timeout: 3)
        let port = try XCTUnwrap(server.port)
        let endpoint = Endpoint(
            name: "Fixture", kind: kind, host: "127.0.0.1", port: Int(port.rawValue),
            username: auth ? "a" : nil, credentialID: auth ? UUID() : nil)
        return await EndpointProbe.test(endpoint, secret: auth ? "b" : nil, timeout: 1)
    }

    func testSOCKS5() async throws {
        let result = try await probe(.socks5, reply: Data([5, 0]))
        XCTAssertTrue(result.ok)
        let auth = try await probe(.socks5, reply: Data([1, 0]), auth: true)
        XCTAssertTrue(auth.ok)
        let rejected = try await probe(.socks5, reply: Data([5, 255]))
        XCTAssertEqual(rejected, .auth)
    }

    func testHTTP() async throws {
        let result = try await probe(.http, reply: Data("HTTP/1.1 200 OK\r\n\r\n".utf8))
        XCTAssertTrue(result.ok)
        let rejected = try await probe(.http, reply: Data("HTTP/1.1 407 Proxy Authentication Required\r\n\r\n".utf8))
        XCTAssertEqual(rejected, .auth)
    }

    func testTimeout() async throws {
        let result = try await probe(.socks5, reply: Data())
        XCTAssertEqual(result, .timeout)
    }
}
