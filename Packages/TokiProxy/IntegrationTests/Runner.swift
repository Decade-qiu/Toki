import AppKit

@testable import TokiProxy

// An opt-in executable. Loads the real session manager with a separate configuration store.
@main struct LiveCheck {
    struct Failure: Error, CustomStringConvertible { let description: String }
    static func require(_ ok: Bool, _ reason: String) throws {
        if !ok { throw Failure(description: reason) }
    }
    @MainActor static func waitFor(_ state: Phase, _ model: Model) async throws {
        for _ in 0..<240 {
            if model.phase == state { return }
            if model.phase == .failed { break }
            try await Task.sleep(for: .milliseconds(100))
        }
        throw Failure(description: "Expected \(state), got \(model.phase) · \(model.issue?.english ?? "timeout")")
    }

    @MainActor static func main() async {
        let root = URL(fileURLWithPath: FileManager.default.currentDirectoryPath)
        let store = ConfigurationStore(file: root.appending(path: "test-proxy.json"))
        let model = Model(store: store)
        do {
            let args = CommandLine.arguments
            let host = args[1]
            let port = args[2]
            let other = args[3]
            let token = args[6]
            let socks = Endpoint(name: "SOCKS", host: "127.0.0.1", port: Int(args[4])!)
            let http = Endpoint(name: "HTTP", kind: .http, host: "127.0.0.1", port: Int(args[5])!)
            func target(_ name: String) -> URL { root.appending(path: name + ".app") }
            var config = ProxyConfiguration()
            config.put(socks, preferred: true)
            config.put(http, preferred: false)
            for name in ["TokiProbeA", "TokiProbeB"] {
                guard var app = AppCatalog.application(target(name), endpoint: name == "TokiProbeA" ? socks.id : http.id, ports: port)
                else { throw Failure(description: "fixture bundle unavailable") }
                app.rules[0].hosts = host
                if name == "TokiProbeA" {
                    app.helperPaths = EmbeddedTools.candidates(in: app.path)
                    try require(app.helpers.count == 1, "embedded helper missing")
                }
                config.applications.append(app)
            }
            try store.save(config)
            model.load()
            func attempt(_ name: String, _ expected: String, _ to: String? = nil, _ address: String? = nil) throws {
                let proc = Process()
                let out = Pipe()
                proc.executableURL =
                    name == "TokiProbeHelper"
                    ? target("TokiProbeA").appending(path: "Contents/Helpers/TokiProbeHelper") : Bundle(url: target(name))?.executableURL
                proc.arguments = [address ?? host, to ?? port, token]
                proc.standardOutput = out
                try proc.run()
                proc.waitUntilExit()
                let reply = String(decoding: out.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
                let label = reply.split(separator: " ").first.map(String.init) ?? "no reply"
                print("\(name) expected \(expected) received \(label) status=\(proc.terminationStatus)")
                try require(reply == "\(expected) \(token)\n", "unexpected path or missing origin response")
            }
            try attempt("TokiProbeA", "DIRECT")
            let check = EngineCheck.inspect()
            print("CLI", check.version ?? "?", "signed", check.signatureOK, "extension", check.extensionState)
            if args.contains("--preflight") {
                try require(check.signatureOK, "CLI not signed")
                for node in [socks, http] { try require(await model.test(node).ok, "proxy probe failed") }
                print("Preflight passed without starting ProxyBridge")
                return
            }
            try require(check.issue == nil && check.extensionState == .active, "CLI occupied or extension not authorized")
            model.start()
            try await waitFor(.running, model)
            print("Profile live with 2 endpoints, 2 apps, 2 rules")
            try attempt("TokiProbeA", "SOCKS")
            try attempt("TokiProbeB", "HTTP")
            try attempt("TokiProbeHelper", "SOCKS")
            try attempt("TokiProbeOther", "DIRECT")
            try attempt("TokiProbeA", "DIRECT", other)
            try attempt("TokiProbeA", "DIRECT", port, "127.0.0.1")
            try await Task.sleep(for: .milliseconds(2100))
            let counts = config.applications.map { model.session.counts[$0.id, default: 0] }
            print("Attributed connections:", counts)
            try require(counts == [2, 1], "incorrect app attribution")
            config.applications[0].endpointID = http.id
            config.applications[1].enabled = false
            try model.save(config)
            try await waitFor(.running, model)
            print("Reload confirmed")
            try attempt("TokiProbeA", "HTTP")
            try attempt("TokiProbeB", "DIRECT")
            model.stop()
            try await waitFor(.stopped, model)
            try await Task.sleep(for: .milliseconds(700))
            try attempt("TokiProbeA", "DIRECT")
            print("PASS: cleanup confirmed, direct route restored")
        } catch {
            print("FAILED", error)
            if model.child != nil {
                model.stop()
                try? await waitFor(.stopped, model)
                model.child?.awaitExit()
            }
            exit(1)
        }
    }
}
