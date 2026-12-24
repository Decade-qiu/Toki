import Darwin
import SwiftUI
import TokiCore
import TokiData

struct ProviderCredentialsDocument: Codable, Sendable, Equatable {
    var schemaVersion: Int = 1
    var providers: [String: ProviderCredentialEntry] = [:]

    enum CodingKeys: String, CodingKey {
        case schemaVersion = "schema_version"
        case providers
    }
}

struct ProviderCredentialEntry: Codable, Sendable, Equatable {
    var apiKey: String?
    var token: String?
    var cookie: String?
    var region: String?
    var organization: String?
    var project: String?
    var baseURL: String?
    var csrfToken: String?
    var headers: [String: String]?

    enum CodingKeys: String, CodingKey {
        case apiKey = "api_key"
        case token
        case cookie
        case region
        case organization
        case project
        case baseURL = "base_url"
        case csrfToken = "csrf_token"
        case headers
    }

    var isEmpty: Bool {
        let strings = [apiKey, token, cookie, region, organization, project, baseURL, csrfToken]
        let hasText = strings.contains { !($0?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true) }
        let hasHeaders = !(headers?.isEmpty ?? true)
        return !hasText && !hasHeaders
    }

    var hasSecret: Bool {
        let secrets = [apiKey, token, cookie, csrfToken, baseURL]
        if secrets.contains(where: { !($0?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true) }) {
            return true
        }
        return !(headers?.isEmpty ?? true)
    }
}

struct ProviderCredentialSpec: Sendable {
    let id: String
    let showAPIKey: Bool
    let apiKeyLabel: (String, String)?
    let showToken: Bool
    let tokenLabel: (String, String)?
    let showCookie: Bool
    let cookieLabel: (String, String)?
    let regions: [(String, String, String)]
    let showOrgProject: Bool
    let showLoopback: Bool
    let hint: (String, String)

