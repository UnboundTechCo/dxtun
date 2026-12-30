package stack

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip/header"
)

// An app that asks for a connection and is gone by then holds nobody up, also
// when it is given up before it could be asked.
func TestAcceptGivesUp(t *testing.T) {
	for port, patience := range map[uint16]time.Duration{1000: 0, 1001: 50 * time.Millisecond} {
		_, w, h := newStack(t)
		failed := make(chan error, 1)
		h.connects = func(request *Request) {
			ctx, cancel := context.WithTimeout(t.Context(), patience)
			defer cancel()
			_, err := request.Accept(ctx)
			failed <- err
		}
		syn := make([]byte, 20)
		binary.BigEndian.PutUint16(syn, port)
		binary.BigEndian.PutUint16(syn[2:], 443)
		syn[12], syn[13] = 5<<4, byte(header.TCPFlagSyn)
		w.arrive <- ip(phone, server, byte(header.TCPProtocolNumber), nil, syn)
		select {
		case err := <-failed:
			if err == nil {
				t.Errorf("%v: connected with nobody", patience)
			}
		case <-time.After(time.Second):
			t.Errorf("%v: it still waits", patience)
		}
		var flags header.TCPFlags
		for packet := w.next(); packet != nil; packet = w.next() {
			flags = header.TCP(packet[ipv4HeaderSize:]).Flags()
			if flags.Contains(header.TCPFlagRst) {
				break
			}
		}
		if !flags.Contains(header.TCPFlagRst) {
			t.Errorf("%v: the app was told %v in the end", patience, flags)
		}
	}
}
