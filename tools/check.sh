#!/usr/bin/env bash
# Everything a change has to pass. The push hook runs all of it, and GitHub again
# for every pull request (.github/workflows/ci.yml).
#
#   tools/check.sh          everything
#   tools/check.sh static   all but the tests
#   tools/check.sh tests    the tests, with the race detector
set -euo pipefail
cd "$(dirname "$0")/.."

static() {
  echo "check: at most 200 lines per file"
  long=$(git ls-files -co --exclude-standard '*.go' '*.sh' | xargs wc -l | awk '$2 != "total" && $1 > 200 { print "  " $2 ": " $1 }')
  [ -z "$long" ] || { echo "$long"; exit 1; }

  echo "check: format"
  unformatted=$(gofmt -l .)
  [ -z "$unformatted" ] || { echo "$unformatted"; exit 1; }

  echo "check: modules"
  go mod tidy -diff

  echo "check: vet on every platform"
  # linux/arm stands in for older phones with 32 bits: android/arm needs the NDK.
  for platform in darwin/arm64 linux/amd64 linux/arm windows/amd64 android/arm64; do
    GOOS=${platform%/*} GOARCH=${platform#*/} CGO_ENABLED=0 go vet ./...
  done

  echo "check: licences"
  platforms=(android/arm64 android/arm ios/arm64 darwin/arm64 windows/amd64 linux/amd64 linux/arm64)
  go run ./tools/licences -quiet "${platforms[@]/%/=./...}"

  if [ -f .compare ]; then
    echo "check: similarity"
    go run ./tools/similar .
  else
    echo "check: similarity left out, there is no .compare (see tools/similar)"
  fi
}

tests() {
  echo "check: tests with the race detector"
  go test -race ./...
}

case "${1:-all}" in
  static) static ;;
  tests) tests ;;
  all)
    static # not "static && tests": an error in it would not end the script then
    tests
    ;;
  *) sed -n '2,7s/^# \{0,1\}//p' "$0"; exit 2 ;;
esac
echo "check: passed"
