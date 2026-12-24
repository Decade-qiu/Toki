import Darwin
import Foundation
import TokiCore

/// Matches the exit codes of cmd/toki-collector. The payload stays in the atomic v2 cache.
public enum CollectionResult: Int32, Sendable {
    case success = 0
    case failed, partial, busy, incompatible, backupFailed, timeout
}

private final class ProcessExitWaiter: @unchecked Sendable {
    private let lock = NSLock()
    private var finished = false
    private var waiters: [UUID: CheckedContinuation<Void, any Error>] = [:]

    func finish() {
        let pending: [CheckedContinuation<Void, any Error>]
        lock.lock()
        guard !finished else {
            lock.unlock()
            return
        }
        finished = true
        pending = Array(waiters.values)
        waiters.removeAll()
        lock.unlock()
        for continuation in pending {
            continuation.resume()
        }
    }

    private func cancel(_ id: UUID) {
        lock.lock()
        let continuation = waiters.removeValue(forKey: id)
        lock.unlock()
        continuation?.resume(throwing: CancellationError())
    }

    func wait() async throws {
        let id = UUID()
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { continuation in
                lock.lock()
                if finished {
                    lock.unlock()
                    continuation.resume()
                } else if Task.isCancelled {
                    lock.unlock()
                    continuation.resume(throwing: CancellationError())
                } else {
                    waiters[id] = continuation
                    lock.unlock()
                }
            }
        } onCancel: {
            self.cancel(id)
        }
    }
}

public struct Collector: Sendable {
    let executable: URL
    let directory: URL
    let timeout: Duration

    public init(executable: URL, directory: URL, timeout: Duration = .seconds(310)) {
        self.executable = executable
        self.directory = directory
        self.timeout = timeout
    }

    public static var bundled: Collector {
        Collector(
            executable: Bundle.main.bundleURL.appending(path: "Contents/Helpers/TokiCollector"),
            directory: SnapshotFileSource.local.directory)
    }

    public var logsDirectory: URL {
        directory.appending(path: "logs", directoryHint: .isDirectory)
    }

    public func refresh() async throws -> CollectionResult {
        do {
            let result = try await run(["refresh"], output: nil)
            if result == .timeout {
                Self.recordSanitizedDiagnostic(logsDirectory: logsDirectory, exit: "timeout", stage: "runner")
            }
            return result
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            Self.recordSanitizedDiagnostic(logsDirectory: logsDirectory, exit: "failed", stage: "launch")
            throw error
        }
    }

    public func report(_ window: ReportWindow) async throws -> Report {
        let format = Date.ISO8601FormatStyle(includingFractionalSeconds: true)
        var args: [String: Any] = [
            "start": format.format(window.start), "end": format.format(window.end),
            "zone": window.zone, "minutes": window.minutes,
        ]
        if let previous = window.comparison {
            args["previousStart"] = format.format(previous.start)
            args["previousEnd"] = format.format(previous.end)
        }
        return try await query(args, as: Report.self)
    }

    public func rhythm(_ filter: RhythmFilter, window: ReportWindow?, asOf: Date, zone: String) async throws -> [ActivityHour] {
        let format = Date.ISO8601FormatStyle(includingFractionalSeconds: true)
        var args: [String: Any] = [
            "end": format.format(window?.end ?? asOf), "zone": zone,
            "rhythm": ["source": filter.source, "model": filter.model],
        ]
        if let window { args["start"] = format.format(window.start) }
        return try await query(args, as: [ActivityHour].self)
    }

    private func query<T: Decodable>(_ args: [String: Any], as type: T.Type) async throws -> T {
        let query = String(decoding: try JSONSerialization.data(withJSONObject: args), as: UTF8.self)
        let pipe = Pipe()
        // Drain stdout concurrently, including reports larger than the pipe buffer.
        let reader = Task.detached { try pipe.fileHandleForReading.readToEnd() ?? Data() }
        defer { try? pipe.fileHandleForWriting.close() }
        guard try await run(["report", query], output: pipe) == .success else { throw SourceError.invalid }
        try? pipe.fileHandleForWriting.close()
        let data = try await reader.value
        try Task.checkCancellation()
        return try SnapshotFileSource.reportDecoder().decode(type, from: data)
    }

    private func run(_ arguments: [String], output: Pipe?) async throws -> CollectionResult {
        try Task.checkCancellation()
        let process = Process()
        process.executableURL = executable
        process.arguments = arguments
        var environment = ProcessInfo.processInfo.environment
        environment["DECADE_DATA_DIR"] = directory.path
        process.environment = environment
        process.standardInput = FileHandle.nullDevice
        if let output { process.standardOutput = output } else { process.standardOutput = FileHandle.nullDevice }
        process.standardError = FileHandle.nullDevice
        let exitWaiter = ProcessExitWaiter()
        process.terminationHandler = { _ in exitWaiter.finish() }
        try process.run()

        enum Outcome: Sendable { case exited, timedOut }
        let outcome: Outcome
        do {
            outcome = try await withThrowingTaskGroup(of: Outcome.self) { group in
                group.addTask {
                    try await exitWaiter.wait()
                    return .exited
                }
                group.addTask {
                    try await Task.sleep(for: timeout)
                    return .timedOut
                }
                defer { group.cancelAll() }
                guard let first = try await group.next() else { return .exited }
                return first
            }
        } catch {
            await Self.stop(process, waiter: exitWaiter)
            throw error
        }
        if outcome == .timedOut {
            await Self.stop(process, waiter: exitWaiter)
            return .timeout
        }
        guard process.terminationReason == .exit else { return .failed }
        return CollectionResult(rawValue: process.terminationStatus) ?? .failed
    }

