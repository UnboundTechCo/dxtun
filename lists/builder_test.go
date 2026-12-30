package lists

import (
	"crypto/rsa"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"net/netip"
	"testing"

	"github.com/UnboundTechCo/dxtun/split"
)

// A list as the builder of Defyx VPN writes and signs it, and the public half of
// the key it used, which was made for this and thrown away.
var (
	//go:embed testdata/ir
	built []byte
	//go:embed testdata/signer.pem
	builder []byte
)

// G3, G7: what is written in PHP is read here.
func TestReadTakesWhatTheBuilderMakes(t *testing.T) {
	block, _ := pem.Decode(builder)
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	list, err := Read(built, "ir", []*rsa.PublicKey{key.(*rsa.PublicKey)})
	if err != nil {
		t.Fatal(err)
	}
	names := split.NewDomainSet(list.Names)
	for name, listed := range map[string]bool{
		"bank.ir": true, "ir": true, "www.example.com": true, "example.com": false,
		"myshop.net": true, "a7.example.org": true, "a7.example.net": false,
	} {
		if names.Contains(name) != listed {
			t.Errorf("%s: want %v", name, listed)
		}
	}
	if !list.Addresses.Contains(netip.MustParseAddr("2.147.255.255")) || len(list.Addresses) != 2 {
		t.Errorf("addresses: %v", list.Addresses)
	}
}
