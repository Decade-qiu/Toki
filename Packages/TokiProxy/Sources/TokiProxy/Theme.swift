import SwiftUI

public enum ProxyVisualTheme: String, CaseIterable {
    case `default`
    case cobalt
    case amber
    case iris
    case rose
    case forest
    case nord
    case graphite

    public static func resolve(_ raw: String?) -> ProxyVisualTheme {
        guard let raw else { return .default }
        let normalized = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return ProxyVisualTheme(rawValue: normalized) ?? .default
    }

    public static let grayCanvas = Color(hex: 0x242632)

    public func palette(dark: Bool, gray: Bool = false) -> ProxyPalette {
        if gray {
            return palette(dark: true).withCanvas(Self.grayCanvas)
        }
        switch (self, dark) {
        case (.default, true):
            return ProxyPalette(
                canvas: Color(hex: 0x171D26),
                surface: Color.white.opacity(0.055),
                surfaceStrong: Color.white.opacity(0.11),
                accent: Color(hex: 0x45D9B7),
                accentSoft: Color(hex: 0xF6AD66),
                accentForeground: Color(hex: 0x111820),
                textPrimary: Color.white.opacity(0.94),
                textSecondary: Color.white.opacity(0.66),
                divider: Color.white.opacity(0.09)
            )
        case (.default, false):
            return ProxyPalette(
                canvas: .white,
                surface: Color.black.opacity(0.042),
                surfaceStrong: Color.black.opacity(0.075),
                accent: Color(hex: 0x007E70),
                accentSoft: Color(hex: 0xF2A452),
                accentForeground: .white,
                textPrimary: Color(hex: 0x18263A),
                textSecondary: Color(hex: 0x566575),
                divider: Color.black.opacity(0.08)
            )
        case (.cobalt, true):
            return ProxyPalette(
                canvas: Color(hex: 0x111827),
                surface: Color(hex: 0x94B3E6).opacity(0.08),
                surfaceStrong: Color(hex: 0x5EA2FF).opacity(0.18),
                accent: Color(hex: 0x5EA2FF),
                accentSoft: Color(hex: 0x38D9C8),
                accentForeground: Color(hex: 0x0C1220),
                textPrimary: Color(hex: 0xF1F6FF),
                textSecondary: Color(hex: 0xC4D3EC).opacity(0.76),
                divider: Color(hex: 0x94B3E6).opacity(0.14)
            )
        case (.cobalt, false):
            return ProxyPalette(
                canvas: .white,
                surface: Color(hex: 0x1D5FD6).opacity(0.055),
                surfaceStrong: Color(hex: 0x1D5FD6).opacity(0.11),
                accent: Color(hex: 0x1D5FD6),
                accentSoft: Color(hex: 0x0E8CA3),
                accentForeground: .white,
                textPrimary: Color(hex: 0x132138),
                textSecondary: Color(hex: 0x4C5F7A),
                divider: Color(hex: 0x142C54).opacity(0.09)
            )
        case (.amber, true):
            return ProxyPalette(
                canvas: Color(hex: 0x1B1815),
                surface: Color(hex: 0xFFE8C8).opacity(0.06),
                surfaceStrong: Color(hex: 0xF0A94F).opacity(0.18),
                accent: Color(hex: 0xF0A94F),
                accentSoft: Color(hex: 0xE07B5F),
                accentForeground: Color(hex: 0x1A1510),
                textPrimary: Color(hex: 0xFCF5EB),
                textSecondary: Color(hex: 0xE2D2C0).opacity(0.75),
                divider: Color(hex: 0xFFE8C8).opacity(0.11)
            )
        case (.amber, false):
            return ProxyPalette(
                canvas: Color(hex: 0xFDFAF4),
                surface: Color(hex: 0x784E22).opacity(0.06),
                surfaceStrong: Color(hex: 0x784E22).opacity(0.12),
                accent: Color(hex: 0xB85C10),
                accentSoft: Color(hex: 0xC45141),
                accentForeground: .white,
                textPrimary: Color(hex: 0x2B2118),
                textSecondary: Color(hex: 0x6C5B4C),
                divider: Color(hex: 0x4A2E12).opacity(0.1)
            )
        case (.iris, true):
            return ProxyPalette(
                canvas: Color(hex: 0x171525),
                surface: Color(hex: 0xC4B5FD).opacity(0.075),
                surfaceStrong: Color(hex: 0xA78BFA).opacity(0.2),
                accent: Color(hex: 0xA78BFA),
                accentSoft: Color(hex: 0xF08CC8),
                accentForeground: Color(hex: 0x141122),
                textPrimary: Color(hex: 0xF6F3FF),
                textSecondary: Color(hex: 0xD1C8EE).opacity(0.76),
                divider: Color(hex: 0xC4B5FD).opacity(0.13)
            )
        case (.iris, false):
            return ProxyPalette(
                canvas: Color(hex: 0xFCFBFF),
                surface: Color(hex: 0x6342C9).opacity(0.055),
                surfaceStrong: Color(hex: 0x6342C9).opacity(0.12),
                accent: Color(hex: 0x6342C9),
                accentSoft: Color(hex: 0xBF4690),
                accentForeground: .white,
                textPrimary: Color(hex: 0x1F1936),
                textSecondary: Color(hex: 0x5D547A),
                divider: Color(hex: 0x362272).opacity(0.09)
            )
        case (.rose, true):
            return ProxyPalette(
                canvas: Color(hex: 0x1D161B),
                surface: Color(hex: 0xFBB6CE).opacity(0.07),
                surfaceStrong: Color(hex: 0xFB7185).opacity(0.19),
                accent: Color(hex: 0xFB7185),
                accentSoft: Color(hex: 0xF5B076),
                accentForeground: Color(hex: 0x1D1217),
                textPrimary: Color(hex: 0xFFF3F6),
                textSecondary: Color(hex: 0xE8CCD6).opacity(0.75),
                divider: Color(hex: 0xFBB6CE).opacity(0.13)
            )
        case (.rose, false):
            return ProxyPalette(
                canvas: Color(hex: 0xFFFBFC),
                surface: Color(hex: 0xBE2D52).opacity(0.055),
                surfaceStrong: Color(hex: 0xBE2D52).opacity(0.11),
                accent: Color(hex: 0xBE2D52),
                accentSoft: Color(hex: 0xD97736),
                accentForeground: .white,
                textPrimary: Color(hex: 0x2E1821),
                textSecondary: Color(hex: 0x735461),
                divider: Color(hex: 0x721C34).opacity(0.09)
            )
        case (.forest, true):
            return ProxyPalette(
                canvas: Color(hex: 0x131C18),
                surface: Color(hex: 0xA4D6B4).opacity(0.07),
                surfaceStrong: Color(hex: 0x6DD487).opacity(0.18),
                accent: Color(hex: 0x6DD487),
                accentSoft: Color(hex: 0xD7C167),
                accentForeground: Color(hex: 0x0F1813),
                textPrimary: Color(hex: 0xF0FAF3),
                textSecondary: Color(hex: 0xC1DAC9).opacity(0.75),
                divider: Color(hex: 0xA4D6B4).opacity(0.12)
            )
        case (.forest, false):
            return ProxyPalette(
                canvas: Color(hex: 0xFBFDFB),
                surface: Color(hex: 0x1F6E43).opacity(0.055),
                surfaceStrong: Color(hex: 0x1F6E43).opacity(0.11),
                accent: Color(hex: 0x1F6E43),
                accentSoft: Color(hex: 0x9B7E1E),
                accentForeground: .white,
                textPrimary: Color(hex: 0x16291E),
                textSecondary: Color(hex: 0x4C6455),
                divider: Color(hex: 0x18442A).opacity(0.09)
            )
        case (.nord, true):
            return ProxyPalette(
                canvas: Color(hex: 0x232934),
                surface: Color(hex: 0xD8DEE9).opacity(0.07),
                surfaceStrong: Color(hex: 0x88C0D0).opacity(0.2),
                accent: Color(hex: 0x88C0D0),
                accentSoft: Color(hex: 0x81A1C1),
                accentForeground: Color(hex: 0x1C212B),
                textPrimary: Color(hex: 0xECEFF4),
                textSecondary: Color(hex: 0xD8DEE9).opacity(0.74),
                divider: Color(hex: 0xD8DEE9).opacity(0.12)
            )
        case (.nord, false):
            return ProxyPalette(
                canvas: Color(hex: 0xF8FAFC),
                surface: Color(hex: 0x2B6B88).opacity(0.055),
                surfaceStrong: Color(hex: 0x2B6B88).opacity(0.11),
                accent: Color(hex: 0x2B6B88),
                accentSoft: Color(hex: 0x4E6FAE),
                accentForeground: .white,
                textPrimary: Color(hex: 0x242B38),
                textSecondary: Color(hex: 0x546276),
                divider: Color(hex: 0x2E3440).opacity(0.09)
            )
        case (.graphite, true):
            return ProxyPalette(
                canvas: Color(hex: 0x161618),
                surface: Color.white.opacity(0.06),
                surfaceStrong: Color.white.opacity(0.14),
                accent: Color(hex: 0xD4D4D8),
                accentSoft: Color(hex: 0x8E8E98),
                accentForeground: Color(hex: 0x141416),
                textPrimary: Color(hex: 0xFAFAFC),
                textSecondary: Color(hex: 0xD0D0D8).opacity(0.72),
                divider: Color.white.opacity(0.1)
            )
        case (.graphite, false):
            return ProxyPalette(
                canvas: .white,
                surface: Color(hex: 0x18181B).opacity(0.048),
                surfaceStrong: Color(hex: 0x18181B).opacity(0.1),
                accent: Color(hex: 0x27272A),
                accentSoft: Color(hex: 0x63636E),
                accentForeground: .white,
                textPrimary: Color(hex: 0x18181B),
                textSecondary: Color(hex: 0x52525B),
                divider: Color(hex: 0x18181B).opacity(0.09)
            )
        }
    }
}

public struct ProxyPalette {
    public let canvas: Color
    public let surface: Color
    public let surfaceStrong: Color
    public let accent: Color
    public let accentSoft: Color
    public let accentForeground: Color
    public let textPrimary: Color
    public let textSecondary: Color
    public let divider: Color
    public var warning: Color { .orange }

    public func withCanvas(_ canvas: Color) -> ProxyPalette {
        ProxyPalette(
            canvas: canvas,
            surface: surface,
            surfaceStrong: surfaceStrong,
            accent: accent,
            accentSoft: accentSoft,
            accentForeground: accentForeground,
            textPrimary: textPrimary,
            textSecondary: textSecondary,
            divider: divider
        )
    }
}

private extension Color {
    init(hex: UInt32) {
        self.init(
            red: Double((hex >> 16) & 0xFF) / 255.0,
            green: Double((hex >> 8) & 0xFF) / 255.0,
            blue: Double(hex & 0xFF) / 255.0
        )
    }
}
