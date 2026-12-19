import Foundation
// Drain both channels in order. Only typed events ever reach the UI.
protocol BridgeSession: AnyObject {
    var running: Bool { get }
    func start(profile: Profile, data: Data, cli: URL, onEvent: @escaping (BridgeEvent) -> Void,
               exit: @escaping (Int32) -> Void) throws
    func stop()
    func awaitExit()
}

final class BridgeProcess: BridgeSession {
    private let process = Process()
    private let finished = DispatchSemaphore(value:0)
    func awaitExit() {
        if running { _ = finished.wait(timeout:.now()+6) }
    }
    private let output = Pipe()
    private let input = Pipe()
    var running: Bool { process.isRunning }

    func start(profile: Profile, data: Data, cli: URL, onEvent: @escaping (BridgeEvent)->Void, exit: @escaping (Int32)->Void) throws {
        process.executableURL = cli
        process.arguments = ["--cli","--profile","-","--verbose","2"]
        // No Toki service environment or diagnostic arguments are passed to the CLI.
        process.environment = ProcessInfo.processInfo.environment.filter { ["PATH","HOME","TMPDIR","LANG","USER","LOGNAME","__CF_USER_TEXT_ENCODING"].contains($0.key) }
        process.standardOutput = output
        process.standardError = output
        process.standardInput = input
        try process.run()
        DispatchQueue.global(qos:.utility).async { [self] in
            var rest = Data()
            while true {
                let chunk = output.fileHandleForReading.availableData
                if chunk.isEmpty { break }
                rest.append(chunk)
                while let newline = rest.firstIndex(of:10) {
                    let line = String(decoding:rest[..<newline], as:UTF8.self)
                    rest.removeSubrange(...newline)
                    if let event = profile.parse(line) {
                        DispatchQueue.main.async { onEvent(event) }
                    }
                }
                if rest.count > 65536 { rest.removeAll() }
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
