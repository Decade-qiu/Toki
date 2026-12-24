import AppKit
import SwiftUI

struct ClashManualFallbackSheet: View {
    @ObservedObject var m: Model
    let p: ProxyPalette
    let presentation: ClashFallbackPresentation
    let onRetryWithFile: (() -> Void)?
    let onDismiss: () -> Void
    @State private var copied = false

    func t(_ en: String, _ zh: String) -> String { m.t(en, zh) }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .foregroundStyle(.orange)
                    .font(.system(size: 16))
                Text(t("Manual Clash Configuration Required", "需要手动粘贴 Clash 配置"))
                    .font(.system(size: 14, weight: .bold))
                Spacer()
            }

            Text(m.text(presentation.issue))
                .font(.callout)
                .foregroundStyle(p.textSecondary)
                .fixedSize(horizontal: false, vertical: true)

            if let path = presentation.targetPath, !path.isEmpty {
                Text((path as NSString).abbreviatingWithTildeInPath)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(p.textSecondary)
                    .lineLimit(2)
            }

            Text(
                presentation.format == .javascript
                    ? t(
                        "Paste this block before `return config;` in your Clash global extension script:",
                        "请将以下 JS 代码粘贴到 Clash 全局扩展脚本的 `return config;` 之前：")
                    : t(
                        "Paste this block into your Clash YAML configuration file:",
                        "请将以下 YAML 片段粘贴到 Clash 配置文件中：")
            )
            .font(.system(size: 12, weight: .medium))

            ScrollView([.vertical, .horizontal]) {
                Text(presentation.snippet)
                    .font(.system(size: 11.5, design: .monospaced))
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10)
            }
            .frame(minHeight: 150, maxHeight: 240)
            .background(p.surface, in: RoundedRectangle(cornerRadius: 9))
            .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(p.divider, lineWidth: 1))

            HStack(spacing: 8) {
                Button {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(presentation.snippet, forType: .string)
                    copied = true
                } label: {
                    Label(
                        copied ? t("Copied", "已复制") : t("Copy snippet", "一键复制代码"),
                        systemImage: copied ? "checkmark" : "doc.on.doc")
                }

                if let onRetryWithFile {
                    Button(t("Choose file & retry", "选择文件重试"), action: onRetryWithFile)
                }

                Spacer()
                Button(t("Done", "完成"), action: onDismiss)
                    .buttonStyle(.borderedProminent)
            }
        }
        .padding(18)
        .frame(width: 460)
    }
}
