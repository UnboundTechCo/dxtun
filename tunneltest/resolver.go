package tunneltest

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"

	"golang.org/x/net/dns/dnsmessage"
)

// DefaultAddress is what a name usually resolves to that Resolver does not know.
var DefaultAddress = netip.MustParseAddr("192.0.2.1")

// Resolver answers lookups of A records, and counts them.
type Resolver struct {
	// Addresses are the names it knows, without a dot at the end, and Address
	// gives those of all others; nil gives them DefaultAddress.
	Addresses map[string]netip.Addr
	Address   func(name string) netip.Addr
	// TTL of its answers in seconds, 60 when it is 0.
	TTL uint32
	// Missing are names that do not exist.
	Missing map[string]bool

	access sync.Mutex
	asked  []string
	open   []net.Conn
}

// Asked are the names asked for, in order.
func (r *Resolver) Asked() []string {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]string(nil), r.asked...)
}

// Sessions is how many connections came for lookups.
func (r *Resolver) Sessions() int {
	r.access.Lock()
	defer r.access.Unlock()
	return len(r.open)
}

func (r *Resolver) serveStream(_ context.Context, conn net.Conn) {
	r.access.Lock()
	r.open = append(r.open, conn)
	r.access.Unlock()
	size := make([]byte, 2)
	for {
		if _, err := io.ReadFull(conn, size); err != nil {
			return
		}
		query := make([]byte, binary.BigEndian.Uint16(size))
		if _, err := io.ReadFull(conn, query); err != nil {
			return
		}
		if reply := r.answer(query); reply != nil {
			conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(reply))), reply...))
		}
	}
}

// answer is the reply to query, nil when it is none.
func (r *Resolver) answer(query []byte) []byte {
	var parser dnsmessage.Parser
	header, err := parser.Start(query)
	if err != nil || header.Response {
		return nil
	}
	question, err := parser.Question()
	if err != nil {
		return nil
	}
	name := strings.TrimSuffix(question.Name.String(), ".")
	r.access.Lock()
	r.asked = append(r.asked, name)
	missing := r.Missing[name]
	address, known := r.Addresses[name]
	ttl := r.TTL
	r.access.Unlock()
	if !known && r.Address != nil {
		address = r.Address(name)
	} else if !known {
		address = DefaultAddress
	}
	if ttl == 0 {
		ttl = 60
	}
	reply := dnsmessage.Header{ID: header.ID, Response: true, RecursionDesired: true, RecursionAvailable: true}
	if missing {
		reply.RCode = dnsmessage.RCodeNameError
	}
	builder := dnsmessage.NewBuilder(nil, reply)
	builder.EnableCompression()
	builder.StartQuestions()
	builder.Question(question)
	builder.StartAnswers()
	resource := dnsmessage.ResourceHeader{Name: question.Name, Class: dnsmessage.ClassINET, TTL: ttl}
	if !missing && question.Type == dnsmessage.TypeA && address.Is4() {
		builder.AResource(resource, dnsmessage.AResource{A: address.As4()})
	}
	if !missing && question.Type == dnsmessage.TypeTXT {
		builder.TXTResource(resource, dnsmessage.TXTResource{TXT: []string{"through-the-core"}})
	}
	message, err := builder.Finish()
	if err != nil {
		return nil
	}
	return message
}
