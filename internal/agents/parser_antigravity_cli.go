package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

func ParseAntigravityCLIWithOptions(opts scanOptions) (*ParseResult, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return &ParseResult{}, nil
	}

	convDir, databases := antigravityCLIUsageDatabases(home)
	if len(databases) == 0 {
		if opts.FullReportStore != nil && opts.FullScan {
			return parseAntigravityCLIToFullReportStore(convDir, databases, opts)
		}
		return &ParseResult{}, nil
	}

	scanFiles := make([]scanFile, 0, len(databases))
	for _, file := range databases {
		cascadeID := strings.TrimSuffix(file.Name(), ".db")
		dbPath := filepath.Join(convDir, file.Name())
		scanFiles = append(scanFiles, scanFile{
			Path: dbPath,
			CanReuse: func(state json.RawMessage) bool {
				return string(state) == `"ag-cli-v2"` && standaloneSQLite(dbPath)
			},
			Parse: func() (*ParseResult, error) {
				standalone := standaloneSQLite(dbPath)
				entries, err := parseAntigravityCLIDB(dbPath, cascadeID)
				if err != nil {
					return nil, err
				}
				res := &ParseResult{Entries: entries}
				if standalone && standaloneSQLite(dbPath) {
					res.CacheState = json.RawMessage(`"ag-cli-v2"`)
				}
				return res, nil
			},
			ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseAntigravityCLIDBToSink(dbPath, cascadeID, sink)
			},
		})
	}

	result, err := parseSourceFilesWithCache("antigravity-cli", scanFiles, opts)
	if result != nil {
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
	}
	return result, err
}

func antigravityCLIUsageDatabases(home string) (string, []os.DirEntry) {
	convDir := filepath.Join(home, ".gemini", "antigravity-cli", "conversations")
	entries, err := os.ReadDir(convDir)
	if err != nil {
		return convDir, nil
	}

	databases := make([]os.DirEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".db") {
			databases = append(databases, entry)
		}
	}
	return convDir, databases
}

func parseAntigravityCLIToFullReportStore(convDir string, databases []os.DirEntry, opts scanOptions) (*ParseResult, error) {
	files := make([]scanFile, 0, len(databases))
	for _, file := range databases {
		cascadeID := strings.TrimSuffix(file.Name(), ".db")
		dbPath := filepath.Join(convDir, file.Name())
		files = append(files, scanFile{
			Path: dbPath,
			Parse: func() (*ParseResult, error) {
				entries, err := parseAntigravityCLIDB(dbPath, cascadeID)
				if err != nil {
					return nil, err
				}
				return &ParseResult{Entries: entries}, nil
			},
			ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseAntigravityCLIDBToSink(dbPath, cascadeID, sink)
			},
		})
	}
	if len(files) == 0 {
		if opts.FullReportStore != nil {
			if err := opts.FullReportStore.finishSource("antigravity-cli"); err != nil {
				return nil, err
			}
		}
		return &ParseResult{fullReportStored: true, fullReportSource: "antigravity-cli"}, nil
	}
	return parseSourceFilesToFullReportStore("antigravity-cli", files, opts)
}

func parseAntigravityCLIDB(dbPath, cascadeID string) ([]TokenEntry, error) {
	return parseAntigravityCLIDBWithSink(dbPath, cascadeID, nil)
}

func parseAntigravityCLIDBToSink(dbPath, cascadeID string, sink fullReportFileSink) error {
	_, err := parseAntigravityCLIDBWithSink(dbPath, cascadeID, sink)
	return err
}

