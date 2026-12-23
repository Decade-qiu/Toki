import SwiftUI

private enum ExportingKey: EnvironmentKey { static let defaultValue = false }

extension EnvironmentValues {
    var exportingPage: Bool {
        get { self[ExportingKey.self] }
        set { self[ExportingKey.self] = newValue }
    }
}

@MainActor
enum PageExport {
    // Render the full content offscreen. Never scroll the visible view or capture other windows.
    static func png(model: AppModel, scheme: ColorScheme) -> Data? {
        guard model.dashboard != nil, model.page.showsUsage else { return nil }
        let view = DashboardView(model: model, exporting: true)
            .environment(\.colorScheme, scheme)
            .frame(width: PanelController.size.width).fixedSize(horizontal: false, vertical: true)
        let renderer = ImageRenderer(content: view)
        renderer.scale = 2
        guard let image = renderer.cgImage else { return nil }
        return NSBitmapImageRep(cgImage: image).representation(using: .png, properties: [:])
    }

    static func copy(model: AppModel, scheme: ColorScheme) -> Bool {
        guard let image = png(model: model, scheme: scheme) else { return false }
        let pasteboard = NSPasteboard.general
        pasteboard.clearContents()
        return pasteboard.setData(image, forType: .png)
    }
}
