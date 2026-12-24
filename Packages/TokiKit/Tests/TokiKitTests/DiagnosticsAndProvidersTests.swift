import Foundation
import Testing
import TokiCore
import TokiData

@Test func providerCatalogPrefersSnapshotNamesAndIncludesUnknownProviders() throws {
    let payload = Data(
        """
        [
          {"provider":"claude-code","display_name":"Claude Custom","status":"ok"},
          {"provider":"new-provider","display_name":"Future Agent","status":"ok"}
        ]
        """.utf8)
    let decoder = JSONDecoder()
    decoder.keyDecodingStrategy = .convertFromSnakeCase
    let snapshotProviders = try decoder.decode([Provider].self, from: payload)

    #expect(Provider.resolvedDisplayName(for: "claude_code", in: snapshotProviders) == "Claude Custom")
    #expect(Provider.resolvedDisplayName(for: "new_provider", in: snapshotProviders) == "Future Agent")
    #expect(Provider.resolvedDisplayName(for: "codex", in: snapshotProviders) == "Codex")
    #expect(Provider.resolvedDisplayName(for: "unseen_id", in: snapshotProviders) == "unseen_id")

    let ordered = Provider.orderedIDs(
        preferredOrder: ["workbuddy", "codex", "workbuddy", "removed_unknown"],
        snapshotProviders: snapshotProviders
    )
    #expect(ordered.prefix(3) == ["workbuddy", "codex", "claude_code"])
    #expect(ordered.contains("new_provider"))
    #expect(!ordered.contains("removed_unknown"))
    #expect(Set(ordered).count == ordered.count)
}

@Test func collectorLogsSanitizedTimeoutAndLaunchFailuresOnlyOnRefresh() async throws {
    let dir = FileManager.default.temporaryDirectory.appending(path: "TokiDiag-\(UUID().uuidString)")
    try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: dir) }

    // 1. Slow helper triggers runner-side timeout diagnostic line.
    let slowScript = dir.appending(path: "slow-collector.sh")
    try "#!/bin/sh\nsleep 5\n".write(to: slowScript, atomically: true, encoding: .utf8)
    try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: slowScript.path)

    let timeoutCollector = Collector(executable: slowScript, directory: dir, timeout: .milliseconds(150))
    let timeoutResult = try await timeoutCollector.refresh()
    #expect(timeoutResult == .timeout)

    // 2. Missing executable records launch failure without exposing binary path.
    let missingExec = dir.appending(path: "secret-user-path-missing-bin")
    let brokenCollector = Collector(executable: missingExec, directory: dir, timeout: .seconds(2))
    do {
        _ = try await brokenCollector.refresh()
        Issue.record("Expected launch error for missing collector executable")
    } catch {}

    let logURL = timeoutCollector.logsDirectory.appending(path: "collector.log")
    let text = try String(contentsOf: logURL, encoding: .utf8)
    #expect(text.contains("cmd=refresh exit=timeout stage=runner"))
    #expect(text.contains("cmd=refresh exit=failed stage=launch"))
    #expect(!text.contains("secret-user-path"))

    // 3. Failed read-only report in a separate directory must NOT create logs/.
    let roDir = FileManager.default.temporaryDirectory.appending(path: "TokiRO-\(UUID().uuidString)")
    try FileManager.default.createDirectory(at: roDir, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: roDir) }
    let roCollector = Collector(executable: missingExec, directory: roDir, timeout: .seconds(2))
    let window = try #require(UsageRange.preset(.day).resolve(at: Date(timeIntervalSince1970: 1_700_000_000), calendar: Calendar(identifier: .gregorian)))
    do {
        _ = try await roCollector.report(window)
        Issue.record("Expected report failure for missing executable")
    } catch {}
    #expect(!FileManager.default.fileExists(atPath: roCollector.logsDirectory.path))
}
