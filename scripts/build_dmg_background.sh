#!/usr/bin/env bash
# Regenerate the Retina DMG installer background (600x380 pt @2x = 1200x760 px).
set -euo pipefail
project_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out_png="${project_dir}/packaging/dmg-background.png"

swift - "$out_png" <<'SWIFT'
import AppKit
import CoreGraphics
import Foundation
import ImageIO
import UniformTypeIdentifiers

let outPath = CommandLine.arguments[1]
let widthPt: CGFloat = 600
let heightPt: CGFloat = 380
let scale: CGFloat = 2
let widthPx = Int(widthPt * scale)
let heightPx = Int(heightPt * scale)

let colorSpace = CGColorSpace(name: CGColorSpace.sRGB)!
guard let ctx = CGContext(
    data: nil,
    width: widthPx,
    height: heightPx,
    bitsPerComponent: 8,
    bytesPerRow: 0,
    space: colorSpace,
    bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
) else {
    fputs("Failed to create CGContext\n", stderr)
    exit(1)
}

func rgba(_ hex: UInt32, _ alpha: CGFloat = 1.0) -> CGColor {
    let r = CGFloat((hex >> 16) & 0xFF) / 255.0
    let g = CGFloat((hex >> 8) & 0xFF) / 255.0
    let b = CGFloat(hex & 0xFF) / 255.0
    return CGColor(colorSpace: colorSpace, components: [r, g, b, alpha])!
}

func nsColor(_ hex: UInt32, _ alpha: CGFloat = 1.0) -> NSColor {
    let r = CGFloat((hex >> 16) & 0xFF) / 255.0
    let g = CGFloat((hex >> 8) & 0xFF) / 255.0
    let b = CGFloat(hex & 0xFF) / 255.0
    return NSColor(srgbRed: r, green: g, blue: b, alpha: alpha)
}

// Use flipped top-down point coordinates (0,0 at top-left, 600x380 pt).
ctx.translateBy(x: 0, y: CGFloat(heightPx))
ctx.scaleBy(x: scale, y: -scale)

// 1. Clean light surface gradient matching Toki's light palette (#FFFFFF -> #ECF5F3).
let bgGrad = CGGradient(
    colorsSpace: colorSpace,
    colors: [rgba(0xF9FCFB), rgba(0xEDF5F3)] as CFArray,
    locations: [0.0, 1.0]
)!
ctx.drawLinearGradient(
    bgGrad,
    start: CGPoint(x: 0, y: 0),
    end: CGPoint(x: 0, y: heightPt),
    options: []
)

// Subtle ambient radial accents behind the left and right zones.
let leftGlow = CGGradient(
    colorsSpace: colorSpace,
    colors: [rgba(0xF5A453, 0.08), rgba(0xF5A453, 0.0)] as CFArray,
    locations: [0.0, 1.0]
)!
ctx.drawRadialGradient(
    leftGlow,
    startCenter: CGPoint(x: 165, y: 200),
    startRadius: 0,
    endCenter: CGPoint(x: 165, y: 200),
    endRadius: 155,
    options: []
)

let rightGlow = CGGradient(
    colorsSpace: colorSpace,
    colors: [rgba(0x007E72, 0.09), rgba(0x007E72, 0.0)] as CFArray,
    locations: [0.0, 1.0]
)!
ctx.drawRadialGradient(
    rightGlow,
    startCenter: CGPoint(x: 435, y: 200),
    startRadius: 0,
    endCenter: CGPoint(x: 435, y: 200),
    endRadius: 155,
    options: []
)

// 2. Subtle drop-zone target card behind Applications (center: 435, 200).
let dropRect = CGRect(x: 435 - 68, y: 200 - 68, width: 136, height: 136)
let dropPath = CGPath(roundedRect: dropRect, cornerWidth: 26, cornerHeight: 26, transform: nil)
ctx.saveGState()
ctx.addPath(dropPath)
ctx.setFillColor(rgba(0xFFFFFF, 0.52))
ctx.fillPath()
ctx.addPath(dropPath)
ctx.setStrokeColor(rgba(0x007E72, 0.28))
ctx.setLineWidth(1.5)
ctx.setLineDash(phase: 0, lengths: [6, 5])
ctx.strokePath()
ctx.restoreGState()

