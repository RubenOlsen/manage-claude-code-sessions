// ABOUTME: Implements cms move: relocates one session to another project folder.
// ABOUTME: Writes a rewritten, verified copy first; the original goes only after the copy is in place.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// errAlreadyThere means the session already belongs to the target folder.
var errAlreadyThere = errors.New("session already belongs to that folder")

type movePlan struct {
	Session Session
	SrcDir  string // project dir holding the session
	DstDir  string // root/encodePath(target)
	OldPath string // shortest cwd in the transcript
	NewPath string // absolute target folder, cleaned
}

// oldProjectPath returns the shortest "cwd" in the transcript at path that encodes to the
// transcript's own project folder name. cwds outside the project (after a "cd ~", say)
// are ignored, so the rewrite never widens beyond the project.
func oldProjectPath(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	project := filepath.Base(filepath.Dir(path))
	best := ""
	err = eachLine(f, func(line []byte) {
		var r struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal(line, &r) != nil || r.Cwd == "" || encodePath(r.Cwd) != project {
			return
		}
		if best == "" || len(r.Cwd) < len(best) {
			best = r.Cwd
		}
	})
	if err != nil {
		return "", err
	}
	if best == "" {
		return "", fmt.Errorf("no cwd in %s matches its project folder %s", path, project)
	}
	return best, nil
}

// planMove resolves idArg among the sessions of cwd's project and works out where it goes.
func planMove(root, cwd, idArg, target string) (movePlan, error) {
	srcDir := filepath.Join(root, encodePath(cwd))
	sessions, err := listSessions(srcDir)
	if err != nil {
		return movePlan{}, err
	}
	s, err := resolveSession(sessions, idArg)
	if err != nil {
		return movePlan{}, err
	}
	newPath, err := filepath.Abs(target)
	if err != nil {
		return movePlan{}, err
	}
	if info, err := os.Stat(newPath); err != nil || !info.IsDir() {
		return movePlan{}, fmt.Errorf("target folder %s does not exist", newPath)
	}
	oldPath, err := oldProjectPath(s.Path)
	if err != nil {
		return movePlan{}, err
	}
	p := movePlan{Session: s, SrcDir: srcDir, DstDir: filepath.Join(root, encodePath(newPath)), OldPath: oldPath, NewPath: newPath}
	if p.DstDir == p.SrcDir || oldPath == newPath {
		return p, errAlreadyThere
	}
	for _, name := range []string{s.ID + ".jsonl", s.ID} {
		if _, err := os.Lstat(filepath.Join(p.DstDir, name)); err == nil {
			return movePlan{}, fmt.Errorf("target already has %s", filepath.Join(p.DstDir, name))
		}
	}
	return p, nil
}

// executeMove carries out p. badLines counts lines that were not valid JSON and were copied as is.
// Both index files are read before anything is written. On any error before the original is
// removed, the source (transcript, side folder and index) is left as it was and the target is
// cleaned up.
func executeMove(p movePlan) (badLines int, err error) {
	dstFile := filepath.Join(p.DstDir, p.Session.ID+".jsonl")
	dstSide := filepath.Join(p.DstDir, p.Session.ID)
	srcSide := filepath.Join(p.SrcDir, p.Session.ID)
	srcIndex := filepath.Join(p.SrcDir, indexFile)
	dstIndex := filepath.Join(p.DstDir, indexFile)

	entry, found, err := findIndexEntry(srcIndex, p.Session.ID)
	if err != nil {
		return 0, fmt.Errorf("source index: %w", err)
	}
	if _, _, err := readIndexFile(dstIndex); err != nil {
		return 0, fmt.Errorf("target index: %w", err)
	}

	createdDir := false
	if _, err := os.Stat(p.DstDir); errors.Is(err, fs.ErrNotExist) {
		createdDir = true
	}
	if err := os.MkdirAll(p.DstDir, 0o700); err != nil {
		return 0, err
	}
	addedToDst := false
	cleanup := func() {
		if addedToDst {
			removeIndexEntry(dstIndex, p.Session.ID)
		}
		os.RemoveAll(dstSide)
		os.Remove(dstFile)
		if createdDir {
			os.Remove(p.DstDir)
		}
	}

	badLines, err = writeRewritten(p, dstFile)
	if err != nil {
		cleanup()
		return 0, err
	}
	if _, err := os.Stat(srcSide); err == nil {
		if err := copyTree(srcSide, dstSide); err != nil {
			cleanup()
			return 0, err
		}
	}

	if found {
		entry["fullPath"] = dstFile
		entry["projectPath"] = p.NewPath
		if err := addIndexEntry(dstIndex, entry); err != nil {
			cleanup()
			return 0, fmt.Errorf("target index: %w", err)
		}
		addedToDst = true
		if _, _, err := removeIndexEntry(srcIndex, p.Session.ID); err != nil {
			cleanup()
			return 0, fmt.Errorf("source index: %w", err)
		}
	}

	if err := os.Remove(p.Session.Path); err != nil {
		return badLines, fmt.Errorf("moved copy is in place but the original could not be removed, both exist: %w", err)
	}
	return badLines, os.RemoveAll(srcSide)
}

