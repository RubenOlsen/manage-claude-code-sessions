// ABOUTME: Edits Claude's per-project sessions-index.json when a session moves.
// ABOUTME: Entries stay generic maps so fields cms doesn't know about survive the edit.
package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
)

const indexFile = "sessions-index.json"

// readIndexFile loads an index; exists is false when the file is absent.
func readIndexFile(path string) (v map[string]any, exists bool, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, true, err
	}
	return v, true, nil
}

// writeIndexFile writes v as two-space indented JSON with a trailing newline, keeping the file mode.
func writeIndexFile(path string, v map[string]any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return os.WriteFile(path, append(b, '\n'), mode)
}

// findIndexEntry returns the entry for sessionID in the index at indexPath without changing it.
// An absent file or entry is not an error; found is then false.
func findIndexEntry(indexPath, sessionID string) (entry map[string]any, found bool, err error) {
	v, exists, err := readIndexFile(indexPath)
	if err != nil || !exists {
		return nil, false, err
	}
	entries, _ := v["entries"].([]any)
	for _, e := range entries {
		if m, ok := e.(map[string]any); ok && m["sessionId"] == sessionID {
			return m, true, nil
		}
	}
	return nil, false, nil
}

// removeIndexEntry drops the entry for sessionID from the index at indexPath and returns it.
// An absent file or entry is not an error; found is then false.
func removeIndexEntry(indexPath, sessionID string) (entry map[string]any, found bool, err error) {
	v, exists, err := readIndexFile(indexPath)
	if err != nil || !exists {
		return nil, false, err
	}
	entries, _ := v["entries"].([]any)
	kept := make([]any, 0, len(entries))
	for _, e := range entries {
		m, ok := e.(map[string]any)
		if ok && !found && m["sessionId"] == sessionID {
			entry, found = m, true
			continue
		}
		kept = append(kept, e)
	}
	if !found {
		return nil, false, nil
	}
	v["entries"] = kept
	return entry, true, writeIndexFile(indexPath, v)
}

// addIndexEntry appends entry to the index at indexPath. An absent file is left absent.
func addIndexEntry(indexPath string, entry map[string]any) error {
	v, exists, err := readIndexFile(indexPath)
	if err != nil || !exists {
		return err
	}
	entries, _ := v["entries"].([]any)
	v["entries"] = append(entries, entry)
	return writeIndexFile(indexPath, v)
}
