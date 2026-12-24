import Foundation

/// Relative executable paths keep an explicit selection valid after moving an app.
/// Never construct a process wildcard from user input.
enum EmbeddedTools {
    static func safePattern(_ path: String) -> Bool {
        !path.isEmpty && path.rangeOfCharacter(from: CharacterSet(charactersIn: "*;,?\\").union(.controlCharacters)) == nil
            && !path.components(separatedBy: "/").contains("..")
    }

    static func candidates(in path: String) -> [String] {
        let root = URL(fileURLWithPath: path).resolvingSymlinksInPath()
        guard root.pathExtension == "app", safePattern(root.path) else { return [] }
        let fm = FileManager.default
        var result = Set<String>()

        func record(_ executable: URL) {
            let real = executable.resolvingSymlinksInPath().path
            guard real.hasPrefix(root.path + "/Contents/"), safePattern(real),
                fm.isExecutableFile(atPath: real),
                (try? executable.resourceValues(forKeys: [.isRegularFileKey]))?.isRegularFile == true
            else { return }
            result.insert(String(real.dropFirst(root.path.count + 1)))
        }

        func scanDirectory(_ directory: URL, allowRawExecutables: Bool) {
            let items =
                (try? fm.contentsOfDirectory(
                    at: directory, includingPropertiesForKeys: nil,
                    options: .skipsHiddenFiles)) ?? []
            for item in items {
                let ext = item.pathExtension.lowercased()
                if ext == "app" || ext == "xpc" {
                    if let url = Bundle(url: item)?.executableURL { record(url) }
                } else if ext == "framework" {
                    scanFramework(item)
                } else if allowRawExecutables && ext != "dylib" && ext != "so" {
                    record(item)
                }
            }
        }

        func scanFramework(_ framework: URL) {
            var visitedDirs = Set<String>()
            var bases = [URL]()
            let currentVersion = framework.appending(path: "Versions/Current")
            if fm.fileExists(atPath: currentVersion.path) {
                bases.append(currentVersion)
            } else {
                let versionsDir = framework.appending(path: "Versions")
                if let versions = try? fm.contentsOfDirectory(at: versionsDir, includingPropertiesForKeys: nil, options: .skipsHiddenFiles),
                    versions.count == 1
                {
                    bases.append(versions[0])
                }
            }
            bases.append(framework)

            for base in bases {
                for sub in ["Helpers", "XPCServices"] {
                    let subDir = base.appending(path: sub)
                    let realSub = subDir.resolvingSymlinksInPath().path
                    guard realSub.hasPrefix(root.path + "/Contents/"),
                        visitedDirs.insert(realSub).inserted,
                        fm.fileExists(atPath: realSub)
                    else { continue }
                    scanDirectory(subDir, allowRawExecutables: sub == "Helpers")
                }
            }
        }

        for folder in ["Frameworks", "Helpers", "XPCServices", "Library/LoginItems"] {
            scanDirectory(root.appending(path: "Contents/\(folder)"), allowRawExecutables: folder == "Helpers")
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
