# AGENTS.md

Guidance for AI coding agents working in this repo.

## What this is

`cms` is a small Go CLI that lists the Claude Code sessions of the current folder and moves a session to another project folder, rewriting the paths inside the transcript. See `README.md` for usage, `docs/superpowers/specs/` for the design and `docs/superpowers/plans/` for the build plan.

## This repo is public

- No employer names, references to other private repos or folders, real usernames, real paths, or real session IDs and titles in committed files.
- Use invented examples: `/Users/alice/...` paths and made-up UUIDs.
- Search the diff for personal or work terms before every commit.

## Build and check

- `make check` is the canonical check (gofmt, go vet, go test). Run it before every commit; it must pass.
- `make build` builds `./cms`.
- `make localinstall` installs to `$HOME/bin/cms`; `make globalinstall` installs the binary and `cms.1` under `$(PREFIX)` (default `/usr/local`).

## Conventions

- Go standard library only. No third-party modules.
- Every hand-written source file starts with two `ABOUTME:` comment lines saying what the file does, placed after any shebang or build tag.
- TDD: write the failing test first. Tests use real files under `t.TempDir()` and a temp `CLAUDE_PROJECTS_DIR`. No mocks.
- Never touch the real `~/.claude/projects` in tests.
- Conventional commits, imperative mood. Work on branches, never commit straight to `main`. Never bypass hooks.
- Users are competent (Unix philosophy): document foot-guns in the README and man page instead of adding runtime guards. Data safety still applies: verify the moved copy before deleting the original.

## Gotchas

Read `gotchas.md` before starting work, and add to it when you learn something non-obvious.
