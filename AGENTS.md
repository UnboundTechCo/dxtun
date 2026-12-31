# AGENTS.md: dxtun

A tunnel engine for VPN apps, in Go, under the MIT licence. **This repository is public.**
These instructions are for every AI agent and every task in it. People find the same in
[CONTRIBUTING.md](CONTRIBUTING.md).

## This repo

- Go 1.27. The root package `dxtun` is what an app uses (`Start`, `Reset`, `Close`). Each part
  is a small package of its own: `stack`, `rules`, `split`, `names`, `peek`, `proxy`, `direct`,
  `relay`, `device`, `lists`, the helpers `socket`, `task` and `clock`, and for Windows and
  Linux `adapter`, `owner` and `desktop`, which puts them together.
- "The core" in comments is the program with the SOCKS5 proxy, which is not part of this repo.
- Goroutines and timers start through `task`, which catches a bug in them and knows when all
  have ended; only `end.go` starts its own. Ask `clock` how long ago something was wherever a
  phone may have slept in between, or its clock been set.
- `tunneltest` plays the apps, the core and the internet, so the tests run in memory, without
  a device or special rights. `system` tests on a real Linux and Windows instead, and changes
  the network of the computer it runs on: **never run it on the computer you work on**, unless
  its owner gave it to you for just that. Then follow `docs/real-computers.md`.
- Read `docs/requirements.md` (what the tunnel must do), `docs/design.md` (how it is built,
  why, and where to look for what), `docs/provenance.md` (what each part was written from),
  `docs/performance.md` (the speed and memory to hold), `docs/lists.md` (country lists),
  `docs/real-computers.md` (testing on a real Linux or Windows).

## Commands

```sh
./setup-hooks.sh                     # once: every check before a push
go vet ./... && go test -race ./...
./tools/check.sh                     # what a change has to pass: file sizes, format, vet on every
                                     # platform, licences, race tests
DXTUN_STORM=30m go test -run TestStorm -v -timeout 2h .
                                     # after a change in how connections or lookups are kept
```

GitHub runs all of it again for every pull request (`ci.yml`), also with ints of 32 bits, as
older Android phones have. The tests on real computers (`system.yml`) run when `adapter`,
`owner`, `direct`, `desktop`, `system` or the example changed, and by hand:
`gh workflow run system.yml --ref BRANCH`. They are `tools/system-linux.sh` and
`tools/system-windows.sh`.

`tools/similar` compares our code by machine with code that must not be copied. It needs a file
`.compare` (not in git) with the paths of that code, one per line. Without the file the check is
left out.

## Repo rules

- **Everything here must be free to give away.** Code that is copied, translated or rewritten
  from code under the GPL, AGPL or LGPL keeps that licence.
  - Write from `docs/requirements.md`, the RFCs and the public documentation of the systems and
    libraries we use. Nothing else.
  - Never open, search, copy, translate or describe from memory the source of a tunnel under one
    of these licences.
  - Every new package gets a line in `docs/provenance.md`: what it was written from.
  - New dependencies: MIT, BSD, Apache-2.0 or ISC. `tools/licences` stops everything else. Ask
    a maintainer before adding any.
- **Nothing private in code, tests, commits, issues or pull requests**: no keys, no addresses of
  real servers or users, nothing about the inside of other UnboundTech products.
- Every behavior has a test that names its requirement (`// C10`). New behavior gets a line in
  `docs/requirements.md` first.
- No host name, address or app name of a user in a log line or an error that leaves dxtun.
- No global state. Whatever is started is stopped by `Close`, and tests check that nothing
  keeps running.
- dxtun never reconnects or changes a connection by itself. It reports, the app decides.
- **200 lines at most per file.** One responsibility per function, type and package; small
  interfaces; clear names over comments; no dead code.
- Other programs use the public API: add to it, don't rename or remove, until there is a
  version for that.

## How a change gets in

- `dev` is where the work happens. `main` is what people use and what visitors see first:
  maintainers move it forward from `dev` when every check has passed there, those on real
  computers too. Never push to it or open a pull request into it.
- Contributors: fork, branch from `dev`, one change per pull request, into `dev`.
- UnboundTech's team: small commits straight to an up-to-date `dev`, checks passed, no feature
  branches in this repository.
- No force-push, no rewritten history, no `--no-verify`. If a check fails, don't push to `dev`.
- Say what you tested and what you couldn't.
