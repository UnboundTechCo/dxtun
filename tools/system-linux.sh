#!/usr/bin/env bash
# The tests on a real Linux (package system). They change the network of the
# computer, so run them on one that you can throw away, such as a virtual machine.
# It needs Go, sudo, nft (nftables), ip (iproute2) and ping.
set -euo pipefail
cd "$(dirname "$0")/.."

programs=$PWD/build/system
parts=(owner direct device adapter desktop system)
export CGO_ENABLED=0 DXTUN_SYSTEM=1 DXTUN_EXAMPLE="$programs/example"

# A test that is cut off leaves its home and the world behind it
# (system/network_linux.go).
tidy() {
  for space in dxhome dxworld; do
    sudo ip netns delete "$space" 2>/dev/null || true
    sudo rm -rf "/etc/netns/$space"
  done
}
trap tidy EXIT

mkdir -p "$programs"
go build -o "$DXTUN_EXAMPLE" ./examples/desktop
for part in "${parts[@]}"; do go test -c -o "$programs/$part" "./$part"; done

echo "Linux $(uname -r), $(nft --version)"
failed=0
for part in "${parts[@]}"; do
  echo "== $part"
  sudo --preserve-env=DXTUN_SYSTEM,DXTUN_EXAMPLE timeout 120 "$programs/$part" -test.v || failed=1
done
sudo "$programs/owner" -test.run '^$' -test.bench .
exit "$failed"
