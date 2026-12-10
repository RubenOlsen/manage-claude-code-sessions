# Gotchas

## Users are competent
cms follows the Unix philosophy: no runtime guards for foot-guns. Document them as README caveats instead (e.g. moving the session you are running cms from). Data safety still applies: verify before deleting.

## Homebrew is postponed
Homebrew packaging is on hold. homebrew-core needs 225 stars / 90 forks / 90 watchers for self-submissions; a personal tap is the realistic route.

## This repo is public
No employer names, references to other private repos or folders, real usernames, paths, or session IDs/titles in committed files. Use invented examples (`/Users/alice/...`, made-up UUIDs) and self-contained instructions. Grep before committing.

## Review fixes wait for approval
When /simplify or another review skill says to apply fixes on its own, list the findings and recommended fixes first. Apply only what the maintainer approves.

## gh may point at another host
If `gh` is logged in to more than one host, it may not default to github.com. Run `GH_HOST=github.com gh pr create ...` for this repo.
