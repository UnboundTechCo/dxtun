#!/usr/bin/env bash
# The tests on a real Windows (package system). For some seconds they take the whole
# traffic of the computer: read docs/real-computers.md before you run them on yours.
# It needs Go, and Git Bash opened as administrator.
set -euo pipefail
cd "$(dirname "$0")/.."

fltmc >/dev/null 2>&1 || { echo "open Git Bash as administrator" >&2; exit 2; }

go run ./tools/wintun build
DXTUN_WINTUN=$(cygpath -w "$PWD/build/wintun.dll")
export DXTUN_WINTUN DXTUN_SYSTEM=1

cmd //c ver
failed=0
# One package after the other: they would see what another one changes. One that hangs
# ends after 3 minutes, and Windows takes back what it changed.
go test -count=1 -p 1 -timeout 3m -v ./owner ./direct ./adapter ./desktop ./system || failed=1
go test -run '^$' -bench . ./owner
exit "$failed"
