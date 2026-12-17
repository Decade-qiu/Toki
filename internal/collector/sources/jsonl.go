package sources

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxJSONLLineBytes = 128 * 1024 * 1024

func findJSONLFiles(ctx context.Context, root string) ([]string, error) {
	info, err := os.Stat(root)
	if errorsIsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}

	var paths []string
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".jsonl") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	sort.Strings(paths)
	return paths, nil
}

func forEachJSONL(ctx context.Context, path string, visit func(line []byte, lineNumber int) error) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 256*1024)
	for lineNumber := 1; ; lineNumber++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, readErr := reader.ReadBytes('\n')
		if len(line) > maxJSONLLineBytes {
			return fmt.Errorf("%s:%d exceeds the %d byte JSONL line limit", path, lineNumber, maxJSONLLineBytes)
		}
		line = []byte(strings.TrimSpace(string(line)))
		if len(line) > 0 {
			if err := visit(line, lineNumber); err != nil {
				return err
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return fmt.Errorf("read %s:%d: %w", path, lineNumber, readErr)
		}
	}
}

func stableID(parts ...string) string {
	hash := sha256.New()
	for _, part := range parts {
		_, _ = hash.Write([]byte(part))
		_, _ = hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func parseTimestamp(raw string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000Z"} {
		if parsed, err := time.Parse(layout, strings.TrimSpace(raw)); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported timestamp %q", raw)
}

func projectFromCWD(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return "unknown"
	}
	project := filepath.Base(filepath.Clean(cwd))
	if project == "." || project == string(filepath.Separator) || project == "" {
		return "unknown"
	}
	return project
}

func mergeCount(target map[string]int, name string) map[string]int {
	name = strings.TrimSpace(name)
	if name == "" {
		return target
	}
	if target == nil {
		target = make(map[string]int)
	}
	target[name]++
	return target
}

func errorsIsNotExist(err error) bool {
	return err != nil && os.IsNotExist(err)
}
