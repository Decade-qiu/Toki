import AppKit
import SwiftUI

extension Integration {
    // Run on the initial AppKit thread, before opening Toki's data store or server.
    @objc static func runDiagnostic() -> Int32 {
        let args = CommandLine.arguments
        guard args.count > 1 else { return 2 }
        switch args[1] {
        case "--check":
            let issue = Services.environmentError()
            let auth = Services.latestAuth()
            let tun = Services.tun()
            print(issue ?? "signatures OK")
            print("TUN:", tun.map(String.init) ?? "unknown")
            print("auth times:", auth.received != nil, auth.next != nil)
            var handshake: Bool?
            Handshake().run { ok, _ in handshake = ok }
            spin(timeout: 4) { handshake != nil }
            print("SOCKS5:", handshake == true)
            return issue == nil && tun == false && handshake == true ? 0 : 1
        case "--test-cycle":
            let model = Model()
            model.onChange = { [weak model] in
                if let model { print(model.headline); fflush(stdout) }
            }
            model.start()
            spin(timeout: 60) { !model.phase.busy }
            let ready = model.phase == .running
            if model.enabled { model.stop() }
            spin(timeout: 8) { model.child == nil }
            if let detail = model.info { print(detail) }
            return ready && model.phase == .stopped && model.child == nil ? 0 : 1
        case "--render" where args.count == 3:
            return render(to: URL(fileURLWithPath: args[2], isDirectory: true))
        default: return 2
        }
    }

    private static func spin(timeout: TimeInterval, until done: () -> Bool) {
        let deadline = Date().addingTimeInterval(timeout)
        while !done() && deadline.timeIntervalSinceNow > 0 {
            RunLoop.main.run(until: Date().addingTimeInterval(0.05))
        }
    }

    private static func render(to path: URL) -> Int32 {
        let m = Model()
        m.gemini = true; m.tun = false; m.socks = true; m.phase = .running
        m.session = ForwardSession(started: Date().addingTimeInterval(-2268))
        m.session.record(at: Date().addingTimeInterval(-120))
        m.session.record(at: Date().addingTimeInterval(-36))
        m.handshakeMS = 1.7
        m.auth.received = Date(timeIntervalSince1970: 1797492346)
        m.auth.next = m.auth.received?.addingTimeInterval(2992)
        for kind in ["light","dark","error","log"] {
            if kind == "error" {
                m.session.finish(at: Date())
                m.phase = .failed
                m.info = "转发被外部停止。请退出 ProxyBridge 主程序后重试。"
            }
            if kind == "log" {
                m.showLog = true
                m.note("本机 SOCKS5 握手成功", kind: .success)
                m.note("已加载 Gemini 的 TCP 443 转发规则", kind: .success)
            }
            let v = NSHostingView(rootView: Panel(m:m,back:{}).environment(\.colorScheme,kind == "dark" ? .dark : .light))
            v.appearance = NSAppearance(named:kind == "dark" ? .darkAqua : .aqua)
            v.sizingOptions = []
            v.frame.size = NSSize(width: 372, height: 510)
            v.layoutSubtreeIfNeeded()
            guard let rep = v.bitmapImageRepForCachingDisplay(in:v.bounds) else { return 2 }
            v.cacheDisplay(in:v.bounds,to:rep)
            guard let data = rep.representation(using:.png,properties:[:]) else { return 2 }
            do { try data.write(to:path.appendingPathComponent(kind+".png"),options:.withoutOverwriting) }
            catch { print(error.localizedDescription); return 3 }
        }
        return 0
    }
}
