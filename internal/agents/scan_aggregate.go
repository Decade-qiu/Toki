package agents

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

var cursorGroupedScanJobs = [...]string{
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
	"cursor-workspaces",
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
	buckets   []BucketPayload
	sessions  []SessionPayload
	logs      []string
	gatherErr error
}

type usageScanAggregation struct {
	buckets   []BucketPayload
	sessions  []SessionPayload
	gatherErr error
}

type usageScanAggregator struct {
	jobNames          []string
	outputs           []usageScanOutput
	outputIndexes     []int
	cursorResults     map[string]scanJobResult
	cursorOutputIndex int
}

func newUsageScanAggregator(jobs []scanJob) *usageScanAggregator {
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
		jobNames:          jobNames,
		outputs:           make([]usageScanOutput, len(jobs)),
		outputIndexes:     outputIndexes,
		cursorResults:     make(map[string]scanJobResult, len(cursorGroupedScanJobs)),
		cursorOutputIndex: cursorOutputIndex,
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
		if aggregate.gatherErr == nil && output.gatherErr != nil {
			aggregate.gatherErr = output.gatherErr
		}
	}

	aggregate.buckets = mergeBucketsByKey(aggregate.buckets)
	aggregate.sessions = dedupeSessionsBySourceHash(aggregate.sessions)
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
		return aggregateStandardScanResult(jobName, result, true), nil
	case ohMyClaudeCodeSource, grokBuildSource, "gemini-cli", "amp", "copilot",
		kimiCodeSource, "openclaw", "claude-app",
		"hermes-agent", "antigravity-cli", "omp", piSource, droidSource, dshSource, "opencode":
		return aggregateStandardScanResult(jobName, result, false), nil
	case "antigravity":
		return aggregateAntigravityScanResult(result), nil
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

func aggregateStandardScanResult(source string, job scanJobResult, propagateRebuildErr bool) usageScanOutput {
	defer releaseScanJobResult(&job)
	if job.err != nil {
		output := usageScanOutput{
			logs: []string{fmt.Sprintf("  %s: %v", source, job.err)},
		}
		if propagateRebuildErr && errors.Is(job.err, errScanCacheBackgroundRebuildIncomplete) {
			output.gatherErr = job.err
		}
		return output
	}

	var output usageScanOutput
	if !hasParseResultData(job.result) {
		return output
	}
	output.buckets = bucketsFromResult(job.result)
	output.sessions = append(output.sessions, sessionsFromResult(job.result, source)...)
	return output
}

func aggregateAntigravityScanResult(job scanJobResult) usageScanOutput {
	defer releaseScanJobResult(&job)
	if job.err != nil {
		return usageScanOutput{logs: []string{fmt.Sprintf("  antigravity: %v", job.err)}}
	}

	var output usageScanOutput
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
		output.buckets = append(output.buckets, bucketsFromResult(result)...)
		output.sessions = append(output.sessions, sessionsFromResult(result, source)...)
	}
	return output
}

func (a *usageScanAggregator) aggregateCursorResults() usageScanOutput {
	cursorWSJob := a.cursorResults["cursor-workspaces"]
	cursorHooksJob := a.cursorResults["cursor-hooks"]
	a.cursorResults = make(map[string]scanJobResult, len(cursorGroupedScanJobs))
	defer releaseScanJobResult(&cursorWSJob)
	defer releaseScanJobResult(&cursorHooksJob)

	var logs []string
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

	wsForMerge := &ParseResult{}
	if cursorWSJob.err == nil {
		wsForMerge = cursorWSResult
	}
	hooksForMerge := &ParseResult{}
	if cursorHooksJob.err == nil {
		hooksForMerge = cursorHooksResult
	}

	cursorResult := mergeCursorLocalResults(wsForMerge, hooksForMerge)
	defer releaseParseResult(cursorResult)

	output := usageScanOutput{logs: logs}
	if hasParseResultData(cursorResult) {
		output.buckets = append(output.buckets, bucketsFromResult(cursorResult)...)
		output.sessions = append(output.sessions, sessionsFromResult(cursorResult, "cursor")...)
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
}
