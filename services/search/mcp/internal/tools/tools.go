// Package tools registers the MCP tools; handlers stay thin and delegate to the
// pipeline.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"search-mcp/internal/config"
	"search-mcp/internal/research"
	"search-mcp/internal/upstream"
)

// Deps are the collaborators the tools need.
type Deps struct {
	Cfg      config.Config
	Search   research.Searcher
	Scraper  research.Scraper
	Reranker *upstream.FlashRank
	Pipeline *research.Pipeline
}

type service struct {
	deps Deps
}

// Register adds all tools and binds each call to the configured deadline.
func Register(server *mcp.Server, deps Deps) {
	s := &service{deps: deps}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "search_web",
		Description: "Search public web through private SearXNG. Raw engine order is preserved because it retains source authority better than the configured MiniLM reranker for documentation queries.",
		InputSchema: json.RawMessage(searchWebSchema),
	}, withDeadline(deps.Cfg, s.searchWeb))

	mcp.AddTool(server, &mcp.Tool{
		Name:        "rerank_documents",
		Description: "Rerank already-selected webpage chunks by semantic relevance with FlashRank. Use after scrape_web, not to reorder search-engine result pages.",
		InputSchema: json.RawMessage(rerankDocumentsSchema),
	}, withDeadline(deps.Cfg, s.rerankDocuments))

	mcp.AddTool(server, &mcp.Tool{
		Name:        "research_sources",
		Description: "Scrape 1-5 authoritative URLs selected from search_web, split their Markdown, then rerank passages for a question. Use this for cited answers instead of sending whole pages to the model.",
		InputSchema: json.RawMessage(researchSourcesSchema),
	}, withDeadline(deps.Cfg, s.researchSources))

	mcp.AddTool(server, &mcp.Tool{
		Name:        "research_daily",
		Description: "Daily web research. Before calling, create 2-4 distinct search_queries that cover user question. Searches them, prefers authoritative domains, scrapes selected sources, FlashRank-ranks all chunks, then Voyage rerank-3 reranks top candidates. Use returned passages as citations; do not claim more than evidence supports.",
		InputSchema: json.RawMessage(researchDailySchema),
	}, withDeadline(deps.Cfg, s.researchDaily))

	mcp.AddTool(server, &mcp.Tool{
		Name:        "research_deep",
		Description: "Deep, slower web research. Runs up to 12 total searches from query plus up to 11 search_queries covering definitions, implementation details, counterarguments, and primary sources. Add preferred_domains when official documentation or institutions are known. Inspect evidence after call; if a material gap or contradiction remains, issue one focused follow-up call rather than guessing. Returns citation-ready passages only.",
		InputSchema: json.RawMessage(researchDeepSchema),
	}, withDeadline(deps.Cfg, s.researchDeep))

	mcp.AddTool(server, &mcp.Tool{
		Name:        "scrape_web",
		Description: "Scrape a public webpage through private Firecrawl and return Markdown. Use after search_web for sources worth reading.",
		InputSchema: json.RawMessage(scrapeWebSchema),
	}, withDeadline(deps.Cfg, s.scrapeWeb))
}

type searchWebInput struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

type searchWebOutput struct {
	Query   string      `json:"query"`
	Results []searchHit `json:"results"`
}

type searchHit struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

func (s *service) searchWeb(ctx context.Context, _ *mcp.CallToolRequest, input searchWebInput) (*mcp.CallToolResult, searchWebOutput, error) {
	hits, err := s.deps.Search.Search(ctx, input.Query)
	if err != nil {
		return failure(err), searchWebOutput{}, nil
	}
	limit := clamp(input.Limit, 1, 10, 10)
	output := searchWebOutput{Query: input.Query, Results: []searchHit{}}
	for _, hit := range hits {
		if len(output.Results) == limit {
			break
		}
		if hit.URL == "" {
			continue
		}
		output.Results = append(output.Results, searchHit{Title: hit.Title, URL: hit.URL, Snippet: hit.Content})
	}
	return nil, output, nil
}

type rerankDocumentsInput struct {
	Query     string           `json:"query"`
	Documents []rerankDocument `json:"documents"`
	Limit     int              `json:"limit"`
}

type rerankDocument struct {
	ID      string `json:"id,omitempty"`
	Title   string `json:"title,omitempty"`
	URL     string `json:"url,omitempty"`
	Content string `json:"content"`
}

func (s *service) rerankDocuments(ctx context.Context, _ *mcp.CallToolRequest, input rerankDocumentsInput) (*mcp.CallToolResult, upstream.FlashRankResponse, error) {
	documents := make([]upstream.Document, 0, len(input.Documents))
	for _, document := range input.Documents {
		documents = append(documents, upstream.Document{
			ID:      document.ID,
			Title:   document.Title,
			URL:     document.URL,
			Content: document.Content,
		})
	}
	ranked, err := s.deps.Reranker.Rerank(ctx, input.Query, documents, clamp(input.Limit, 1, 20, 5))
	if err != nil {
		return failure(err), upstream.FlashRankResponse{}, nil
	}
	return nil, ranked, nil
}

