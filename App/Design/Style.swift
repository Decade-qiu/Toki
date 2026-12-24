import SwiftUI
import TokiCore

extension QuotaSeverity {
    var alertColor: Color? {
        switch self {
        case .normal: nil
        case .warning: .fresh
        case .critical: .dangerInk
        }
    }
}

extension Color {
    private static func pair(_ light: Int, _ dark: Int) -> Color {
        Color(
            nsColor: NSColor(name: nil) { appearance in
                let rgb = appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua ? dark : light
                return NSColor(
                    srgbRed: CGFloat(rgb >> 16) / 255, green: CGFloat((rgb >> 8) & 255) / 255,
                    blue: CGFloat(rgb & 255) / 255, alpha: 1)
            })
    }

    static let surface = pair(0xffffff, 0x181e25)
    static let ink = pair(0x162539, 0xf1f2f4)
    static let muted = pair(0x556678, 0xb3b6bb)
    static let mintInk = pair(0x007e72, 0x46d7ba)
    static let hero = pair(0xecf5f3, 0x1b2b30)
    static let fresh = pair(0xf5a453, 0xf8af65)
    static let dangerInk = pair(0xc34f53, 0xdc7271)
    static let line = Color.ink.opacity(0.085)
}

extension Text {
    func captionStyle() -> some View {
        self.font(.system(size: 10.5, weight: .bold)).tracking(0.45).foregroundStyle(Color.muted)
    }
}

struct Track: View {
    let share: Double
    let fill: Color
    var rest: Color = .ink.opacity(0.06)
    var height: CGFloat = 5
    var body: some View {
        GeometryReader { proxy in
            ZStack(alignment: .leading) {
                rest
                fill.frame(width: max(0, min(1, share)) * proxy.size.width).clipShape(Capsule())
            }.clipShape(Capsule())
        }
        .frame(height: height)
    }
}

struct TinyButtonStyle: ButtonStyle {
    @State private var hover = false
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .frame(width: 24, height: 25)
            .contentShape(Rectangle())
            .background(
                Color.ink.opacity(configuration.isPressed ? 0.14 : hover ? 0.07 : 0),
                in: RoundedRectangle(cornerRadius: 6)
            )
            .onHover { hover = $0 }
    }
}

private enum TokiAccentKey: EnvironmentKey {
    static let defaultValue = Color.mintInk
}

extension EnvironmentValues {
    var tokiAccent: Color {
        get { self[TokiAccentKey.self] }
        set { self[TokiAccentKey.self] = newValue }
    }
}
