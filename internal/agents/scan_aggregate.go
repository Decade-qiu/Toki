package agents

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var cursorGroupedScanJobs = [...]string{
	"cursor-csv",
	"cursor-workspaces",
	"cursor-hooks",
}

// canonicalUsageScanAggregationOrder preserves the pre-streaming source order
// for logs and first-error selection. Final payload slices are sorted after
// cross-source deduplication.
var canonicalUsageScanAggregationOrder = [...]string{
	"claude-code",
	coworkSource,
	ohMyClaudeCodeSource,
	"codex",
	grokBuildSource,
	"gemini-cli",
	"cursor-csv",
	"opencode",
	"zed",
	"amp",
	"copilot",
	kimiCodeSource,
	"openclaw",
	"claude-app",
	"hermes-agent",
	"antigravity-cli",
	"antigravity",
	"omp",
	piSource,
	droidSource,
	dshSource,
}

type usageScanOutput struct {
	buckets          []BucketPayload
	sessions         []SessionPayload
	autonomySessions []AutonomySessionPayload
	autonomyStatuses []AutonomySourceStatusPayload
	summaries        []parserSummary
	logs             []string
	gatherErr        error
}

type usageScanAggregation struct {
	buckets          []BucketPayload
	sessions         []SessionPayload
	autonomySessions []AutonomySessionPayload
	autonomyStatuses []AutonomySourceStatusPayload
	summaries        []parserSummary
	gatherErr        error
}

type usageScanAggregator struct {
	jobNames            []string
	outputs             []usageScanOutput
	outputIndexes       []int
	jobErrors           map[string]error
	cursorResults       map[string]scanJobResult
	cursorOutputIndex   int
	autonomyWindowStart time.Time
	autonomyWindowEnd   time.Time
	skipAutonomy        bool
	skipEditLines       bool
}

func newUsageScanAggregator(jobs []scanJob, autonomyWindowStart, autonomyWindowEnd time.Time) *usageScanAggregator {
	jobNames := make([]string, len(jobs))
	jobIndexes := make(map[string]int, len(jobs))
	cursorOutputIndex := -1
	for index, job := range jobs {
		jobNames[index] = job.name
		jobIndexes[job.name] = index
		if job.name == cursorGroupedScanJobs[0] {
			cursorOutputIndex = index
		}
	}
	outputIndexes := make([]int, 0, len(jobs))
	for _, jobName := range canonicalUsageScanAggregationOrder {
		if index, ok := jobIndexes[jobName]; ok {
			outputIndexes = append(outputIndexes, index)
		}
	}
	return &usageScanAggregator{
		jobNames:            jobNames,
		outputs:             make([]usageScanOutput, len(jobs)),
		outputIndexes:       outputIndexes,
		jobErrors:           make(map[string]error, len(jobs)),
		cursorResults:       make(map[string]scanJobResult, len(cursorGroupedScanJobs)),
		cursorOutputIndex:   cursorOutputIndex,
		autonomyWindowStart: autonomyWindowStart,
		autonomyWindowEnd:   autonomyWindowEnd,
	}
}

func (a *usageScanAggregator) consume(completion scanJobCompletion) error {
	if a == nil {
		releaseScanJobResult(&completion.result)
		return errors.New("aggregate scan completion: nil aggregator")
	}
	if completion.index < 0 || completion.index >= len(a.jobNames) {
		releaseScanJobResult(&completion.result)
		return fmt.Errorf("aggregate scan completion: invalid job index %d", completion.index)
	}
	jobName := a.jobNames[completion.index]
	if completion.result.name != jobName {
		releaseScanJobResult(&completion.result)
		return fmt.Errorf(
			"aggregate scan completion: job index %d is %q, result is %q",
			completion.index,
			jobName,
			completion.result.name,
		)
	}
	a.jobErrors[jobName] = completion.result.err

	if isCursorGroupedScanJob(jobName) {
		if _, exists := a.cursorResults[jobName]; exists {
			releaseScanJobResult(&completion.result)
			return fmt.Errorf("aggregate scan completion: duplicate cursor result %q", jobName)
		}
		a.cursorResults[jobName] = completion.result
		if len(a.cursorResults) == len(cursorGroupedScanJobs) {
			if a.cursorOutputIndex < 0 {
				a.releaseCursorResults()
				return errors.New("aggregate scan completion: cursor output job is missing")
			}
			a.outputs[a.cursorOutputIndex] = a.aggregateCursorResults()
		}
		return nil
	}

	output, err := a.aggregateIndependentResult(jobName, completion.result)
	if err != nil {
		return err
	}
	a.outputs[completion.index] = output
	return nil
}

