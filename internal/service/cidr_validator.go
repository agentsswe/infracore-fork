package service

import (
	"errors"
	"fmt"
	"net/netip"
)

var (
	errNoCIDRsAllowed = errors.New("at least one allowed CIDR must be specified")
	errCIDRNotAllowed = errors.New("CIDR is not within any allowed range")
)

// CIDRValidator validates that CIDRs are within allowed parent ranges.
type CIDRValidator struct {
	allowedPrefixes []netip.Prefix
}

// NewCIDRValidator creates a new CIDR validator with the given allowed parent CIDRs.
// Returns an error if any of the allowed CIDRs are invalid.
func NewCIDRValidator(allowedCIDRs []string) (*CIDRValidator, error) {
	if len(allowedCIDRs) == 0 {
		return nil, errNoCIDRsAllowed
	}

	prefixes := make([]netip.Prefix, 0, len(allowedCIDRs))
	for _, cidr := range allowedCIDRs {
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			return nil, fmt.Errorf("invalid allowed CIDR %q: %w", cidr, err)
		}

		prefixes = append(prefixes, prefix)
	}

	return &CIDRValidator{
		allowedPrefixes: prefixes,
	}, nil
}

// Validate checks if the given CIDR is within one of the allowed parent ranges.
// A CIDR is valid if:
// 1. It exactly matches an allowed CIDR, OR
// 2. It is a subnet of an allowed CIDR (prefix length is greater and network overlaps).
func (v *CIDRValidator) Validate(cidr string) error {
	testPrefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return fmt.Errorf("invalid CIDR format: %w", err)
	}

	// Check if the test prefix is within any of the allowed prefixes
	for _, allowed := range v.allowedPrefixes {
		if v.isSubnetOf(testPrefix, allowed) {
			return nil
		}
	}

	return fmt.Errorf("%w: %s", errCIDRNotAllowed, cidr)
}

// AllowedCIDRs returns the list of allowed parent CIDRs.
func (v *CIDRValidator) AllowedCIDRs() []string {
	cidrs := make([]string, len(v.allowedPrefixes))
	for i, prefix := range v.allowedPrefixes {
		cidrs[i] = prefix.String()
	}

	return cidrs
}

// isSubnetOf checks if test is a subnet of (or equal to) parent.
// A prefix is a subnet if:
// 1. The prefix length is >= parent's prefix length.
// 2. The network address of test falls within parent's range.
func (v *CIDRValidator) isSubnetOf(test, parent netip.Prefix) bool {
	// Check if prefix lengths are compatible
	if test.Bits() < parent.Bits() {
		// Test prefix is larger (less specific) than parent, cannot be a subnet
		return false
	}

	// Check if the network address of test falls within the parent range
	return parent.Contains(test.Addr())
}
