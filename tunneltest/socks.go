package tunneltest

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
)

const (
	typeIPv4 = 1
	typeName = 3
	typeIPv6 = 4
)

// readAddress reads a SOCKS5 address and port: an address, or a name.
func readAddress(from io.Reader) (address netip.AddrPort, name string, err error) {
	kind := make([]byte, 1)
	if _, err = io.ReadFull(from, kind); err != nil {
		return address, "", err
	}
	size := 0
	switch kind[0] {
	case typeIPv4:
		size = 4
	case typeIPv6:
		size = 16
	case typeName:
		if _, err = io.ReadFull(from, kind); err != nil {
			return address, "", err
		}
		text := make([]byte, kind[0])
		if _, err = io.ReadFull(from, text); err != nil {
			return address, "", err
		}
		name = string(text)
	default:
		return address, "", errors.New("unknown address type")
	}
	rest := make([]byte, size+2)
	if _, err = io.ReadFull(from, rest); err != nil {
		return address, "", err
	}
	ip, _ := netip.AddrFromSlice(rest[:size])
	return netip.AddrPortFrom(ip, binary.BigEndian.Uint16(rest[size:])), name, nil
}

// appendAddress adds address in the form of SOCKS5.
func appendAddress(to []byte, address netip.AddrPort) []byte {
	if ip := address.Addr(); ip.Is6() {
		to = append(append(to, typeIPv6), ip.AsSlice()...)
	} else if ip.Is4() {
		to = append(append(to, typeIPv4), ip.AsSlice()...)
	} else {
		to = append(to, typeIPv4, 0, 0, 0, 0)
	}
	return binary.BigEndian.AppendUint16(to, address.Port())
}

func reply(to io.Writer, code byte, bound netip.AddrPort) {
	to.Write(appendAddress([]byte{5, code, 0}, bound))
}

// associate relays UDP for as long as conn is open.
func (c *Core) associate(conn net.Conn) {
	if c.noUDP.Load() {
		reply(conn, socksNoCommand, netip.AddrPort{})
		return
	}
	var how net.ListenConfig
	if c.shares.Load() {
		how.Control = share
	}
	packets, err := how.ListenPacket(context.Background(), "udp4", "127.0.0.1:0")
	if err != nil {
		return
	}
	relay := packets.(*net.UDPConn)
	defer relay.Close()
	relay.SetReadBuffer(4 << 20)
	if c.goesWrong(LosesUDP) {
		relay.Close()
	}
	reply(conn, socksOK, relay.LocalAddr().(*net.UDPAddr).AddrPort())
	go c.relay(relay)
	io.Copy(io.Discard, conn)
}

// relay hands the datagrams of one association to the internet, which may
// answer from any address. When the first address is at port 443 or 53 all
// datagrams go there, whatever they say: Xray's VLESS and VMess are like that.
func (c *Core) relay(relay *net.UDPConn) {
	datagram := make([]byte, 65535)
	var first, last netip.AddrPort
	for {
		size, from, err := relay.ReadFromUDPAddrPort(datagram)
		if err != nil {
			return
		}
		reader := bytes.NewReader(datagram[min(3, size):size])
		target, _, err := readAddress(reader)
		if err != nil {
			continue
		}
		if !first.IsValid() {
			first = target
		}
		if first.Port() == 443 || first.Port() == 53 {
			target = first
		}
		if target != last {
			last = target
			c.access.Lock()
			c.packets = append(c.packets, target)
			c.access.Unlock()
		}
		payload := bytes.Clone(datagram[size-reader.Len() : size])
		c.Internet.Packet(target, payload, func(source netip.AddrPort, answer []byte) {
			relay.WriteToUDPAddrPort(append(appendAddress([]byte{0, 0, 0}, source), answer...), from)
		})
	}
}
