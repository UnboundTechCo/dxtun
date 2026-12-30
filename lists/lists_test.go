package lists

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/UnboundTechCo/dxtun/split"
)

// ours is a key pair for the tests.
var ours = sync.OnceValue(newSigner)

func newSigner() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
}

// sign makes the list that the builder would make of lines.
func sign(key *rsa.PrivateKey, lines ...string) []byte {
	text := strings.Join(lines, "\n") + "\n"
	hash := sha256.Sum256([]byte(text))
	made, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, hash[:])
	if err != nil {
		panic(err)
	}
	return []byte(text + "signature " + base64.StdEncoding.EncodeToString(made) + "\n")
}

func signers() []*rsa.PublicKey { return []*rsa.PublicKey{&ours().PublicKey} }

// G3
func TestReadGivesAddressesAndNames(t *testing.T) {
	content := sign(ours(), "country 1 ir",
		"ip 2.57.3.0 256", "ip 2.57.4.0 1", "ip 255.255.255.255 1",
		"name www.example.com", "under ir", "under xn--mgba3a4f16a", "word snapp", `pattern ^a b\d$`)
	list, err := Read(content, "ir", signers())
	if err != nil {
		t.Fatal(err)
	}
	for address, inside := range map[string]bool{
		"2.57.2.255": false, "2.57.3.0": true, "2.57.3.255": true, "2.57.4.0": true, "2.57.4.1": false,
		"255.255.255.255": true, "0.0.0.0": false,
	} {
		if list.Addresses.Contains(netip.MustParseAddr(address)) != inside {
			t.Errorf("%s: want %v", address, inside)
		}
	}
	if len(list.Addresses) != 2 {
		t.Errorf("ranges that touch are not one: %v", list.Addresses)
	}
	want := split.Domains{
		Exact: []string{"www.example.com"}, Under: []string{"ir", "xn--mgba3a4f16a"},
		Words: []string{"snapp"}, Patterns: []string{`^a b\d$`},
	}
	if !slices.Equal(list.Names.Exact, want.Exact) || !slices.Equal(list.Names.Under, want.Under) ||
		!slices.Equal(list.Names.Words, want.Words) || !slices.Equal(list.Names.Patterns, want.Patterns) {
		t.Errorf("names: %+v", list.Names)
	}
}

// G3: newer lists may have kinds of lines that this reader does not know.
func TestReadLeavesOutWhatItDoesNotKnow(t *testing.T) {
	list, err := Read(sign(ours(), "country 1 tr", "ip6 2001:db8:: 32", "", "ip 5.2.80.0 8"), "tr", signers())
	if err != nil || len(list.Addresses) != 1 {
		t.Errorf("got %+v, %v", list, err)
	}
}

// G7
func TestReadRefusesWhatWeDidNotSign(t *testing.T) {
	good := sign(ours(), "country 1 ir", "ip 2.57.3.0 256")
	changed := slices.Clone(good)
	changed[len("country 1 ir\nip 2.5")] = '8'
	lines := strings.SplitAfter(string(good), "\n")
	for name, content := range map[string][]byte{
		"someone else's":            sign(newSigner(), "country 1 ir", "ip 2.57.3.0 256"),
		"changed":                   changed,
		"cut short":                 good[:len(good)/2],
		"without its signature":     []byte(lines[0] + lines[1]),
		"with a line after it":      append(slices.Clone(good), "ip 9.9.9.9 1\n"...),
		"with a line before":        append([]byte("ip 9.9.9.9 1\n"), good...),
		"with a broken signature":   []byte(lines[0] + lines[1] + "signature ???\n"),
		"only a signature":          []byte("signature AAAA\n"),
		"empty":                     nil,
		"a page of a login network": []byte("<html>\n<body>Welcome</body>\n</html>\n"),
	} {
		if _, err := Read(content, "ir", signers()); !errors.Is(err, ErrUnsigned) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, err := Read(good, "ir", nil); !errors.Is(err, ErrUnsigned) {
		t.Errorf("nobody may sign: got %v", err)
	}
	if _, err := Read(good, "ir", []*rsa.PublicKey{&newSigner().PublicKey, &ours().PublicKey}); err != nil {
		t.Errorf("signed by the second of two signers: %v", err)
	}
}

// G7
func TestReadRefusesAnotherCountryOrFormat(t *testing.T) {
	for _, head := range []string{"country 1 cn", "country 2 ir", "country 1 irx", "country 1", "ip 2.57.3.0 256"} {
		if _, err := Read(sign(ours(), head, "ip 2.57.3.0 256"), "ir", signers()); !errors.Is(err, ErrOther) {
			t.Errorf("%q: got %v", head, err)
		}
	}
}

func TestReadRefusesALineItCannotRead(t *testing.T) {
	for _, line := range []string{
		"ip", "ip 2.57.3.0", "ip 2.57.3.0 0", "ip 2.57.3.0 -1", "ip 2.57.3.0 x", "ip 2.57.3 256", "ip 2001:db8:: 1",
		"ip 255.255.255.255 2", "ip 0.0.0.0 4294967297", "ip 0.0.0.0 99999999999999999999", "name", "under ", "word", "pattern",
	} {
		if list, err := Read(sign(ours(), "country 1 ir", line), "ir", signers()); err == nil {
			t.Errorf("%q: read as %+v", line, list)
		}
	}
	if list, err := Read(sign(ours(), "country 1 ir", "ip 0.0.0.0 4294967296"), "ir", signers()); err != nil ||
		!list.Addresses.Contains(netip.MustParseAddr("255.255.255.255")) {
		t.Errorf("all addresses there are: %+v, %v", list, err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add("ip 2.57.3.0 256\nunder ir\nword a\n")
	f.Add("ip 255.255.255.255 1\nip 0.0.0.0 4294967296\npattern (\n")
	f.Fuzz(func(t *testing.T, lines string) {
		list, err := parse(lines)
		if err != nil {
			return
		}
		for index, one := range list.Addresses {
			if one.First > one.Last || index > 0 && uint64(list.Addresses[index-1].Last)+1 >= uint64(one.First) {
				t.Fatalf("not in order: %v", list.Addresses)
			}
		}
		split.NewDomainSet(list.Names).Contains("www.example.com")
	})
}
