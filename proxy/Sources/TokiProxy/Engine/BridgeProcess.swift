import Foundation
// Drain both channels in order. Only typed events ever reach the UI.
protocol BridgeSession: AnyObject {
    var running: Bool { get }
    func start(profile: Profile, data: Data, cli: URL, onEvent: @escaping (BridgeEvent) -> Void,
               exit: @escaping (Int32) -> Void) throws
    func start(profile: Profile, data: Data, cli: URL, onBatch: @escaping ([BridgeEvent]) -> Void,
               exit: @escaping (Int32) -> Void) throws
    func stop()
    func awaitExit()
}

extension BridgeSession {
    func start(profile: Profile, data: Data, cli: URL, onBatch: @escaping ([BridgeEvent]) -> Void,
               exit: @escaping (Int32) -> Void) throws {
        try start(profile: profile, data: data, cli: cli, onEvent: { onBatch([$0]) }, exit: exit)
    }
}

final class BridgeProcess: BridgeSession {
    private static let forwardedCoalesceDelay: DispatchTimeInterval = .milliseconds(200)
    private static let forwardedFlushThreshold = 64

    private let process = Process()
    private let finished = DispatchSemaphore(value: 0)
    private let batchQueue = DispatchQueue(label: "TokiProxy.bridge.batch")
    func awaitExit() {
        if running { _ = finished.wait(timeout: .now() + 6) }
    }
    private let output = Pipe()
    private let input = Pipe()
    var running: Bool { process.isRunning }

    func start(profile: Profile, data: Data, cli: URL, onEvent: @escaping (BridgeEvent) -> Void, exit: @escaping (Int32) -> Void) throws {
        try start(profile: profile, data: data, cli: cli, onBatch: { batch in
            for event in batch { onEvent(event) }
        }, exit: exit)
    }

    func start(profile: Profile, data: Data, cli: URL, onBatch: @escaping ([BridgeEvent]) -> Void, exit: @escaping (Int32) -> Void) throws {
        process.executableURL = cli
        process.arguments = ["--cli", "--profile", "-", "--verbose", "2"]
        // No Toki service environment or diagnostic arguments are passed to the CLI.
        process.environment = ProcessInfo.processInfo.environment.filter { ["PATH", "HOME", "TMPDIR", "LANG", "USER", "LOGNAME", "__CF_USER_TEXT_ENCODING"].contains($0.key) }
        process.standardOutput = output
        process.standardError = output
        process.standardInput = input
        try process.run()
        DispatchQueue.global(qos: .utility).async { [self] in
            var rest = Data()
            var pendingForwarded = [BridgeEvent]()
            var flushWorkItem: DispatchWorkItem?

            func flushLocked() {
                flushWorkItem?.cancel()
                flushWorkItem = nil
                guard !pendingForwarded.isEmpty else { return }
                let batch = pendingForwarded
                pendingForwarded.removeAll(keepingCapacity: true)
                DispatchQueue.main.async { onBatch(batch) }
            }

            func scheduleFlushLocked() {
                guard flushWorkItem == nil else { return }
                let item = DispatchWorkItem {
                    flushLocked()
                }
                flushWorkItem = item
                batchQueue.asyncAfter(deadline: .now() + Self.forwardedCoalesceDelay, execute: item)
            }

            while true {
                let chunk = output.fileHandleForReading.availableData
                if chunk.isEmpty { break }
                rest.append(chunk)
                var parsed = [BridgeEvent]()
                var start = rest.startIndex
                while start < rest.endIndex, let newline = rest[start...].firstIndex(of: 10) {
                    let line = String(decoding: rest[start..<newline], as: UTF8.self)
                    start = rest.index(after: newline)
                    if let event = profile.parse(line) {
                        parsed.append(event)
                    }
                }
                if start > rest.startIndex {
                    rest.removeSubrange(..<start)
                }
                if rest.count > 65536 { rest.removeAll() }
                if !parsed.isEmpty {
                    batchQueue.sync {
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
                                DispatchQueue.main.async { onBatch(batch) }
                            }
                        }
                    }
                }
            }
            batchQueue.sync {
                flushLocked()
            }
            process.waitUntilExit()
            finished.signal()
            let code = process.terminationStatus
            DispatchQueue.main.async { exit(code) }
        }
        defer { try? input.fileHandleForWriting.close() }
        try input.fileHandleForWriting.write(contentsOf: data)
    }
    func stop() {
        if running { process.terminate() }
    }
}
