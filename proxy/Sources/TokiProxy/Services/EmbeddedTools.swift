import Foundation

/// Relative executable paths keep an explicit selection valid after moving an app.
/// Never construct a process wildcard from user input.
enum EmbeddedTools {
    static func safePattern(_ path: String) -> Bool {
        !path.isEmpty && path.rangeOfCharacter(from: CharacterSet(charactersIn: "*;,?\\").union(.controlCharacters)) == nil &&
            !path.components(separatedBy: "/").contains("..")
    }

    static func candidates(in path: String) -> [String] {
        let root = URL(fileURLWithPath: path).resolvingSymlinksInPath()
        guard root.pathExtension == "app", safePattern(root.path) else { return [] }
        let fm = FileManager.default
        var result = Set<String>()
        for folder in ["Frameworks", "Helpers", "XPCServices", "Library/LoginItems"] {
            let directory = root.appending(path: "Contents/\(folder)")
            let items = (try? fm.contentsOfDirectory(at: directory, includingPropertiesForKeys: nil,
                                                     options: .skipsHiddenFiles)) ?? []
            for item in items {
                let executable: URL
                if ["app", "xpc"].contains(item.pathExtension), let url = Bundle(url: item)?.executableURL {
                    executable = url
                } else if folder == "Helpers" { executable = item }
                else { continue }
                let real = executable.resolvingSymlinksInPath().path
                guard real.hasPrefix(root.path + "/Contents/"), safePattern(real),
                      fm.isExecutableFile(atPath: real),
                      (try? executable.resourceValues(forKeys: [.isRegularFileKey]))?.isRegularFile == true else { continue }
                result.insert(String(real.dropFirst(root.path.count + 1)))
            }
        }
        return result.sorted()
    }
}

extension ProxyApplication {
    var helpers: [String] { helperPaths ?? [] }
    var patterns: String { ([id] + helpers.map { path + "/" + $0 }).joined(separator: ";") }
    var processLabels: Set<String> {
        Set([id, executable] + helpers.map { ($0 as NSString).lastPathComponent })
    }
    var suggested: Bool {
        ["Gemini", "Cursor", "ChatGPT", "Claude", "Codex", "Antigravity", "Visual Studio Code"].contains(name)
    }
}
