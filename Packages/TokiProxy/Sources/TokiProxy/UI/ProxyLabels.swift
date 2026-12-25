import Foundation

/// Resolves localized TokiProxy UI copy from the bundled `Proxy.xcstrings` catalog.
///
/// Under Xcode builds, `Proxy.xcstrings` is compiled into `<lang>.lproj/Proxy.strings`
/// inside `Bundle.module`. Under plain SwiftPM CLI test runs where `.xcstrings` is
/// copied without compilation, this falls back to decoding `Proxy.xcstrings` directly
/// so both pipelines share a single source of truth.
enum ProxyLabels {
    static let languages = ["zh-hant", "ja", "ko", "es", "fr", "de", "pt", "ru", "it"]

    private struct StringCatalog: Decodable {
        struct Entry: Decodable {
            struct Localization: Decodable {
                struct StringUnit: Decodable {
                    let value: String
                }
                let stringUnit: StringUnit?
            }
            let localizations: [String: Localization]?
        }
        let strings: [String: Entry]
    }

    private static let lprojURLs: [String: URL] = {
        var urls: [String: URL] = [:]
        for code in languages {
            let name = code == "zh-hant" ? "zh-Hant" : code
            if let url = Bundle.module.url(forResource: name, withExtension: "lproj") {
                urls[code] = url
            }
        }
        return urls
    }()

    private static let catalogFallback: [String: [String: String]] = {
        guard lprojURLs.count < languages.count,
            let url = Bundle.module.url(forResource: "Proxy", withExtension: "xcstrings"),
            let data = try? Data(contentsOf: url),
            let catalog = try? JSONDecoder().decode(StringCatalog.self, from: data)
        else { return [:] }
        var byLanguage: [String: [String: String]] = [:]
        for (key, entry) in catalog.strings {
            guard let localizations = entry.localizations else { continue }
            for (rawLang, localization) in localizations {
                guard let value = localization.stringUnit?.value else { continue }
                let code = rawLang == "zh-Hant" ? "zh-hant" : rawLang
                byLanguage[code, default: [:]][key] = value
            }
        }
        return byLanguage
    }()

    static func localize(_ key: String, language: String, fallback: String? = nil) -> String {
        let defaultText = fallback ?? key
        if let url = lprojURLs[language], let bundle = Bundle(url: url) {
            let sentinel = "\u{0000}"
            let translated = bundle.localizedString(forKey: key, value: sentinel, table: "Proxy")
            if translated != sentinel {
                return translated
            }
        }
        return catalogFallback[language]?[key] ?? defaultText
    }
}
