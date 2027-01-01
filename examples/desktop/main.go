// Command desktop sends the traffic of this Linux or Windows computer through a
// SOCKS5 proxy that runs on it, until Ctrl+C ends it. It needs the rights of an
// administrator. With ssh as the proxy:
//
//	ssh -N -D 1080 you@your-server
//	sudo ./desktop -proxy 127.0.0.1:1080 -own ssh
//
// -own names the programs that the proxy consists of. Their own connections stay
// outside the tunnel, or they would go in circles.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/UnboundTechCo/dxtun"
	"github.com/UnboundTechCo/dxtun/adapter"
	"github.com/UnboundTechCo/dxtun/desktop"
	"github.com/UnboundTechCo/dxtun/split"
)

func main() {
	log.SetFlags(0)
	proxy := flag.String("proxy", "127.0.0.1:1080", "the SOCKS5 proxy")
	own := flag.String("own", "", "the programs that the proxy consists of, such as ssh,xray")
	around := flag.String("around", "", "sites that go around the tunnel, such as example.com,example.org")
	flag.Parse()
	address, err := netip.ParseAddrPort(*proxy)
	if err != nil {
		log.Fatal(err)
	}
	if *own == "" {
		log.Fatal("say with -own which programs the proxy consists of")
	}

	tunnel, err := desktop.Start(theInterface(), dxtun.Config{
		Proxy:    address,
		Resolver: netip.MustParseAddrPort("1.1.1.1:53"), // asked through the proxy
		Own:      desktop.Programs(list(*own)),
		Split: split.Split{
			Mode:  split.Exclude,
			Names: []split.Names{split.NewDomainSet(split.Domains{Under: list(*around)})},
		},
		Log: func(message string) { log.Print(message) },
	})
	if errors.Is(err, errors.ErrUnsupported) {
		log.Fatal("only Linux and Windows: elsewhere an app has to open the interface")
	}
	if err != nil {
		log.Fatal(err)
	}
	defer tunnel.Close()
	fmt.Println("The tunnel is up. Ctrl+C ends it.")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case <-stop:
	case <-tunnel.Done():
		log.Print("the tunnel ended: ", tunnel.Err())
	}
}

// theInterface has addresses that no real network uses (RFC 2544), and an IPv6
// one of our own. Without that one, IPv6 would go around the tunnel.
func theInterface() adapter.Options {
	return adapter.Options{
		Name: "dxtun", MTU: 9000, Ahead: true,
		Addresses: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30"), netip.MustParsePrefix("fdd8:1a3c:77e2::1/126")},
		DNS:       []netip.Addr{netip.MustParseAddr("198.18.0.2"), netip.MustParseAddr("fdd8:1a3c:77e2::2")},
	}
}

// list is the words of a text with commas between them.
func list(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' })
}
