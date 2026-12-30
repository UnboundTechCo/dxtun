package adapter

import (
	"encoding/binary"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The part of the Windows Filtering Platform that is needed here, with the
// structures of fwpmtypes.h and fwptypes.h.

const (
	authenticate   = 10 // RPC_C_AUTHN_WINNT
	dynamicSession = 1  // FWPM_SESSION_FLAG_DYNAMIC

	matchEqual   = 0 // FWP_MATCH_EQUAL
	matchAllSet  = 6 // FWP_MATCH_FLAGS_ALL_SET
	isLoopback   = 1 // FWP_CONDITION_FLAG_IS_LOOPBACK
	actionBlock  = 0x1001
	actionPermit = 0x1002

	kindUint8  = 1 // FWP_DATA_TYPE
	kindUint16 = 2
	kindUint32 = 3
	kindUint64 = 4
	kindBlob   = 12
)

var (
	connectIPv4 = guid(0xc38d57d1, 0x05a7, 0x4c33, 0x904f7fbceee60e82)
	connectIPv6 = guid(0x4a72393b, 0x319f, 0x44bc, 0x84c3ba54dcb3b6b4)

	byRemotePort = guid(0xc35a604d, 0xd22b, 0x4e1a, 0x91b468f674ee674b)
	byInterface  = guid(0x4cd62a49, 0x59c3, 0x4969, 0xb7f3bda5d32890a4)
	byProgram    = guid(0xd78e1e87, 0x8644, 0x4ea5, 0x9437d809ecefc971)
	byFlags      = guid(0x632ce23b, 0x5167, 0x435c, 0x86d7e903684aa80c)

	library           = windows.NewLazySystemDLL("fwpuclnt.dll")
	engineOpen        = library.NewProc("FwpmEngineOpen0")
	engineClose       = library.NewProc("FwpmEngineClose0")
	subLayerAdd       = library.NewProc("FwpmSubLayerAdd0")
	filterAdd         = library.NewProc("FwpmFilterAdd0")
	programFromFile   = library.NewProc("FwpmGetAppIdFromFileName0")
	freeFirewallBytes = library.NewProc("FwpmFreeMemory0")
)

// guid is one of the GUIDs in the form that the headers give them in.
func guid(first uint32, second, third uint16, last uint64) windows.GUID {
	id := windows.GUID{Data1: first, Data2: second, Data3: third}
	binary.BigEndian.PutUint64(id.Data4[:], last)
	return id
}

type display struct{ name, description *uint16 }

type blob struct {
	size uint32
	data *byte
}

type fwpmSession struct {
	key         windows.GUID
	display     display
	flags, wait uint32
	process     uint32
	sid         *windows.SID
	user        *uint16
	inKernel    int32
}

type fwpmSubLayer struct {
	key      windows.GUID
	display  display
	flags    uint32
	provider *windows.GUID
	data     blob
	weight   uint16
}

// fwpValue holds a number of up to 32 bits, or where anything longer is.
type fwpValue struct {
	kind    uint32
	content uintptr
}

type condition struct {
	field windows.GUID
	match uint32
	value fwpValue
}

type fwpmFilter struct {
	key             windows.GUID
	display         display
	flags           uint32
	provider        *windows.GUID
	data            blob
	layer, subLayer windows.GUID
	weight          fwpValue
	count           uint32
	conditions      *condition
	action          uint32
	callout         windows.GUID
	context         [2]uint64
	reserved        *windows.GUID
	id              uint64
	effective       fwpValue
}

// The sizes that Windows has them in; Go would not build with others.
var (
	_ [72]byte  = [unsafe.Sizeof(fwpmSession{})]byte{}
	_ [72]byte  = [unsafe.Sizeof(fwpmSubLayer{})]byte{}
	_ [40]byte  = [unsafe.Sizeof(condition{})]byte{}
	_ [200]byte = [unsafe.Sizeof(fwpmFilter{})]byte{}
)

// wall is filters that last as long as it is open, or the process lives.
type wall struct {
	engine   uintptr
	subLayer windows.GUID
	name     *uint16
	pinned   runtime.Pinner
}

func openWall(name string) (*wall, error) {
	w := &wall{}
	var err error
	if w.name, err = windows.UTF16PtrFromString(name); err != nil {
		return nil, err
	}
	if w.subLayer, err = windows.GenerateGUID(); err != nil {
		return nil, err
	}
	w.pinned.Pin(w.name)
	session := &fwpmSession{display: display{name: w.name}, flags: dynamicSession}
	if err := call(engineOpen, 0, authenticate, 0, uintptr(unsafe.Pointer(session)), uintptr(unsafe.Pointer(&w.engine))); err != nil {
		return nil, err
	}
	layer := &fwpmSubLayer{key: w.subLayer, display: display{name: w.name}, weight: ^uint16(0)}
	if err := call(subLayerAdd, w.engine, uintptr(unsafe.Pointer(layer)), 0); err != nil {
		w.close()
		return nil, err
	}
	return w, nil
}

func (w *wall) close() {
	engineClose.Call(w.engine)
	w.pinned.Unpin()
}

// add adds a filter to layer for what fits all conditions. Of those that do,
// the one with the highest weight decides.
func (w *wall) add(layer windows.GUID, action uint32, weight uint8, conditions ...condition) error {
	w.pinned.Pin(&conditions[0])
	filter := &fwpmFilter{
		display: display{name: w.name}, layer: layer, subLayer: w.subLayer,
		weight: fwpValue{kind: kindUint8, content: uintptr(weight)},
		count:  uint32(len(conditions)), conditions: &conditions[0], action: action,
	}
	return call(filterAdd, w.engine, uintptr(unsafe.Pointer(filter)), 0, 0)
}

//go:uintptrescapes
func call(function *windows.LazyProc, arguments ...uintptr) error {
	if err := function.Find(); err != nil {
		return err
	}
	if result, _, _ := function.Call(arguments...); result != 0 {
		return syscall.Errno(result)
	}
	return nil
}
