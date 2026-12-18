import Foundation
import Darwin
import TokiCore

/// Matches the exit codes of cmd/toki-collector. The payload stays in the atomic v2 cache.
public enum CollectionResult: Int32, Sendable {
    case success = 0, failed, partial, busy, incompatible, backupFailed, timeout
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
        Collector(executable: Bundle.main.bundleURL.appending(path: "Contents/Helpers/TokiCollector"),
                  directory: SnapshotFileSource.local.directory)
    }

    public func refresh() async throws -> CollectionResult {
        try Task.checkCancellation()
        let process = Process()
        process.executableURL = executable
        process.arguments = ["refresh"]
        var environment = ProcessInfo.processInfo.environment
        environment["DECADE_DATA_DIR"] = directory.path
        process.environment = environment
        process.standardInput = FileHandle.nullDevice
        process.standardOutput = FileHandle.nullDevice
        process.standardError = FileHandle.nullDevice
        try process.run()
        let deadline = ContinuousClock.now + timeout
        do {
            while process.isRunning {
                if ContinuousClock.now >= deadline {
                    await Self.stop(process)
                    return .timeout
                }
                try await Task.sleep(for: .milliseconds(125))
            }
        } catch {
            await Self.stop(process)
            throw error
        }
        guard process.terminationReason == .exit else { return .failed }
        return CollectionResult(rawValue: process.terminationStatus) ?? .failed
    }

    // Foundation reaps the child. Cleanup must not inherit cancellation or
    // block a cooperative thread in waitUntilExit on a stopped run loop.
    private static func stop(_ process: Process) async {
        await Task.detached {
            guard process.isRunning else { return }
            process.terminate()
            for _ in 0..<20 {
                guard process.isRunning else { return }
                try? await Task.sleep(for: .milliseconds(25))
            }
            guard process.isRunning else { return }
            kill(process.processIdentifier, SIGKILL)
            for _ in 0..<20 where process.isRunning {
                try? await Task.sleep(for: .milliseconds(25))
            }
        }.value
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
           (try? JSONDecoder().decode(Preferences.self, from: data)) != nil {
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