    static let catalog: [String: ProviderCredentialSpec] = [
        "claude_code": ProviderCredentialSpec(
            id: "claude_code",
            showAPIKey: false, apiKeyLabel: nil,
            showToken: true, tokenLabel: ("OAuth token", "OAuth Token"),
            showCookie: false, cookieLabel: nil,
            regions: [],
            showOrgProject: false, showLoopback: false,
            hint: (
                "Auto-reads $CLAUDE_CONFIG_DIR / ~/.claude/.credentials.json or falls back to local statusline snapshot.",
                "自动读取 $CLAUDE_CONFIG_DIR / ~/.claude/.credentials.json，并保留本地 statusline 回退（不读取钥匙串）。"
            )
        ),
        "cursor": ProviderCredentialSpec(
            id: "cursor",
            showAPIKey: false, apiKeyLabel: nil,
            showToken: true, tokenLabel: ("Session token / JWT", "Session Token / JWT"),
            showCookie: true, cookieLabel: ("Cookie header (optional)", "Cookie 头（可选）"),
            regions: [],
            showOrgProject: false, showLoopback: false,
            hint: (
                "Auto-reads plaintext Cursor Desktop state.vscdb or ~/.config/cursor/auth.json. Cursor 3.x encrypted tokens require manual input.",
                "自动读取明文 Cursor Desktop state.vscdb 或 ~/.config/cursor/auth.json；Cursor 3.x 加密态请手动填入 Token。"
            )
        ),
        "grok": ProviderCredentialSpec(
            id: "grok",
            showAPIKey: false, apiKeyLabel: nil,
            showToken: true, tokenLabel: ("Session token", "Session Token"),
            showCookie: false, cookieLabel: nil,
            regions: [],
            showOrgProject: false, showLoopback: false,
            hint: ("Auto-reads ~/.grok/auth.json. API keys do not expose subscription quota.", "自动读取 ~/.grok/auth.json。纯 API Key 不支持订阅额度。")
        ),
        "copilot": ProviderCredentialSpec(
            id: "copilot",
            showAPIKey: false, apiKeyLabel: nil,
            showToken: true, tokenLabel: ("GitHub / Copilot token", "GitHub / Copilot Token"),
            showCookie: false, cookieLabel: nil,
            regions: [],
            showOrgProject: false, showLoopback: false,
            hint: (
                "Auto-reads env, ~/.config/github-copilot/{apps,hosts}.json, ~/.copilot/config.json, or gh CLI.",
                "自动读取环境变量、apps.json、~/.copilot/config.json 或 gh CLI（不读取钥匙串）。"
            )
        ),
        "windsurf": ProviderCredentialSpec(
            id: "windsurf",
            showAPIKey: true, apiKeyLabel: ("API key (optional, auto-read from Windsurf)", "API Key（可选，自动从 Windsurf 读取）"),
            showToken: false, tokenLabel: nil,
            showCookie: false, cookieLabel: nil,
            regions: [],
            showOrgProject: false, showLoopback: true,
            hint: (
                "Auto-discovers local Windsurf language server and state.vscdb API key. Manual URL must be 127.0.0.1 or localhost.",
                "自动发现本地 Windsurf 语言服务与 state.vscdb API Key；手动填写的地址仅允许 127.0.0.1 / localhost。"
            )
        ),
        "zed": ProviderCredentialSpec(
            id: "zed",
            showAPIKey: false, apiKeyLabel: nil,
            showToken: true, tokenLabel: ("Client token (optional)", "客户端 Token（可选）"),
            showCookie: true, cookieLabel: ("Session cookie (zed.session=...)", "Session Cookie（zed.session=...）"),
            regions: [],
            showOrgProject: false, showLoopback: false,
            hint: (
                "Paste zed.session cookie for token spend limits, or client token for plan info.",
                "填写 zed.session Cookie 可查 token 额度，或填写客户端 Token 查套餐与预测次数（不读取钥匙串）。"
            )
        ),
        "openrouter": ProviderCredentialSpec(
            id: "openrouter",
            showAPIKey: true, apiKeyLabel: ("API / Management key", "API / Management Key"),
            showToken: false, tokenLabel: nil,
            showCookie: false, cookieLabel: nil,
            regions: [],
            showOrgProject: false, showLoopback: false,
            hint: ("Management key reads /api/v1/credits; standard key reads /api/v1/key.", "Management Key 读取总余额，普通 Key 读取单 Key 限额。")
        ),
        "zai": ProviderCredentialSpec(
            id: "zai",
            showAPIKey: true, apiKeyLabel: ("Coding Plan API key", "Coding Plan API Key"),
            showToken: false, tokenLabel: nil,
            showCookie: false, cookieLabel: nil,
            regions: [
                ("global", "Global (api.z.ai)", "国际版 (api.z.ai)"),
                ("cn", "CN (open.bigmodel.cn)", "国内版 (open.bigmodel.cn)"),
            ],
            showOrgProject: true, showLoopback: false,
            hint: ("Team plans on CN can optionally fill Organization and Project IDs.", "国内版团队套餐可选填 Organization 和 Project ID。")
        ),
        "trae": ProviderCredentialSpec(
            id: "trae",
            showAPIKey: false, apiKeyLabel: nil,
            showToken: true, tokenLabel: ("Cloud-IDE-JWT token", "Cloud-IDE-JWT Token"),
            showCookie: false, cookieLabel: nil,
            regions: [
                ("cn", "CN (api.trae.cn)", "国内版 (api.trae.cn)"),
                ("intl", "Global (trae.ai)", "国际版 (trae.ai)"),
                ("enterprise", "Enterprise (ToB)", "企业版 (ToB)"),
            ],
            showOrgProject: false, showLoopback: false,
            hint: ("Auto-reads Trae Desktop storage.json when logged in locally.", "本机已登录 Trae 桌面端时会自动读取 storage.json。")
        ),
        "workbuddy": ProviderCredentialSpec(
            id: "workbuddy",
            showAPIKey: false, apiKeyLabel: nil,
            showToken: true, tokenLabel: ("Bearer auth token", "Bearer 认证 Token"),
            showCookie: true, cookieLabel: ("Cookie header (optional)", "Cookie 头（可选）"),
            regions: [
                ("cn", "CN (codebuddy.cn / copilot.tencent.com)", "国内版 (codebuddy.cn / copilot.tencent.com)"),
                ("intl", "Global (codebuddy.ai)", "国际版 (codebuddy.ai)"),
            ],
            showOrgProject: false, showLoopback: false,
            hint: (
                "Auto-reads CodeBuddyExtension/Data/Public/auth, local .info files, or CODEBUDDY_AUTH_TOKEN.",
                "自动读取 CodeBuddyExtension/Data/Public/auth、本地 .info 或 CODEBUDDY_AUTH_TOKEN。"
            )
        ),
    ]
}

