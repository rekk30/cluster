// Package config holds every tunable of the search MCP server in one place.
package config

import (
	"os"
	"time"
)

// Config is built once from the environment and passed explicitly; no package
// globals, so tests can construct their own.
type Config struct {
	SearXNGURL   string
	FirecrawlURL string
	FlashRankURL string
	VoyageURL    string
	VoyageAPIKey string
	VoyageModel  string

	// ToolDeadline bounds one whole tool call, below the proxy SDK's default
	// 60-second request deadline.
	ToolDeadline time.Duration
	// HTTPTimeout bounds one upstream request; the remaining tool budget wins
	// when it is shorter.
	HTTPTimeout time.Duration
	// ScrapeTimeout is the deadline Firecrawl itself applies to a page.
	ScrapeTimeout time.Duration
	// SearchInterval spaces SearXNG requests to stay inside engine rate limits.
	SearchInterval time.Duration
	// SearchCacheTTL reuses a query's results for repeated tool calls.
	SearchCacheTTL time.Duration
	// ScrapeConcurrency bounds parallel Firecrawl calls.
	ScrapeConcurrency int

	ChunkSize        int
	ChunkOverlap     int
	MaxDocumentChars int
}

// FromEnv reads the same environment variables the Node server used, so no
// deployment configuration changes with the rewrite.
func FromEnv() Config {
	return Config{
		SearXNGURL:        env("SEARXNG_URL", "http://100.100.1.52:18083"),
		FirecrawlURL:      env("FIRECRAWL_URL", "https://firecrawl.private.2kb.zip"),
		FlashRankURL:      env("RERANK_URL", "http://100.100.1.52:18084"),
		VoyageURL:         env("VOYAGE_RERANK_URL", "https://api.voyageai.com/v1/rerank"),
		VoyageAPIKey:      os.Getenv("VOYAGE_API_KEY"),
		VoyageModel:       env("VOYAGE_RERANK_MODEL", "rerank-3"),
		ToolDeadline:      50 * time.Second,
		HTTPTimeout:       20 * time.Second,
		ScrapeTimeout:     15 * time.Second,
		SearchInterval:    2 * time.Second,
		SearchCacheTTL:    5 * time.Minute,
		ScrapeConcurrency: 3,
		ChunkSize:         1_800,
		ChunkOverlap:      250,
		MaxDocumentChars:  50_000,
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
