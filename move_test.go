// ABOUTME: Tests for planning and running a session move between project folders.
// ABOUTME: Real temp folders stand in for /Users/alice/...; nothing touches ~/.claude.
package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// moveFixture builds a projects root, a source and a target folder, and one session
// whose cwd is the source folder. It chdirs into the source folder.
type moveFixture struct {
	root, src, dst, srcDir, dstDir, file string
}

func newMoveFixture(t *testing.T) moveFixture {
	t.Helper()
	base := t.TempDir()
	f := moveFixture{root: filepath.Join(base, "projects"), src: filepath.Join(base, "src"), dst: filepath.Join(base, "dst")}
	os.MkdirAll(f.src, 0o755)
	os.MkdirAll(f.dst, 0o755)
	t.Setenv("CLAUDE_PROJECTS_DIR", f.root)
	t.Chdir(f.src)
	cwd, _ := os.Getwd()
	f.src = cwd
	f.srcDir = filepath.Join(f.root, encodePath(f.src))
	f.dstDir = filepath.Join(f.root, encodePath(f.dst))
	f.file = writeSession(t, f.srcDir, idA, t0,
		`{"type":"custom-title","customTitle":"Add retry logic"}`,
		`{"type":"user","cwd":"`+f.src+`","message":{"content":"edit `+f.src+`/f.go and `+f.src+`-other/g.go"}}`,
		`{"type":"assistant","cwd":"`+f.src+`/sub"}`,
		`this line is not json`)
	writeFile(t, filepath.Join(f.srcDir, idA, "tool-results", "r.txt"), "x")
	writeFile(t, filepath.Join(f.srcDir, "memory", "MEMORY.md"), "- note\n")
	return f
}

func TestReadTranscriptProjectCwdPicksShortestCwd(t *testing.T) {
	p := writeSession(t, filepath.Join(t.TempDir(), encodePath("/a/src")), idA, t0, `{"cwd":"/a/src/sub"}`, `{"cwd":"/a/src"}`, `junk`)
	got, err := readTranscript(p)
	if err != nil || got.ProjectCwd != "/a/src" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestReadTranscriptProjectCwdEmptyWithoutCwd(t *testing.T) {
	p := writeSession(t, t.TempDir(), idA, t0, `{"type":"user"}`)
	if got, err := readTranscript(p); err != nil || got.ProjectCwd != "" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestExecuteMoveRewritesAndRemovesOriginal(t *testing.T) {
	f := newMoveFixture(t)
	p, err := planMove(f.srcDir, "1", f.dst)
	if err != nil {
		t.Fatal(err)
	}
	bad, err := executeMove(p)
	if err != nil || bad != 1 {
		t.Fatalf("bad=%d err=%v", bad, err)
	}
	moved := filepath.Join(f.dstDir, idA+".jsonl")
	b, err := os.ReadFile(moved)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{`"cwd":"` + f.dst + `"`, f.dst + `/f.go`, f.src + `-other/g.go`, `"cwd":"` + f.dst + `/sub"`, "this line is not json\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if info, _ := os.Stat(moved); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	if _, err := os.Stat(f.file); !os.IsNotExist(err) {
		t.Errorf("original still there")
	}
	if _, err := os.Stat(filepath.Join(f.srcDir, idA)); !os.IsNotExist(err) {
		t.Errorf("original side folder still there")
	}
	if _, err := os.Stat(filepath.Join(f.dstDir, idA, "tool-results", "r.txt")); err != nil {
		t.Errorf("side folder not moved: %v", err)
	}
}

func TestExecuteMoveUpdatesBothIndexes(t *testing.T) {
	f := newMoveFixture(t)
	srcIdx := writeIndex(t, f.srcDir, map[string]any{"sessionId": idA, "fullPath": f.file, "projectPath": f.src, "summary": "s"})
	dstIdx := writeIndex(t, f.dstDir)
	p, err := planMove(f.srcDir, idA, f.dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executeMove(p); err != nil {
		t.Fatal(err)
	}
	if es := readIndex(t, srcIdx)["entries"].([]any); len(es) != 0 {
		t.Fatalf("src index: %v", es)
	}
	es := readIndex(t, dstIdx)["entries"].([]any)
	e := es[0].(map[string]any)
	if len(es) != 1 || e["fullPath"] != filepath.Join(f.dstDir, idA+".jsonl") || e["projectPath"] != f.dst || e["summary"] != "s" {
		t.Fatalf("dst index: %v", es)
	}
}

func TestExecuteMoveSkipsAbsentDstIndex(t *testing.T) {
	f := newMoveFixture(t)
	writeIndex(t, f.srcDir, map[string]any{"sessionId": idA})
	p, _ := planMove(f.srcDir, "1", f.dst)
	if _, err := executeMove(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.dstDir, indexFile)); !os.IsNotExist(err) {
		t.Fatal("dst index created")
	}
}

func TestExecuteMoveLeavesMemoryAlone(t *testing.T) {
	f := newMoveFixture(t)
	p, _ := planMove(f.srcDir, "1", f.dst)
	if _, err := executeMove(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.srcDir, "memory", "MEMORY.md")); err != nil {
		t.Fatal("src memory gone")
	}
	if _, err := os.Stat(filepath.Join(f.dstDir, "memory")); !os.IsNotExist(err) {
		t.Fatal("memory copied")
	}
}

func TestPlanMoveRefusesExistingTarget(t *testing.T) {
	f := newMoveFixture(t)
	writeSession(t, f.dstDir, idA, t0, `{}`)
	if _, err := planMove(f.srcDir, "1", f.dst); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("%v", err)
	}
}

