package agents

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
)

const (
	defaultScanConcurrency = 4
	maxScanConcurrency     = 16
)

type scanJob struct {
	name string
	run  func() scanJobResult
}

type scanJobResult struct {
	name    string
	result  *ParseResult
	results []*ParseResult
	err     error
}

type scanJobCompletion struct {
	index  int
	result scanJobResult
}

type scanJobCompletionHandler func(scanJobCompletion) error

type pendingScanJobCompletion struct {
	completion scanJobCompletion
	consumed   chan struct{}
}

func scanConcurrency() int {
	raw := strings.TrimSpace(os.Getenv("DECADE_COLLECTOR_SCAN_CONCURRENCY"))
	if raw == "" {
		return defaultScanConcurrency
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return defaultScanConcurrency
	}
	if n < 1 {
		return 1
	}
	if n > maxScanConcurrency {
		return maxScanConcurrency
	}
	return n
}

// runScanJobsStreamingWithContext calls handle as each parser finishes. The
// handler is serialized, may observe completion order differing from job order,
// and owns the result after the callback begins. Callers that do not retain a
// result should release its ParseResult slices before returning from handle.
func runScanJobsStreamingWithContext(ctx context.Context, jobs []scanJob, concurrency int, handle scanJobCompletionHandler) error {
	if len(jobs) == 0 {
		return nil
	}
	if handle == nil {
		return errors.New("run scan jobs streaming: nil completion handler")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	restoreScanContext := activateScanContext(runCtx)
	defer restoreScanContext()

	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > len(jobs) {
		concurrency = len(jobs)
	}

	jobIndexes := make(chan int, len(jobs))
	for index := range jobs {
		jobIndexes <- index
	}
	close(jobIndexes)

	completions := make(chan pendingScanJobCompletion)
	var wg sync.WaitGroup
	wg.Add(concurrency)
	for range concurrency {
		go func() {
			defer wg.Done()
			for index := range jobIndexes {
				job := jobs[index]
				result := scanJobResult{name: job.name}
				if err := checkContext(runCtx); err != nil {
					result.err = err
				} else {
					result = job.run()
					result.name = job.name
				}
				pending := pendingScanJobCompletion{
					completion: scanJobCompletion{index: index, result: result},
					consumed:   make(chan struct{}),
				}
				completions <- pending
				<-pending.consumed
			}
		}()
	}
	go func() {
		wg.Wait()
		close(completions)
	}()

	var handleErr error
	for pending := range completions {
		completion := pending.completion
		if handleErr != nil {
			releaseScanJobResult(&completion.result)
			close(pending.consumed)
			continue
		}
		if err := handle(completion); err != nil {
			handleErr = err
			cancel()
			releaseScanJobResult(&completion.result)
		}
		close(pending.consumed)
	}
	return handleErr
}

func releaseScanJobResult(result *scanJobResult) {
	if result == nil {
		return
	}
	releaseParseResult(result.result)
	for _, value := range result.results {
		releaseParseResult(value)
	}
	result.result = nil
	result.results = nil
}

func insertScanJob(jobs []scanJob, index int, job scanJob) []scanJob {
	if index < 0 {
		index = 0
	}
	if index > len(jobs) {
		index = len(jobs)
	}
	jobs = append(jobs, scanJob{})
	copy(jobs[index+1:], jobs[index:])
	jobs[index] = job
	return jobs
}