// writeRewritten writes the rewritten transcript to a temp file in p.DstDir, verifies it
// and renames it to dstFile.
func writeRewritten(p movePlan, dstFile string) (badLines int, err error) {
	in, err := os.Open(p.Session.Path)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(p.DstDir, ".cms-*.jsonl")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return 0, err
	}
	w := bufio.NewWriter(tmp)
	var verr error
	err = eachLine(in, func(line []byte) {
		out, ok, rerr := rewriteLine(line, p.OldPath, p.NewPath)
		if !ok {
			badLines++
		} else if rerr != nil {
			verr = fmt.Errorf("verification failed: %w", rerr)
		} else if !bytes.Equal(out, line) && !json.Valid(out) {
			verr = fmt.Errorf("verification failed: a rewritten line is not valid JSON")
		}
		w.Write(out)
		w.WriteByte('\n')
	})
	if err == nil {
		err = verr
	}
	if err == nil {
		err = w.Flush()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, err
	}
	return badLines, os.Rename(tmp.Name(), dstFile)
}

// runMove parses move's flags, shows the plan, asks, and moves.
func runMove(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("move", flag.ContinueOnError)
	fs.SetOutput(stderr)
	yes := fs.Bool("y", false, "move without asking")
	dry := fs.Bool("dry-run", false, "show what would happen and write nothing")
	// Parse in a loop so flags may come before, between or after the two arguments.
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(pos) != 2 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	cwd, _, err := cwdProjectDir()
	if err != nil {
		fmt.Fprintf(stderr, "cms: %v\n", err)
		return 1
	}
	root, err := projectsRoot()
	if err != nil {
		fmt.Fprintf(stderr, "cms: %v\n", err)
		return 1
	}
	p, err := planMove(root, cwd, pos[0], pos[1])
	if errors.Is(err, errAlreadyThere) {
		fmt.Fprintf(stdout, "session %s already belongs to %s, nothing to do\n", p.Session.ID, p.NewPath)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "cms: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "session : %s  %s\n", p.Session.ID, p.Session.Title)
	fmt.Fprintf(stdout, "from    : %s\n", p.Session.Path)
	fmt.Fprintf(stdout, "to      : %s\n", filepath.Join(p.DstDir, p.Session.ID+".jsonl"))
	fmt.Fprintf(stdout, "path    : %s  ->  %s\n", p.OldPath, p.NewPath)
	if *dry {
		fmt.Fprintln(stdout, "(dry run, nothing written)")
		return 0
	}
	if !*yes && !confirm("Move?", stdin, stdout) {
		return 0
	}
	bad, err := executeMove(p)
	if err != nil {
		fmt.Fprintf(stderr, "cms: %v\n", err)
		return 1
	}
	if bad > 0 {
		fmt.Fprintf(stdout, "copied %d line(s) that were not JSON as is\n", bad)
	}
	fmt.Fprintf(stdout, "cd %s && claude --resume %s\n", p.NewPath, p.Session.ID)
	return 0
}

// confirm asks prompt on out and reads one line from in. Only "y" or "yes"
// (any case, trimmed) count as yes; an empty line, EOF or a nil reader mean no.
func confirm(prompt string, in io.Reader, out io.Writer) bool {
	fmt.Fprintf(out, "%s [y/N]: ", prompt)
	if in == nil {
		return false
	}
	line, _ := bufio.NewReader(in).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

// copyTree copies the folder src to dst (which must not exist), keeping file and folder
// modes and copying symlinks as links.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			if err := os.Mkdir(target, 0o700); err != nil {
				return err
			}
			return os.Chmod(target, info.Mode().Perm())
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case d.Type().IsRegular():
			return copyFile(path, target, info.Mode().Perm())
		default:
			return fmt.Errorf("cannot copy %s: not a file, folder or symlink", path)
		}
	})
}

// copyFile copies a regular file and sets mode on the copy.
func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Chmod(mode); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
