import AppKit
import Foundation

@MainActor
public enum AppIconCache {
    private static let cache: NSCache<NSString, NSImage> = {
        let store = NSCache<NSString, NSImage>()
        store.countLimit = 128
        return store
    }()
    private static var missingTimestamps = [String: CFAbsoluteTime]()
    private static let missingTTL: CFTimeInterval = 60

    public static func icon(forPath path: String) -> NSImage? {
        guard !path.isEmpty else { return nil }
        let key = path as NSString
        if let cached = cache.object(forKey: key) {
            return cached
        }
        let now = CFAbsoluteTimeGetCurrent()
        if let missingAt = missingTimestamps[path], now - missingAt < missingTTL {
            return nil
        }
        guard FileManager.default.fileExists(atPath: path) else {
            if missingTimestamps.count >= 256 {
                missingTimestamps = missingTimestamps.filter { now - $0.value < missingTTL }
            }
            missingTimestamps[path] = now
            return nil
        }
        missingTimestamps.removeValue(forKey: path)
        let image = NSWorkspace.shared.icon(forFile: path)
        cache.setObject(image, forKey: key)
        return image
    }

    public static func clear() {
        cache.removeAllObjects()
        missingTimestamps.removeAll()
    }
}
