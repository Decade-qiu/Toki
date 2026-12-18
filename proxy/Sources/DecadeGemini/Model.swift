import AppKit
import SwiftUI

public enum ProxyTab: String, CaseIterable {
    case overview
    case config
    case logs
}

enum NoticeKind {
    case info, success, warning, error
}

enum Phase {
    case stopped, checking, enabling, running, stopping, failed
    var label: String {
        label(copy: .zh)
    }
    func label(copy: ProxyCopy) -> String {
        switch self {
        case .stopped: return copy.phaseStopped
        case .checking: return copy.phaseChecking
        case .enabling: return copy.phaseEnabling
        case .running: return copy.phaseRunning
        case .stopping: return copy.phaseStopping
        case .failed: return copy.phaseFailed
        }
    }
    var busy: Bool { self == .checking || self == .enabling || self == .stopping }
}

struct Notice: Identifiable {
    let id = UUID()
    var time = Date()
    let text: String
    var kind: NoticeKind = .info
}

@MainActor final class Model: ObservableObject {
    @Published var phase = Phase.stopped { didSet { onChange?() } }
    @Published var socks: Bool? { didSet { if oldValue != socks { onChange?() } } }
    @Published var tun: Bool?
    @Published var probing = false
    @Published var gemini = false
    @Published var info: String?
    @Published var session = ForwardSession()
    @Published var handshakeMS: Double?
    @Published var events = [Notice]()
    @Published var auth = AuthSnapshot()
    @Published var selectedTab: ProxyTab = .overview
    @Published var visualTheme: ProxyVisualTheme = .default
    @Published var language: String = "zh"
    @Published var envCheck = EnvironmentCheck()
    @Published var checkingEnvironment = false
    let simulated: Bool

    init(simulated: Bool = false) {
        self.simulated = simulated
        self.openWithGemini = !simulated && UserDefaults.standard.bool(forKey: "GeminiProxy.follow")
    }

    @Published var openWithGemini: Bool {
        didSet {
            guard !simulated else { return }
            UserDefaults.standard.set(openWithGemini, forKey:"GeminiProxy.follow")
            if openWithGemini && gemini {
                if phase == .stopped { start(auto:true) }
                else if enabled { automatic = true }
            } else if !openWithGemini { automatic = false }
        }
    }
    var onChange: (() -> Void)?
    var child: BridgeProcess?
    private var activation = Activation()
    private var launchAfter = false
    private var problem: String?
    private var token = UUID()
    private var automatic = false
    private var cleared = false
    private var inspecting = false
    private var requestedStop = false
    private var readyOnce = false
    private var lastSuccess: Date?
    private var lastFailure = false
    var needsAttention: Bool { phase == .failed || (phase == .running && socks == false) }
    var headline: String { headline(copy: .zh) }
    func headline(copy: ProxyCopy) -> String {
        phase == .running && socks == false ? copy.clashUnavailable : phase.label(copy: copy)
    }
    var enabled: Bool { phase == .running || phase == .checking || phase == .enabling }
    var timeText: (Date)->String = { $0.formatted(.dateTime.hour(.twoDigits(amPM:.omitted)).minute(.twoDigits).second(.twoDigits)) }

    func note(_ s: String, kind: NoticeKind = .info) {
        if Integration.diagnosticLogging {
            NSLog("Toki proxy: %@", s)
        }
        events.insert(Notice(text:s, kind:kind), at:0)
        events = Array(events.prefix(40))
    }

