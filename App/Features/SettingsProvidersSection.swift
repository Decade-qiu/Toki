import SwiftUI
import TokiCore

extension SettingsPage {
    var providerIDs: [String] {
        Provider.orderedIDs(
            preferredOrder: settings.providerOrder,
            snapshotProviders: model.dashboard?.snapshot.quotas
        )
    }

    private func providerDisplayName(_ id: String) -> String {
        Provider.resolvedDisplayName(for: id, in: model.dashboard?.snapshot.quotas ?? [])
    }

    private func thresholdBinding(
        _ display: KeyPath<QuotaThresholds, Int>,
        _ stored: WritableKeyPath<Preferences, Int?>
    ) -> Binding<Int> {
        Binding(
            get: { settings.quotaThresholds[keyPath: display] },
            set: { value in
                let used = settings.quotaThresholds.usedPercent(forDisplay: value)
                model.change { $0[keyPath: stored] = used }
            })
    }

    var providers: some View {
        let ids = providerIDs
        let visible = settings.visibleProviders ?? model.dashboard?.providers.map(\.id) ?? []
        return section(t("PROVIDER QUOTA", "服务额度")) {
            HStack {
                Text(t("Display", "显示方式"))
                Spacer()
                segments(
                    binding(\.planValueSemantics, "remaining"),
                    [("remaining", t("Remaining", "剩余")), ("used", t("Used", "已用"))]
                )
                .frame(width: 162)
            }
            divider
            HStack {
                let thresholds = settings.quotaThresholds
                let comparison = settings.used ? "≥" : "≤"
                Stepper(
                    t("Warn", "预警") + " \(comparison) \(thresholds.warning)%",
                    value: thresholdBinding(\.warning, \.warningPercent), in: thresholds.warningRange
                )
                .foregroundStyle(Color.fresh)
                Spacer(minLength: 8)
                Stepper(
                    t("Critical", "严重") + " \(comparison) \(thresholds.critical)%",
                    value: thresholdBinding(\.critical, \.criticalPercent), in: thresholds.criticalRange
                )
                .foregroundStyle(Color.dangerInk)
            }
            divider
            help(t("Providers · Drag to reorder · Click key to configure credentials", "服务商 · 拖动排序 · 点击钥匙图标配置密钥/认证头"))
            ForEach(ids, id: \.self) { id in
                let index = ids.firstIndex(of: id) ?? 0
                let spec = ProviderCredentialSpec.catalog[id]
                let configured = credentialsDoc.providers[id]?.hasSecret == true
                let displayName = providerDisplayName(id)
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 7) {
                        Image(systemName: "line.3.horizontal").foregroundStyle(Color.muted)
                        Text(displayName)
                        if spec != nil && configured {
                            Circle().fill(accent).frame(width: 5, height: 5)
                                .help(t("Custom credentials saved", "已配置自定义凭据"))
                        }
                        Spacer()
                        if spec != nil {
                            Button {
                                expandedCredentialID = expandedCredentialID == id ? nil : id
                            } label: {
                                Image(systemName: configured ? "key.fill" : "key")
                                    .foregroundStyle(expandedCredentialID == id || configured ? accent : Color.muted)
                            }
                            .accessibilityLabel(t("Credentials", "密钥与认证"))
                            .help(t("Configure API key / token / headers", "配置 API Key / Token / 认证头"))
                        }
                        Button {
                            move(id, to: index - 1)
                        } label: {
                            Image(systemName: "chevron.up")
                        }
                        .disabled(index == 0).accessibilityLabel(t("Move up", "上移"))
                        Button {
                            move(id, to: index + 1)
                        } label: {
                            Image(systemName: "chevron.down")
                        }
                        .disabled(index == ids.count - 1).accessibilityLabel(t("Move down", "下移"))
                        Toggle(
                            displayName,
                            isOn: Binding(
                                get: { visible.contains(id) },
                                set: { flag in
                                    model.change { $0.visibleProviders = flag ? visible + [id] : visible.filter { $0 != id } }
                                })
                        ).labelsHidden()
                    }
                    .buttonStyle(.plain)
                    .contentShape(Rectangle())
                    .draggable(id)
                    .dropDestination(for: String.self) { values, _ in
                        guard let value = values.first, ids.contains(value) else { return false }
                        move(value, to: index)
                        return true
                    }
                    if let spec, expandedCredentialID == id {
                        ProviderCredentialEditor(
                            model: model,
                            spec: spec,
                            existing: credentialsDoc.providers[id] ?? ProviderCredentialEntry()
                        ) { updated in
                            if let updated { credentialsDoc.providers[id] = updated } else { credentialsDoc.providers.removeValue(forKey: id) }
                        }
                    }
                }
            }
        }
    }

    private func move(_ item: String, to index: Int) {
        var ids = providerIDs
        guard ids.indices.contains(index), let start = ids.firstIndex(of: item) else { return }
        ids.remove(at: start)
        ids.insert(item, at: index)
        model.change { $0.providerOrder = ids }
    }
}
