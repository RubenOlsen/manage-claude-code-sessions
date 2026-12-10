// ABOUTME: End-to-end test: builds the real cms binary and runs list and move against temp folders.
// ABOUTME: No mocks; a temp CLAUDE_PROJECTS_DIR keeps it away from the real session store.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var cmsBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "cms-e2e-bin")
	if err != nil {
		panic(err)
	}
	cmsBin = filepath.Join(dir, "cms")
	if out, err := exec.Command("go", "build", "-o", cmsBin, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// cms runs the built binary in dir with root as the projects store.
func cms(t *testing.T, root, dir string, args ...string) string {
	t.Helper()
	c := exec.Command(cmsBin, args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "CLAUDE_PROJECTS_DIR="+root, "PWD="+dir, "COLUMNS=")
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("cms %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestEndToEndListThenMove(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "projects")
	src := filepath.Join(base, "work", "src")
	dst := filepath.Join(base, "work", "dst")
	os.MkdirAll(src, 0o755)
	os.MkdirAll(dst, 0o755)
	srcDir := filepath.Join(root, encodePath(src))
	writeSession(t, srcDir, idA, t0,
		`{"type":"custom-title","customTitle":"Add retry logic"}`,
		`{"type":"user","cwd":"`+src+`","message":{"content":"look at `+src+`/main.go"}}`)
	writeSession(t, srcDir, idB, t0.Add(time.Hour),
		`{"type":"ai-title","aiTitle":"Fix flaky date parsing test"}`,
		`{"type":"user","cwd":"`+src+`","message":{"content":"hi"}}`)

	out := cms(t, root, src, "list")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], idB) || !strings.Contains(lines[1], idA) {
		t.Fatalf("list before:\n%s", out)
	}

	out = cms(t, root, src, "move", "-y", "2", dst)
	if !strings.Contains(out, "cd "+dst+" && claude --resume "+idA) {
		t.Fatalf("move:\n%s", out)
	}

	out = cms(t, root, dst, "list")
	if !strings.Contains(out, idA) || !strings.Contains(out, "Add retry logic") {
		t.Fatalf("list in dst:\n%s", out)
	}
	b, _ := os.ReadFile(filepath.Join(root, encodePath(dst), idA+".jsonl"))
	if !strings.Contains(string(b), dst+"/main.go") || strings.Contains(string(b), src) {
		t.Fatalf("moved transcript:\n%s", b)
	}

	out = cms(t, root, src, "list")
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 1 || !strings.Contains(out, idB) {
		t.Fatalf("list after in src:\n%s", out)
	}
}
