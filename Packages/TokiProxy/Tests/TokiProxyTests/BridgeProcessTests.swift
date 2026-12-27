import Foundation
import XCTest

@testable import TokiProxy

private final class AutoreleaseCanary: NSObject, @unchecked Sendable {
    private let onDeinit: @Sendable () -> Void

    init(onDeinit: @escaping @Sendable () -> Void) {
        self.onDeinit = onDeinit
        super.init()
    }

    deinit {
        onDeinit()
    }
}

private final class AutoreleaseCanaryFactory: NSObject, @unchecked Sendable {
    private let onDeinit: @Sendable () -> Void

    init(onDeinit: @escaping @Sendable () -> Void) {
        self.onDeinit = onDeinit
        super.init()
    }

    // Calling via `perform(_:)` goes through `objc_msgSend` without Swift's
    // `objc_retainAutoreleasedReturnValue` handoff, guaranteeing the returned
    // object is placed into the active thread's autorelease pool.
    @objc func makeCanary() -> AnyObject {
        AutoreleaseCanary(onDeinit: onDeinit)
    }
}

private final class LockedLines: @unchecked Sendable {
    private let lock = NSLock()
    private var storage = [String]()

    func append(_ batch: [String]) {
        lock.lock()
        storage.append(contentsOf: batch)
        lock.unlock()
    }

    var values: [String] {
        lock.lock()
        defer { lock.unlock() }
        return storage
    }
}

private final class SendableHandle: @unchecked Sendable {
    let handle: FileHandle
    init(_ handle: FileHandle) { self.handle = handle }
}

final class BridgeProcessTests: XCTestCase {
    private func sampleProfile() throws -> Profile {
        var config = ProxyConfiguration()
        let endpoint = Endpoint(
            id: UUID(uuidString: "BCBD0411-70A7-43AF-AEFE-93FBF95799BA")!,
            name: "Local",
            kind: .socks5,
            host: "127.0.0.1",
            port: 1080
        )
        config.put(endpoint, preferred: true)
        config.applications = [
            ProxyApplication(
                bundleID: "org.test.app",
                name: "Test App",
                executable: "Test App",
                path: "/Applications/Test App.app",
                endpointID: endpoint.id,
                rules: [ForwardRule(ports: "443")]
            )
        ]
        return try Profile(config)
    }

    func testShouldDecodeLineMatchesProfileParseAndSkipsDirectNoise() throws {
        let profile = try sampleProfile()
        let ignoredLines = [
            "",
            "[21:03:27] TCP QQ -> 113.240.75.249:443 via Direct (no rule)",
            "[21:03:30] UDP WeChat -> unknown:unknown via Direct (no rule)",
            "[21:03:32] TCP Test App -> 1.1.1.1:443 via Direct",
            "[21:03:33] TCP via SOCKS5 fake -> 1.1.1.1:443 via Direct (no rule)",
            "[21:03:34] bracketed line without marker",
        ]
        for line in ignoredLines {
            let bytes = Array(line.utf8)
            XCTAssertFalse(BridgeProcess.shouldDecodeLine(bytes[...]), "Expected ignored: \(line)")
            XCTAssertNil(profile.parse(line), "Profile.parse must also ignore: \(line)")
        }

        let decodedLines = [
            "Extension: active",
            "Extension: waiting for your approval",
            "DNS proxy: off (host name rules and send hostname do not work)",
            "DNS proxy: on",
            "Profile \"Toki\": 1 proxies, 1 rules applied",
            "Redirecting traffic. Press Ctrl+C to stop.",
            "Rules cleared, tunnel stopped.",
            "ERROR: app is running",
            "warning: unexpected state",
            "[15:25:46] TCP Test App -> 192.0.2.4:443 via SOCKS5 127.0.0.1:1080",
            "[15:25:47] TCP Test App -> 192.0.2.4:443 via HTTP 127.0.0.1:8080",
            "[15:25:48] UDP Test App -> 192.0.2.4:443 via SOCKS5 127.0.0.1:1080",
            "[15:25:49] malformed line via SOCKS5 127.0.0.1:1080",
        ]
        for line in decodedLines {
            let bytes = Array(line.utf8)
            XCTAssertTrue(BridgeProcess.shouldDecodeLine(bytes[...]), "Expected decoded: \(line)")
        }
    }

