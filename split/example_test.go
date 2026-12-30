package split_test

import (
	"fmt"
	"net/netip"

	"github.com/UnboundTechCo/dxtun/split"
)

// A bank and everything below it goes around the tunnel, and so does one range of
// addresses.
func Example() {
	around := split.Split{
		Mode:      split.Exclude,
		Names:     []split.Names{split.NewDomainSet(split.Domains{Under: []string{"bank.example"}})},
		Addresses: []split.Addresses{split.NewRanges([]netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")})},
	}
	for _, name := range []string{"www.bank.example", "news.example"} {
		fmt.Printf("%s goes around the tunnel: %v\n", name, around.Listed(name))
	}
	// Output:
	// www.bank.example goes around the tunnel: true
	// news.example goes around the tunnel: false
}
