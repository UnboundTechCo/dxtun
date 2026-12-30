//go:build linux && !android

package owner

import (
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// What Linux tells about processes (proc(5)).

const (
	processes    = "/proc/"
	socketPrefix = "socket:["
)

// all are the processes that run.
func all() []int {
	var found []int
	for _, name := range namesIn(processes) {
		if process, err := strconv.Atoi(name); err == nil {
			found = append(found, process)
		}
	}
	return found
}

func namesIn(path string) []string {
	folder, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer folder.Close()
	names, _ := folder.Readdirnames(-1)
	return names
}

// program is the path of the program that process runs, "" when unknown.
func program(process int) string {
	path, err := os.Readlink(processes + strconv.Itoa(process) + "/exe")
	if err != nil {
		return ""
	}
	// The system adds this after an update has replaced the file.
	return strings.TrimSuffix(path, " (deleted)")
}

// user is the user that process belongs to.
func user(process int) uint32 {
	var status unix.Stat_t
	if unix.Stat(processes+strconv.Itoa(process), &status) != nil {
		return ^uint32(0)
	}
	return status.Uid
}

// open are the sockets that process has open, as "socket:[inode]".
func open(process int) []string {
	path := processes + strconv.Itoa(process) + "/fd/"
	var sockets []string
	target := make([]byte, 64)
	for _, descriptor := range namesIn(path) {
		size, err := unix.Readlink(path+descriptor, target)
		if err == nil && strings.HasPrefix(string(target[:size]), socketPrefix) {
			sockets = append(sockets, string(target[:size]))
		}
	}
	return sockets
}

func nameOf(inode uint32) string {
	return socketPrefix + strconv.FormatUint(uint64(inode), 10) + "]"
}

func inodeOf(name string) uint32 {
	inode, _ := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(name, socketPrefix), "]"), 10, 32)
	return uint32(inode)
}
