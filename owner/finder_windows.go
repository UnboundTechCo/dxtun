package owner

import (
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Finder finds programs.
type Finder struct{}

// New makes a Finder.
func New() *Finder { return &Finder{} }

// Find gives the path of the program that has a connection of network "tcp" or
// "udp", or "" when there is none on this computer, or not any more.
func (f *Finder) Find(network string, source, destination netip.AddrPort) string {
	type list struct {
		row    row
		table  *windows.LazyProc
		family uintptr
		class  uintptr
	}
	lists := []list{
		{rowTCP, tableTCP, windows.AF_INET, allTCP}, {rowTCPv6, tableTCP, windows.AF_INET6, allTCP},
	}
	if network == "udp" {
		lists = []list{
			{rowUDP, tableUDP, windows.AF_INET, allUDP}, {rowUDPv6, tableUDP, windows.AF_INET6, allUDP},
		}
	}
	if source.Addr().Is6() {
		lists = lists[1:]
	}
	for _, list := range lists {
		table, err := read(list.table, list.family, list.class)
		if err != nil {
			continue
		}
		if process, found := list.row.ownerIn(table, source, destination); found {
			return program(process)
		}
	}
	return ""
}

var (
	library  = windows.NewLazySystemDLL("iphlpapi.dll")
	tableTCP = library.NewProc("GetExtendedTcpTable")
	tableUDP = library.NewProc("GetExtendedUdpTable")
)

const (
	allTCP = 5 // TCP_TABLE_OWNER_PID_ALL
	allUDP = 1 // UDP_TABLE_OWNER_PID
)

// read has Windows write one of its tables. The table may grow between asking
// how large it is and reading it.
func read(table *windows.LazyProc, family, class uintptr) ([]byte, error) {
	if err := table.Find(); err != nil {
		return nil, err
	}
	size := uint32(16 << 10)
	for {
		buffer := make([]byte, size)
		result, _, _ := table.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)), 0, family, class, 0)
		switch err := windows.Errno(result); err {
		case windows.NO_ERROR:
			return buffer, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += size / 4
		default:
			return nil, err
		}
	}
}

// program is the path of the program that process runs, "" when unknown.
func program(process uint32) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, process)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)
	path := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(path))
	if err := windows.QueryFullProcessImageName(handle, 0, &path[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(path[:size])
}

// Connections has nothing to tell: Windows leaves the connections from before
// where they are by itself.
func Connections(func(path string) bool) []Connection { return nil }