func TestPlanMoveRefusesMissingTarget(t *testing.T) {
	f := newMoveFixture(t)
	if _, err := planMove(f.srcDir, "1", filepath.Join(f.dst, "nope")); err == nil {
		t.Fatal("expected error")
	}
}

func TestPlanMoveSameFolderIsErrAlreadyThere(t *testing.T) {
	f := newMoveFixture(t)
	if _, err := planMove(f.srcDir, "1", f.src); err != errAlreadyThere {
		t.Fatalf("%v", err)
	}
}

func TestPlanMoveTrailingSlashAndRelativeTarget(t *testing.T) {
	f := newMoveFixture(t)
	p, err := planMove(f.srcDir, "1", "../dst/")
	if err != nil {
		t.Fatal(err)
	}
	if p.NewPath != f.dst || p.DstDir != f.dstDir || p.OldPath != f.src {
		t.Fatalf("%+v want %s", p, f.dst)
	}
}

func TestRunMoveDryRunWritesNothing(t *testing.T) {
	f := newMoveFixture(t)
	var out, errb bytes.Buffer
	code := run([]string{"move", "--dry-run", "1", f.dst}, strings.NewReader("y\n"), &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "dry run") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	if _, err := os.Stat(f.dstDir); !os.IsNotExist(err) {
		t.Fatal("dst written")
	}
}

func TestRunMoveDeclineWritesNothing(t *testing.T) {
	f := newMoveFixture(t)
	var out, errb bytes.Buffer
	code := run([]string{"move", "1", f.dst}, strings.NewReader("n\n"), &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "Move? [y/N]") || !strings.Contains(out.String(), "Add retry logic") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	if _, err := os.Stat(f.file); err != nil {
		t.Fatal("original gone")
	}
	if _, err := os.Stat(f.dstDir); !os.IsNotExist(err) {
		t.Fatal("dst written")
	}
}

func TestRunMoveYesPrintsResumeHint(t *testing.T) {
	f := newMoveFixture(t)
	var out, errb bytes.Buffer
	code := run([]string{"move", "-y", "1", f.dst}, nil, &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "cd "+f.dst+" && claude --resume "+idA) || !strings.Contains(out.String(), "1 line") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
}

