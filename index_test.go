// ABOUTME: Tests for editing Claude's per-project sessions-index.json during a move.
// ABOUTME: Unknown fields must survive; absent index files must stay absent.
package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveIndexEntryDropsOnlyThatEntry(t *testing.T) {
	p := writeIndex(t, t.TempDir(), map[string]any{"sessionId": idA}, map[string]any{"sessionId": idB})
	if err := removeIndexEntry(p, idA); err != nil {
		t.Fatal(err)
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

func TestRemoveIndexEntryMissingFileIsNoop(t *testing.T) {
	p := filepath.Join(t.TempDir(), indexFile)
	if err := removeIndexEntry(p, idA); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("index created: %v", err)
	}
}

func TestMoveIndexEntryRetargetsAndKeepsUnknownFields(t *testing.T) {
	src := writeIndex(t, t.TempDir(),
		map[string]any{"sessionId": idA, "summary": "keep me", "extra": 7.0},
		map[string]any{"sessionId": idB})
	dst := writeIndex(t, t.TempDir(), map[string]any{"sessionId": idC})
	added, err := moveIndexEntry(src, dst, idA, "/Users/alice/dst/x.jsonl", "/Users/alice/dst")
	if err != nil || !added {
		t.Fatalf("%v %v", added, err)
	}
	if es := readIndex(t, src)["entries"].([]any); len(es) != 1 || es[0].(map[string]any)["sessionId"] != idB {
		t.Fatalf("src: %v", es)
	}
	es := readIndex(t, dst)["entries"].([]any)
	e := es[1].(map[string]any)
	if len(es) != 2 || e["sessionId"] != idA || e["summary"] != "keep me" || e["extra"] != 7.0 ||
		e["fullPath"] != "/Users/alice/dst/x.jsonl" || e["projectPath"] != "/Users/alice/dst" {
		t.Fatalf("dst: %v", es)
	}
}

func TestMoveIndexEntryAbsentTargetStaysAbsent(t *testing.T) {
	src := writeIndex(t, t.TempDir(), map[string]any{"sessionId": idA})
	dst := filepath.Join(t.TempDir(), indexFile)
	added, err := moveIndexEntry(src, dst, idA, "f", "p")
	if err != nil || added {
		t.Fatalf("%v %v", added, err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("index created: %v", err)
	}
	if es := readIndex(t, src)["entries"].([]any); len(es) != 0 {
		t.Fatalf("src: %v", es)
	}
}

func TestMoveIndexEntryAbsentSourceIsNoop(t *testing.T) {
	dst := writeIndex(t, t.TempDir())
	added, err := moveIndexEntry(filepath.Join(t.TempDir(), indexFile), dst, idA, "f", "p")
	if err != nil || added {
		t.Fatalf("%v %v", added, err)
	}
}

func TestMoveIndexEntryBrokenTargetWritesNothing(t *testing.T) {
	src := writeIndex(t, t.TempDir(), map[string]any{"sessionId": idA})
	dst := filepath.Join(t.TempDir(), indexFile)
	writeFile(t, dst, "{broken")
	if _, err := moveIndexEntry(src, dst, idA, "f", "p"); err == nil {
		t.Fatal("expected error")
	}
	if es := readIndex(t, src)["entries"].([]any); len(es) != 1 {
		t.Fatalf("src changed: %v", es)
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
	if err := removeIndexEntry(p, idB); err != nil {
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

func TestMoveIndexEntryNullTargetIsError(t *testing.T) {
	src := writeIndex(t, t.TempDir(), map[string]any{"sessionId": idA})
	dst := filepath.Join(t.TempDir(), indexFile)
	writeFile(t, dst, "null")
	if _, err := moveIndexEntry(src, dst, idA, "f", "p"); err == nil {
		t.Fatal("expected error")
	}
}

func TestWriteIndexFileKeepsHTMLAndBigNumbers(t *testing.T) {
	p := filepath.Join(t.TempDir(), indexFile)
	writeFile(t, p, `{"entries":[{"sessionId":"x","firstPrompt":"<a>&b","n":9007199254740993}]}`)
	if err := removeIndexEntry(p, "nope"); err != nil {
		t.Fatal(err)
	}
	v, _, err := readIndexFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeIndexFile(p, v); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), `"<a>&b"`) || !strings.Contains(string(b), "9007199254740993") {
		t.Fatalf("%s", b)
	}
}
