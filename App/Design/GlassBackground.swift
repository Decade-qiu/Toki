import AppKit
import SwiftUI
import TokiCore

struct WindowCanvasBackground: View {
    let canvas: Color
    let dark: Bool
    let glassEnabled: Bool
    let transparencyPercent: Int
    let cornerRadius: CGFloat
    let exporting: Bool
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency

    private var activeGlass: Bool {
        glassEnabled && !exporting && !reduceTransparency
    }

    private var transparency: Double {
        Double(Preferences.clampedGlassTransparencyPercent(transparencyPercent)) / 100.0
    }

    private var opacity: Double {
        1.0 - transparency
    }

    var body: some View {
        if activeGlass {
            glassSurface
        } else {
            canvas
        }
    }

    @ViewBuilder
    private var glassSurface: some View {
        if #available(macOS 26.0, *) {
            let tintAlpha = min(0.55, opacity * 0.65)
            let overlayAlpha = pow(opacity, 1.35) * 0.82
            ZStack {
                LiquidGlassBackdrop(
                    canvas: canvas,
                    dark: dark,
                    clearStyle: transparency >= 0.75,
                    tintAlpha: tintAlpha,
                    cornerRadius: cornerRadius
                )
                if overlayAlpha > 0.005 {
                    canvas.opacity(overlayAlpha)
                }
            }
        } else {
            let overlayAlpha = opacity * 0.82
            let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
            ZStack {
                FrostedGlassBackdrop(dark: dark)
                if overlayAlpha > 0.005 {
                    canvas.opacity(overlayAlpha)
                }
                shape.strokeBorder(
                    LinearGradient(
                        colors: [
                            Color.white.opacity(dark ? 0.22 : 0.65),
                            Color.white.opacity(dark ? 0.06 : 0.22)
                        ],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    ),
                    lineWidth: 1
                )
            }
        }
    }
}

@available(macOS 26.0, *)
private struct LiquidGlassBackdrop: NSViewRepresentable {
    let canvas: Color
    let dark: Bool
    let clearStyle: Bool
    let tintAlpha: Double
    let cornerRadius: CGFloat

    func makeNSView(context: Context) -> NSGlassEffectView {
        let view = NSGlassEffectView()
        apply(to: view)
        return view
    }

    func updateNSView(_ view: NSGlassEffectView, context: Context) {
        apply(to: view)
    }

    private func apply(to view: NSGlassEffectView) {
        let appearance = NSAppearance(named: dark ? .darkAqua : .aqua)
        if view.appearance?.name != appearance?.name {
            view.appearance = appearance
        }
        if view.cornerRadius != cornerRadius {
            view.cornerRadius = cornerRadius
        }
        let targetStyle: NSGlassEffectView.Style = clearStyle ? .clear : .regular
        if view.style != targetStyle {
            view.style = targetStyle
        }
        view.tintColor = tintAlpha > 0.005 ? NSColor(canvas).withAlphaComponent(tintAlpha) : nil
    }
}

private struct FrostedGlassBackdrop: NSViewRepresentable {
    let dark: Bool

    func makeNSView(context: Context) -> NSVisualEffectView {
        let view = NSVisualEffectView()
        view.blendingMode = .behindWindow
        view.state = .active
        apply(to: view)
        return view
    }

    func updateNSView(_ view: NSVisualEffectView, context: Context) {
        apply(to: view)
    }

    private func apply(to view: NSVisualEffectView) {
        let material: NSVisualEffectView.Material = dark ? .hudWindow : .popover
        if view.material != material {
            view.material = material
        }
        let appearance = NSAppearance(named: dark ? .darkAqua : .aqua)
        if view.appearance?.name != appearance?.name {
            view.appearance = appearance
        }
    }
}