func (a *usageScanAggregator) lightweightJobResults() map[string]scanJobResult {
	results := make(map[string]scanJobResult, len(a.jobErrors))
	for _, jobName := range a.jobNames {
		if err, ok := a.jobErrors[jobName]; ok {
			results[jobName] = scanJobResult{name: jobName, err: err}
		}
	}
	return results
}

func (a *usageScanAggregator) finish() (usageScanAggregation, error) {
	if a == nil {
		return usageScanAggregation{}, errors.New("finish scan aggregation: nil aggregator")
	}
	if err := a.validateOutputCoverage(); err != nil {
		a.releaseCursorResults()
		return usageScanAggregation{}, err
	}
	if len(a.cursorResults) != 0 {
		retained := make([]string, 0, len(a.cursorResults))
		for name := range a.cursorResults {
			retained = append(retained, name)
		}
		sort.Strings(retained)
		a.releaseCursorResults()
		return usageScanAggregation{}, fmt.Errorf(
			"finish scan aggregation: incomplete cursor group %v",
			retained,
		)
	}

	var aggregate usageScanAggregation
	for _, outputIndex := range a.outputIndexes {
		output := a.outputs[outputIndex]
		for _, message := range output.logs {
			logf("%s", message)
		}
		aggregate.buckets = append(aggregate.buckets, output.buckets...)
		aggregate.sessions = append(aggregate.sessions, output.sessions...)
		aggregate.autonomySessions = append(aggregate.autonomySessions, output.autonomySessions...)
		for _, status := range output.autonomyStatuses {
			if status.Status == "ok" {
				aggregate.autonomyStatuses = appendAutonomyOKStatus(aggregate.autonomyStatuses, status.Source)
			} else {
				aggregate.autonomyStatuses = append(aggregate.autonomyStatuses, status)
			}
		}
		aggregate.summaries = append(aggregate.summaries, output.summaries...)
		if aggregate.gatherErr == nil && output.gatherErr != nil {
			aggregate.gatherErr = output.gatherErr
		}
	}

	aggregate.buckets = mergeBucketsByKey(aggregate.buckets)
	aggregate.sessions = dedupeSessionsBySourceHash(aggregate.sessions)
	aggregate.autonomySessions = dedupeAutonomySessionsBySourceHash(aggregate.autonomySessions)
	sortUsageScanAggregation(&aggregate)
	return aggregate, nil
}

