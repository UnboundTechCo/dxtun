package names

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/UnboundTechCo/dxtun/task"
)

// server is a resolver in memory. What it does with a lookup is up to answer,
// which gets the number of the connection and the name; nil keeps it waiting.
type server struct {
	t      *testing.T
	answer func(conn int, name string) *dnsmessage.Message

	access  sync.Mutex
	refuses bool
	dialed  int
	names   []string
	open    map[int]net.Conn
	counted []bool
	failed  int
	warned  []string
}

func address(name string) dnsmessage.Resource {
	return dnsmessage.Resource{
		Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(name), Class: dnsmessage.ClassINET, TTL: 100},
		Body:   &dnsmessage.AResource{A: [4]byte{93, 184, 216, 34}},
	}
}

func addressed(_ int, name string) *dnsmessage.Message {
	return &dnsmessage.Message{Answers: []dnsmessage.Resource{address(name)}}
}

func (s *server) dial(ctx context.Context) (net.Conn, error) {
	s.access.Lock()
	defer s.access.Unlock()
	if s.refuses {
		return nil, errors.New("refused")
	}
	s.dialed++
	near, far := net.Pipe()
	s.open[s.dialed] = far
	go s.serve(s.dialed, far)
	return near, nil
}

func (s *server) serve(number int, conn net.Conn) {
	for {
		message, err := readMessage(conn)
		if err != nil {
			return
		}
		var asked dnsmessage.Message
		if err := asked.Unpack(message); err != nil {
			s.t.Error(err)
			return
		}
		name := asked.Questions[0].Name.String()
		s.access.Lock()
		s.names = append(s.names, name)
		s.access.Unlock()
		reply := s.answer(number, name)
		if reply == nil {
			continue
		}
		reply.ID, reply.Response = asked.ID, true
		reply.Questions = asked.Questions
		packed, err := reply.Pack()
		if err != nil {
			s.t.Error(err)
			return
		}
		conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(packed))), packed...))
	}
}

func (s *server) did(what func()) {
	s.access.Lock()
	defer s.access.Unlock()
	what()
}

// begin starts a Names in front of s. stop checks that nothing is left.
func begin(t *testing.T, s *server, change func(*Options)) (names *Names, stop func()) {
	s.t, s.open = t, map[int]net.Conn{}
	if s.answer == nil {
		s.answer = addressed
	}
	tasks := task.NewGroup(func(cause any, stack []byte) { t.Errorf("%v\n%s", cause, stack) })
	options := Options{
		Tasks: tasks, Dial: s.dial, Answers: 100, Addresses: 100,
		Direct: func(name string) bool { return strings.HasSuffix(name, ".direct") },
		Local: func(context.Context, string) ([]netip.Addr, error) {
			return nil, errors.New("no local resolver")
		},
		Plain:  func(context.Context, []byte) ([]byte, error) { return nil, errors.New("no way out") },
		Asked:  func(answered bool) { s.did(func() { s.counted = append(s.counted, answered) }) },
		Failed: func(error) { s.did(func() { s.failed++ }) },
		Warn:   func(message string) { s.did(func() { s.warned = append(s.warned, message) }) },
	}
	if change != nil {
		change(&options)
	}
	names = New(options)
	return names, func() {
		tasks.Close()
		names.Close()
		tasks.Wait()
	}
}

func lookup(name string, kind dnsmessage.Type, id uint16) []byte {
	message := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(name), Type: kind, Class: dnsmessage.ClassINET}},
	}
	packed, err := message.Pack()
	if err != nil {
		panic(err)
	}
	return packed
}

// look asks for name like an app and reads the answer.
func look(t *testing.T, names *Names, name string, kind dnsmessage.Type) dnsmessage.Message {
	t.Helper()
	var answer dnsmessage.Message
	if err := answer.Unpack(names.Answer(lookup(name, kind, 7), true)); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if answer.ID != 7 || !answer.Response || len(answer.Questions) != 1 || answer.Questions[0].Name.String() != name || answer.Questions[0].Type != kind {
		t.Fatalf("%s: not an answer to it: %+v", name, answer)
	}
	return answer
}

func equal[T comparable](t *testing.T, what string, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}
