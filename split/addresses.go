package split

import (
	"cmp"
	"encoding/binary"
	"net/netip"
	"slices"
)

// Range is the IPv4 addresses from First to Last, both included.
type Range struct{ First, Last uint32 }

// NewRange is count addresses from first on. It is false when there are not
// so many.
func NewRange(first netip.Addr, count uint64) (Range, bool) {
	if !first.Is4() {
		return Range{}, false
	}
	start := number(first)
	if count == 0 || count > 1<<32-uint64(start) {
		return Range{}, false
	}
	return Range{First: start, Last: start + uint32(count-1)}, true
}

// Ranges is a set of IPv4 addresses. IPv6 never gets as far as the split
// (C4, C5), so it holds none.
type Ranges []Range

// NewRanges makes the set of all addresses in prefixes.
func NewRanges(prefixes []netip.Prefix) Ranges {
	ranges := make(Ranges, 0, len(prefixes))
	for _, prefix := range prefixes {
		if prefix.IsValid() && prefix.Addr().Is4() {
			first := number(prefix.Masked().Addr())
			ranges = append(ranges, Range{First: first, Last: first | uint32(1<<(32-prefix.Bits())-1)})
		}
	}
	return ranges.Joined()
}

// Joined is the same set in order, with what touches made one. Contains
// needs it so.
func (r Ranges) Joined() Ranges {
	slices.SortFunc(r, func(a, b Range) int { return cmp.Compare(a.First, b.First) })
	joined := r[:0]
	for _, next := range r {
		if last := len(joined) - 1; last >= 0 && uint64(next.First) <= uint64(joined[last].Last)+1 {
			joined[last].Last = max(joined[last].Last, next.Last)
			continue
		}
		joined = append(joined, next)
	}
	return joined
}

// Contains tells whether address is in the set.
func (r Ranges) Contains(address netip.Addr) bool {
	if !address.Is4() {
		return false
	}
	wanted := number(address)
	index, found := slices.BinarySearchFunc(r, wanted, func(have Range, wanted uint32) int {
		return cmp.Compare(have.First, wanted)
	})
	return found || index > 0 && wanted <= r[index-1].Last
}

func number(address netip.Addr) uint32 {
	bytes := address.As4()
	return binary.BigEndian.Uint32(bytes[:])
}
