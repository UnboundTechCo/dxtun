//go:build unix

package dxtun

import (
	"net/netip"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func question(t testing.TB, name string, kind dnsmessage.Type) []byte {
	t.Helper()
	message := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: 77, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(name), Type: kind, Class: dnsmessage.ClassINET}},
	}
	packed, err := message.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return packed
}

// resolve asks server for name like an app, over UDP.
func (w *world) resolve(t testing.TB, server, name string, kind dnsmessage.Type) dnsmessage.Message {
	t.Helper()
	app := w.talk(t, server)
	app.Write(question(t, name, kind))
	buffer := make([]byte, 4096)
	size, err := app.Read(buffer)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return unpack(t, buffer[:size])
}

func unpack(t testing.TB, message []byte) (answer dnsmessage.Message) {
	t.Helper()
	if err := answer.Unpack(message); err != nil {
		t.Fatal(err)
	}
	if answer.ID != 77 || !answer.Response {
		t.Fatalf("no answer: %+v", answer)
	}
	return answer
}

func first(answer dnsmessage.Message) string {
	if len(answer.Answers) == 0 {
		return ""
	}
	return netip.AddrFrom4(answer.Answers[0].Body.(*dnsmessage.AResource).A).String()
}
