package adapter

import (
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

// Up tells whether an interface called name is there, and whether it is one of
// ours, in whichever process it was opened.
func Up(name string) (up, ours bool) {
	adapters, err := winipcfg.GetAdaptersAddresses(windows.AF_UNSPEC, winipcfg.GAAFlagDefault)
	if err != nil {
		return false, false
	}
	for _, adapter := range adapters {
		if adapter.FriendlyName() == name {
			id, err := adapter.LUID.GUID()
			return true, err == nil && *id == identity
		}
	}
	return false, false
}
