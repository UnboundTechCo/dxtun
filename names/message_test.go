package names

import (
	"bytes"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestWhatIsALookup(t *testing.T) {
	good := lookup("a.example.", dnsmessage.TypeA, 1)
	response := bytes.Clone(good)
	response[2] |= 0x80
	two := bytes.Clone(good)
	two[5] = 2
	loop := append(bytes.Clone(good[:HeaderSize]), 0xc0, HeaderSize, 0, 1, 0, 1)
	for what, test := range map[string]struct {
		message []byte
		want    bool
	}{
		"a lookup": {good, true}, "nothing": {nil, false}, "an answer": {response, false}, "two questions": {two, false},
		"cut short": {good[:len(good)-1], false}, "a name that never ends": {loop, false},
		"something else": {[]byte("GET / HTTP/1.1\r\n\r\n"), false},
	} {
		if IsLookup(test.message) != test.want {
			t.Errorf("%s: want %v", what, test.want)
		}
	}
}

// An answer longer than the app takes over UDP makes it ask over TCP.
func TestLongAnswers(t *testing.T) {
	long := &dnsmessage.Message{}
	for range 40 {
		long.Answers = append(long.Answers, address("a.example."))
	}
	q, _ := parseQuery(lookup("a.example.", dnsmessage.TypeA, 7))
	long.Header, long.Questions = dnsmessage.Header{Response: true}, []dnsmessage.Question{{Name: dnsmessage.MustNewName("a.example."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}
	packed, err := long.Pack()
	if err != nil {
		t.Fatal(err)
	}
	var short dnsmessage.Message
	if err := short.Unpack(q.fit(packed)); err != nil || !short.Truncated || len(short.Answers) > 0 {
		t.Errorf("%v, %+v", err, short)
	}
	q.udpSize = 4096
	if len(q.fit(packed)) != len(packed) {
		t.Error("an app that takes more got less")
	}
}

// How long "there is none" counts is in the SOA record (RFC 2308).
func TestNothingCountsAsLongAsItSays(t *testing.T) {
	q, _ := parseQuery(lookup("a.example.", dnsmessage.TypeA, 7))
	name := dnsmessage.MustNewName("example.")
	none := dnsmessage.Message{
		Header:    dnsmessage.Header{Response: true, RCode: dnsmessage.RCodeNameError},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("a.example."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
		Authorities: []dnsmessage.Resource{{
			Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET, TTL: 900},
			Body:   &dnsmessage.SOAResource{NS: name, MBox: name, MinTTL: 60},
		}},
	}
	packed, _ := none.Pack()
	a, ok := parseAnswer(packed, q)
	if !ok || a.keep != time.Minute {
		t.Errorf("ok %v, kept for %v", ok, a.keep)
	}
	none.RCode = dnsmessage.RCodeServerFailure
	packed, _ = none.Pack()
	if a, ok := parseAnswer(packed, q); !ok || a.keep != 0 {
		t.Error("a failure is kept")
	}
	if _, ok := parseAnswer(packed[:len(packed)-1], q); ok {
		t.Error("an answer that was cut counts")
	}
}

func TestMemoryKeepsWhatIsUsed(t *testing.T) {
	m := newMemory[int, int](10)
	for i := range 1000 {
		m.change(i, func(int) int { return i })
		if _, found := m.get(0); !found {
			t.Fatalf("0 is gone after %d others, although it is used", i)
		}
	}
	if size := len(m.young) + len(m.old); size > 10 {
		t.Errorf("%d entries", size)
	}
	m.forget()
	if _, found := m.get(0); found {
		t.Error("still known after forget")
	}
}

func FuzzMessages(f *testing.F) {
	f.Add(lookup("a.example.", dnsmessage.TypeA, 1))
	reply := addressed(0, "a.example.")
	reply.Header.Response = true
	reply.Questions = []dnsmessage.Question{{Name: dnsmessage.MustNewName("a.example."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}
	packed, _ := reply.Pack()
	f.Add(packed)
	asked, _ := parseQuery(lookup("a.example.", dnsmessage.TypeA, 1))
	f.Fuzz(func(t *testing.T, message []byte) {
		if q, ok := parseQuery(message); ok {
			if got, ok := parseQuery(append(bytes.Clone(q.message[:q.end]), make([]byte, 0)...)); ok && got.name != q.name {
				t.Error("another name")
			}
			var made dnsmessage.Message
			if err := made.Unpack(q.reply(codeFailure, nil, 0)); err != nil && len(q.name) > 0 {
				t.Logf("our reply is not one: %v", err)
			}
			q.fit(make([]byte, 5000))
		}
		if a, ok := parseAnswer(message, asked); ok {
			a.to(asked, time.Hour)
		}
	})
}
