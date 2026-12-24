import Foundation
import TokiCore

public enum SourceError: Error {
    case missing, invalid, unsupported(Int)
}

public protocol DashboardSource: Sendable {
    func load() async throws -> Dashboard
}

public struct SnapshotFileSource: DashboardSource {
    public let directory: URL

    public init(directory: URL) { self.directory = directory }

    public var logsDirectory: URL {
        directory.appending(path: "logs", directoryHint: .isDirectory)
    }

    public static var local: Self {
        if let path = ProcessInfo.processInfo.environment["DECADE_DATA_DIR"]?.trimmingCharacters(in: .whitespacesAndNewlines), !path.isEmpty {
            return Self(directory: URL(fileURLWithPath: path, isDirectory: true))
        }
        return Self(directory: URL.applicationSupportDirectory.appending(path: "Decade"))
    }

    public func preferences() async -> Preferences {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        let url = directory.appending(path: "settings.json")
        return (try? decoder.decode(Preferences.self, from: Data(contentsOf: url))) ?? Preferences()
    }

    public func load() async throws -> Dashboard {
        let url = directory.appending(path: "snapshot-cache.json")
        guard FileManager.default.fileExists(atPath: url.path) else { throw SourceError.missing }
        let settings = try? Data(contentsOf: directory.appending(path: "settings.json"))
        return try Self.decode(Data(contentsOf: url), settings: settings)
    }

    static func reportDecoder() -> JSONDecoder {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        decoder.dateDecodingStrategy = .custom { decoder in
            let value = try decoder.singleValueContainer().decode(String.self)
            if let date = try? Date(value, strategy: .iso8601.time(includingFractionalSeconds: true)) {
                return date
            }
            return try Date(value, strategy: .iso8601)
        }
        return decoder
    }

    public static func decode(_ data: Data, settings: Data? = nil) throws -> Dashboard {
        let decoder = reportDecoder()
        struct ValidatedSnapshot: Decodable {
            let snapshot: Snapshot

            enum CodingKeys: String, CodingKey {
                case schemaVersion
            }

            init(from decoder: Decoder) throws {
                let container = try decoder.container(keyedBy: CodingKeys.self)
                let version = try container.decode(Int.self, forKey: .schemaVersion)
                guard version == 2 else { throw SourceError.unsupported(version) }
                let snapshot = try Snapshot(from: decoder)
                guard Period.allCases.allSatisfy({ snapshot.periods[$0.rawValue] != nil }) else {
                    throw SourceError.invalid
                }
                self.snapshot = snapshot
            }
        }
        let snapshot: Snapshot
        do {
            snapshot = try decoder.decode(ValidatedSnapshot.self, from: data).snapshot
        } catch let error as SourceError {
            throw error
        } catch {
            throw SourceError.invalid
        }
        let preferences = settings.flatMap { try? decoder.decode(Preferences.self, from: $0) } ?? Preferences()
        return Dashboard(snapshot: snapshot, settings: preferences)
    }
}
