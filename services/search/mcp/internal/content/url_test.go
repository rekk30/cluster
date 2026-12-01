package content_test

import (
	"testing"

	"search-mcp/internal/content"
)

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"strips fragment", "https://example.test/page#section", "https://example.test/page"},
		{"drops utm parameters any case", "https://example.test/page?utm_source=1&UTM_Medium=2&utm_CAMPAIGN=3", "https://example.test/page"},
		{"drops gclid and fbclid", "https://example.test/page?gclid=abc&FBCLID=def", "https://example.test/page"},
		{"keeps unrelated parameters", "https://example.test/page?utm_source=1&q=go&page=2", "https://example.test/page?page=2&q=go"},
		{"sorts query parameters", "https://example.test/page?b=2&a=1", "https://example.test/page?a=1&b=2"},
		{"trims trailing slash", "https://example.test/docs/", "https://example.test/docs"},
		{"keeps root slash", "https://example.test/", "https://example.test/"},
		{"decodes unreserved escapes", "https://example.test/%7Euser", "https://example.test/~user"},
		{"uppercases reserved escapes", "https://example.test/a%2fb", "https://example.test/a%2Fb"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := content.NormalizeURL(test.in)
			if err != nil {
				t.Fatalf("NormalizeURL(%q) error: %v", test.in, err)
			}
			if got != test.want {
				t.Errorf("NormalizeURL(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}

func TestNormalizeURLRejectsInvalid(t *testing.T) {
	for _, raw := range []string{"/relative/path", "example.test/x", "", "https://", "?q=1"} {
		t.Run(raw, func(t *testing.T) {
			if got, err := content.NormalizeURL(raw); err == nil {
				t.Errorf("NormalizeURL(%q) = %q, want error", raw, got)
			}
		})
	}
}

func TestParseURL(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		wantOK bool
	}{
		{"absolute http", "http://a.test/x", true},
		{"absolute https", "https://a.test/x", true},
		{"relative path", "/x", false},
		{"bare host", "a.test/x", false},
		{"scheme relative", "//a.test/x", false},
		{"empty", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			u, err := content.ParseURL(test.in)
			if test.wantOK {
				if err != nil {
					t.Fatalf("ParseURL(%q) error: %v", test.in, err)
				}
				if u.Scheme == "" || u.Host == "" {
					t.Errorf("ParseURL(%q) = %+v, want scheme and host", test.in, u)
				}
				return
			}
			if err == nil {
				t.Errorf("ParseURL(%q) = %+v, want error", test.in, u)
			}
		})
	}
}

func TestHostname(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"lowercases host", "https://Docs.Example.TEST/x", "docs.example.test"},
		{"invalid returns empty", "/relative", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := content.Hostname(test.in); got != test.want {
				t.Errorf("Hostname(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}

func TestHostGroup(t *testing.T) {
	preferred := []string{"example.com", "docs.io"}
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"collapses subdomain", "https://docs.example.com/a", "example.com"},
		{"keeps preferred domain", "https://example.com/a", "example.com"},
		{"collapses deep subdomain", "https://api.docs.io/a", "docs.io"},
		{"returns bare host otherwise", "https://other.test/a", "other.test"},
		{"does not match suffix without dot", "https://notexample.com/a", "notexample.com"},
		{"invalid returns empty", "/relative", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := content.HostGroup(test.in, preferred); got != test.want {
				t.Errorf("HostGroup(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}

func TestLooksLikePDF(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"pdf suffix", "https://a.test/file.pdf", true},
		{"pdf suffix uppercase", "https://a.test/FILE.PDF", true},
		{"pdf path segment", "https://a.test/PDF/manual", true},
		{"html page", "https://a.test/page.html", false},
		{"pdf prefix is not a segment", "https://a.test/pdfx/y", false},
		{"invalid url", "/file.pdf", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := content.LooksLikePDF(test.in); got != test.want {
				t.Errorf("LooksLikePDF(%q) = %v, want %v", test.in, got, test.want)
			}
		})
	}
}

func TestUniqueSources(t *testing.T) {
	tests := []struct {
		name      string
		sources   []content.Source
		wantURLs  []string
		wantTitle string
	}{
		{
			name: "dedupes by normalized url and keeps first",
			sources: []content.Source{
				{URL: "https://a.test/x?utm_source=1", Title: "first"},
				{URL: "https://a.test/x", Title: "second"},
			},
			wantURLs:  []string{"https://a.test/x"},
			wantTitle: "first",
		},
		{
			name: "keeps first-seen order and normalizes urls",
			sources: []content.Source{
				{URL: "https://b.test/2/", Title: "b"},
				{URL: "https://a.test/1#top", Title: "a"},
			},
			wantURLs:  []string{"https://b.test/2", "https://a.test/1"},
			wantTitle: "b",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := content.UniqueSources(test.sources)
			if len(got) != len(test.wantURLs) {
				t.Fatalf("UniqueSources returned %d sources, want %d", len(got), len(test.wantURLs))
			}
			for i, want := range test.wantURLs {
				if got[i].URL != want {
					t.Errorf("source %d URL = %q, want %q", i, got[i].URL, want)
				}
			}
			if got[0].Title != test.wantTitle {
				t.Errorf("source 0 Title = %q, want %q", got[0].Title, test.wantTitle)
			}
		})
	}
}
