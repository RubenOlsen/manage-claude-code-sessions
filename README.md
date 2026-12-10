# cms

List and move Claude Code sessions between project folders.

Claude Code keeps each session under `~/.claude/projects/<encoded folder>/`, keyed by the directory you started it in. Start a session in the wrong place, or move a project on disk, and `claude --resume` can't find it from where you are. `cms` lists the sessions of the current folder and moves one to another folder, rewriting the project path inside the transcript so it resumes cleanly.

A Go take on [enginyilmaaz/claude-code-move-session](https://github.com/enginyilmaaz/claude-code-move-session), with a session list, short IDs and a path rewrite that leaves `/x/src-old` alone when moving `/x/src`.

## Install

Needs Go 1.24 or later.

```sh
make localinstall     # builds and installs to $HOME/bin/cms
make globalinstall    # installs to /usr/local/bin/cms and the man page to /usr/local/share/man/man1/cms.1
make globalinstall PREFIX=/opt/local   # somewhere else
```

Both install targets run `make check` (gofmt, go vet, go test) first.

## Usage

```
$ cd ~/src/my-app && cms list
 1  3f9a1c2e-7b4d-4e8a-9c61-0d5e2b7a8f14  Add retry logic to the uploader
 2  a82e6d0b-19c3-4f57-b2e4-6c1f9d3a0e75  Fix flaky date parsing test
 3  d4c07b91-5e2a-4b86-8f13-2a9e7c6b1d08  explain how the config loader picks...
```

Sessions show newest first by last activity. The title is the name you gave the session, else Claude's generated title, else the first prompt.

```
$ cms move 2 ../uploader
session : a82e6d0b-19c3-4f57-b2e4-6c1f9d3a0e75  Fix flaky date parsing test
from    : /Users/alice/.claude/projects/-Users-alice-src-my-app/a82e6d0b-....jsonl
to      : /Users/alice/.claude/projects/-Users-alice-src-uploader/a82e6d0b-....jsonl
path    : /Users/alice/src/my-app  ->  /Users/alice/src/uploader
Move? [y/N]: y
cd /Users/alice/src/uploader && claude --resume a82e6d0b-19c3-4f57-b2e4-6c1f9d3a0e75
```

The ID can be a row number, a full UUID, or the last few characters of one (`cms move 0e75 ../uploader`). `-y` skips the prompt and `--dry-run` writes nothing. `CLAUDE_PROJECTS_DIR` points `cms` at another store.

A move writes a rewritten copy, checks it, updates `sessions-index.json` where one exists, and only then removes the original. The project's `memory/` folder stays where it is.

See `man cms` for the details.

## Caveats

`cms` assumes you know what you're doing, so these are documented instead of guarded:

- Moving the session you are running `cms` from (row 1 when inside Claude) moves a file that is still being written. Claude keeps appending to the old path. Don't do that, or exit the session first.
- An ID made only of digits is a row number. For a suffix like `8014`, give more characters.
- A path followed by a space in prose (`cd /old/dir && ls`) isn't rewritten. Paths followed by `/`, or that end a string, are, unless a letter, digit, `-`, `_`, `.` or `~` comes right before them (so `/tmp/app` inside `/private/tmp/app` stays).
- Folders whose names differ only in `-` versus `/` (`my-app` and `my/app`) share one Claude project folder, so `cms` refuses to move between them.
- Row numbers follow the sort order, so a new or resumed session shifts them. Read the confirmation.

## Fun fact

A group of unicorns is called a blessing. 🦄

## License

Apache 2.0, see `LICENSE`.
