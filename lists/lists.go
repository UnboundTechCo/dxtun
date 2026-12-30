// Package lists reads signed lists of countries: which addresses are a country's,
// and which names (docs/lists.md).
package lists

import (
	"crypto/rsa"
	"errors"
	"strings"

	"github.com/UnboundTechCo/dxtun/split"
)

// version is the format. It changes only if a list were read wrong without:
// a new kind of line needs none.
const version = "1"

// ErrOther is a signed list that is not the one asked for.
var ErrOther = errors.New("not the list of this country")

// List is what belongs to one country.
type List struct {
	Addresses split.Ranges
	Names     split.Domains
}

// Read reads the list of country, which is two small letters. One of signers
// must have signed it.
func Read(content []byte, country string, signers []*rsa.PublicKey) (List, error) {
	signed, err := verify(content, signers)
	if err != nil {
		return List{}, err
	}
	head, lines, _ := strings.Cut(string(signed), "\n")
	if head != "country "+version+" "+country {
		return List{}, ErrOther
	}
	return parse(lines)
}
