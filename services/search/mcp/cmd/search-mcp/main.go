// Command search-mcp serves the search stack over MCP stdio.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"runtime"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"search-mcp/internal/config"
	"search-mcp/internal/research"
	"search-mcp/internal/tools"
	"search-mcp/internal/upstream"
)

const version = "1.2.0"

func main() {
	showVersion := flag.Bool("version", false, "print version and target platform, then exit")
	flag.Parse()
	if *showVersion {
		fmt.Printf("search-mcp %s %s/%s\n", version, runtime.GOOS, runtime.GOARCH)
		return
	}

	cfg := config.FromEnv()
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	client := upstream.NewClient(cfg.HTTPTimeout)
	searcher := upstream.NewSearcher(client, cfg.SearXNGURL, cfg.SearchInterval, cfg.SearchCacheTTL)
	firecrawl := upstream.NewFirecrawler(client, cfg.FirecrawlURL, cfg.ScrapeTimeout)
	flashrank := upstream.NewFlashRank(client, cfg.FlashRankURL)
	voyage := upstream.NewVoyage(client, cfg.VoyageURL, cfg.VoyageAPIKey, cfg.VoyageModel)

	pipeline := research.New(searcher, firecrawl, flashrank, voyage, cfg)

	server := mcp.NewServer(&mcp.Implementation{Name: "search-stack", Version: version}, nil)
	tools.Register(server, tools.Deps{
		Cfg:      cfg,
		Search:   searcher,
		Scraper:  firecrawl,
		Reranker: flashrank,
		Pipeline: pipeline,
	})

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
