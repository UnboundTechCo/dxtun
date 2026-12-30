//go:build linux && !android

package adapter

import (
	"os"
	"strings"
)

// sign tells an interface of ours from others of the same name. It is the alias
// (ip-link(8)), which every program can read.
const sign = "dxtun"

// Up tells whether an interface called name is there, and whether it is one of
// ours, in whichever process it was opened.
func Up(name string) (up, ours bool) {
	alias, err := os.ReadFile("/sys/class/net/" + name + "/ifalias")
	return err == nil, strings.TrimSpace(string(alias)) == sign
}
