import Darwin
import Foundation

// Drain both channels in order. Only typed events ever reach the UI.
protocol BridgeSession: AnyObject {
    var running: Bool { get }
    func start(
        profile: Profile, data: Data, cli: URL, onEvent: @escaping @MainActor (BridgeEvent) -> Void,
        exit: @escaping @MainActor (Int32) -> Void) throws
    func start(
        profile: Profile, data: Data, cli: URL, onBatch: @escaping @MainActor ([BridgeEvent]) -> Void,
        exit: @escaping @MainActor (Int32) -> Void) throws
    func stop()
    func awaitExit()
}

extension BridgeSession {
    func start(
        profile: Profile, data: Data, cli: URL, onBatch: @escaping @MainActor ([BridgeEvent]) -> Void,
        exit: @escaping @MainActor (Int32) -> Void
    ) throws {
        try start(profile: profile, data: data, cli: cli, onEvent: { onBatch([$0]) }, exit: exit)
    }
}

/// All mutable buffer state is strictly confined to `batchQueue`.
private final class ForwardedBatchBuffer: @unchecked Sendable {
    private static let forwardedCoalesceDelay: DispatchTimeInterval = .milliseconds(200)
    private static let forwardedFlushThreshold = 64

    private let queue: DispatchQueue
    private let onBatch: @MainActor ([BridgeEvent]) -> Void
    private var pendingForwarded = [BridgeEvent]()
    private var flushWorkItem: DispatchWorkItem?

    init(queue: DispatchQueue, onBatch: @escaping @MainActor ([BridgeEvent]) -> Void) {
        self.queue = queue
        self.onBatch = onBatch
    }

    func enqueue(_ parsed: [BridgeEvent]) {
        queue.sync {
            for event in parsed {
                if case .forwarded = event {
                    pendingForwarded.append(event)
                    if pendingForwarded.count >= Self.forwardedFlushThreshold {
                        flushLocked()
                    } else {
                        scheduleFlushLocked()
                    }
                } else {
                    flushWorkItem?.cancel()
                    flushWorkItem = nil
                    var batch = pendingForwarded
                    pendingForwarded.removeAll(keepingCapacity: true)
                    batch.append(event)
                    let deliver = onBatch
                    DispatchQueue.main.async {
                        MainActor.assumeIsolated { deliver(batch) }
                    }
                }
            }
        }
    }

    func flush() {
        queue.sync { flushLocked() }
    }

    private func flushLocked() {
        flushWorkItem?.cancel()
        flushWorkItem = nil
        guard !pendingForwarded.isEmpty else { return }
        let batch = pendingForwarded
        pendingForwarded.removeAll(keepingCapacity: true)
        let deliver = onBatch
        DispatchQueue.main.async {
            MainActor.assumeIsolated { deliver(batch) }
        }
    }

    private func scheduleFlushLocked() {
        guard flushWorkItem == nil else { return }
        let item = DispatchWorkItem { [weak self] in
            self?.flushLocked()
        }
        flushWorkItem = item
        queue.asyncAfter(deadline: .now() + Self.forwardedCoalesceDelay, execute: item)
    }
}

/// Process, Pipe, and Semaphore references are configured on start before the
/// single background reader thread observes them; UI callbacks hop to MainActor.
final class BridgeProcess: BridgeSession, @unchecked Sendable {
    static let readBufferSize = 8192
    static let maxLineBufferBytes = 65_536
    private static let viaMarker = Array(" via ".utf8)
    private static let socks5Prefix = Array("SOCKS5 ".utf8)
    private static let httpPrefix = Array("HTTP ".utf8)

    private let process = Process()
    private let finished = DispatchSemaphore(value: 0)
    private let batchQueue = DispatchQueue(label: "TokiProxy.bridge.batch")
    func awaitExit() {
        if running { _ = finished.wait(timeout: .now() + 6) }
    }
    private let output = Pipe()
    private let input = Pipe()
    var running: Bool { process.isRunning }

    /// Fast-path filter on raw UTF-8 line bytes matching `Profile.parse(_:)`.
    /// ProxyBridge CLI `--verbose 2` logs every unmatched system connection as
    /// `[time] ... via Direct (no rule)`; skipping those before `String`
    /// decoding avoids per-line allocations without altering parsed events.
    static func shouldDecodeLine(_ bytes: ArraySlice<UInt8>) -> Bool {
        guard let first = bytes.first else { return false }
        guard first == UInt8(ascii: "[") else { return true }
        guard let viaEnd = lastMatchEnd(of: viaMarker, in: bytes) else { return false }
        let label = bytes[viaEnd...]
        return label.starts(with: socks5Prefix) || label.starts(with: httpPrefix)
    }

    private static func lastMatchEnd(of needle: [UInt8], in haystack: ArraySlice<UInt8>) -> Int? {
        let needleCount = needle.count
        guard needleCount > 0, haystack.count >= needleCount else { return nil }
        let lower = haystack.startIndex
        var index = haystack.endIndex - needleCount
        while index >= lower {
            if haystack[index] == needle[0],
                haystack[index..<(index + needleCount)].elementsEqual(needle)
            {
                return index + needleCount
            }
            index -= 1
        }
        return nil
    }

