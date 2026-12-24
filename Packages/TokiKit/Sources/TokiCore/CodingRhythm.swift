import Foundation

public enum RhythmMetric: Sendable {
    case tokens, cost
}

public struct RhythmFilter: Equatable, Sendable {
    public var source = ""
    public var model = ""

    public init() {}
    public var isEmpty: Bool { source.isEmpty && model.isEmpty }
    public var names: [String] { [source, model].filter { !$0.isEmpty } }
}

/// Sunday first on the wire, with 24 hourly cells per day.
public struct ActivityHour: Decodable, Equatable, Sendable {
    public internal(set) var tokens: Int64 = 0
    public internal(set) var costCents: Int64 = 0
    public internal(set) var days = 0
    public internal(set) var coveredDays = 0
    public internal(set) var activeDays = 0

    public enum Coverage { case outside, unknown, partial, recorded }

    public var coverage: Coverage {
        if days == 0 { return .outside }
        if coveredDays == 0 { return .unknown }
        return coveredDays < days ? .partial : .recorded
    }

    public func total(_ metric: RhythmMetric) -> Int64 {
        switch metric {
        case .tokens: tokens
        case .cost: costCents
        }
    }
}

public struct CodingRhythm: Equatable, Sendable {
    public let hours: [ActivityHour]
    public let values: [Double]
    public let peakIndex: Int?
    public let peak: Double
    public let busiestDay: Int?
    public let busiestHour: Int?
    public let regularIndex: Int?
    public let weekendShare: Double?

    public func level(at index: Int) -> Int {
        guard peak > 0, values[index] > 0 else { return 0 }
        return min(4, Int(ceil(4 * sqrt(values[index] / peak))))
    }

    public init?(_ data: [ActivityHour]?, firstWeekday: Int, metric: RhythmMetric, average: Bool, partial: Bool) {
        guard let data, data.count == 168, (1...7).contains(firstWeekday) else { return nil }
        let offset = (firstWeekday - 1) * 24
        var cells = Array(data[offset...] + data[..<offset])
        var amounts = [Double]()
        var weekdays = Array(repeating: 0.0, count: 7)
        var clock = Array(repeating: 0.0, count: 24)
        var samples = Array(repeating: 0, count: 24)
        var total = 0.0
        var weekend = 0.0
        for i in cells.indices {
            if partial { cells[i].coveredDays = cells[i].activeDays }
            let amount = Double(cells[i].total(metric))
            let weekday = (firstWeekday - 1 + i / 24) % 7
            let h = i % 24
            let value = average ? amount / Double(max(1, cells[i].coveredDays)) : amount
            amounts.append(value)
            // Compare all seven rows, including weekends. In average mode
            // each row sums the hourly means displayed in the grid.
            weekdays[i / 24] += value
            clock[h] += amount
            samples[h] += cells[i].coveredDays
            total += amount
            if weekday == 0 || weekday == 6 { weekend += amount }
        }
        if average {
            for h in clock.indices { clock[h] /= Double(max(1, samples[h])) }
        }
        func best(_ values: [Double]) -> Int? {
            guard let maximum = values.max(), maximum > 0 else { return nil }
            return values.firstIndex(of: maximum)
        }
        hours = cells
        values = amounts
        peak = amounts.max() ?? 0
        peakIndex = best(amounts)
        busiestDay = best(weekdays)
        busiestHour = best(clock)
        weekendShare = total > 0 ? weekend / total : nil
        // Require repeat observations. Prefer more dates, then a higher
        // recurrence rate, then the selected metric as the final tie-break.
        regularIndex = cells.indices.filter { cells[$0].activeDays >= 2 && amounts[$0] > 0 }.max { a, b in
            let x = cells[a]
            let y = cells[b]
            if x.activeDays != y.activeDays { return x.activeDays < y.activeDays }
            if x.coveredDays != y.coveredDays { return x.coveredDays > y.coveredDays }
            return amounts[a] < amounts[b]
        }
    }
}
