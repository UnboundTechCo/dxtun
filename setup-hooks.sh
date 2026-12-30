#!/bin/sh
# Turns on the hooks of this repository: once per clone.
cd "$(dirname "$0")" && git config core.hooksPath .githooks && echo "hooks are on"
