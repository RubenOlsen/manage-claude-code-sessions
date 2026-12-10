// ABOUTME: Tests for cms list: column layout, truncation and current-folder scoping.
// ABOUTME: Uses a temp CLAUDE_PROJECTS_DIR and t.Chdir for the working folder.
package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestPrintListColumns(t *testing.T) {
	ss := []Session{{ID: idA, Title: "Add retry logic"}, {ID: idB, Title: "Fix flaky test"}}
	var b bytes.Buffer
	printList(&b, ss, 0)
	want := " 1  " + idA + "  Add retry logic\n" +
		" 2  " + idB + "  Fix flaky test\n"
	if b.String() != want {
		t.Fatalf("%q", b.String())
	}
}

func TestPrintListRightAlignsRowNumbers(t *testing.T) {
	rows := func(n int) []string {
		var ss []Session
		for i := 0; i < n; i++ {
			ss = append(ss, Session{ID: fmt.Sprintf("id-%d", i), Title: "t"})
		}
		var b bytes.Buffer
		printList(&b, ss, 0)
		return strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
	}
	ten := rows(10)
	if !strings.HasPrefix(ten[0], " 1  ") || !strings.HasPrefix(ten[9], "10  ") {
		t.Fatalf("%q", ten)
	}
	hundred := rows(100)
	if !strings.HasPrefix(hundred[0], "  1  ") || !strings.HasPrefix(hundred[99], "100  ") {
		t.Fatalf("%q %q", hundred[0], hundred[99])
	}
}

func TestPrintListTruncatesTitleToWidth(t *testing.T) {
	ss := []Session{{ID: idA, Title: strings.Repeat("ünicorn ", 20)}}
	var b bytes.Buffer
	printList(&b, ss, 50)
	line := strings.TrimSuffix(b.String(), "\n")
	if n := utf8.RuneCountInString(line); n > 50 || !strings.HasSuffix(line, "...") {
		t.Fatalf("len=%d %q", n, line)
	}
}

func TestRunListUsesCurrentFolder(t *testing.T) {
	root := t.TempDir()
	work := t.TempDir()
	t.Setenv("CLAUDE_PROJECTS_DIR", root)
	t.Chdir(work)
	_, _, dir, err := cwdProjectDir()
	if err != nil {
		t.Fatal(err)
	}
	writeSession(t, dir, idA, t0, `{"type":"custom-title","customTitle":"Mine"}`)
	writeSession(t, projectDir(root, "/Users/alice/other"), idB, t0.Add(time.Hour), `{"type":"custom-title","customTitle":"Theirs"}`)
	var out, errb bytes.Buffer
	code := run([]string{"list"}, nil, &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "Mine") || strings.Contains(out.String(), "Theirs") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
}

func TestRunListUnknownFolderPrintsNothing(t *testing.T) {
	t.Setenv("CLAUDE_PROJECTS_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"list"}, nil, &out, &errb); code != 0 || out.Len() != 0 {
		t.Fatalf("code=%d out=%q", code, out.String())
	}
}

func TestRunListKeepsGoingPastUnreadableSession(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	t.Setenv("CLAUDE_PROJECTS_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	_, _, dir, err := cwdProjectDir()
	if err != nil {
		t.Fatal(err)
	}
	writeSession(t, dir, idA, t0, `{"type":"custom-title","customTitle":"Readable"}`)
	bad := writeSession(t, dir, idB, t0.Add(time.Hour), `{}`)
	os.Chmod(bad, 0o000)
	var out, errb bytes.Buffer
	code := run([]string{"list"}, nil, &out, &errb)
	if code != 0 || !strings.Contains(out.String(), "Readable") || !strings.Contains(out.String(), idB) || errb.Len() == 0 {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
}
