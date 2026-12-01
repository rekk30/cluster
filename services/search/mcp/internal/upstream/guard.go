package upstream

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"
)

// ErrPrivateAddress is returned for URLs that are not safely public.
var ErrPrivateAddress = errors.New("URL must resolve only to public addresses")

var carrierGradeNAT = netip.MustParsePrefix("100.64.0.0/10")

// CheckURL validates a user-supplied URL before it is handed to Firecrawl:
// HTTP(S) only, no local names, and every resolved address public. The actual
// page fetch happens inside Firecrawl, so this is a policy gate, not a
// substitute for Firecrawl's own egress filtering.
func CheckURL(ctx context.Context, raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, errors.New("invalid URL: " + raw)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("URL must use HTTP or HTTPS")
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") {
		return nil, errors.New("local URLs are not allowed")
	}
	if address, err := netip.ParseAddr(host); err == nil {
		if !PublicIP(address) {
			return nil, ErrPrivateAddress
		}
		return parsed, nil
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, ErrPrivateAddress
	}
	for _, address := range addresses {
		if !PublicIP(address) {
			return nil, ErrPrivateAddress
		}
	}
	return parsed, nil
}

// PublicIP reports whether an address is routable on the public internet.
func PublicIP(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsValid() || address.IsUnspecified() || !address.IsGlobalUnicast() {
		return false
	}
	if address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() {
		return false
	}
	return !carrierGradeNAT.Contains(address)
}
