package peek

import (
	"context"
	"crypto/tls"
	"net"
	"strings"
	"testing"
)

// hello is what a TLS client sends first.
func hello(t testing.TB, name string) []byte {
	t.Helper()
	near, far := net.Pipe()
	go tls.Client(near, &tls.Config{ServerName: name, InsecureSkipVerify: true}).HandshakeContext(context.Background())
	defer near.Close()
	defer far.Close()
	first := make([]byte, Most)
	size, err := far.Read(first)
	if err != nil {
		t.Fatal(err)
	}
	return first[:size]
}

// G4: TLS, however little of it is there.
func TestTLS(t *testing.T) {
	first := hello(t, "Site.Example")
	if name, state := Stream(first); name != "site.example" || state != Found {
		t.Fatalf("%q, %d", name, state)
	}
	told := false
	for size := range len(first) {
		name, state := Stream(first[:size])
		if state == None || state == Found && name != "site.example" || told && state != Found {
			t.Fatalf("after %d of %d bytes: %q, %d", size, len(first), name, state)
		}
		told = state == Found
	}
	// The same message in many small records.
	body := first[recordHeaderSize:]
	var spread []byte
	for len(body) > 0 {
		size := min(len(body), 7)
		spread = append(append(spread, recordHandshake, 3, 1, 0, byte(size)), body[:size]...)
		body = body[size:]
	}
	if name, state := Stream(spread); name != "site.example" || state != Found {
		t.Errorf("in small records: %q, %d", name, state)
	}
	if name, state := Stream(hello(t, "")); state != None {
		t.Errorf("without a name: %q, %d", name, state)
	}
}

func TestHTTP(t *testing.T) {
	for first, want := range map[string]struct {
		name  string
		state State
	}{
		"GET / HTTP/1.1\r\nHost: Site.Example\r\n\r\n":                  {"site.example", Found},
		"POST /x HTTP/1.1\r\nAccept: */*\r\nhost:site.example:8080\r\n": {"site.example", Found},
		"GET / HTTP/1.1\nHost: site.example.\n":                         {"site.example", Found},
		"GET / HTTP/1.1\r\nHost: 93.184.216.34\r\n\r\n":                 {"", None},
		"GET / HTTP/1.1\r\nHost: [::1]:80\r\n\r\n":                      {"", None},
		"GET / HTTP/1.0\r\nAccept: */*\r\n\r\n":                         {"", None},
		"GET / HTTP/1.1\r\nHost: site.exam":                             {"", NotYet},
		"GET / HTT":                                                     {"", NotYet},
		"GE":                                                            {"", NotYet},
		"":                                                              {"", NotYet},
		"GET /\r\n":                                                     {"", None},
		"SSH-2.0-OpenSSH\r\n":                                           {"", None},
		"\x00\x01\x02":                                                  {"", None},
		"GET / HTTP/1.1\r\nHost: a b\r\n":                               {"", None},
		"GET / HTTP/1.1\r\nCookie: " + strings.Repeat("x", Most) + "\r\nHost: a.example\r\n": {"a.example", Found},
		"GET / HTTP/1.1\r\nCookie: " + strings.Repeat("x", Most):                             {"", None},
	} {
		if name, state := Stream([]byte(first)); name != want.name || state != want.state {
			t.Errorf("%.40q: got %q, %d", first, name, state)
		}
	}
}

func FuzzStream(f *testing.F) {
	f.Add(hello(f, "site.example"))
	f.Add([]byte("GET / HTTP/1.1\r\nHost: site.example\r\n\r\n"))
	f.Fuzz(func(t *testing.T, first []byte) {
		name, state := Stream(first)
		if (state == Found) != (name != "") {
			t.Errorf("%q with state %d", name, state)
		}
	})
}