enum ProviderCredentialsStore {
    static var fileURL: URL {
        SnapshotFileSource.local.directory.appending(path: "provider-credentials.json")
    }

    static func load(from url: URL = fileURL) -> ProviderCredentialsDocument {
        guard let data = try? Data(contentsOf: url),
            let doc = try? JSONDecoder().decode(ProviderCredentialsDocument.self, from: data)
        else {
            return ProviderCredentialsDocument()
        }
        return doc
    }

    static func save(_ document: ProviderCredentialsDocument, to url: URL = fileURL) throws {
        let dir = url.deletingLastPathComponent()
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        chmod(dir.path, 0o700)

        var output = document
        output.schemaVersion = 1
        output.providers = output.providers.filter { !$0.value.isEmpty }

        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]
        let data = try encoder.encode(output)

        let tmpURL = dir.appending(path: ".provider-credentials-\(UUID().uuidString).tmp")
        guard FileManager.default.createFile(atPath: tmpURL.path, contents: data, attributes: [.posixPermissions: 0o600]) else {
            throw CocoaError(.fileWriteUnknown)
        }
        chmod(tmpURL.path, 0o600)
        if Darwin.rename(tmpURL.path, url.path) != 0 {
            try? FileManager.default.removeItem(at: tmpURL)
            throw POSIXError(POSIXErrorCode(rawValue: errno) ?? .EIO)
        }
    }

    static func formatHeaders(_ headers: [String: String]?) -> String {
        guard let headers, !headers.isEmpty else { return "" }
        return headers.keys.sorted().compactMap { key in
            guard let val = headers[key], !val.isEmpty else { return nil }
            return "\(key): \(val)"
        }.joined(separator: "\n")
    }

    static func parseHeaders(_ text: String) -> ([String: String], String?) {
        var result: [String: String] = [:]
        for rawLine in text.split(whereSeparator: \.isNewline) {
            let line = rawLine.trimmingCharacters(in: .whitespaces)
            if line.isEmpty { continue }
            guard let idx = line.firstIndex(of: ":") else {
                return ([:], "Invalid header line (expected Key: Value)")
            }
            let key = line[..<idx].trimmingCharacters(in: .whitespaces)
            let val = line[line.index(after: idx)...].trimmingCharacters(in: .whitespaces)
            if key.isEmpty || val.isEmpty || key.contains("\r") || key.contains("\n") || val.contains("\r") || val.contains("\n") {
                return ([:], "Invalid header name or value")
            }
            result[key] = val
        }
        return (result, nil)
    }

    static func isLoopbackURL(_ raw: String) -> Bool {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return true }
        guard let url = URL(string: trimmed),
            let scheme = url.scheme?.lowercased(),
            scheme == "http" || scheme == "https",
            let host = url.host?.lowercased(),
            url.port != nil
        else { return false }
        let normalizedHost = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        return normalizedHost == "127.0.0.1" || normalizedHost == "localhost" || normalizedHost == "::1"
    }
}

struct ProviderCredentialEditor: View {
    @ObservedObject var model: AppModel
    @Environment(\.tokiAccent) private var accent
    let spec: ProviderCredentialSpec
    let existing: ProviderCredentialEntry
    let onSaved: (ProviderCredentialEntry?) -> Void

