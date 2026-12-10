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
	"sort"
	"strings"
	"time"
)

// Session is one Claude Code transcript in a project folder.
type Session struct {
	ID      string // UUID, the .jsonl base name
	Path    string // absolute path to <ID>.jsonl
	ModTime time.Time
	Title   string // one line; empty only if the file has no title and no real prompt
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

// listSessions returns the sessions in projectDir, newest first by modification time.
// A missing projectDir yields no sessions and no error.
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
		if err != nil {
			return nil, err
		}
		p := filepath.Join(projectDir, name)
		title, err := readTitle(p)
		if err != nil {
			return nil, err
		}
		out = append(out, Session{ID: strings.TrimSuffix(name, ".jsonl"), Path: p, ModTime: info.ModTime(), Title: title})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ModTime.After(out[j].ModTime) })
	return out, nil
}

// record holds the transcript fields that matter for picking a title.
type record struct {
	Type        string `json:"type"`
	CustomTitle string `json:"customTitle"`
	AITitle     string `json:"aiTitle"`
	IsMeta      bool   `json:"isMeta"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// readTitle picks a session title: the last custom title, else the last AI title,
// else the first real user prompt. Whitespace runs collapse to one space.
func readTitle(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var custom, ai, prompt string
	err = eachLine(f, func(line []byte) {
		var r record
		if json.Unmarshal(line, &r) != nil {
			return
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
		return "", err
	}
	for _, s := range []string{custom, ai, prompt} {
		if s = strings.Join(strings.Fields(s), " "); s != "" {
			return s, nil
		}
	}
	return "", nil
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
// and write's error stops the rename.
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
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
