package cidrcollision

import (
	"errors"
	"fmt"
	"net/netip"
	"sort"
)

var ErrCIDROverlap = errors.New("CIDR prefixes overlap")

// DetectOverlaps checks if any of the given CIDR prefixes overlap.
func DetectOverlaps(prefixes []netip.Prefix) error {
	// Sort prefixes by starting IP
	sort.Slice(prefixes, func(i, j int) bool {
		return prefixes[i].Addr().Less(prefixes[j].Addr())
	})

	for i := 1; i < len(prefixes); i++ {
		// If current prefix overlaps with previous one, return true
		if prefixes[i].Overlaps(prefixes[i-1]) {
			return fmt.Errorf("%w: %s overlaps with %s", ErrCIDROverlap, prefixes[i], prefixes[i-1])
		}
	}

	return nil
}
