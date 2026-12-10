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

// leftoverError means the move is done but the source side folder could not be removed.
type leftoverError struct{ err error }

func (e leftoverError) Error() string {
	return fmt.Sprintf("session moved, but the old side folder could not be removed: %v", e.err)
}

type movePlan struct {
	Session Session // Title filled
	SrcDir  string  // project dir holding the session
	DstDir  string  // project dir of NewPath
	DstFile string  // DstDir/<ID>.jsonl
	DstSide string  // DstDir/<ID>, the side folder
	OldPath string  // the transcript's project cwd
	NewPath string  // absolute target folder, cleaned
}

// planMove resolves idArg among the sessions in srcDir, a project folder under the projects
// root, and works out where it goes.
func planMove(srcDir, idArg, target string) (movePlan, error) {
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
	t, err := readTranscript(s.Path)
	if err != nil {
		return movePlan{}, err
	}
	if t.ProjectCwd == "" {
		return movePlan{}, fmt.Errorf("no cwd in %s matches its project folder %s", s.Path, filepath.Base(srcDir))
	}
	s.Title = t.Title
	dstDir := projectDir(filepath.Dir(srcDir), newPath)
	p := movePlan{
		Session: s, SrcDir: srcDir, DstDir: dstDir,
		DstFile: filepath.Join(dstDir, s.ID+".jsonl"), DstSide: filepath.Join(dstDir, s.ID),
		OldPath: t.ProjectCwd, NewPath: newPath,
	}
	if p.OldPath == newPath {
		return p, errAlreadyThere
	}
	if p.DstDir == p.SrcDir {
		return movePlan{}, fmt.Errorf("%s and %s share the same project folder %s, cms can't move between them", p.OldPath, newPath, filepath.Base(dstDir))
	}
	for _, path := range []string{p.DstFile, p.DstSide} {
		if _, err := os.Lstat(path); err == nil {
			return movePlan{}, fmt.Errorf("target already has %s", path)
		}
	}
	return p, nil
}

// executeMove carries out p. badLines counts non-empty lines that were not valid JSON and
// were copied as is. A leftoverError means the move is done but the source side folder stays.
// Both index files are read before anything is written. On any error before the original is
// removed, the source (transcript, side folder and index) is left as it was and the target is
// cleaned up.
func executeMove(p movePlan) (badLines int, err error) {
	srcSide := filepath.Join(p.SrcDir, p.Session.ID)
	srcIndex := filepath.Join(p.SrcDir, indexFile)
	dstIndex := filepath.Join(p.DstDir, indexFile)

	if _, _, err := readIndexFile(srcIndex); err != nil {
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
		removeTree(p.DstSide)
		os.Remove(p.DstFile)
		if createdDir {
			os.Remove(p.DstDir)
		}
	}

	badLines, err = writeRewritten(p)
	if err != nil {
		cleanup()
		return 0, err
	}
	if _, err := os.Stat(srcSide); err == nil {
		if err := copyTree(srcSide, p.DstSide); err != nil {
			cleanup()
			return 0, err
		}
	}

	addedToDst, err = moveIndexEntry(srcIndex, dstIndex, p.Session.ID, p.DstFile, p.NewPath)
	if err != nil {
		cleanup()
		return 0, err
	}

	if err := os.Remove(p.Session.Path); err != nil {
		return badLines, fmt.Errorf("moved copy is in place but the original could not be removed, both exist: %w", err)
	}
	if err := removeTree(srcSide); err != nil {
		return badLines, leftoverError{err}
	}
	return badLines, nil
}

// writeRewritten writes the rewritten transcript to p.DstFile atomically, verifying each line
// as it goes; a failed check leaves p.DstFile unwritten.
func writeRewritten(p movePlan) (badLines int, err error) {
	in, err := os.Open(p.Session.Path)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	err = writeFileAtomic(p.DstFile, 0o600, func(f io.Writer) error {
		w := bufio.NewWriter(f)
		var verr error
		err := eachLine(in, func(line []byte) {
			out, ok, rerr := rewriteLine(line, p.OldPath, p.NewPath)
			if !ok && len(line) > 0 {
				badLines++
			} else if rerr != nil {
				verr = fmt.Errorf("verification failed: %w", rerr)
			} else if !bytes.Equal(out, line) && !json.Valid(out) {
				verr = fmt.Errorf("verification failed: a rewritten line is not valid JSON")
			}
			w.Write(out)
			w.WriteByte('\n')
		})
		if err != nil {
			return err
		}
		if verr != nil {
			return verr
		}
		return w.Flush()
	})
	if err != nil {
		return 0, err
	}
	return badLines, nil
}

// runMove parses move's flags, shows the plan, asks, and moves.
func runMove(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("move", flag.ContinueOnError)
	flags.SetOutput(stderr)
	yes := flags.Bool("y", false, "move without asking")
	dry := flags.Bool("dry-run", false, "show what would happen and write nothing")
	// Parse in a loop so flags may come before, between or after the two arguments.
	var pos []string
	for {
		if err := flags.Parse(args); err != nil {
			return 2
		}
		if flags.NArg() == 0 {
			break
		}
		pos = append(pos, flags.Arg(0))
		args = flags.Args()[1:]
	}
	if len(pos) != 2 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	_, _, srcDir, err := cwdProjectDir()
	if err != nil {
		fmt.Fprintf(stderr, "cms: %v\n", err)
		return 1
	}
	p, err := planMove(srcDir, pos[0], pos[1])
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
	fmt.Fprintf(stdout, "to      : %s\n", p.DstFile)
	fmt.Fprintf(stdout, "path    : %s  ->  %s\n", p.OldPath, p.NewPath)
	if *dry {
		fmt.Fprintln(stdout, "(dry run, nothing written)")
		return 0
	}
	if !*yes && !confirm("Move?", stdin, stdout) {
		return 0
	}
	bad, err := executeMove(p)
	var leftover leftoverError
	if errors.As(err, &leftover) {
		fmt.Fprintf(stderr, "cms: warning: %v\n", err)
	} else if err != nil {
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
// modes and copying symlinks as links. Folders stay 0700 while they fill and get their
// own modes at the end, deepest first, so a read-only folder can still be filled.
func copyTree(src, dst string) error {
	type dirMode struct {
		path string
		mode fs.FileMode
	}
	var dirs []dirMode
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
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
			dirs = append(dirs, dirMode{target, info.Mode().Perm()})
			return os.Mkdir(target, 0o700)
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
	if err != nil {
		return err
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := os.Chmod(dirs[i].path, dirs[i].mode); err != nil {
			return err
		}
	}
	return nil
}

// removeTree removes path like os.RemoveAll, first making its folders writable so
// read-only folders inside it don't stop the removal.
func removeTree(path string) error {
	filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			os.Chmod(p, 0o700)
		}
		return nil
	})
	return os.RemoveAll(path)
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
