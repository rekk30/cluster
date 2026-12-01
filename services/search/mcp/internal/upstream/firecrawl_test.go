package upstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestScrapeSendsFormatsAndTimeout(t *testing.T) {
	var got struct {
		URL     string   `json:"url"`
		Formats []string `json:"formats"`
		Timeout int64    `json:"timeout"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/v1/scrape" {
			t.Errorf("path = %s, want /v1/scrape", r.URL.Path)
		}
		mustDecodeJSON(t, r, &got)
		_, _ = w.Write([]byte(`{"data":{"markdown":"# Page","metadata":{"url":"https://93.184.216.34/page"}}}`))
	}))
	defer server.Close()

	const pageLimit = 2500 * time.Millisecond
	crawler := NewFirecrawler(NewClient(time.Second), server.URL, pageLimit)
	source, err := crawler.Scrape(context.Background(), "https://93.184.216.34/page")
	if err != nil {
		t.Fatalf("Scrape: %v", err)
	}

	if got.URL != "https://93.184.216.34/page" {
		t.Errorf("request url = %q", got.URL)
	}
	if len(got.Formats) != 1 || got.Formats[0] != "markdown" {
		t.Errorf("formats = %v, want [markdown]", got.Formats)
	}
	if got.Timeout != pageLimit.Milliseconds() {
		t.Errorf("timeout = %d, want %d", got.Timeout, pageLimit.Milliseconds())
	}
	if source.Markdown != "# Page" {
		t.Errorf("markdown = %q", source.Markdown)
	}
}

func TestScrapePrefersMetadataURLAndNormalizes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"markdown":"# Canonical","metadata":{
			"url":"https://Example.com/Path/?utm_source=x&b=2#frag",
			"ogUrl":"https://og.example.com/other",
			"sourceURL":"https://source.example.com/other",
			"title":"Canonical Title"}}}`))
	}))
	defer server.Close()

	crawler := NewFirecrawler(NewClient(time.Second), server.URL, time.Second)
	source, err := crawler.Scrape(context.Background(), "https://example.net/redirected")
	if err != nil {
		t.Fatalf("Scrape: %v", err)
	}

	const want = "https://Example.com/Path?b=2"
	if source.URL != want {
		t.Errorf("URL = %q, want %q", source.URL, want)
	}
	if source.Title != "Canonical Title" {
		t.Errorf("Title = %q", source.Title)
	}
	if source.Markdown != "# Canonical" {
		t.Errorf("Markdown = %q", source.Markdown)
	}
}

func TestScrapeFallsBackToRequestedURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"markdown":"# Fallback","metadata":{"title":"No Canonical"}}}`))
	}))
	defer server.Close()

	const requested = "https://example.org/page"
	crawler := NewFirecrawler(NewClient(time.Second), server.URL, time.Second)
	source, err := crawler.Scrape(context.Background(), requested)
	if err != nil {
		t.Fatalf("Scrape: %v", err)
	}
	if source.URL != requested {
		t.Errorf("URL = %q, want %q", source.URL, requested)
	}
}