func (a *usageScanAggregator) validateOutputCoverage() error {
	covered := make([]bool, len(a.jobNames))
	for _, index := range a.outputIndexes {
		if index >= 0 && index < len(covered) {
			covered[index] = true
		}
	}
	var missing []string
	for index, jobName := range a.jobNames {
		if covered[index] || (isCursorGroupedScanJob(jobName) && jobName != cursorGroupedScanJobs[0]) {
			continue
		}
		missing = append(missing, jobName)
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	return fmt.Errorf("finish scan aggregation: jobs missing from canonical order: %s", strings.Join(missing, ", "))
}

func (a *usageScanAggregator) aggregateIndependentResult(jobName string, result scanJobResult) (usageScanOutput, error) {
	switch jobName {
	case "claude-code", coworkSource, "codex", "zed":
		return aggregateEditLineScanResult(
			jobName,
			result,
			a.autonomyWindowStart,
			a.autonomyWindowEnd,
			a.skipAutonomy,
			a.skipEditLines,
		), nil
	case ohMyClaudeCodeSource, grokBuildSource, "gemini-cli", "amp", "copilot",
		kimiCodeSource, "openclaw", "claude-app",
		"hermes-agent", "antigravity-cli", "omp", piSource, droidSource, dshSource:
		return aggregateUnsupportedScanResult(
			jobName,
			result,
			a.autonomyWindowStart,
			a.autonomyWindowEnd,
			a.skipAutonomy,
		), nil
	case "opencode":
		return aggregateMultiSourceScanResult(
			jobName,
			result,
			a.autonomyWindowStart,
			a.autonomyWindowEnd,
			a.skipAutonomy,
		), nil
	case "antigravity":
		return aggregateAntigravityScanResult(
			result,
			a.autonomyWindowStart,
			a.autonomyWindowEnd,
			a.skipAutonomy,
		), nil
	default:
		releaseScanJobResult(&result)
		return usageScanOutput{}, fmt.Errorf("aggregate scan completion: unsupported job %q", jobName)
	}
}

func bucketsFromResult(r *ParseResult) []BucketPayload {
	if r == nil {
		return nil
	}
	if r.Buckets != nil {
		return r.Buckets
	}
	return AggregateToBuckets(r.Entries)
}

func aggregateEditLineScanResult(source string, job scanJobResult, windowStart, windowEnd time.Time, skipAutonomy, skipEditLines bool) usageScanOutput {
	defer releaseScanJobResult(&job)
	if job.err != nil {
		output := usageScanOutput{
			logs: []string{fmt.Sprintf("  %s: %v", source, job.err)},
			autonomyStatuses: []AutonomySourceStatusPayload{{
				Source: source,
				Status: "failed",
				Error:  job.err.Error(),
			}},
		}
		if errors.Is(job.err, errScanCacheBackgroundRebuildIncomplete) {
			output.gatherErr = job.err
		}
		return output
	}

	output := usageScanOutput{
		autonomyStatuses: []AutonomySourceStatusPayload{{Source: source, Status: "ok"}},
	}
	if !hasParseResultData(job.result) {
		return output
	}
	buckets := bucketsFromResult(job.result)
	if !skipEditLines && len(job.result.EditLines) > 0 {
		buckets = applyEditLinesToBuckets(buckets, job.result.EditLines)
	}
	output.buckets = buckets
	output.sessions = append(output.sessions, sessionsFromResult(job.result, source)...)
	if !skipAutonomy {
		output.autonomySessions = append(
			output.autonomySessions,
			autonomySessionsFromResult(job.result, source, windowStart, windowEnd)...,
		)
	}
	output.summaries = append(output.summaries, parserSummary{
		source:   source,
		buckets:  len(output.buckets),
		sessions: len(output.sessions),
		autonomy: len(output.autonomySessions),
	})
	return output
}

func aggregateUnsupportedScanResult(source string, job scanJobResult, windowStart, windowEnd time.Time, skipAutonomy bool) usageScanOutput {
	defer releaseScanJobResult(&job)
	if job.err != nil {
		return usageScanOutput{logs: []string{fmt.Sprintf("  %s: %v", source, job.err)}}
	}

	output := usageScanOutput{
		autonomyStatuses: []AutonomySourceStatusPayload{{Source: source, Status: "ok"}},
	}
	if !hasParseResultData(job.result) {
		return output
	}
	output.buckets = bucketsFromResult(job.result)
	output.sessions = append(output.sessions, sessionsFromResult(job.result, source)...)
	if !skipAutonomy {
		output.autonomySessions = append(
			output.autonomySessions,
			unsupportedAutonomySessionsFromSessions(output.sessions, source, windowStart, windowEnd)...,
		)
	}
	output.summaries = append(output.summaries, parserSummary{
		source:   source,
		buckets:  len(output.buckets),
		sessions: len(output.sessions),
		autonomy: len(output.autonomySessions),
	})
	return output
}

func aggregateMultiSourceScanResult(source string, job scanJobResult, windowStart, windowEnd time.Time, skipAutonomy bool) usageScanOutput {
	defer releaseScanJobResult(&job)
	if job.err != nil {
		return usageScanOutput{logs: []string{fmt.Sprintf("  %s: %v", source, job.err)}}
	}

	output := usageScanOutput{
		autonomyStatuses: []AutonomySourceStatusPayload{{Source: source, Status: "ok"}},
	}
	if !hasParseResultData(job.result) {
		return output
	}
	output.buckets = bucketsFromResult(job.result)
	output.sessions = append(output.sessions, sessionsFromResult(job.result, source)...)
	if !skipAutonomy {
		output.autonomySessions = append(
			output.autonomySessions,
			unsupportedAutonomySessionsFromSessions(output.sessions, source, windowStart, windowEnd)...,
		)
	}
	output.autonomyStatuses = appendAutonomyOKStatusesBySource(
		output.autonomyStatuses,
		source,
		output.buckets,
		output.sessions,
		output.autonomySessions,
	)
	output.summaries = appendParserSummariesBySource(
		output.summaries,
		source,
		output.buckets,
		output.sessions,
		output.autonomySessions,
	)
	return output
}

func aggregateAntigravityScanResult(job scanJobResult, windowStart, windowEnd time.Time, skipAutonomy bool) usageScanOutput {
	defer releaseScanJobResult(&job)
	if job.err != nil {
		return usageScanOutput{logs: []string{fmt.Sprintf("  antigravity: %v", job.err)}}
	}

	output := usageScanOutput{
		autonomyStatuses: []AutonomySourceStatusPayload{
			{Source: "antigravity-ide", Status: "ok"},
			{Source: "antigravity", Status: "ok"},
		},
	}
	for _, result := range job.results {
		if !hasParseResultData(result) {
			continue
		}
		source := "antigravity"
		if len(result.Entries) > 0 {
			source = result.Entries[0].Source
		} else if len(result.Buckets) > 0 {
			source = result.Buckets[0].Source
		} else if len(result.Events) > 0 {
			source = result.Events[0].Source
		}
		buckets := bucketsFromResult(result)
		sessions := sessionsFromResult(result, source)
		var autonomySessions []AutonomySessionPayload
		if !skipAutonomy {
			autonomySessions = unsupportedAutonomySessionsFromSessions(sessions, source, windowStart, windowEnd)
		}
		output.buckets = append(output.buckets, buckets...)
		output.sessions = append(output.sessions, sessions...)
		output.autonomySessions = append(output.autonomySessions, autonomySessions...)
		output.summaries = append(output.summaries, parserSummary{
			source:   source,
			buckets:  len(buckets),
			sessions: len(sessions),
			autonomy: len(autonomySessions),
		})
	}
	return output
}

func (a *usageScanAggregator) aggregateCursorResults() usageScanOutput {
	cursorCSVJob := a.cursorResults["cursor-csv"]
	cursorWSJob := a.cursorResults["cursor-workspaces"]
	cursorHooksJob := a.cursorResults["cursor-hooks"]
	a.cursorResults = make(map[string]scanJobResult, len(cursorGroupedScanJobs))
	defer releaseScanJobResult(&cursorCSVJob)
	defer releaseScanJobResult(&cursorWSJob)
	defer releaseScanJobResult(&cursorHooksJob)

	var logs []string
	cursorCSVResult := cursorCSVJob.result
	if cursorCSVJob.err != nil {
		if !errors.Is(cursorCSVJob.err, errCursorSourceUnavailable) {
			logs = append(logs, fmt.Sprintf("  cursor-csv: %v", cursorCSVJob.err))
		}
		if cursorCSVResult == nil {
			cursorCSVResult = &ParseResult{}
		}
	}
	if cursorCSVResult == nil {
		cursorCSVResult = &ParseResult{}
	}

	cursorWSResult := cursorWSJob.result
	if cursorWSJob.err != nil {
		logs = append(logs, fmt.Sprintf("  cursor-workspaces: %v", cursorWSJob.err))
		if cursorWSResult == nil {
			cursorWSResult = &ParseResult{}
		}
	}
	if cursorWSResult == nil {
		cursorWSResult = &ParseResult{}
	}

	cursorHooksResult := cursorHooksJob.result
	if cursorHooksJob.err != nil {
		logs = append(logs, fmt.Sprintf("  cursor-hooks: %v", cursorHooksJob.err))
		if cursorHooksResult == nil {
			cursorHooksResult = &ParseResult{}
		}
	}
	if cursorHooksResult == nil {
		cursorHooksResult = &ParseResult{}
	}

	cursorCSVDegraded := cursorCSVResult.Degraded
	degradedReason := strings.TrimSpace(cursorCSVResult.DegradedReason)
	cursorAutonomyOK := cursorCSVJob.err == nil && cursorWSJob.err == nil && cursorHooksJob.err == nil && !cursorCSVDegraded

	// Only include results from sub-parsers that succeeded. A missing/expired
	// Cursor CSV token must NOT discard valid local hooks or workspace data, and
	// CSV + Hooks must be merged non-overlapping so enabled hooks never double-count.
	csvForMerge := &ParseResult{}
	if cursorCSVJob.err == nil {
		csvForMerge = cursorCSVResult
	}
	wsForMerge := &ParseResult{}
	if cursorWSJob.err == nil {
		wsForMerge = cursorWSResult
	}
	hooksForMerge := &ParseResult{}
	if cursorHooksJob.err == nil {
		hooksForMerge = cursorHooksResult
	}

	cursorResult := mergeCursorResultsWithHooks(csvForMerge, wsForMerge, hooksForMerge)
	defer releaseParseResult(cursorResult)

	output := usageScanOutput{logs: logs}
	cursorHasData := hasParseResultData(cursorResult)
	if cursorAutonomyOK {
		output.autonomyStatuses = append(output.autonomyStatuses, AutonomySourceStatusPayload{Source: "cursor", Status: "ok"})
	} else if cursorCSVDegraded ||
		cursorHasData ||
		cursorParserFailed(cursorCSVJob.err) ||
		cursorParserFailed(cursorWSJob.err) ||
		cursorParserFailed(cursorHooksJob.err) {
		errorMessage := "one or more cursor parsers failed"
		if cursorCSVDegraded && degradedReason != "" {
			errorMessage = degradedReason
		}
		output.autonomyStatuses = append(output.autonomyStatuses, AutonomySourceStatusPayload{
			Source: "cursor",
			Status: "failed",
			Error:  errorMessage,
		})
	}

	if hasParseResultData(cursorResult) {
		buckets := bucketsFromResult(cursorResult)
		sessions := sessionsFromResult(cursorResult, "cursor")
		var autonomySessions []AutonomySessionPayload
		if cursorAutonomyOK && !a.skipAutonomy {
			autonomySessions = unsupportedAutonomySessionsFromSessions(
				sessions,
				"cursor",
				a.autonomyWindowStart,
				a.autonomyWindowEnd,
			)
		}
		output.buckets = append(output.buckets, buckets...)
		output.sessions = append(output.sessions, sessions...)
		output.autonomySessions = append(output.autonomySessions, autonomySessions...)
		output.summaries = append(output.summaries, parserSummary{
			source:   "cursor",
			buckets:  len(buckets),
			sessions: len(sessions),
			autonomy: len(autonomySessions),
		})
	}
	return output
}

func (a *usageScanAggregator) releaseCursorResults() {
	for name, result := range a.cursorResults {
		releaseScanJobResult(&result)
		delete(a.cursorResults, name)
	}
}

func isCursorGroupedScanJob(name string) bool {
	for _, groupedName := range cursorGroupedScanJobs {
		if name == groupedName {
			return true
		}
	}
	return false
}

func sortUsageScanAggregation(aggregate *usageScanAggregation) {
	sort.SliceStable(aggregate.buckets, func(i, j int) bool {
		left := aggregate.buckets[i]
		right := aggregate.buckets[j]
		if left.Hostname != right.Hostname {
			return left.Hostname < right.Hostname
		}
		if left.Source != right.Source {
			return left.Source < right.Source
		}
		if left.Model != right.Model {
			return left.Model < right.Model
		}
		if left.Project != right.Project {
			return left.Project < right.Project
		}
		return left.BucketStart < right.BucketStart
	})
	sort.SliceStable(aggregate.sessions, func(i, j int) bool {
		left := aggregate.sessions[i]
		right := aggregate.sessions[j]
		if left.Hostname != right.Hostname {
			return left.Hostname < right.Hostname
		}
		if left.Source != right.Source {
			return left.Source < right.Source
		}
		if left.SessionHash != right.SessionHash {
			return left.SessionHash < right.SessionHash
		}
		if left.Project != right.Project {
			return left.Project < right.Project
		}
		return left.FirstMessageAt < right.FirstMessageAt
	})
	sort.SliceStable(aggregate.autonomySessions, func(i, j int) bool {
		left := aggregate.autonomySessions[i]
		right := aggregate.autonomySessions[j]
		if left.Hostname != right.Hostname {
			return left.Hostname < right.Hostname
		}
		if left.Source != right.Source {
			return left.Source < right.Source
		}
		if left.SessionHash != right.SessionHash {
			return left.SessionHash < right.SessionHash
		}
		if left.Project != right.Project {
			return left.Project < right.Project
		}
		return left.FirstEventAt < right.FirstEventAt
	})
	sort.SliceStable(aggregate.autonomyStatuses, func(i, j int) bool {
		left := aggregate.autonomyStatuses[i]
		right := aggregate.autonomyStatuses[j]
		if left.Source != right.Source {
			return left.Source < right.Source
		}
		if left.Status != right.Status {
			return left.Status < right.Status
		}
		return left.Error < right.Error
	})
	sort.SliceStable(aggregate.summaries, func(i, j int) bool {
		left := aggregate.summaries[i]
		right := aggregate.summaries[j]
		if left.source != right.source {
			return left.source < right.source
		}
		if left.buckets != right.buckets {
			return left.buckets < right.buckets
		}
		if left.sessions != right.sessions {
			return left.sessions < right.sessions
		}
		return left.autonomy < right.autonomy
	})
}
