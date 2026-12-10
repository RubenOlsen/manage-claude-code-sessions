// ABOUTME: Shared test helpers that build fake Claude Code project folders on disk.
// ABOUTME: Used by store, list, move and end-to-end tests; all data is invented.
package main

import (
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