func TestRunMoveMissingArgsIsUsageError(t *testing.T) {
	newMoveFixture(t)
	var out, errb bytes.Buffer
	if code := run([]string{"move", "1"}, nil, &out, &errb); code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestExecuteMoveIntoSubfolderOfOldPath(t *testing.T) {
	f := newMoveFixture(t)
	sub := filepath.Join(f.src, "cmd")
	os.MkdirAll(sub, 0o755)
	p, err := planMove(f.srcDir, "1", sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executeMove(p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(f.root, encodePath(sub), idA+".jsonl"))
	if !strings.Contains(string(b), `"cwd":"`+sub+`"`) || !strings.Contains(string(b), sub+`/f.go`) {
		t.Fatalf("%s", b)
	}
}

func TestExecuteMoveBrokenTargetIndexLeavesSourceIntact(t *testing.T) {
	f := newMoveFixture(t)
	srcIdx := writeIndex(t, f.srcDir, map[string]any{"sessionId": idA})
	writeFile(t, filepath.Join(f.dstDir, indexFile), "{broken")
	p, err := planMove(f.srcDir, "1", f.dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executeMove(p); err == nil {
		t.Fatal("expected error")
	}
	if _, err := os.Stat(f.file); err != nil {
		t.Fatal("original gone")
	}
	if es := readIndex(t, srcIdx)["entries"].([]any); len(es) != 1 {
		t.Fatalf("source index changed: %v", es)
	}
	if _, err := os.Stat(filepath.Join(f.dstDir, idA+".jsonl")); !os.IsNotExist(err) {
		t.Fatal("copy left in target")
	}
	if _, err := os.Stat(filepath.Join(f.dstDir, idA)); !os.IsNotExist(err) {
		t.Fatal("side folder left in target")
	}
}

func TestPlanMoveRefusesExistingTargetSideFolder(t *testing.T) {
	f := newMoveFixture(t)
	keep := filepath.Join(f.dstDir, idA, "keep.txt")
	writeFile(t, keep, "mine")
	if _, err := planMove(f.srcDir, "1", f.dst); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("existing side folder touched")
	}
}

func TestReadTranscriptProjectCwdIgnoresCwdOutsideProject(t *testing.T) {
	dir := filepath.Join(t.TempDir(), encodePath("/Users/alice/src"))
	p := writeSession(t, dir, idA, t0, `{"cwd":"/Users/alice"}`, `{"cwd":"/Users/alice/src/sub"}`, `{"cwd":"/Users/alice/src"}`)
	got, err := readTranscript(p)
	if err != nil || got.ProjectCwd != "/Users/alice/src" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestReadTranscriptProjectCwdEmptyWithoutMatchingCwd(t *testing.T) {
	dir := filepath.Join(t.TempDir(), encodePath("/Users/alice/src"))
	p := writeSession(t, dir, idA, t0, `{"cwd":"/Users/alice"}`)
	if got, err := readTranscript(p); err != nil || got.ProjectCwd != "" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestRunMoveAcceptsFlagsAfterArgs(t *testing.T) {
	f := newMoveFixture(t)
	var out, errb bytes.Buffer
	code := run([]string{"move", "1", f.dst, "--dry-run"}, nil, &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "dry run") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
}

func TestExecuteMoveKeepsSideFolderModes(t *testing.T) {
	f := newMoveFixture(t)
	side := filepath.Join(f.srcDir, idA)
	os.Chmod(filepath.Join(side, "tool-results", "r.txt"), 0o600)
	os.Chmod(filepath.Join(side, "tool-results"), 0o700)
	if err := os.Symlink("r.txt", filepath.Join(side, "tool-results", "link")); err != nil {
		t.Fatal(err)
	}
	p, err := planMove(f.srcDir, "1", f.dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executeMove(p); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(f.dstDir, idA, "tool-results")
	if info, _ := os.Stat(filepath.Join(moved, "r.txt")); info == nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v", info)
	}
	if info, _ := os.Stat(moved); info == nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", info)
	}
	if target, err := os.Readlink(filepath.Join(moved, "link")); err != nil || target != "r.txt" {
		t.Fatalf("symlink %q %v", target, err)
	}
}

func TestExecuteMoveFailedDeleteSaysBothExist(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	f := newMoveFixture(t)
	os.RemoveAll(filepath.Join(f.srcDir, idA))
	p, _ := planMove(f.srcDir, "1", f.dst)
	os.Chmod(f.srcDir, 0o500)
	defer os.Chmod(f.srcDir, 0o755)
	_, err := executeMove(p)
	if err == nil || !strings.Contains(err.Error(), "both exist") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(f.file); err != nil {
		t.Fatal("original gone")
	}
	if _, err := os.Stat(filepath.Join(f.dstDir, idA+".jsonl")); err != nil {
		t.Fatal("copy gone")
	}
}

func TestPlanMoveNoProjectCwdErrors(t *testing.T) {
	f := newMoveFixture(t)
	writeSession(t, f.srcDir, idA, t0, `{"type":"user","cwd":"/Users/alice"}`)
	if _, err := planMove(f.srcDir, "1", f.dst); err == nil || !strings.Contains(err.Error(), "no cwd") {
		t.Fatalf("%v", err)
	}
}

func TestExecuteMoveCopiesReadOnlySubfolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	f := newMoveFixture(t)
	ro := filepath.Join(f.srcDir, idA, "ro")
	writeFile(t, filepath.Join(ro, "f"), "x")
	os.Chmod(ro, 0o555)
	t.Cleanup(func() {
		os.Chmod(ro, 0o755)
		os.Chmod(filepath.Join(f.dstDir, idA, "ro"), 0o755)
	})
	p, err := planMove(f.srcDir, "1", f.dst)
	if err != nil {
		t.Fatal(err)
	}
	_, err = executeMove(p)
	moved := filepath.Join(f.dstDir, idA, "ro")
	if b, rerr := os.ReadFile(filepath.Join(moved, "f")); rerr != nil || string(b) != "x" {
		t.Fatalf("copy: %q %v (move err %v)", b, rerr, err)
	}
	if info, _ := os.Stat(moved); info == nil || info.Mode().Perm() != 0o555 {
		t.Fatalf("dir mode %v", info)
	}
}

func TestExecuteMoveLeftoverSourceSideFolderIsWarning(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	f := newMoveFixture(t)
	locked := filepath.Join(f.srcDir, idA, "locked")
	writeFile(t, locked, "x")
	// An immutable file can't be removed even by its owner (BSD and macOS chflags).
	if err := exec.Command("chflags", "uchg", locked).Run(); err != nil {
		t.Skip("chflags uchg not available")
	}
	t.Cleanup(func() { exec.Command("chflags", "nouchg", locked).Run() })
	var out, errb bytes.Buffer
	code := run([]string{"move", "-y", "1", f.dst}, nil, &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "claude --resume") || !strings.Contains(errb.String(), "warning") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
}

func TestExecuteMoveBlankLinesAreNotBad(t *testing.T) {
	f := newMoveFixture(t)
	writeSession(t, f.srcDir, idA, t0, `{"type":"user","cwd":"`+f.src+`"}`, ``, `{"cwd":"`+f.src+`"}`)
	p, err := planMove(f.srcDir, "1", f.dst)
	if err != nil {
		t.Fatal(err)
	}
	if bad, err := executeMove(p); err != nil || bad != 0 {
		t.Fatalf("bad=%d err=%v", bad, err)
	}
}

func TestPlanMoveSameProjectFolderDifferentPathFails(t *testing.T) {
	f := newMoveFixture(t)
	// "a-b" and "a/b" encode alike; build such a twin of the target folder.
	dash := filepath.Join(filepath.Dir(f.src), "x-y")
	slash := filepath.Join(filepath.Dir(f.src), "x", "y")
	os.MkdirAll(dash, 0o755)
	os.MkdirAll(slash, 0o755)
	t.Chdir(dash)
	dir := filepath.Join(f.root, encodePath(dash))
	writeSession(t, dir, idB, t0, `{"type":"user","cwd":"`+dash+`"}`)
	_, err := planMove(dir, "1", slash)
	if err == nil || err == errAlreadyThere || !strings.Contains(err.Error(), "same project folder") {
		t.Fatalf("%v", err)
	}
}
