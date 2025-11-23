package cidrcollision

import (
	"errors"
	"net/netip"
	"testing"
)

func TestDetectAnyCollision(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		blocks []netip.Prefix
		want   error // true means collision expected
	}{
		{
			name: "No overlap",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("10.0.0.0/24"),
				netip.MustParsePrefix("192.168.1.0/24"),
			},
			want: nil, // no collision expected
		},
		{
			name: "One block inside another (narrower)",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("10.0.0.0/8"),
				netip.MustParsePrefix("10.0.1.0/24"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name: "Two overlapping blocks",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("192.168.1.0/24"),
				netip.MustParsePrefix("192.168.1.128/25"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name: "Identical blocks",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("10.0.0.0/24"),
				netip.MustParsePrefix("10.0.0.0/24"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name: "Multiple non-overlapping blocks",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("10.0.0.0/24"),
				netip.MustParsePrefix("10.0.1.0/24"),
				netip.MustParsePrefix("10.0.2.0/24"),
			},
			want: nil, // no collision expected
		},
		{
			name: "Multiple blocks with one collision",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("10.0.0.0/8"),
				netip.MustParsePrefix("10.0.1.0/24"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name: "Broader block after narrower",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("192.168.1.128/25"),
				netip.MustParsePrefix("192.168.1.0/24"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name: "IPv6 no overlap",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("2001:db8::/32"),
				netip.MustParsePrefix("2001:db9::/32"),
			},
			want: nil, // no collision expected
		},
		{
			name: "IPv6 overlapping blocks",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("2001:db8::/32"),
				netip.MustParsePrefix("2001:db8:1::/48"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name: "IPv6 identical blocks",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("2001:db8::/48"),
				netip.MustParsePrefix("2001:db8::/48"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name: "IPv6 broader after narrower",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("2001:db8:1::/48"),
				netip.MustParsePrefix("2001:db8::/32"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name: "Mixed IPv4 and IPv6 no overlap",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("192.168.1.0/24"),
				netip.MustParsePrefix("2001:db8::/32"),
			},
			want: nil, // no collision expected
		},
		{
			name: "IPv4 full mask /32",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("192.168.1.1/32"),
				netip.MustParsePrefix("192.168.1.1/32"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name: "IPv6 full mask /128",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("2001:db8::1/128"),
				netip.MustParsePrefix("2001:db8::1/128"),
			},
			want: ErrCIDROverlap, // collision expected
		},
		{
			name:   "Empty block list",
			blocks: []netip.Prefix{},
			want:   nil,
		},
		{
			name: "Single block",
			blocks: []netip.Prefix{
				netip.MustParsePrefix("10.0.0.0/24"),
			},
			want: nil, // no collision expected
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := DetectOverlaps(tc.blocks)
			if !errors.Is(got, tc.want) {
				t.Errorf("DetectOverlaps() = %v, want %v for blocks %v", got, tc.want, tc.blocks)
			}
		})
	}
}
