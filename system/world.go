//go:build windows || (linux && !android)

package system

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"

	"golang.org/x/net/dns/dnsmessage"
)

// The world outside, as playWorld answers it: whoever asks learns how the
// computer looks from there, and what was looked up.
const (
	portWho   = "7"    // says "ADDRESS said TEXT"
	portNames = "1053" // says which names were asked for at port 53
	// worldAddress is where every name leads that is looked up out there.
	worldAddress = "203.0.113.53"
)

// playWorld serves at every address until the one who started it is gone.
func playWorld() {
	var names nameList
	for _, port := range []string{portWho, "443"} {
		serve(port, func(conn net.Conn) {
			buffer := make([]byte, 100)
			for {
				size, err := conn.Read(buffer)
				if err != nil {
					return
				}
				io.WriteString(conn, said(conn.RemoteAddr(), buffer[:size]))
			}
		}, func(from net.Addr, message []byte) []byte { return []byte(said(from, message)) })
	}
	serve(portNames, func(conn net.Conn) {
		conn.Read(make([]byte, 100))
		io.WriteString(conn, names.all())
		io.Copy(io.Discard, conn)
	}, nil)
	serve("53", func(net.Conn) {}, names.answer)
	fmt.Println("ready")
	io.Copy(io.Discard, os.Stdin)
}

func said(who net.Addr, text []byte) string {
	address := netip.MustParseAddrPort(who.String()).Addr().Unmap()
	return fmt.Sprintf("%s said %s", address, text)
}

// serve answers connections and datagrams to port.
func serve(port string, stream func(net.Conn), packet func(from net.Addr, message []byte) []byte) {
	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				log.Fatal(err)
			}
			go func() { defer conn.Close(); stream(conn) }()
		}
	}()
	if packet == nil {
		return
	}
	// One socket for each address: the answer has to come from the one asked.
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		log.Fatal(err)
	}
	for _, address := range addresses {
		ip := address.(*net.IPNet).IP
		if ip.IsLinkLocalUnicast() {
			continue
		}
		conn, err := net.ListenPacket("udp", net.JoinHostPort(ip.String(), port))
		if err != nil {
			log.Fatal(err)
		}
		go func() {
			buffer := make([]byte, 1500)
			for {
				size, from, err := conn.ReadFrom(buffer)
				if err != nil {
					log.Fatal(err)
				}
				if answer := packet(from, buffer[:size]); answer != nil {
					conn.WriteTo(answer, from)
				}
			}
		}()
	}
}

// nameList is what was looked up.
type nameList struct {
	access sync.Mutex
	names  []string
}

func (n *nameList) all() string {
	n.access.Lock()
	defer n.access.Unlock()
	return "names: " + strings.Join(n.names, " ")
}

func (n *nameList) answer(_ net.Addr, query []byte) []byte {
	var message dnsmessage.Message
	if message.Unpack(query) != nil || len(message.Questions) != 1 {
		return nil
	}
	question := message.Questions[0]
	n.access.Lock()
	n.names = append(n.names, strings.TrimSuffix(question.Name.String(), "."))
	n.access.Unlock()
	message.Response, message.Additionals = true, nil
	if question.Type == dnsmessage.TypeA {
		message.Answers = []dnsmessage.Resource{{
			Header: dnsmessage.ResourceHeader{Name: question.Name, Class: question.Class, TTL: 60},
			Body:   &dnsmessage.AResource{A: netip.MustParseAddr(worldAddress).As4()},
		}}
	}
	answer, err := message.Pack()
	if err != nil {
		return nil
	}
	return answer
}