    // Foundation reaps the child. Cleanup must not inherit cancellation or
    // block a cooperative thread in waitUntilExit on a stopped run loop.
    private static func stop(_ process: Process, waiter: ProcessExitWaiter) async {
        await Task.detached {
            guard process.isRunning else { return }
            process.terminate()
            if await Self.waitForExit(waiter, timeout: .milliseconds(500)) { return }
            guard process.isRunning else { return }
            kill(process.processIdentifier, SIGKILL)
            _ = await Self.waitForExit(waiter, timeout: .milliseconds(500))
        }.value
    }

    private static func waitForExit(_ waiter: ProcessExitWaiter, timeout: Duration) async -> Bool {
        (try? await withThrowingTaskGroup(of: Bool.self) { group in
            group.addTask {
                try await waiter.wait()
                return true
            }
            group.addTask {
                try await Task.sleep(for: timeout)
                return false
            }
            defer { group.cancelAll() }
            return try await group.next() ?? false
        }) ?? false
    }

    private static let maxDiagnosticLogBytes: UInt64 = 256 * 1024

    // Writes a single strictly sanitized line (timestamp, verb, exit, stage) on
    // runner-side failures that TokiCollector itself cannot record (launch/timeout).
    private static func recordSanitizedDiagnostic(logsDirectory: URL, exit: String, stage: String) {
        let fm = FileManager.default
        let dataDir = logsDirectory.deletingLastPathComponent()
        guard fm.fileExists(atPath: dataDir.path) else { return }
        try? fm.createDirectory(at: logsDirectory, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        let logURL = logsDirectory.appending(path: "collector.log")
        let timestamp = Date.ISO8601FormatStyle().format(Date())
        let line = "\(timestamp) cmd=refresh exit=\(exit) stage=\(stage)\n"
        guard let payload = line.data(using: .utf8) else { return }
        if let attrs = try? fm.attributesOfItem(atPath: logURL.path),
            let size = attrs[.size] as? UInt64,
            size + UInt64(payload.count) > maxDiagnosticLogBytes
        {
            let backupURL = logsDirectory.appending(path: "collector.log.1")
            try? fm.removeItem(at: backupURL)
            try? fm.moveItem(at: logURL, to: backupURL)
        }
        if fm.fileExists(atPath: logURL.path),
            let handle = try? FileHandle(forWritingTo: logURL)
        {
            defer { try? handle.close() }
            _ = try? handle.seekToEnd()
            try? handle.write(contentsOf: payload)
        } else {
            fm.createFile(atPath: logURL.path, contents: payload, attributes: [.posixPermissions: 0o600])
        }
    }
}

/// Main-actor ownership keeps simultaneous menu, timer and wake requests single-flight.
@MainActor
public final class RefreshCoordinator {
    private let collector: Collector
    private var worker: Task<CollectionResult, Never>?
    private let completion = DispatchGroup()
    private var stopped = false

    public init(collector: Collector) { self.collector = collector }
    public var running: Bool { worker != nil }

    public func start(onFinish: @escaping @MainActor (CollectionResult) -> Void) {
        guard !running, !stopped else { return }
        completion.enter()
        let job = Task.detached(priority: .utility) { [collector, completion] in
            defer { completion.leave() }
            return (try? await collector.refresh()) ?? CollectionResult.failed
        }
        worker = job
        Task { [weak self] in
            let result = await job.value
            guard let self, !stopped else { return }
            worker = nil
            onFinish(result)
        }
    }

    /// Only called at termination. AppKit can enter a nested event loop here,
    /// so child cleanup must complete independently of the main actor.
    public func stop() {
        stopped = true
        guard let worker else { return }
        worker.cancel()
        _ = completion.wait(timeout: .now() + 1.5)
        self.worker = nil
    }
}

public enum NativePreferences {
    public static let key = "native.preferences.v1"

    /// Import explicit preview changes once. Preserve any existing production
    /// values, including an explicit "off" for Gemini follow mode.
    public static func migrate(defaults: UserDefaults, preview: [String: Any]) {
        let marker = "native.migrated.v1"
        guard !defaults.bool(forKey: marker) else { return }
        if defaults.object(forKey: key) == nil, let data = preview[key] as? Data,
            (try? JSONDecoder().decode(Preferences.self, from: data)) != nil
        {
            defaults.set(data, forKey: key)
        }
        let follow = "GeminiProxy.follow"
        if defaults.object(forKey: follow) == nil, let enabled = preview[follow] as? Bool {
            defaults.set(enabled, forKey: follow)
        }
        if defaults.object(forKey: "native.panel.frame") == nil, let frame = preview["native.panel.frame"] as? String {
            defaults.set(frame, forKey: "native.panel.frame")
        }
        defaults.set(true, forKey: marker)
    }
}
