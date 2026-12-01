// Package content turns fetched pages and search hits into normalized URLs and
// rerank-sized passages.
package content

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// ParseURL requires an absolute URL; url.Parse alone would accept relative ones.
func ParseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid URL: %s", raw)
	}
	return u, nil
}

// NormalizeURL makes the same page compare equal across search engines:
// fragment dropped, tracking parameters dropped, query sorted, unreserved
// percent-escapes decoded, trailing slash trimmed.
func NormalizeURL(raw string) (string, error) {
	u, err := ParseURL(raw)
	if err != nil {
		return "", err
	}
	u.Fragment = ""
	query := u.Query()
	for key := range query {
		if trackingParameter(key) {
			query.Del(key)
		}
	}
	u.RawQuery = query.Encode()

	escaped := normalizeEscapes(u.EscapedPath())
	path, err := url.PathUnescape(escaped)
	if err != nil {
		return "", fmt.Errorf("invalid URL path in %s", raw)
	}
	if len(path) > 1 {
		path = strings.TrimRight(path, "/")
	}
	u.Path = path
	if canonical := (&url.URL{Path: path}).EscapedPath(); canonical != escaped {
		u.RawPath = escaped
	} else {
		u.RawPath = ""
	}
	return u.String(), nil
}

// Hostname returns the lower-case host of an absolute URL, or "" when invalid.
func Hostname(raw string) string {
	u, err := ParseURL(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// HostGroup collapses subdomains of a preferred domain onto that domain so a
// cap of two passages per source does not treat docs.example.com and
// example.com as different sources.
func HostGroup(raw string, preferred []string) string {
	host := Hostname(raw)
	for _, domain := range preferred {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return domain
		}
	}
	return host
}

// LooksLikePDF decides the tie-break between an HTML page and its PDF twin.
func LooksLikePDF(raw string) bool {
	u, err := ParseURL(raw)
	if err != nil {
		return false
	}
	path := strings.ToLower(u.Path)
	return strings.HasSuffix(path, ".pdf") || strings.Contains(path, "/pdf/")
}

func trackingParameter(key string) bool {
	switch strings.ToLower(key) {
	case "gclid", "fbclid":
		return true
	}
	lower := strings.ToLower(key)
	return strings.HasPrefix(lower, "utm_") && len(lower) > 4
}

func normalizeEscapes(path string) string {
	var b strings.Builder
	b.Grow(len(path))
	for i := 0; i < len(path); i++ {
		if path[i] == '%' && i+2 < len(path) {
			if value, err := strconv.ParseUint(path[i+1:i+3], 16, 8); err == nil {
				if character := byte(value); unreserved(character) {
					b.WriteByte(character)
				} else {
					b.WriteByte('%')
					b.WriteString(strings.ToUpper(path[i+1 : i+3]))
				}
				i += 2
				continue
			}
		}
		b.WriteByte(path[i])
	}
	return b.String()
}

func unreserved(character byte) bool {
	switch {
	case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z',
		character >= '0' && character <= '9':
		return true
	}
	return strings.IndexByte("-._~", character) >= 0
}
