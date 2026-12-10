// ABOUTME: Finds the Claude Code sessions stored for a project folder and reads their titles.
// ABOUTME: Sessions live as <uuid>.jsonl files under ~/.claude/projects/<encoded folder>/.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// Session is one Claude Code transcript in a project folder.
type Session struct {
	ID      string // UUID, the .jsonl base name
	Path    string // absolute path to <ID>.jsonl
	ModTime time.Time
	Title   string // one line, filled by readTranscript; empty if the file has none
}

// projectsRoot returns $CLAUDE_PROJECTS_DIR, or ~/.claude/projects when it is unset.
func projectsRoot() (string, error) {
	if d := os.Getenv("CLAUDE_PROJECTS_DIR"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "projects"), nil
}

// projectDir returns the Claude project folder under root for the absolute folder abs.
func projectDir(root, abs string) string {
	return filepath.Join(root, encodePath(abs))
}

// cwdProjectDir returns the current folder, the projects root and the folder's Claude project
// folder. The folder is used as os.Getwd returns it, without resolving symlinks, because
// Claude encodes the path it was started in.
func cwdProjectDir() (cwd, root, dir string, err error) {
	if cwd, err = os.Getwd(); err != nil {
		return "", "", "", err
	}
	if cwd, err = filepath.Abs(cwd); err != nil {
		return "", "", "", err
	}
	if root, err = projectsRoot(); err != nil {
		return "", "", "", err
	}
	return cwd, root, projectDir(root, cwd), nil
}

// encodePath turns an absolute folder path into Claude's project folder name:
// every character outside [a-zA-Z0-9] becomes '-'.
func encodePath(abs string) string {
	b := []byte(abs)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			b[i] = '-'
		}
	}
	return string(b)
}

// listSessions returns the sessions in projectDir, newest first by modification time,
// without reading the files (Title is empty). A missing projectDir yields no sessions.
func listSessions(projectDir string) ([]Session, error) {
	entries, err := os.ReadDir(projectDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Session
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".jsonl") || strings.HasPrefix(name, ".") {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed since ReadDir
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Session{ID: strings.TrimSuffix(name, ".jsonl"), Path: filepath.Join(projectDir, name), ModTime: info.ModTime()})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ModTime.After(out[j].ModTime) })
	return out, nil
}

// record holds the transcript fields cms reads.
type record struct {
	Type        string `json:"type"`
	Cwd         string `json:"cwd"`
	CustomTitle string `json:"customTitle"`
	AITitle     string `json:"aiTitle"`
	IsMeta      bool   `json:"isMeta"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// transcript is what one pass over a session file yields.
type transcript struct {
	// Title is the last custom title, else the last AI title, else the first real user
	// prompt, with control characters dropped and whitespace runs collapsed to one space.
	Title string
	// ProjectCwd is the shortest "cwd" that encodes to the file's own project folder name,
	// or "". cwds outside the project (after a "cd ~", say) are ignored, so a rewrite of
	// it never widens beyond the project.
	ProjectCwd string
}

// readTranscript reads the session file at path once and returns its title and project cwd.
func readTranscript(path string) (transcript, error) {
	f, err := os.Open(path)
	if err != nil {
		return transcript{}, err
	}
	defer f.Close()

	project := filepath.Base(filepath.Dir(path))
	var custom, ai, prompt, cwd string
	err = eachLine(f, func(line []byte) {
		var r record
		if json.Unmarshal(line, &r) != nil {
			return
		}
		if r.Cwd != "" && (cwd == "" || len(r.Cwd) < len(cwd)) && encodePath(r.Cwd) == project {
			cwd = r.Cwd
		}
		switch r.Type {
		case "custom-title":
			if r.CustomTitle != "" {
				custom = r.CustomTitle
			}
		case "ai-title":
			if r.AITitle != "" {
				ai = r.AITitle
			}
		case "user":
			if prompt == "" && !r.IsMeta {
				prompt = promptText(r.Message.Content)
			}
		}
	})
	if err != nil {
		return transcript{}, err
	}
	t := transcript{ProjectCwd: cwd}
	for _, s := range []string{custom, ai, prompt} {
		if s = strings.Join(strings.Fields(strings.Map(dropControl, s)), " "); s != "" {
			t.Title = s
			break
		}
	}
	return t, nil
}

// dropControl drops runes that are neither printable nor whitespace, such as terminal
// escape bytes, so a title can't steer the terminal.
func dropControl(r rune) rune {
	if unicode.IsSpace(r) || unicode.IsPrint(r) {
		return r
	}
	return -1
}

// promptText returns the text a person typed, or "" for tool results,
// command tags and hook output (anything starting with '<').
func promptText(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) != nil {
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(content, &parts) != nil {
			return ""
		}
		for _, p := range parts {
			if p.Type == "text" {
				text = p.Text
				break
			}
		}
	}
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "<") {
		return ""
	}
	return text
}

// eachLine calls fn for every line of r without a line length limit.
// The trailing newline is stripped; a final line without one is still passed.
func eachLine(r io.Reader, fn func([]byte)) error {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			fn(trimNewline(line))
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// trimNewline drops one trailing "\n" or "\r\n".
func trimNewline(b []byte) []byte {
	return bytes.TrimSuffix(bytes.TrimSuffix(b, []byte("\n")), []byte("\r"))
}

// writeFileAtomic writes path through a temp file in the same folder and renames it into
// place, so readers never see a half-written file. The temp file gets mode before any data,
// is synced to disk before the rename, and write's error stops the rename.
func writeFileAtomic(path string, mode fs.FileMode, write func(io.Writer) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cms-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = tmp.Chmod(mode)
	if err == nil {
		err = write(tmp)
	}
	if err == nil {
		err = tmp.Sync() // the caller may delete the only other copy next
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

// syncDir flushes a folder's entries so a rename in it survives a crash. A file system that
// can't sync folders at all (EINVAL or ENOTSUP) is not an error; any other failure is.
// Windows opens folders read-only, so it can't sync them; NTFS journals the rename instead.
func syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTSUP) || errors.Is(err, errors.ErrUnsupported) {
		err = nil
	}
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}
