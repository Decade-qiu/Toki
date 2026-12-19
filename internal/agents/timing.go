package agents

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func timingLogsEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("DECADE_COLLECTOR_TIMING_LOGS"))) {
	case "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

func logTiming(stage string, started time.Time, fields ...string) {
	if !timingLogsEnabled() || started.IsZero() {
		return
	}
	parts := []string{fmt.Sprintf("%s=%s", stage, formatTimingDuration(time.Since(started)))}
	for _, field := range fields {
		if strings.TrimSpace(field) != "" {
			parts = append(parts, field)
		}
	}
	logf("  timing        %s", strings.Join(parts, " "))
}

func formatTimingDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	return d.Round(time.Millisecond).String()
}

func parseResultTimingFields(result *ParseResult, err error) []string {
	fields := []string{}
	if result != nil {
		if len(result.Buckets) > 0 && len(result.Entries) == 0 {
			fields = append(fields,
				fmt.Sprintf("buckets=%d", len(result.Buckets)),
				fmt.Sprintf("sessions=%d", len(result.Sessions)),
			)
		} else {
			fields = append(fields,
				fmt.Sprintf("entries=%d", len(result.Entries)),
				fmt.Sprintf("events=%d", len(result.Events)),
				fmt.Sprintf("sessions=%d", len(result.Sessions)),
			)
		}
	}
	if err != nil {
		fields = append(fields, "err=1")
	}
	return fields
}

func timedParseResult(stage string, fn func() (*ParseResult, error)) (*ParseResult, error) {
	started := time.Now()
	result, err := fn()
	logTiming(stage, started, parseResultTimingFields(result, err)...)
	return result, err
}

func timedParseResults(stage string, fn func() ([]*ParseResult, error)) ([]*ParseResult, error) {
	started := time.Now()
	results, err := fn()
	fields := []string{fmt.Sprintf("results=%d", len(results))}
	if err != nil {
		fields = append(fields, "err=1")
	}
	logTiming(stage, started, fields...)
	return results, err
}
