package agents

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

const antigravityCLICacheState = `"ag-cli-v4"`

func ParseAntigravityCLIWithOptions(opts scanOptions) (*ParseResult, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return &ParseResult{}, nil
	}

	convDir, databases := antigravityCLIUsageDatabases(home)
	if len(databases) == 0 {
		return &ParseResult{}, nil
	}

	scanFiles := make([]scanFile, 0, len(databases))
	for _, file := range databases {
		cascadeID := strings.TrimSuffix(file.Name(), ".db")
		dbPath := filepath.Join(convDir, file.Name())
		scanFiles = append(scanFiles, scanFile{
			Path: dbPath,
			CanReuse: func(state json.RawMessage) bool {
				return string(state) == antigravityCLICacheState && standaloneSQLite(dbPath)
			},
			Parse: func() (*ParseResult, error) {
				standalone := standaloneSQLite(dbPath)
				entries, err := parseAntigravityCLIDB(dbPath, cascadeID)
				if err != nil {
					return nil, err
				}
				res := &ParseResult{Entries: entries}
				if standalone && standaloneSQLite(dbPath) {
					res.CacheState = json.RawMessage(antigravityCLICacheState)
				}
				return res, nil
			},
		})
	}

	return parseSourceFilesWithAggregatedCache("antigravity-cli", scanFiles, opts, finalizeAntigravityCLIEntries)
}

// Keep the enum alongside each file's display name so cached conversations
// can supply names for new WAL rows and vice versa, even across forks.
func finalizeAntigravityCLIEntries(entries []TokenEntry) []TokenEntry {
	names := make(map[string]string)
	for _, e := range entries {
		if e.ModelID != "" && e.Model != e.ModelID {
			names[e.ModelID] = e.Model
		}
	}
	for i := range entries {
		if name := names[entries[i].ModelID]; name != "" {
			entries[i].Model = name
		}
	}
	return dedupeTokenEntriesByKey(entries)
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

func parseAntigravityCLIDB(dbPath, cascadeID string) ([]TokenEntry, error) {
	db, err := openAntigravityConversation(dbPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()

	// Current agy writes the timestamp and request usage to steps.metadata.
	// gen_metadata can repeat the same request without its timestamp.
	var hasSteps, hasGenerator bool
	if err := db.QueryRow(`SELECT
		EXISTS(SELECT 1 FROM pragma_table_info('steps') WHERE name='metadata'),
		EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='gen_metadata')`).Scan(&hasSteps, &hasGenerator); err != nil {
		return nil, err
	}
	if hasSteps {
		names := make(map[string]string)
		conv, err := readAntigravitySteps(db, "antigravity-cli", "", names)
		if err != nil {
			return nil, err
		}
		if len(conv.entries) > 0 {
			for i := range conv.entries {
				conv.entries[i].ModelID = conv.entries[i].Model
			}
			resolveAntigravityModels(conv.entries, names)
			return conv.entries, nil
		}
	}
	if !hasGenerator {
		return nil, nil
	}
	return readLegacyAntigravityCLIUsage(db, cascadeID)
}

func readLegacyAntigravityCLIUsage(db *sql.DB, cascadeID string) ([]TokenEntry, error) {
	rows, err := db.Query("SELECT idx, data FROM gen_metadata ORDER BY idx")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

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
				entries = append(entries, entry)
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
						if l3 < 0 {
							break
						}
						ts = int64(val)
						v = v[l3:]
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