func parseAntigravityCLIDBWithSink(dbPath, cascadeID string, sink fullReportFileSink) ([]TokenEntry, error) {
	db, err := sql.Open(sqliteDriver, fmt.Sprintf("file:%s?mode=ro", dbPath))
	if err != nil {
		return nil, err
	}
	defer db.Close()

	row := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='gen_metadata'")
	var tableName string
	if err := row.Scan(&tableName); err != nil {
		return nil, nil
	}

	rows, err := db.Query("SELECT idx, data FROM gen_metadata ORDER BY idx")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []TokenEntry

	for rows.Next() {
		var idx int
		var data []byte
		if err := rows.Scan(&idx, &data); err != nil {
			continue
		}

		entry := parseAntigravityCLIGenMetadata(data)
		if entry.Model != "" && entry.Timestamp.Unix() > 0 {
			entry.Source = "antigravity-cli"
			entry.Project = "antigravity-cli"

			if entry.DedupKey == "" {
				entry.DedupKey = fmt.Sprintf("antigravity-cli:%s:%d", cascadeID, idx)
			} else {
				entry.DedupKey = "antigravity-cli:" + entry.DedupKey
			}

			if resolved, ok := antigravityModelNames[entry.Model]; ok {
				entry.Model = resolved
			}

			if entry.InputTokens > 0 || entry.OutputTokens > 0 || entry.CachedInputTokens > 0 ||
				entry.CacheCreationInputTokens > 0 || entry.ReasoningOutputTokens > 0 {
				if sink != nil {
					if err := sink.AddEntry(entry); err != nil {
						return nil, err
					}
				} else {
					entries = append(entries, entry)
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return entries, nil
}

func skipFieldValue(num protowire.Number, typ protowire.Type, data []byte) ([]byte, bool) {
	n := protowire.ConsumeFieldValue(num, typ, data)
	if n < 0 {
		return data, false
	}
	return data[n:], true
}

func parseAntigravityCLIGenMetadata(data []byte) TokenEntry {
	var entry TokenEntry
	var tsSeconds int64

	for len(data) > 0 {
		num, typ, length := protowire.ConsumeTag(data)
		if length < 0 {
			break
		}
		data = data[length:]

		if num == 1 && typ == protowire.BytesType {
			v, length := protowire.ConsumeBytes(data)
			if length >= 0 {
				parseMessage1(v, &entry, &tsSeconds)
				data = data[length:]
			} else {
				break
			}
		} else if num == 21 && typ == protowire.BytesType {
			v, length := protowire.ConsumeBytes(data)
			if length >= 0 {
				entry.Model = string(v)
				data = data[length:]
			} else {
				break
			}
		} else {
			var ok bool
			if data, ok = skipFieldValue(num, typ, data); !ok {
				break
			}
		}
	}

	if tsSeconds > 0 {
		entry.Timestamp = time.Unix(tsSeconds, 0).UTC()
	}
	return entry
}

func parseMessage1(data []byte, entry *TokenEntry, tsSeconds *int64) {
	for len(data) > 0 {
		num, typ, length := protowire.ConsumeTag(data)
		if length < 0 {
			break
		}
		data = data[length:]

		if num == 4 && typ == protowire.BytesType {
			v, length := protowire.ConsumeBytes(data)
			if length >= 0 {
				entry.InputTokens, entry.OutputTokens, entry.ReasoningOutputTokens, entry.CachedInputTokens, entry.CacheCreationInputTokens = parseUsage(v)
				data = data[length:]
			} else {
				break
			}
		} else if num == 9 && typ == protowire.BytesType {
			v, length := protowire.ConsumeBytes(data)
			if length >= 0 {
				*tsSeconds = parseTime(v)
				data = data[length:]
			} else {
				break
			}
		} else if num == 19 && typ == protowire.BytesType {
			v, length := protowire.ConsumeBytes(data)
			if length >= 0 {
				entry.Model = string(v)
				data = data[length:]
			} else {
				break
			}
		} else if num == 20 && typ == protowire.BytesType {
			v, length := protowire.ConsumeBytes(data)
			if length >= 0 {
				key, val := parseKV(v)
				if key == "trajectory_id" {
					// trajectory_id is a session ID, do NOT use it as DedupKey
				} else if key == "model_enum" && entry.Model == "" {
					entry.Model = val
				}
				data = data[length:]
			} else {
				break
			}
		} else {
			var ok bool
			if data, ok = skipFieldValue(num, typ, data); !ok {
				break
			}
		}
	}
}

func parseUsage(data []byte) (input, output, thinking, cacheRead, cacheCreate int64) {
	for len(data) > 0 {
		num, typ, length := protowire.ConsumeTag(data)
		if length < 0 {
			break
		}
		data = data[length:]

		if typ == protowire.VarintType {
			v, length := protowire.ConsumeVarint(data)
			if length < 0 {
				break
			}
			data = data[length:]
			switch num {
			case 1:
				input = int64(v)
			case 2:
				output = int64(v)
			case 3:
				thinking = int64(v)
			case 5:
				cacheRead = int64(v)
			case 6:
				cacheCreate = int64(v)
			}
		} else {
			var ok bool
			if data, ok = skipFieldValue(num, typ, data); !ok {
				break
			}
		}
	}
	return
}

func parseTime(data []byte) int64 {
	var ts int64
	for len(data) > 0 {
		num, typ, length := protowire.ConsumeTag(data)
		if length < 0 {
			break
		}
		data = data[length:]

		if num == 4 && typ == protowire.BytesType {
			v, length := protowire.ConsumeBytes(data)
			if length >= 0 {
				for len(v) > 0 {
					n2, t2, l2 := protowire.ConsumeTag(v)
					if l2 < 0 {
						break
					}
					v = v[l2:]
					if n2 == 1 && t2 == protowire.VarintType {
						val, l3 := protowire.ConsumeVarint(v)
						if l3 >= 0 {
							ts = int64(val)
						}
					} else {
						var ok bool
						if v, ok = skipFieldValue(n2, t2, v); !ok {
							break
						}
					}
				}
				data = data[length:]
			} else {
				break
			}
		} else {
			var ok bool
			if data, ok = skipFieldValue(num, typ, data); !ok {
				break
			}
		}
	}
	return ts
}

func parseKV(data []byte) (key, value string) {
	for len(data) > 0 {
		num, typ, length := protowire.ConsumeTag(data)
		if length < 0 {
			break
		}
		data = data[length:]

		if num == 1 && typ == protowire.BytesType {
			v, l2 := protowire.ConsumeBytes(data)
			if l2 >= 0 {
				key = string(v)
				data = data[l2:]
			} else {
				break
			}
		} else if num == 2 && typ == protowire.BytesType {
			v, l2 := protowire.ConsumeBytes(data)
			if l2 >= 0 {
				value = string(v)
				data = data[l2:]
			} else {
				break
			}
		} else {
			var ok bool
			if data, ok = skipFieldValue(num, typ, data); !ok {
				break
			}
		}
	}
	return
}
