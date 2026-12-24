import Foundation
import Security

protocol Credentials {
    func read(_ id: UUID) throws -> String
    func add(_ password: String, id: UUID) throws
    func delete(_ id: UUID)
}

struct Keychain: Credentials {
    private func query(_ id: UUID) -> [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "io.github.decade-app.decade.proxy",
            kSecAttrAccount as String: id.uuidString,
        ]
    }
    func read(_ id: UUID) throws -> String {
        var q = query(id)
        q[kSecReturnData as String] = true
        var value: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &value) == errSecSuccess,
            let data = value as? Data, let secret = String(data: data, encoding: .utf8)
        else { throw ProxyIssue.password }
        return secret
    }
    func add(_ password: String, id: UUID) throws {
        guard (1...255).contains(password.utf8.count) else { throw ProxyIssue.password }
        var q = query(id)
        q[kSecValueData as String] = Data(password.utf8)
        q[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
        guard SecItemAdd(q as CFDictionary, nil) == errSecSuccess else { throw ProxyIssue.password }
    }
    func delete(_ id: UUID) { SecItemDelete(query(id) as CFDictionary) }
}

struct ConfigurationStore {
    static var defaultFile: URL {
        let path = ProcessInfo.processInfo.environment["DECADE_DATA_DIR"]?.trimmingCharacters(in: .whitespacesAndNewlines)
        if let path, !path.isEmpty { return URL(fileURLWithPath: path).appending(path: "proxy.json") }
        return URL.applicationSupportDirectory.appending(path: "Decade/proxy.json")
    }
    var file = Self.defaultFile
    var defaults = UserDefaults.standard
    var credentials: Credentials = Keychain()

    func load() throws -> ProxyConfiguration {
        if FileManager.default.fileExists(atPath: file.path) {
            let config = try JSONDecoder().decode(ProxyConfiguration.self, from: Data(contentsOf: file))
            try config.validate()
            return config
        }
        var config = ProxyConfiguration()
        // Only migrate explicit preferences. New installations have no preselected apps.
        if let follow = defaults.object(forKey: "GeminiProxy.follow") as? Bool {
            let local = Endpoint(name: "Local SOCKS5", host: "127.0.0.1", port: 7890)
            config.put(local, preferred: true)
            config.applications = [
                ProxyApplication(
                    bundleID: "com.google.GeminiMacOS", name: "Gemini",
                    executable: "Gemini", path: "/Applications/Gemini.app", endpointID: local.id, follow: follow, expectedTeam: "EQHXZ8M8AV")
            ]
            try save(config)
            defaults.removeObject(forKey: "GeminiProxy.follow")
        }
        return config
    }

    func save(
        _ config: ProxyConfiguration, replacing old: ProxyConfiguration = .init(),
        newSecret: (UUID, String)? = nil
    ) throws {
        try config.validate()
        var previous = Set(old.endpoints.compactMap(\.credentialID))
        if let oldClashSecret = old.clash?.secretCredentialID { previous.insert(oldClashSecret) }
        var next = Set(config.endpoints.compactMap(\.credentialID))
        if let nextClashSecret = config.clash?.secretCredentialID { next.insert(nextClashSecret) }
        if let (id, password) = newSecret {
            guard next.contains(id), !previous.contains(id) else { throw ProxyIssue.password }
            try credentials.add(password, id: id)
        }
        do {
            let data = try JSONEncoder().encode(config)
            let directory = file.deletingLastPathComponent()
            try FileManager.default.createDirectory(
                at: directory, withIntermediateDirectories: true,
                attributes: [.posixPermissions: 0o700])
            let staged = directory.appending(path: ".proxy-\(UUID().uuidString)")
            defer { try? FileManager.default.removeItem(at: staged) }
            try data.write(to: staged, options: .withoutOverwriting)
            try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: staged.path)
            guard rename(staged.path, file.path) == 0 else { throw ProxyIssue.storage }
        } catch {
            if let (id, _) = newSecret { credentials.delete(id) }
            throw ProxyIssue.storage
        }
        for id in previous.subtracting(next) { credentials.delete(id) }
    }
}