    func checkEnvironment() {
        guard !simulated else { return }
        guard !checkingEnvironment else { return }
        checkingEnvironment = true
        probe(user: false)
        DispatchQueue.global(qos: .utility).async {
            let check = Services.environmentCheck()
            let t = Services.tun()
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.envCheck = check
                self.tun = t
                self.checkingEnvironment = false
            }
        }
    }

    func inspect() {
        guard !simulated else { return }
        guard !inspecting else { return }
        inspecting = true
        let wasOpen = gemini
        gemini = !NSRunningApplication.runningApplications(withBundleIdentifier:Profile.app).isEmpty
        if !wasOpen && gemini && openWithGemini && phase == .stopped { start(auto:true) }
        if wasOpen && !gemini && openWithGemini && automatic && enabled { stop() }
        DispatchQueue.global(qos:.utility).async {
            let t = Services.tun()
            let a = Services.latestAuth()
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.inspecting = false
                self.tun = t
                if self.auth != a {
                    self.auth = a
                    if let t = a.received, self.lastSuccess != t {
                        self.lastSuccess = t
                        self.note("Gemini 日志 · \(self.timeText(t)) 认证成功", kind: .success)
                    }
                    if a.failed && !self.lastFailure { self.note("Gemini 日志 · 刷新令牌失败", kind: .warning) }
                    self.lastFailure = a.failed
                }
            }
        }
    }

    func probe(user: Bool = false) {
        guard !simulated else { return }
        guard !probing else { return }
        probing = true
        Handshake().run { [weak self] ok, elapsed in
            guard let self else { return }
            self.handshakeMS = elapsed
            let changed = self.socks != ok
            self.socks = ok
            self.probing = false
            if user || changed { self.note(ok ? "本机 SOCKS5 握手成功" : "本机 SOCKS5 握手失败", kind: ok ? .success : .warning) }
        }
    }

    func start(open: Bool = false, auto: Bool = false) {
        guard !simulated else { return }
        guard child == nil, !phase.busy else { return }
        phase = .checking
        info = nil
        problem = nil
        launchAfter = open
        automatic = auto
        requestedStop = false
        readyOnce = false
        cleared = false
        token = UUID()
        let id = token
        activation = Activation()
        if !NSRunningApplication.runningApplications(withBundleIdentifier:"local.geminiproxy.Menu").isEmpty {
            fail("请先退出其他代理管理进程，再由 Toki 接管。")
            return
        }
        if !NSRunningApplication.runningApplications(withBundleIdentifier:"com.interceptsuite.ProxyBridge").isEmpty {
            fail("请先用 ⌘Q 退出 ProxyBridge 主程序或停止已有 CLI。")
            return
        }
        DispatchQueue.global(qos:.userInitiated).async {
            let issue = Services.environmentError()
            let t = Services.tun()
            DispatchQueue.main.async { [weak self] in
                guard let self, self.token == id else { return }
                self.tun = t
                if let issue { self.fail(issue); return }
                if t != false { self.fail(t == true ? "请先关闭 Clash 虚拟网卡。" : "无法确认 Clash Party 的 TUN 状态。"); return }
                Handshake().run { [weak self] ok, elapsed in
                    guard let self, self.token == id else { return }
                    self.handshakeMS = elapsed
                    self.socks = ok
                    if !ok { self.fail("请先启动 Clash Party，检查 7890 端口。"); return }
                    self.attach()
                }
            }
        }
    }

    private func attach() {
        phase = .enabling
        let proc = BridgeProcess()
        child = proc
        do {
            try proc.start { [weak self] event in
                self?.received(event)
            } exit: { [weak self] code in self?.finished(code) }
        } catch {
            if !proc.running { child = nil }
            fail("无法启动 ProxyBridge CLI。")
        }
    }

    private func received(_ event: BridgeEvent) {
        if case .stopped = event { cleared = true; return }
        guard !requestedStop else { return }
        let ready = activation.receive(event)
        switch event {
        case .ready:
            guard ready else { fail("未确认单条规则与 DNS 状态，已取消。"); return }
            info = nil
            phase = .running
            readyOnce = true
            session = ForwardSession(started: Date())
            note("已加载 Gemini 的 TCP 443 转发规则", kind: .success)
            if launchAfter { openGemini() }
        case .approval: info = "请在系统设置中批准 ProxyBridge 网络扩展。"
        case .forwarded:
            session.record(at: Date())
            let count = session.count
            if count == 1 || count.isMultiple(of:10) { note("已观察到 \(count) 条 Gemini 转发记录") }
        case .failure(let message): fail(message)
        default: break
        }
    }

    func fail(_ error: String) {
        problem = error
        info = error
        note(error, kind: .error)
        if child != nil { stop() } else { phase = .failed }
    }

    func stop() {
        token = UUID()
        launchAfter = false
        requestedStop = true
        if let child {
            phase = .stopping
            child.stop()
        } else {
            info = nil
            phase = .stopped
        }
    }

    private func finished(_ code: Int32) {
        session.finish(at: Date())
        child = nil
        if problem == nil {
            if !requestedStop || code != 0 { problem = "后台进程已结束，请检查代理冲突后重试。" }
            else if readyOnce && !cleared { problem = "未确认规则清理，请检查系统代理状态。" }
        }
        info = problem
        phase = problem == nil ? .stopped : .failed
        if cleared { note("已撤销规则并停止转发", kind: .info) }
        else if let problem, events.first?.text != problem { note(problem, kind: .error) }
    }

    func openGemini() {
        guard !simulated else { return }
        guard phase == .running else { start(open:true, auto:openWithGemini); return }
        NSWorkspace.shared.openApplication(at: URL(fileURLWithPath:"/Applications/Gemini.app"), configuration:.init()) { [weak self] _, error in
            if error != nil {
                DispatchQueue.main.async { self?.info = "无法打开 Gemini，请检查应用位置。" }
            }
        }
    }
}

