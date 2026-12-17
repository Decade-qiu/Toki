package agents

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const defaultFullReportLegacyJSONMaxBytes int64 = 16 * 1024 * 1024

func openFullReportLegacyJSONFile(path, label string) (*os.File, error) {
	maxBytes := byteLimitFromEnv("DECADE_COLLECTOR_FULL_REPORT_LEGACY_JSON_MAX_BYTES", defaultFullReportLegacyJSONMaxBytes)
	if maxBytes > 0 {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if info.Size() > maxBytes {
			return nil, fmt.Errorf("%w: %s full-report JSON file %s exceeds record cap (%s)", errFullReportCapacity, label, path, formatBytes(maxBytes))
		}
	}
	return os.Open(path)
}

func decodeJSONObjectFieldsStrict(dec *json.Decoder, fieldHandlers map[string]func(*json.Decoder) error) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return fmt.Errorf("expected JSON object")
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := tok.(string)
		if !ok {
			return fmt.Errorf("expected JSON object key")
		}
		if handler := fieldHandlers[key]; handler != nil {
			if err := handler(dec); err != nil {
				return err
			}
			continue
		}
		if err := skipJSONValue(dec); err != nil {
			return err
		}
	}
	tok, err = dec.Token()
	if err != nil {
		return err
	}
	delim, ok = tok.(json.Delim)
	if !ok || delim != '}' {
		return fmt.Errorf("expected JSON object end")
	}
	return rejectTrailingJSON(dec)
}

func rejectTrailingJSON(dec *json.Decoder) error {
	if _, err := dec.Token(); err != nil {
		if err == io.EOF {
			return nil
		}
		return err
	}
	return fmt.Errorf("unexpected trailing JSON content")
}

func skipJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{', '[':
		depth := 1
		for depth > 0 {
			tok, err := dec.Token()
			if err != nil {
				return err
			}
			next, ok := tok.(json.Delim)
			if !ok {
				continue
			}
			switch next {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
		}
		return nil
	case '}', ']':
		return fmt.Errorf("unexpected JSON delimiter %q while skipping value", delim)
	default:
		return nil
	}
}

func byteLimitFromEnv(name string, defaultValue int64) int64 {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return defaultValue
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		logf("invalid byte limit env=%s value=%q default_bytes=%d", name, raw, defaultValue)
		return defaultValue
	}
	return value
}
