package upstream

import (
	"context"
	"net/netip"
	"testing"
)

func TestPublicIP(t *testing.T) {
	tests := []struct {
		address string
		want    bool
	}{
		{"8.8.8.8", true},
		{"2001:4860:4860::8888", true},
		{"127.0.0.1", false},
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"169.254.1.1", false},
		{"100.64.0.1", false},
		{"0.0.0.0", false},
		{"224.0.0.1", false},
		{"::1", false},
		{"::", false},
		{"fc00::1", false},
		{"fe80::1", false},
		{"::ffff:127.0.0.1", false},
	}
	for _, test := range tests {
		t.Run(test.address, func(t *testing.T) {
			if got := PublicIP(netip.MustParseAddr(test.address)); got != test.want {
				t.Errorf("PublicIP(%s) = %v, want %v", test.address, got, test.want)
			}
		})
	}
}

// CheckURL only resolves names it cannot reject syntactically, so every case
// here stays off DNS.
func TestCheckURLRejectsNonPublicTargets(t *testing.T) {
	rejected := []string{
		"ftp://example.com/file",
		"http://localhost/",
		"http://foo.local/",
		"http://127.0.0.1/",
		"http://10.1.2.3/",
	}
	for _, raw := range rejected {
		t.Run(raw, func(t *testing.T) {
			parsed, err := CheckURL(context.Background(), raw)
			if err == nil {
				t.Fatalf("CheckURL(%q) accepted as %v, want rejection", raw, parsed)
			}
			if parsed != nil {
				t.Fatalf("CheckURL(%q) returned URL %v with error", raw, parsed)
			}
		})
	}
}

func TestCheckURLAcceptsPublicIP(t *testing.T) {
	parsed, err := CheckURL(context.Background(), "http://93.184.216.34/")
	if err != nil {
		t.Fatalf("CheckURL rejected public IP: %v", err)
	}
	if parsed == nil || parsed.Host != "93.184.216.34" {
		t.Fatalf("unexpected URL: %v", parsed)
	}
}