    @State private var apiKey = ""
    @State private var token = ""
    @State private var cookie = ""
    @State private var region = ""
    @State private var organization = ""
    @State private var project = ""
    @State private var baseURL = ""
    @State private var csrfToken = ""
    @State private var headersText = ""
    @State private var statusText: String?
    @State private var isError = false

    private func t(_ en: String, _ zh: String) -> String { model.t(en, zh) }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(t(spec.hint.0, spec.hint.1))
                .font(.system(size: 10, weight: .regular))
                .foregroundStyle(Color.muted)
                .fixedSize(horizontal: false, vertical: true)

            if spec.showAPIKey, let label = spec.apiKeyLabel {
                secureRow(t(label.0, label.1), text: $apiKey)
            }
            if spec.showToken, let label = spec.tokenLabel {
                secureRow(t(label.0, label.1), text: $token)
            }
            if spec.showCookie, let label = spec.cookieLabel {
                secureRow(t(label.0, label.1), text: $cookie)
            }
            if !spec.regions.isEmpty {
                HStack {
                    Text(t("Region", "区域")).font(.system(size: 10.5, weight: .medium)).foregroundStyle(Color.muted)
                    Spacer()
                    Picker("", selection: $region) {
                        ForEach(spec.regions, id: \.0) { item in
                            Text(t(item.1, item.2)).tag(item.0)
                        }
                    }.labelsHidden().frame(width: 190)
                }
            }
            if spec.showOrgProject {
                HStack(spacing: 8) {
                    plainRow(t("Organization (optional)", "组织 ID（可选）"), text: $organization)
                    plainRow(t("Project (optional)", "项目 ID（可选）"), text: $project)
                }
            }
            if spec.showLoopback {
                plainRow(t("Loopback URL (e.g. https://127.0.0.1:42123)", "本地地址（如 https://127.0.0.1:42123）"), text: $baseURL)
                secureRow(t("CSRF token", "CSRF Token"), text: $csrfToken)
            }
            VStack(alignment: .leading, spacing: 3) {
                Text(t("Custom auth headers (optional, one Header: Value per line)", "自定义认证头（可选，每行一个 Header: Value）"))
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(Color.muted)
                TextEditor(text: $headersText)
                    .font(.system(size: 10.5, design: .monospaced))
                    .frame(height: 46)
                    .scrollContentBackground(.hidden)
                    .padding(4)
                    .background(Color.ink.opacity(0.05), in: RoundedRectangle(cornerRadius: 6))
                    .overlay(RoundedRectangle(cornerRadius: 6).strokeBorder(Color.line, lineWidth: 1))
            }

            if let statusText {
                Text(statusText)
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(isError ? Color.dangerInk : accent)
            }

