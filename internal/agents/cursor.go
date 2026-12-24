package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type CursorReader struct {
	stateDBPath string
}

func NewCursorReader(stateDBPath string) *CursorReader {
	return &CursorReader{stateDBPath: stateDBPath}
}

// WorkspaceInfo from Cursor's workspace storage
type WorkspaceInfo struct {
	Path string
	Hash string
}

func (r *CursorReader) ListWorkspaces() ([]WorkspaceInfo, error) {
	home, _ := os.UserHomeDir()
	baseDir, ok := cursorWorkspaceStorageDir(home)
	if !ok {
		return nil, nil
	}

	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return nil, fmt.Errorf("read cursor workspace storage %s: %w", baseDir, err)
	}

	var workspaces []WorkspaceInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		wsPath := filepath.Join(baseDir, e.Name(), "workspace.json")
		data, err := os.ReadFile(wsPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read cursor workspace metadata %s: %w", wsPath, err)
		}
		var ws struct {
			Folder string `json:"folder"`
		}
		if err := json.Unmarshal(data, &ws); err != nil {
			return nil, fmt.Errorf("parse cursor workspace metadata %s: %w", wsPath, err)
		}
		if ws.Folder == "" {
			continue
		}
		folder := ws.Folder
		folder = strings.TrimPrefix(folder, "file://")
		workspaces = append(workspaces, WorkspaceInfo{
			Path: folder,
			Hash: e.Name(),
		})
	}
	return workspaces, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