// 3. Minimalist drag arrow centered between Toki.app (165, 200) and Applications (435, 200).
let arrowCenter = CGPoint(x: 300, y: 200)
let badgeRect = CGRect(x: arrowCenter.x - 24, y: arrowCenter.y - 24, width: 48, height: 48)
let badgePath = CGPath(ellipseIn: badgeRect, transform: nil)
ctx.saveGState()
ctx.setShadow(offset: CGSize(width: 0, height: -2), blur: 10, color: rgba(0x162539, 0.08))
ctx.addPath(badgePath)
ctx.setFillColor(rgba(0xFFFFFF, 0.88))
ctx.fillPath()
ctx.restoreGState()

ctx.saveGState()
ctx.addPath(badgePath)
ctx.setStrokeColor(rgba(0x162539, 0.08))
ctx.setLineWidth(1.0)
ctx.strokePath()

// Arrow glyph inside badge.
ctx.setStrokeColor(rgba(0x007E72, 0.92))
ctx.setLineWidth(2.6)
ctx.setLineCap(.round)
ctx.setLineJoin(.round)
ctx.beginPath()
ctx.move(to: CGPoint(x: arrowCenter.x - 10, y: arrowCenter.y))
ctx.addLine(to: CGPoint(x: arrowCenter.x + 9, y: arrowCenter.y))
ctx.move(to: CGPoint(x: arrowCenter.x + 2, y: arrowCenter.y - 7))
ctx.addLine(to: CGPoint(x: arrowCenter.x + 9.5, y: arrowCenter.y))
ctx.addLine(to: CGPoint(x: arrowCenter.x + 2, y: arrowCenter.y + 7))
ctx.strokePath()
ctx.restoreGState()

// 4. Header typography via NSGraphicsContext (flipped so text renders upright).
let nsCtx = NSGraphicsContext(cgContext: ctx, flipped: true)
NSGraphicsContext.saveGraphicsState()
NSGraphicsContext.current = nsCtx

let paragraph = NSMutableParagraphStyle()
paragraph.alignment = .center

let titleAttrs: [NSAttributedString.Key: Any] = [
    .font: NSFont.systemFont(ofSize: 22, weight: .semibold),
    .foregroundColor: nsColor(0x162539, 0.95),
    .kern: -0.3,
    .paragraphStyle: paragraph,
]
let subtitleAttrs: [NSAttributedString.Key: Any] = [
    .font: NSFont.systemFont(ofSize: 12.5, weight: .medium),
    .foregroundColor: nsColor(0x556678, 0.92),
    .paragraphStyle: paragraph,
]

let title = NSAttributedString(string: "Toki", attributes: titleAttrs)
title.draw(in: CGRect(x: 0, y: 36, width: widthPt, height: 30))

let subtitle = NSAttributedString(string: "Drag Toki to Applications to install", attributes: subtitleAttrs)
subtitle.draw(in: CGRect(x: 0, y: 69, width: widthPt, height: 22))

NSGraphicsContext.restoreGraphicsState()

guard let image = ctx.makeImage() else {
    fputs("Failed to render image\n", stderr)
    exit(1)
}

let url = URL(fileURLWithPath: outPath)
guard let dest = CGImageDestinationCreateWithURL(url as CFURL, UTType.png.identifier as CFString, 1, nil) else {
    fputs("Failed to create PNG destination\n", stderr)
    exit(1)
}
let props: [CFString: Any] = [
    kCGImagePropertyDPIWidth: 144.0,
    kCGImagePropertyDPIHeight: 144.0,
]
CGImageDestinationAddImage(dest, image, props as CFDictionary)
if !CGImageDestinationFinalize(dest) {
    fputs("Failed to write PNG\n", stderr)
    exit(1)
}
SWIFT

echo "Wrote $out_png"
