// ABOUTME: Edits Claude's per-project sessions-index.json when a session moves.
// ABOUTME: Entries stay generic maps so fields cms doesn't know about survive the edit.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
)

const indexFile = "sessions-index.json"

// readIndexFile loads an index; exists is false when the file is absent.
func readIndexFile(path string) (v map[string]any, exists bool, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber() // keeps integers above 2^53 exact
	if err := dec.Decode(&v); err != nil {
		return nil, true, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, true, fmt.Errorf("%s: data after the JSON object", path)
	}
	if v == nil {
		return nil, true, fmt.Errorf("%s: not a JSON object", path)
	}
	return v, true, nil
}

// writeIndexFile writes v as two-space indented JSON with a trailing newline, atomically,
// keeping path's mode. "<", ">" and "&" stay as written.
func writeIndexFile(path string, v map[string]any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return writeFileAtomic(path, mode, func(w io.Writer) error {
		_, err := w.Write(b.Bytes())
		return err
	})
}

// sessionEntry returns the entries of index v and the position of sessionID's entry, or -1.
func sessionEntry(v map[string]any, sessionID string) ([]any, int) {
	entries, _ := v["entries"].([]any)
	return entries, slices.IndexFunc(entries, func(e any) bool {
		m, ok := e.(map[string]any)
		return ok && m["sessionId"] == sessionID
	})
}

// moveIndexEntry moves sessionID's entry from the index at srcIndex to the one at dstIndex,
// pointing it at fullPath and projectPath. Both files are read before either is written.
// An absent source file or entry means nothing to do; an absent target file stays absent.
// added reports whether dstIndex was written, so a caller can undo it with removeIndexEntry.
func moveIndexEntry(srcIndex, dstIndex, sessionID, fullPath, projectPath string) (added bool, err error) {
	src, srcExists, err := readIndexFile(srcIndex)
	if err != nil {
		return false, fmt.Errorf("source index: %w", err)
	}
	dst, dstExists, err := readIndexFile(dstIndex)
	if err != nil {
		return false, fmt.Errorf("target index: %w", err)
	}
	if !srcExists {
		return false, nil
	}
	entries, i := sessionEntry(src, sessionID)
	if i < 0 {
		return false, nil
	}
	entry := entries[i].(map[string]any)
	entry["fullPath"] = fullPath
	entry["projectPath"] = projectPath
	if dstExists {
		dstEntries, _ := dst["entries"].([]any)
		dst["entries"] = append(dstEntries, entry)
		if err := writeIndexFile(dstIndex, dst); err != nil {
			return false, fmt.Errorf("target index: %w", err)
		}
		added = true
	}
	src["entries"] = slices.Delete(entries, i, i+1)
	if err := writeIndexFile(srcIndex, src); err != nil {
		return added, fmt.Errorf("source index: %w", err)
	}
	return added, nil
}

// removeIndexEntry drops sessionID's entry from the index at indexPath.
// An absent file or entry is not an error.
func removeIndexEntry(indexPath, sessionID string) error {
	v, exists, err := readIndexFile(indexPath)
	if err != nil || !exists {
		return err
	}
	entries, i := sessionEntry(v, sessionID)
	if i < 0 {
		return nil
	}
	v["entries"] = slices.Delete(entries, i, i+1)
	return writeIndexFile(indexPath, v)
}
