// ABOUTME: Shared test helpers that build fake Claude Code project folders on disk.
// ABOUTME: Used by store, list, move and end-to-end tests; all data is invented.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeSession writes <dir>/<id>.jsonl with one line per arg, sets its mtime and returns its path.
func writeSession(t *testing.T, dir, id string, mtime time.Time, lines ...string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, id+".jsonl")
	data := strings.Join(lines, "\n")
	if len(lines) > 0 {
		data += "\n"
	}
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return p
}

// writeFile writes data to path, creating its parent folders.
func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeIndex writes a sessions-index.json holding entries into dir and returns its path.
func writeIndex(t *testing.T, dir string, entries ...map[string]any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"version": 1, "entries": entries, "originalPath": "/Users/alice/src"})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, indexFile)
	writeFile(t, p, string(b))
	return p
}

func readIndex(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