type researchSourcesInput struct {
	Query string   `json:"query"`
	URLs  []string `json:"urls"`
	Limit int      `json:"limit"`
}

func (s *service) researchSources(ctx context.Context, _ *mcp.CallToolRequest, input researchSourcesInput) (*mcp.CallToolResult, research.Result, error) {
	result, err := s.deps.Pipeline.FromURLs(ctx, input.Query, input.URLs, clamp(input.Limit, 1, 12, 8))
	if err != nil {
		return failure(err), research.Result{}, nil
	}
	return nil, result, nil
}

type researchDailyInput struct {
	Query            string   `json:"query"`
	SearchQueries    []string `json:"search_queries"`
	PreferredDomains []string `json:"preferred_domains"`
	Limit            int      `json:"limit"`
	RerankCandidates int      `json:"rerank_candidates"`
}

func (s *service) researchDaily(ctx context.Context, _ *mcp.CallToolRequest, input researchDailyInput) (*mcp.CallToolResult, research.Result, error) {
	request := research.Request{
		Query:            input.Query,
		SearchQueries:    input.SearchQueries,
		PreferredDomains: lowercase(input.PreferredDomains),
		Limit:            clamp(input.Limit, 1, 8, 6),
		RerankCandidates: clamp(input.RerankCandidates, 3, 12, 8),
	}
	result, err := s.deps.Pipeline.Research(ctx, request, research.DailyBudget)
	if err != nil {
		return failure(err), research.Result{}, nil
	}
	return nil, result, nil
}

type researchDeepInput struct {
	Query            string   `json:"query"`
	SearchQueries    []string `json:"search_queries"`
	PreferredDomains []string `json:"preferred_domains"`
	Limit            int      `json:"limit"`
	RerankCandidates int      `json:"rerank_candidates"`
}

func (s *service) researchDeep(ctx context.Context, _ *mcp.CallToolRequest, input researchDeepInput) (*mcp.CallToolResult, research.Result, error) {
	request := research.Request{
		Query:            input.Query,
		SearchQueries:    input.SearchQueries,
		PreferredDomains: lowercase(input.PreferredDomains),
		Limit:            clamp(input.Limit, 1, 12, 10),
		RerankCandidates: clamp(input.RerankCandidates, 5, 12, 12),
	}
	result, err := s.deps.Pipeline.Research(ctx, request, research.DeepBudget)
	if err != nil {
		return failure(err), research.Result{}, nil
	}
	return nil, result, nil
}

type scrapeWebInput struct {
	URL      string `json:"url"`
	MaxChars int    `json:"max_chars"`
}

type scrapeWebOutput struct {
	URL      string `json:"url"`
	Title    string `json:"title"`
	Markdown string `json:"markdown"`
}

func (s *service) scrapeWeb(ctx context.Context, _ *mcp.CallToolRequest, input scrapeWebInput) (*mcp.CallToolResult, scrapeWebOutput, error) {
	safe, err := upstream.CheckURL(ctx, input.URL)
	if err != nil {
		return failure(research.Staged("url", err)), scrapeWebOutput{}, nil
	}
	page, err := s.deps.Scraper.Scrape(ctx, safe.String())
	if err != nil {
		return failure(research.Staged("scrape", err)), scrapeWebOutput{}, nil
	}
	return nil, scrapeWebOutput{
		URL:      page.URL,
		Title:    page.Title,
		Markdown: truncate(page.Markdown, clamp(input.MaxChars, 1_000, 100_000, 20_000)),
	}, nil
}

// withDeadline bounds one whole tool call; the request context still cancels
// when the client disconnects.
func withDeadline[In, Out any](cfg config.Config, handler mcp.ToolHandlerFor[In, Out]) mcp.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, request *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		ctx, cancel := context.WithTimeout(ctx, cfg.ToolDeadline)
		defer cancel()
		return handler(ctx, request, input)
	}
}

type failureBody struct {
	Error   string `json:"error"`
	Stage   string `json:"stage,omitempty"`
	Message string `json:"message"`
}

// failure renders a tool error with the same JSON envelope the Node server
// used: a stable code, the failing stage, and a message that never includes a
// response body.
func failure(err error) *mcp.CallToolResult {
	code := "SEARCH_UPSTREAM_ERROR"
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		code = "SEARCH_DEADLINE_EXCEEDED"
	}
	encoded, _ := json.MarshalIndent(failureBody{
		Error:   code,
		Stage:   research.StageOf(err),
		Message: err.Error(),
	}, "", "  ")
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}},
	}
}

func clamp(value, low, high, fallback int) int {
	if value == 0 {
		return fallback
	}
	return max(low, min(high, value))
}

func lowercase(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, strings.ToLower(value))
	}
	return result
}

// truncate cuts at max bytes without splitting a UTF-8 sequence.
func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}
