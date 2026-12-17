import AppKit
import Network

struct EnvironmentCheck: Equatable {
    var proxyBridgeOK: Bool?
    var proxyBridgeError: String?
    var geminiAppOK: Bool?
    var geminiAppError: String?
    var checkedAt: Date?
}

enum Services {
    static let cli = "/Applications/ProxyBridge.app/Contents/MacOS/ProxyBridge"
    static let home = FileManager.default.homeDirectoryForCurrentUser

    private static let requiredApps: [(name: String, id: String, team: String)] = [
        ("ProxyBridge", "com.interceptsuite.ProxyBridge", "L4HJT32Z59"),
        ("Gemini", Profile.app, "EQHXZ8M8AV")
    ]

    private static func verifyApp(name: String, id: String, team: String) -> String? {
        let app = "/Applications/\(name).app"
        guard FileManager.default.fileExists(atPath: app) else { return "请先将 \(name) 安装至「应用程序」。" }
        let check = Process()
        check.executableURL = URL(fileURLWithPath: "/usr/bin/codesign")
        let requirement = "anchor apple generic and identifier \"\(id)\" and certificate leaf[subject.OU] = \"\(team)\""
        check.arguments = ["--verify", "--strict", "-R=" + requirement, app]
        check.standardError = FileHandle.nullDevice
        do { try check.run(); check.waitUntilExit() } catch { return "无法检查 \(name) 的签名。" }
        if check.terminationStatus != 0 { return "\(name) 的签名与预期不一致。" }
        return nil
    }

    static func environmentError() -> String? {
        for app in requiredApps {
            if let error = verifyApp(name: app.name, id: app.id, team: app.team) {
                return error
            }
        }
        return nil
    }

    static func environmentCheck() -> EnvironmentCheck {
        let pbError = verifyApp(name: requiredApps[0].name, id: requiredApps[0].id, team: requiredApps[0].team)
        let gmError = verifyApp(name: requiredApps[1].name, id: requiredApps[1].id, team: requiredApps[1].team)
        return EnvironmentCheck(
            proxyBridgeOK: pbError == nil,
            proxyBridgeError: pbError,
            geminiAppOK: gmError == nil,
            geminiAppError: gmError,
            checkedAt: Date()
        )
    }

    static func tun() -> Bool? {
        let file = home.appendingPathComponent("Library/Application Support/mihomo-party/work/config.yaml")
        guard let str = try? String(contentsOf: file, encoding: .utf8) else { return nil }
        var inside = false
        for line in str.split(separator: "\n") {
            if line == "tun:" { inside = true; continue }
            if inside && !line.hasPrefix(" ") { break }
            if inside && line.hasPrefix("  enable: ") {
                return Bool(line.dropFirst(10).trimmingCharacters(in: .whitespaces))
            }
        }
        return nil
    }

    static func latestAuth() -> AuthSnapshot {
        let dir = home.appendingPathComponent("Library/Caches/com.google.GeminiMacOS/Logs")
        guard let files = try? FileManager.default.contentsOfDirectory(atPath: dir.path),
              let last = files.filter({ $0.hasPrefix("diagnostic") && $0.hasSuffix(".log") }).max(),
              let handle = try? FileHandle(forReadingFrom: dir.appendingPathComponent(last)) else { return .init() }
        defer { try? handle.close() }
        let size = (try? handle.seekToEnd()) ?? 0
        try? handle.seek(toOffset: size > 2_097_152 ? size - 2_097_152 : 0)
        guard let data = try? handle.read(upToCount: 2_097_152) else { return .init() }
        return .parse(String(decoding: data, as: UTF8.self))
    }
}

// Only test the local SOCKS5 handshake. No external site or account is needed.
final class Handshake {
    private let queue = DispatchQueue(label: "GeminiProxy.socks")
    private let conn = NWConnection(host:"127.0.0.1", port:7890, using:.tcp)
    private var done = false
    func run(_ reply: @escaping (Bool, Double?) -> Void) {
        let started = DispatchTime.now().uptimeNanoseconds
        func finish(_ ok: Bool) {
            guard !self.done else { return }
            let elapsed = Double(DispatchTime.now().uptimeNanoseconds - started) / 1_000_000
            self.done = true
            self.conn.stateUpdateHandler = nil
            self.conn.cancel()
            DispatchQueue.main.async { reply(ok, ok ? elapsed : nil) }
        }
        conn.stateUpdateHandler = { [self] status in
            switch status {
            case .failed, .waiting: finish(false)
            case .ready:
                conn.send(content: Data([5,1,0]), completion: .contentProcessed { [self] error in
                    guard error == nil else { finish(false); return }
                    conn.receive(minimumIncompleteLength: 2, maximumLength: 2) { data, _, _, _ in
                        finish(data == Data([5,0]))
                    }
                })
            default: break
            }
        }
        conn.start(queue: queue)
        queue.asyncAfter(deadline: .now()+2) { finish(false) }
    }
}

// Drain both channels in order. Only typed events ever reach the UI.
final class BridgeProcess {
    private let process = Process()
    private let finished = DispatchSemaphore(value:0)
    func awaitExit() {
        if running { _ = finished.wait(timeout:.now()+6) }
    }
    private let output = Pipe()
    private let input = Pipe()
    var running: Bool { process.isRunning }

    func start(onEvent: @escaping (BridgeEvent)->Void, exit: @escaping (Int32)->Void) throws {
        let profile = try Profile.data()
        process.executableURL = URL(fileURLWithPath: Services.cli)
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
                    if let event = BridgeEvent.parse(line) {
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
        try input.fileHandleForWriting.write(contentsOf: profile)
    }
    func stop() {
        if running { process.terminate() }
    }
}

