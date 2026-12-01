package upstream

import (
	"context"
	"strings"
	"time"

	"search-mcp/internal/content"
)

// Firecrawler turns a URL into Markdown through the private Firecrawl instance.
type Firecrawler struct {
	client    *Client
	base      string
	pageLimit time.Duration
}

// NewFirecrawler creates a Firecrawl client. pageLimit is the deadline Firecrawl
// applies to the page itself.
func NewFirecrawler(client *Client, baseURL string, pageLimit time.Duration) *Firecrawler {
	return &Firecrawler{client: client, base: strings.TrimRight(baseURL, "/"), pageLimit: pageLimit}
}

// Scrape returns the page Markdown and its canonical URL. A page Firecrawl
// reports as empty is still a successful scrape; callers decide what to keep.
func (f *Firecrawler) Scrape(ctx context.Context, target string) (content.Source, error) {
	request := map[string]any{
		"url":     target,
		"formats": []string{"markdown"},
		"timeout": f.pageLimit.Milliseconds(),
	}
	var payload struct {
		Data struct {
			Markdown string `json:"markdown"`
			Metadata struct {
				URL       string `json:"url"`
				OGURL     string `json:"ogUrl"`
				SourceURL string `json:"sourceURL"`
				Title     string `json:"title"`
			} `json:"metadata"`
		} `json:"data"`
	}
	if err := f.client.PostJSON(ctx, f.base+"/v1/scrape", request, &payload, nil); err != nil {
		return content.Source{}, err
	}
	canonical := firstNonEmpty(payload.Data.Metadata.URL, payload.Data.Metadata.OGURL, payload.Data.Metadata.SourceURL, target)
	if normalized, err := content.NormalizeURL(canonical); err == nil {
		canonical = normalized
	}
	return content.Source{
		URL:      canonical,
		Title:    payload.Data.Metadata.Title,
		Markdown: payload.Data.Markdown,
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
