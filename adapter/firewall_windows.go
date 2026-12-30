package adapter

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// guardLookups keeps lookups from leaving beside the tunnel (K4). Windows asks
// the servers of all interfaces at once, each over its own, so everything but
// ours is closed for them. The core's own programs may still ask the network:
// the names of their servers have to be known without the tunnel.
func (a *Adapter) guardLookups() error {
	w, err := openWall(a.options.Name)
	if err != nil {
		return err
	}
	a.later(w.close)
	id := uint64(a.id)
	w.pinned.Pin(&id)

	lookup := condition{field: byRemotePort, value: fwpValue{kindUint16, dnsPort}}
	allowed := []condition{
		{field: byInterface, value: fwpValue{kindUint64, uintptr(unsafe.Pointer(&id))}},
		{field: byFlags, match: matchAllSet, value: fwpValue{kindUint32, isLoopback}},
	}
	paths, err := ownPaths()
	if err != nil {
		return err
	}
	for _, path := range paths {
		program, err := w.program(path)
		if err != nil {
			return err
		}
		allowed = append(allowed, condition{field: byProgram, value: fwpValue{kindBlob, uintptr(unsafe.Pointer(program))}})
	}
	for _, layer := range []windows.GUID{connectIPv4, connectIPv6} {
		for _, exception := range allowed {
			if err := w.add(layer, actionPermit, 1, lookup, exception); err != nil {
				return err
			}
		}
		if err := w.add(layer, actionBlock, 0, lookup); err != nil {
			return err
		}
	}
	return nil
}

// ownPaths are the paths of the program of this process: the one it was started
// with and the full one. They differ when a folder was named in its short form,
// as in C:\PROGRA~1.
func ownPaths() ([]string, error) {
	started, err := os.Executable()
	if err != nil {
		return nil, err
	}
	paths := []string{started}
	started16, err := windows.UTF16PtrFromString(started)
	if err != nil {
		return nil, err
	}
	full := make([]uint16, windows.MAX_LONG_PATH)
	size, err := windows.GetLongPathName(started16, &full[0], uint32(len(full)))
	if name := windows.UTF16ToString(full[:size]); err == nil && name != started {
		paths = append(paths, name)
	}
	return paths, nil
}

// program is what the filters know the program at path by.
func (w *wall) program(path string) (*blob, error) {
	path16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var found *blob
	if err := call(programFromFile, uintptr(unsafe.Pointer(path16)), uintptr(unsafe.Pointer(&found))); err != nil {
		return nil, err
	}
	defer freeFirewallBytes.Call(uintptr(unsafe.Pointer(&found)))
	bytes := append([]byte(nil), unsafe.Slice(found.data, found.size)...)
	own := &blob{size: uint32(len(bytes)), data: &bytes[0]}
	w.pinned.Pin(own)
	w.pinned.Pin(own.data)
	return own, nil
}

var flushResolverCache = windows.NewLazySystemDLL("dnsapi.dll").NewProc("DnsFlushResolverCache")

// flushNames has Windows forget the answers it remembers. They are from another
// network, which may have told lies.
func flushNames() {
	if flushResolverCache.Find() == nil {
		flushResolverCache.Call()
	}
}