            HStack(spacing: 8) {
                Button(t("Save & refresh", "保存并刷新")) { save(refresh: true) }
                    .buttonStyle(.plain)
                    .font(.system(size: 10.5, weight: .semibold))
                    .padding(.horizontal, 9).frame(height: 22)
                    .foregroundStyle(Color.white)
                    .background(model.sample ? Color.muted : accent, in: RoundedRectangle(cornerRadius: 6))
                    .disabled(model.sample)
                Button(t("Save", "保存")) { save(refresh: false) }
                    .buttonStyle(.plain)
                    .font(.system(size: 10.5, weight: .semibold))
                    .padding(.horizontal, 9).frame(height: 22)
                    .background(Color.ink.opacity(0.08), in: RoundedRectangle(cornerRadius: 6))
                    .disabled(model.sample)
                Spacer()
                if !existing.isEmpty {
                    Button(t("Clear", "清除")) { clear() }
                        .buttonStyle(.plain)
                        .font(.system(size: 10.5, weight: .medium))
                        .foregroundStyle(Color.dangerInk)
                        .disabled(model.sample)
                }
            }
            if model.sample {
                Text(t("Editing credentials is disabled in sample mode.", "示例模式下已禁用凭据编辑。"))
                    .font(.system(size: 10)).foregroundStyle(Color.muted)
            }
        }
        .padding(9)
        .background(Color.ink.opacity(0.035), in: RoundedRectangle(cornerRadius: 8))
        .onAppear(perform: populate)
        .onChange(of: existing) { _ in populate() }
    }

    private func secureRow(_ placeholder: String, text: Binding<String>) -> some View {
        SecureField(placeholder, text: text)
            .textFieldStyle(.roundedBorder)
            .font(.system(size: 10.8, design: .monospaced))
            .disabled(model.sample)
    }

    private func plainRow(_ placeholder: String, text: Binding<String>) -> some View {
        TextField(placeholder, text: text)
            .textFieldStyle(.roundedBorder)
            .font(.system(size: 10.8, design: .monospaced))
            .disabled(model.sample)
    }

    private func populate() {
        apiKey = existing.apiKey ?? ""
        token = existing.token ?? ""
        cookie = existing.cookie ?? ""
        region = existing.region ?? spec.regions.first?.0 ?? ""
        organization = existing.organization ?? ""
        project = existing.project ?? ""
        baseURL = existing.baseURL ?? ""
        csrfToken = existing.csrfToken ?? ""
        headersText = ProviderCredentialsStore.formatHeaders(existing.headers)
        statusText = nil
        isError = false
    }

    private func nonEmpty(_ value: String) -> String? {
        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }

    private func save(refresh: Bool) {
        let (headers, headerErr) = ProviderCredentialsStore.parseHeaders(headersText)
        if let headerErr {
            statusText = t(headerErr, "认证头格式无效，请使用 Header: Value")
            isError = true
            return
        }
        if spec.showLoopback && !ProviderCredentialsStore.isLoopbackURL(baseURL) {
            statusText = t("URL must use http(s)://127.0.0.1:<port> or localhost:<port>", "地址须为 http(s)://127.0.0.1:<端口> 或 localhost:<端口>")
            isError = true
            return
        }
        let defaultRegion = spec.regions.first?.0
        let cleanedRegion = nonEmpty(region)
        let entry = ProviderCredentialEntry(
            apiKey: spec.showAPIKey ? nonEmpty(apiKey) : nil,
            token: spec.showToken ? nonEmpty(token) : nil,
            cookie: spec.showCookie ? nonEmpty(cookie) : nil,
            region: (!spec.regions.isEmpty && (cleanedRegion != defaultRegion || !entryHasOnlyDefaultRegion())) ? cleanedRegion : nil,
            organization: spec.showOrgProject ? nonEmpty(organization) : nil,
            project: spec.showOrgProject ? nonEmpty(project) : nil,
            baseURL: spec.showLoopback ? nonEmpty(baseURL) : nil,
            csrfToken: spec.showLoopback ? nonEmpty(csrfToken) : nil,
            headers: headers.isEmpty ? nil : headers
        )
        var doc = ProviderCredentialsStore.load()
        if entry.isEmpty {
            doc.providers.removeValue(forKey: spec.id)
        } else {
            doc.providers[spec.id] = entry
        }
        do {
            try ProviderCredentialsStore.save(doc)
            isError = false
            statusText = t("Saved to provider-credentials.json (0600)", "已保存至 provider-credentials.json（0600）")
            onSaved(entry.isEmpty ? nil : entry)
            if refresh && model.live { model.refresh() }
        } catch {
            isError = true
            statusText = t("Could not save credentials.", "凭据保存失败。")
        }
    }

    private func entryHasOnlyDefaultRegion() -> Bool {
        nonEmpty(apiKey) == nil && nonEmpty(token) == nil && nonEmpty(cookie) == nil && nonEmpty(organization) == nil && nonEmpty(project) == nil
            && nonEmpty(baseURL) == nil && nonEmpty(csrfToken) == nil && headersText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private func clear() {
        var doc = ProviderCredentialsStore.load()
        doc.providers.removeValue(forKey: spec.id)
        do {
            try ProviderCredentialsStore.save(doc)
            isError = false
            statusText = t("Cleared", "已清除")
            onSaved(nil)
        } catch {
            isError = true
            statusText = t("Could not clear credentials.", "清除失败。")
        }
    }
}
