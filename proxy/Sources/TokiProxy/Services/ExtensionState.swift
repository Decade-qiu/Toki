import Foundation

enum ExtensionState: String {
    case unknown, missing, approval, active, inactive

    static func parse(_ output: String) -> Self {
        let matches = output.split(separator: "\n").filter { row in
            let fields = row.split(whereSeparator: \.isWhitespace)
            return fields.contains("L4HJT32Z59") && fields.contains("com.interceptsuite.ProxyBridge.extension")
        }
        if matches.contains(where: { $0.contains("[activated enabled]") }) { return .active }
        if matches.contains(where: { $0.contains("waiting for user") }) { return .approval }
        if !matches.isEmpty { return .inactive }
        return output.contains("extension(s)") ? .missing : .unknown
    }

    static func inspect() -> Self {
        guard let text = command("/usr/bin/systemextensionsctl", ["list"]) else { return .unknown }
        return parse(text)
    }

    static var hasController: Bool {
        command("/usr/bin/pgrep", ["-x", "ProxyBridge"])?.isEmpty == false
    }

    private static func command(_ executable: String, _ arguments: [String]) -> String? {
        let process = Process()
        let pipe = Pipe()
        process.executableURL = URL(fileURLWithPath: executable)
        process.arguments = arguments
        process.standardOutput = pipe
        process.standardError = FileHandle.nullDevice
        do { try process.run() } catch { return nil }
        let data = pipe.fileHandleForReading.readDataToEndOfFile()
        process.waitUntilExit()
        return process.terminationStatus == 0 ? String(decoding: data, as: UTF8.self) : nil
    }
}