    func testDrainStreamDrainsAutoreleasePoolOnEveryReadBeforeEOF() throws {
        let pipe = Pipe()
        let readBox = SendableHandle(pipe.fileHandleForReading)
        let firstLineParsed = DispatchSemaphore(value: 0)
        let canaryReleased = DispatchSemaphore(value: 0)
        let readerFinished = DispatchSemaphore(value: 0)
        let factory = AutoreleaseCanaryFactory {
            canaryReleased.signal()
        }

        DispatchQueue.global(qos: .utility).async {
            let readHandle = readBox.handle
            withExtendedLifetime(readHandle) {
                BridgeProcess.drainStream(
                    fileDescriptor: readHandle.fileDescriptor,
                    parse: { bytes -> String? in
                        _ = factory.perform(#selector(AutoreleaseCanaryFactory.makeCanary))
                        // Confirm the canary actually entered the active autorelease pool
                        // rather than being freed synchronously by ARC.
                        XCTAssertEqual(canaryReleased.wait(timeout: .now()), .timedOut)
                        return String(decoding: bytes, as: UTF8.self)
                    },
                    onBatch: { _ in
                        firstLineParsed.signal()
                    }
                )
            }
            try? readHandle.close()
            readerFinished.signal()
        }

        // Write a line while keeping the pipe open so the GCD closure cannot return.
        try pipe.fileHandleForWriting.write(contentsOf: Data("first line\n".utf8))
        XCTAssertEqual(firstLineParsed.wait(timeout: .now() + 2), .success)

        // The autoreleased canary created during iteration 1 must be deallocated
        // before EOF; without a per-iteration autoreleasepool it stays alive until
        // the write handle closes.
        XCTAssertEqual(
            canaryReleased.wait(timeout: .now() + 2),
            .success,
            "Autoreleased object was retained across read iterations until pipe EOF"
        )

        try pipe.fileHandleForWriting.close()
        XCTAssertEqual(readerFinished.wait(timeout: .now() + 2), .success)
    }

    func testDrainStreamHandlesPartialChunksUTF8CRLFAndOversizedLines() throws {
        let pipe = Pipe()
        let readBox = SendableHandle(pipe.fileHandleForReading)
        let received = LockedLines()
        let done = DispatchSemaphore(value: 0)

        DispatchQueue.global(qos: .utility).async {
            let readHandle = readBox.handle
            withExtendedLifetime(readHandle) {
                BridgeProcess.drainStream(
                    fileDescriptor: readHandle.fileDescriptor,
                    bufferSize: 64,
                    maxLineBytes: 128,
                    parse: { bytes in
                        String(decoding: bytes, as: UTF8.self)
                    },
                    onBatch: { batch in
                        received.append(batch)
                    }
                )
            }
            try? readHandle.close()
            done.signal()
        }

        let writer = pipe.fileHandleForWriting
        // Split a UTF-8 line across chunks (multi-byte Chinese character split mid-sequence).
        let utf8Line = Data("prefix-中文-suffix\r\n".utf8)
        let splitAt = 8
        try writer.write(contentsOf: utf8Line.prefix(splitAt))
        try writer.write(contentsOf: utf8Line.dropFirst(splitAt))

        // Oversized line exceeding maxLineBytes across multiple chunks, followed by a valid line.
        let giantLine = Data(repeating: UInt8(ascii: "x"), count: 300)
        try writer.write(contentsOf: giantLine)
        try writer.write(contentsOf: Data("tail-must-be-dropped\nRedirecting traffic.\n".utf8))

        // Trailing bytes without newline are ignored at EOF.
        try writer.write(contentsOf: Data("unterminated".utf8))
        try writer.close()

        XCTAssertEqual(done.wait(timeout: .now() + 2), .success)
        XCTAssertEqual(received.values, ["prefix-中文-suffix", "Redirecting traffic."])
    }

    @MainActor
    func testBridgeProcessStreamsEventsFiltersDirectNoiseAndExitsCleanly() async throws {
        let profile = try sampleProfile()
        let dir = FileManager.default.temporaryDirectory.appending(path: "toki-bridge-test-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }

        let argsRecord = dir.appending(path: "args.txt")
        let fakeCLI = dir.appending(path: "fake-proxybridge.sh")
        let script = """
            #!/bin/sh
            printf '%s\n' "$@" > "\(argsRecord.path)"
            cat >/dev/null
            printf 'ProxyBridge CLI 4.3.0\n'
            printf 'Extension: active\n'
            printf 'DNS proxy: off (host name rules and send hostname do not work)\n'
            printf 'Profile "Toki": 1 proxies, 1 rules applied\n'
            printf 'Redirecting traffic. Press Ctrl+C to stop.\n'
            i=1
            while [ "$i" -le 2000 ]; do
              printf '[12:00:00] TCP NoiseApp -> 198.51.100.1:443 via Direct (no rule)\n'
              if [ "$i" -eq 400 ] || [ "$i" -eq 800 ] || [ "$i" -eq 1200 ] || [ "$i" -eq 1600 ] || [ "$i" -eq 2000 ]; then
                printf '[12:00:01] TCP Test App -> 192.0.2.4:443 via SOCKS5 127.0.0.1:1080\n'
              fi
              i=$((i + 1))
            done
            printf 'Rules cleared, tunnel stopped.\n'
            exit 0
            """
        try Data(script.utf8).write(to: fakeCLI)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: fakeCLI.path)

        let bridge = BridgeProcess()
        var events = [BridgeEvent]()
        var exitCode: Int32?

        try bridge.start(
            profile: profile,
            data: Data("{\"name\":\"Toki\"}".utf8),
            cli: fakeCLI,
            onBatch: { batch in
                events.append(contentsOf: batch)
            },
            exit: { code in
                exitCode = code
            }
        )

        for _ in 0..<200 where exitCode == nil {
            try await Task.sleep(for: .milliseconds(25))
        }
        bridge.awaitExit()

        XCTAssertEqual(exitCode, 0)
        let recordedArgs = try String(contentsOf: argsRecord, encoding: .utf8)
            .split(separator: "\n")
            .map(String.init)
        XCTAssertEqual(recordedArgs, ["--cli", "--profile", "-", "--verbose", "2"])

        let forwarded = events.compactMap { event -> ForwardedConnection? in
            if case .forwarded(let connection) = event { return connection }
            return nil
        }
        XCTAssertEqual(forwarded.count, 5)
        XCTAssertTrue(forwarded.allSatisfy { $0.appID == "org.test.app" && $0.destination == "192.0.2.4:443" })
        XCTAssertTrue(events.contains(.extensionActive))
        XCTAssertTrue(events.contains(.dnsOff))
        XCTAssertTrue(events.contains(.rules))
        XCTAssertTrue(events.contains(.ready))
        XCTAssertTrue(events.contains(.stopped))
        XCTAssertFalse(
            events.contains {
                if case .failure = $0 { return true }
                return false
            })
    }
}
