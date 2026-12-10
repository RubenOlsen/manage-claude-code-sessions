# cms: list and move Claude Code sessions

## Intent

A Go port of [enginyilmaaz/claude-code-move-session](https://github.com/enginyilmaaz/claude-code-move-session),
named `cms`. Claude Code keys each session under `~/.claude/projects/<encoded cwd>/`.
Sessions started in the wrong folder, or left behind when a project moves, don't
show up in `claude --resume` from the right place. `cms` lists the sessions of the
current folder and moves one to another project folder, fixing the paths inside it.

## Goals

- `cms list`: sessions of the current folder only, newest first.
- `cms move <id> <folder>`: move one session to another project folder so
  `claude --resume <uuid>` works from there.
- Plain Unix tool: stdlib only, man page, Makefile install targets.

## Non-goals

- Listing sessions across all projects.
- Homebrew packaging (postponed).
- Guarding users against moving a session that is in use. Users are competent;
  the README documents the caveat.

## Anti-goals

- Corrupting a transcript, or touching paths that only share a prefix with the
  old path (`/x/source` must not rewrite `/x/source-other`).
- Losing the original before the copy is verified.

## Behaviour

### Store location and encoding

- Projects root: `$CLAUDE_PROJECTS_DIR` if set (same as upstream), else `~/.claude/projects`.
- Folder encoding: absolute path with every char outside `[a-zA-Z0-9]` replaced by `-`
  (upstream's `encode`; matches observed folder names like `-Users-alice-src-my-app`).
- Current folder = `$PWD` resolved to an absolute path. Subfolders are separate projects,
  as in Claude itself.

### `cms list`

```
$ cms list
 1  3f9a1c2e-7b4d-4e8a-9c61-0d5e2b7a8f14  Add retry logic to the uploader
 2  a82e6d0b-19c3-4f57-b2e4-6c1f9d3a0e75  Fix flaky date parsing test
 3  d4c07b91-5e2a-4b86-8f13-2a9e7c6b1d08  explain how the config loader picks...
```

- One row per `*.jsonl` directly in the encoded folder.
- Synthetic ID: row number, 1 = most recent. Sorted by file mtime, newest first
  (last activity, so a resumed session counts as recent).
- Title, first non-empty of: last `custom-title.customTitle`, last `ai-title.aiTitle`,
  first user prompt text. One line, truncated to the terminal width.
- No sessions: print nothing, exit 0. Folder not known to Claude: same.

### `cms move <id> <folder> [-y] [--dry-run]`

- `<id>` resolves against the current folder's sessions, in order: synthetic ID
  (all digits and in range), full UUID, unique UUID suffix. A suffix matching
  more than one session fails and lists the matches. No match fails.
- `<folder>`: relative or absolute directory; must exist; resolved to absolute.
- Old project path: the shortest `cwd` value in the transcript (upstream's rule).
- Prints title, source file, target file, `old path -> new path`, then asks `y/N`.
  `-y` skips the prompt. `--dry-run` prints and exits 0 without writing.
- Same source and target: print a note, exit 0.
- Target already has a session with that UUID: fail.
- Steps:
  1. Write the rewritten transcript to a temp file in the target folder (mode 0600).
  2. Rewrite: parse each line as JSON and walk every string value. Replace the old
     path only where it is followed by `/`, `"`-end of string, or end of string.
     Lines that fail to parse are copied unchanged (and counted).
  3. Verify: every line that parsed before parses after; old path no longer occurs
     as a path (same boundary rule). Fail and remove the temp file otherwise.
  4. Rename temp file into place. Copy the `<uuid>/` side folder (tool results) if present.
  5. Update `sessions-index.json`: remove the entry from the source index, add it to
     the target index with `fullPath` and `projectPath` fixed, if those files exist.
     Don't create an index where none exists.
  6. Delete the original `.jsonl` and `<uuid>/` folder.
  7. Print `cd <folder> && claude --resume <uuid>`.
- `memory/` is per project, not per session: not copied (upstream copied it; that
  leaks one project's memory into another).

### Other

- `cms --version`: version from Go build info (`runtime/debug`), stamped from the git tag.
- `cms help`, unknown command: usage on stderr, exit 2.
- Errors: message on stderr, exit 1.

## Project layout and build

- Go module `manage-claude-code-sessions`, binary `cms`, stdlib only, `flag` package.
- Files (builder's call to adjust): `main.go`, `store.go` (find, title, resolve),
  `move.go` (rewrite, verify, swap), `cms.1`, `scripts/check`, `Makefile`,
  each Go file with the two `ABOUTME:` lines.
- `scripts/check`: gofmt, go vet, go test.
- Makefile:
  - `build`: `go build -o cms .`
  - `check`: `scripts/check`
  - `localinstall`: check, build to `$(HOME)/bin/cms`, run `--version`.
  - `globalinstall`: check, install `$(PREFIX)/bin/cms` and
    `$(PREFIX)/share/man/man1/cms.1`, `PREFIX ?= /usr/local`. No `sudo` baked in.
- Man page: hand-written roff, sections NAME, SYNOPSIS, DESCRIPTION, COMMANDS,
  OPTIONS, ENVIRONMENT, FILES, EXIT STATUS, CAVEATS, SEE ALSO.

## README

Usage, install targets, the caveat below, credit to upstream, and the unicorn fact:
a group of unicorns is a blessing.

Caveat: moving the session you are running `cms` from (row 1 when inside Claude)
moves a file that is still being written. Claude keeps appending to the old path.
Don't do that, or exit the session first.

## Testing

- Unit: encoding, title picking (custom over ai over first prompt), ID resolution
  (number, full, suffix, ambiguous, missing), path rewrite boundary
  (`/x/source` vs `/x/source-other`, `/x/source/a`, exact `/x/source`).
- End to end: build the binary, run `list` and `move -y` against a temp
  `CLAUDE_PROJECTS_DIR` and temp folders; check target file, side folder,
  index files, original gone, no stale paths.

## Approaches

1. **Stdlib Go, `flag`, JSON-aware rewrite** (picked). Small,
   no dependencies, fixes the prefix bug.
2. Cobra CLI: nicer help, but a dependency for two commands. Rejected.
3. Byte-level `sed`-style replace as upstream: simplest, but corrupts prefix-sharing
   paths. Rejected.

## Left to the builder

File split, exact usage text, truncation details, table padding.
