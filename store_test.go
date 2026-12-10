// ABOUTME: Tests for finding a project's sessions and picking a title for each.
// ABOUTME: Covers encoding, sort order, skipped files and title fallbacks.
package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	idA = "3f9a1c2e-7b4d-4e8a-9c61-0d5e2b7a8f14"
	idB = "a82e6d0b-19c3-4f57-b2e4-6c1f9d3a0e75"
	idC = "d4c07b91-5e2a-4b86-8f13-2a9e7c6b1d08"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func TestEncodePathReplacesNonAlnum(t *testing.T) {
	if got := encodePath("/Users/alice/my.app_v2"); got != "-Users-alice-my-app-v2" {
		t.Fatal(got)
	}
}

func TestProjectsRootHonoursEnv(t *testing.T) {
	t.Setenv("CLAUDE_PROJECTS_DIR", "/tmp/somewhere")
	got, err := projectsRoot()
	if err != nil || got != "/tmp/somewhere" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestProjectsRootDefaultsToHome(t *testing.T) {
	t.Setenv("CLAUDE_PROJECTS_DIR", "")
	t.Setenv("HOME", "/Users/alice")
	got, err := projectsRoot()
	if err != nil || got != "/Users/alice/.claude/projects" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestListSessionsNewestFirst(t *testing.T) {
	dir := t.TempDir()
	title := `{"type":"custom-title","customTitle":"x"}`
	writeSession(t, dir, idA, t0, title)
	writeSession(t, dir, idB, t0.Add(2*time.Hour), title)
	writeSession(t, dir, idC, t0.Add(time.Hour), title)
	ss, err := listSessions(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 3 || ss[0].ID != idB || ss[1].ID != idC || ss[2].ID != idA {
		t.Fatalf("%+v", ss)
	}
	if ss[0].Path != filepath.Join(dir, idB+".jsonl") || !ss[0].ModTime.Equal(t0.Add(2*time.Hour)) {
		t.Fatalf("%+v", ss[0])
	}
}

func TestListSessionsMissingDirReturnsEmpty(t *testing.T) {
	ss, err := listSessions(filepath.Join(t.TempDir(), "nope"))
	if err != nil || len(ss) != 0 {
		t.Fatalf("%v %v", ss, err)
	}
}

func TestListSessionsIgnoresSubdirsAndNonJSONL(t *testing.T) {
	dir := t.TempDir()
	writeSession(t, dir, idA, t0, `{"type":"ai-title","aiTitle":"x"}`)
	writeFile(t, filepath.Join(dir, "memory", "MEMORY.md"), "")
	writeFile(t, filepath.Join(dir, idA, "tool-results", "r.txt"), "")
	writeFile(t, filepath.Join(dir, indexFile), `{}`)
	ss, err := listSessions(dir)
	if err != nil || len(ss) != 1 || ss[0].ID != idA {
		t.Fatalf("%+v %v", ss, err)
	}
}

func titleOf(t *testing.T, lines ...string) string {
	t.Helper()
	p := writeSession(t, t.TempDir(), idA, t0, lines...)
	got, err := readTranscript(p)
	if err != nil {
		t.Fatal(err)
	}
	return got.Title
}

func TestReadTitlePrefersLastCustomTitle(t *testing.T) {
	got := titleOf(t,
		`{"type":"ai-title","aiTitle":"A"}`,
		`{"type":"custom-title","customTitle":"Old"}`,
		`{"type":"custom-title","customTitle":"New"}`)
	if got != "New" {
		t.Fatal(got)
	}
}

func TestReadTitleFallsBackToLastAITitle(t *testing.T) {
	got := titleOf(t,
		`{"type":"user","message":{"content":"a prompt"}}`,
		`{"type":"ai-title","aiTitle":"First"}`,
		`{"type":"ai-title","aiTitle":"Second"}`)
	if got != "Second" {
		t.Fatal(got)
	}
}

func TestReadTitleFallsBackToFirstRealPrompt(t *testing.T) {
	got := titleOf(t,
		`{"type":"user","isMeta":true,"message":{"content":"Stop hook feedback"}}`,
		`{"type":"user","message":{"content":"<command-name>/plan</command-name>"}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","content":"x"}]}}`,
		`{"type":"user","message":{"content":[{"type":"text","text":"fix the\nflaky   test"}]}}`,
		`{"type":"user","message":{"content":"second prompt"}}`)
	if got != "fix the flaky test" {
		t.Fatalf("%q", got)
	}
}

func TestReadTitleSkipsBrokenLines(t *testing.T) {
	got := titleOf(t, `not json`, `{"type":"custom-title","customTitle":"Kept"}`)
	if got != "Kept" {
		t.Fatal(got)
	}
}

func TestReadTitleHandlesLinesOver64KB(t *testing.T) {
	big := make([]byte, 100_000)
	for i := range big {
		big[i] = 'x'
	}
	got := titleOf(t, `{"type":"assistant","x":"`+string(big)+`"}`, `{"type":"ai-title","aiTitle":"After"}`)
	if got != "After" {
		t.Fatal(got)
	}
}

func TestListSessionsSkipsDotfiles(t *testing.T) {
	dir := t.TempDir()
	writeSession(t, dir, idA, t0, `{"type":"ai-title","aiTitle":"x"}`)
	writeSession(t, dir, ".cms-123", t0, `{"type":"ai-title","aiTitle":"tmp"}`)
	ss, err := listSessions(dir)
	if err != nil || len(ss) != 1 || ss[0].ID != idA {
		t.Fatalf("%+v %v", ss, err)
	}
}

func TestReadTitleDropsControlCharacters(t *testing.T) {
	got := titleOf(t, `{"type":"custom-title","customTitle":"a\u001b[2Jb\u0007c"}`)
	if got != "a[2Jbc" {
		t.Fatalf("%q", got)
	}
}

func TestSyncDirReportsErrors(t *testing.T) {
	if err := syncDir(filepath.Join(t.TempDir(), "gone")); !os.IsNotExist(err) {
		t.Fatalf("%v", err)
	}
	if err := syncDir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
