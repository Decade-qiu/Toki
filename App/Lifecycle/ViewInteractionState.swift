import Foundation
import SwiftUI
import TokiCore

/// High-frequency, view-only interaction state. Kept off `AppModel` so expanding
/// a row or switching a chart metric does not republish application-wide state.
@MainActor
final class ViewInteractionState: ObservableObject {
    @Published var expanded = Set<String>()
    @Published var breakdowns = Set<InsightSection>()
    @Published var drilldowns = Set<String>()
    @Published var trendMetric: AgentMetric = .tokens
    @Published var rhythmMetric: RhythmMetric = .tokens
    @Published var rhythmAverage = false
    @Published var modelMetric: ModelMetric = .tokens
    @Published var agentMetric: AgentMetric?
    @Published var skillMetric: SkillMetric?
    @Published var selectedDay: LocalDay?
    @Published var editingDates = false
    @Published var settingsSection: SettingsSection?

    func reset() {
        expanded.removeAll()
        breakdowns.removeAll()
        drilldowns.removeAll()
        trendMetric = .tokens
        rhythmMetric = .tokens
        rhythmAverage = false
        modelMetric = .tokens
        agentMetric = nil
        skillMetric = nil
        selectedDay = nil
        editingDates = false
    }
}