    /// Reads a pipe with a single reused buffer and drains an `autoreleasepool`
    /// after every read so long-lived GCD reader loops never accumulate
    /// Foundation/ObjC temporary objects.
    static func drainStream<Event>(
        fileDescriptor: Int32,
        bufferSize: Int = readBufferSize,
        maxLineBytes: Int = maxLineBufferBytes,
        parse: (ArraySlice<UInt8>) -> Event?,
        onBatch: ([Event]) -> Void
    ) {
        let capacity = max(64, bufferSize)
        let retainLimit = min(maxLineBytes, capacity * 2)
        var chunk = [UInt8](repeating: 0, count: capacity)
        var rest = [UInt8]()
        rest.reserveCapacity(capacity)
        var parsed = [Event]()
        var droppingOversizedLine = false

        while true {
            let bytesRead: Int = chunk.withUnsafeMutableBytes { raw in
                guard let base = raw.baseAddress else { return 0 }
                while true {
                    let count = Darwin.read(fileDescriptor, base, raw.count)
                    if count < 0 && errno == EINTR { continue }
                    return count
                }
            }
            if bytesRead <= 0 { break }

            autoreleasepool {
                var incomingStart = 0
                if droppingOversizedLine {
                    guard let newline = chunk[0..<bytesRead].firstIndex(of: 10) else {
                        return
                    }
                    droppingOversizedLine = false
                    incomingStart = newline + 1
                }

                if incomingStart < bytesRead {
                    rest.append(contentsOf: chunk[incomingStart..<bytesRead])
                }

                var start = 0
                while start < rest.count, let newline = rest[start...].firstIndex(of: 10) {
                    var lineEnd = newline
                    if lineEnd > start && rest[lineEnd - 1] == 13 {
                        lineEnd -= 1
                    }
                    if lineEnd - start <= maxLineBytes, let event = parse(rest[start..<lineEnd]) {
                        parsed.append(event)
                    }
                    start = newline + 1
                }

                if start > 0 {
                    if start == rest.count {
                        rest.removeAll(keepingCapacity: rest.capacity <= retainLimit)
                    } else {
                        rest.removeFirst(start)
                    }
                }

                if rest.count > maxLineBytes {
                    rest.removeAll(keepingCapacity: false)
                    droppingOversizedLine = true
                }

                if !parsed.isEmpty {
                    onBatch(parsed)
                    parsed.removeAll(keepingCapacity: parsed.capacity <= 64)
                }
            }
        }
    }

    func start(profile: Profile, data: Data, cli: URL, onEvent: @escaping @MainActor (BridgeEvent) -> Void, exit: @escaping @MainActor (Int32) -> Void) throws {
        try start(
            profile: profile, data: data, cli: cli,
            onBatch: { batch in
                for event in batch { onEvent(event) }
            }, exit: exit)
    }

    func start(profile: Profile, data: Data, cli: URL, onBatch: @escaping @MainActor ([BridgeEvent]) -> Void, exit: @escaping @MainActor (Int32) -> Void) throws
    {
        process.executableURL = cli
        // ProxyBridge CLI 4.3.0 --verbose levels: 0 silent, 1 log messages only,
        // 2 connections only, 3 both. Level 2 is required for forwarded connection
        // tracking and scope enforcement; Direct (no rule) lines are filtered on
        // raw UTF-8 bytes in drainStream before String decoding.
        process.arguments = ["--cli", "--profile", "-", "--verbose", "2"]
        // No Toki service environment or diagnostic arguments are passed to the CLI.
        process.environment = ProcessInfo.processInfo.environment.filter {
            ["PATH", "HOME", "TMPDIR", "LANG", "USER", "LOGNAME", "__CF_USER_TEXT_ENCODING"].contains($0.key)
        }
        process.standardOutput = output
        process.standardError = output
        process.standardInput = input
        try process.run()
        try? output.fileHandleForWriting.close()
        let buffer = ForwardedBatchBuffer(queue: batchQueue, onBatch: onBatch)
        DispatchQueue.global(qos: .utility).async { [self] in
            let readHandle = output.fileHandleForReading
            withExtendedLifetime(readHandle) {
                Self.drainStream(
                    fileDescriptor: readHandle.fileDescriptor,
                    parse: { bytes in
                        guard Self.shouldDecodeLine(bytes) else { return nil }
                        return profile.parse(String(decoding: bytes, as: UTF8.self))
                    },
                    onBatch: { batch in
                        buffer.enqueue(batch)
                    }
                )
            }
            try? readHandle.close()
            buffer.flush()
            process.waitUntilExit()
            finished.signal()
            let code = process.terminationStatus
            DispatchQueue.main.async {
                MainActor.assumeIsolated { exit(code) }
            }
        }
        defer { try? input.fileHandleForWriting.close() }
        try input.fileHandleForWriting.write(contentsOf: data)
    }
    func stop() {
        if running { process.terminate() }
    }
}
