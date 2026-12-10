// ABOUTME: Tests for editing Claude's per-project sessions-index.json during a move.
// ABOUTME: Unknown fields must survive; absent index files must stay absent.
package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeIndex(t *testing.T, dir string, entries ...map[string]any) string {
	t.Helper()
	os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "sessions-index.json")
	b, _ := json.Marshal(map[string]any{"version": 1, "entries": entries, "originalPath": "/Users/alice/src"})
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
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

func TestRemoveIndexEntryReturnsAndDropsEntry(t *testing.T) {
	p := writeIndex(t, t.TempDir(),
		map[string]any{"sessionId": idA, "summary": "keep me", "extra": 7.0},
		map[string]any{"sessionId": idB})
	e, found, err := removeIndexEntry(p, idA)
	if err != nil || !found || e["summary"] != "keep me" || e["extra"] != 7.0 {
		t.Fatalf("%v %v %v", e, found, err)
	}
	v := readIndex(t, p)
	es := v["entries"].([]any)
	if len(es) != 1 || es[0].(map[string]any)["sessionId"] != idB || v["originalPath"] != "/Users/alice/src" {
		t.Fatalf("%v", v)
	}
	b, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(b), "{\n  \"") || !strings.HasSuffix(string(b), "}\n") {
		t.Fatalf("format: %q", b)
	}
}

func TestRemoveIndexEntryMissingFileIsNotFound(t *testing.T) {
	_, found, err := removeIndexEntry(filepath.Join(t.TempDir(), "sessions-index.json"), idA)
	if err != nil || found {
		t.Fatalf("%v %v", found, err)
	}
}

func TestAddIndexEntryAppends(t *testing.T) {
	p := writeIndex(t, t.TempDir(), map[string]any{"sessionId": idB})
	if err := addIndexEntry(p, map[string]any{"sessionId": idA}); err != nil {
		t.Fatal(err)
	}
	es := readIndex(t, p)["entries"].([]any)
	if len(es) != 2 || es[1].(map[string]any)["sessionId"] != idA {
		t.Fatalf("%v", es)
	}
}

func TestAddIndexEntryAbsentFileIsNoop(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sessions-index.json")
	if err := addIndexEntry(p, map[string]any{"sessionId": idA}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("index created: %v", err)
	}
}

func TestWriteIndexFileReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	p := writeIndex(t, dir, map[string]any{"sessionId": idB})
	os.Chmod(p, 0o600)
	before, _ := os.ReadFile(p)
	reader, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := addIndexEntry(p, map[string]any{"sessionId": idA}); err != nil {
		t.Fatal(err)
	}
	old, _ := io.ReadAll(reader)
	if string(old) != string(before) {
		t.Fatalf("open reader saw a rewritten file: %q", old)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode())
	}
	if files, _ := filepath.Glob(filepath.Join(dir, ".*")); len(files) != 0 {
		t.Fatalf("temp files left: %v", files)
	}
}
