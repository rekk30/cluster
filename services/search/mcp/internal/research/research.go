// Package research runs the citation pipeline: search, select, scrape, chunk,
// rerank, cap. Tools are thin wrappers around it.
package research

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sync/errgroup"

	"search-mcp/internal/config"
	"search-mcp/internal/content"
	"search-mcp/internal/sources"
	"search-mcp/internal/upstream"
)

// Searcher returns engine-ordered hits for one query.
type Searcher interface {
	Search(ctx context.Context, query string) ([]upstream.SearchResult, error)
}

// Scraper turns a URL into Markdown.
type Scraper interface {
	Scrape(ctx context.Context, target string) (content.Source, error)
}

// Ranker scores passages against a query.
type Ranker = upstream.Ranker

// Passage is one citation-ready extract.
type Passage struct {
	Score   float64 `json:"score"`
	URL     string  `json:"url"`
	Title   string  `json:"title"`
	Content string  `json:"content"`
}

// Link identifies a scraped source.
type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Failure is one non-fatal stage error; the result still carries what worked.
type Failure struct {
	Stage string `json:"stage"`
	Query string `json:"query,omitempty"`
	URL   string `json:"url,omitempty"`
	Error string `json:"error"`
}

// Counts describes pipeline volume for one call.
type Counts struct {
	Sources          int `json:"sources"`
	Chunks           int `json:"chunks"`
	RerankCandidates int `json:"rerank_candidates"`
}

// Result is the tool-facing answer.
type Result struct {
	Query         string    `json:"query"`
	SearchQueries []string  `json:"search_queries,omitempty"`
	Reranker      string    `json:"reranker,omitempty"`
	Counts        *Counts   `json:"counts,omitempty"`
	Sources       []Link    `json:"sources,omitempty"`
	Errors        []Failure `json:"errors"`
	Passages      []Passage `json:"passages"`
}

// Request is one research question after tool-level defaults are applied.
type Request struct {
	Query            string
	SearchQueries    []string
	PreferredDomains []string
	Limit            int
	RerankCandidates int
}

// Budget caps how much work one tool call may do.
type Budget struct {
	Searches int
	Results  int
	Sources  int
	Chunks   int
}

// Budgets for the two research tools.
var (
	DailyBudget = Budget{Searches: 4, Results: 10, Sources: 5, Chunks: 100}
	DeepBudget  = Budget{Searches: 12, Results: 15, Sources: 10, Chunks: 240}
)

// Pipeline holds the collaborators of one research run.
type Pipeline struct {
	search  Searcher
	scraper Scraper
	broad   Ranker
	precise Ranker
	cfg     config.Config
}

// New wires a pipeline. broad is FlashRank, precise is Voyage; a nil precise
// reranker is reported and the FlashRank order is kept.
func New(search Searcher, scraper Scraper, broad, precise Ranker, cfg config.Config) *Pipeline {
	return &Pipeline{search: search, scraper: scraper, broad: broad, precise: precise, cfg: cfg}
}

// Research runs the full pipeline for a question.
func (p *Pipeline) Research(ctx context.Context, request Request, budget Budget) (Result, error) {
	variants := uniqueStrings(append([]string{request.Query}, request.SearchQueries...))
	if len(variants) > budget.Searches {
		variants = variants[:budget.Searches]
	}
	result := Result{Query: request.Query, SearchQueries: variants, Errors: []Failure{}, Passages: []Passage{}}

	var candidates []sources.Candidate
	for _, variant := range variants {
		hits, err := p.search.Search(ctx, variant)
		if err != nil {
			result.Errors = append(result.Errors, Failure{Stage: "search", Query: variant, Error: err.Error()})
			continue
		}
		if len(hits) > budget.Results {
			hits = hits[:budget.Results]
		}
		for _, hit := range hits {
			candidates = append(candidates, sources.Candidate{
				Result: sources.Result{Title: hit.Title, URL: hit.URL, Content: hit.Content},
				Query:  variant,
			})
		}
	}

	selected := sources.Select(candidates, budget.Sources, request.PreferredDomains)
	urls := make([]string, 0, len(selected))
	for _, candidate := range selected {
		checked, err := upstream.CheckURL(ctx, candidate.URL)
		if err != nil {
			result.Errors = append(result.Errors, Failure{Stage: "url", URL: candidate.URL, Error: err.Error()})
			continue
		}
		urls = append(urls, checked.String())
	}

	scraped, failures := p.scrapeAll(ctx, urls)
	result.Errors = append(result.Errors, failures...)
	pages := content.UniqueSources(scraped)
	if len(pages) == 0 {
		stage := "scrape"
		if len(candidates) == 0 {
			stage = "search"
		}
		return result, Staged(stage, fmt.Errorf("Unable to extract passages from selected sources: %s", summarize(result.Errors)))
	}

	documents := p.documents(pages, variants, budget.Chunks)
	if len(documents) == 0 {
		return result, Staged("passages", errors.New("Unable to extract passages from selected sources: no Markdown content"))
	}

	ranked, reranker, errs := p.rank(ctx, request.Query, documents, request.RerankCandidates)
	result.Errors = append(result.Errors, errs...)
	result.Reranker = reranker
	result.Passages = passages(sources.CapPerSource(ranked, request.Limit, func(item upstream.Ranked) string {
		return content.HostGroup(item.URL, request.PreferredDomains)
	}))
	result.Counts = &Counts{
		Sources:          len(pages),
		Chunks:           len(documents),
		RerankCandidates: len(ranked),
	}
	return result, nil
}

// FromURLs runs the same chunk-and-rerank path over sources the caller already
// chose.
func (p *Pipeline) FromURLs(ctx context.Context, query string, urls []string, limit int) (Result, error) {
	result := Result{Query: query, Errors: []Failure{}, Passages: []Passage{}}
	checked := make([]string, 0, len(urls))
	for _, raw := range urls {
		safe, err := upstream.CheckURL(ctx, raw)
		if err != nil {
			result.Errors = append(result.Errors, Failure{Stage: "url", URL: raw, Error: err.Error()})
			continue
		}
		checked = append(checked, safe.String())
	}

	scraped, failures := p.scrapeAll(ctx, checked)
	result.Errors = append(result.Errors, failures...)
	pages := content.UniqueSources(scraped)
	if len(pages) == 0 {
		return result, Staged("scrape", errors.New("Unable to scrape any selected source"))
	}

	documents := make([]upstream.Document, 0, len(pages)*4)
	for _, page := range pages {
		for index, passage := range content.Chunk(page.Markdown, p.cfg.ChunkSize, p.cfg.ChunkOverlap) {
			documents = append(documents, upstream.Document{
				ID:      page.URL + "#" + strconv.Itoa(index),
				Title:   page.Title,
				URL:     page.URL,
				Content: passage,
			})
		}
	}
	if len(documents) == 0 {
		return result, Staged("passages", errors.New("Unable to scrape any selected source: no Markdown content"))
	}

	ranked, _, errs := p.rank(ctx, query, documents, limit)
	result.Errors = append(result.Errors, errs...)
	if len(ranked) == 0 {
		return result, Staged("rerank", errors.New("Reranker returned no passages"))
	}
	result.Sources = links(pages)
	result.Passages = passages(sources.CapPerSource(ranked, limit, func(item upstream.Ranked) string {
		return item.URL
	}))
	return result, nil
}

// rank applies FlashRank to all candidates, then Voyage to the shortlist. A
// failing stage is reported and the previous order is kept.
func (p *Pipeline) rank(ctx context.Context, query string, documents []upstream.Document, candidates int) ([]upstream.Ranked, string, []Failure) {
	var failures []Failure
	shortlist := sources.Balance(documents, min(len(documents), max(1, candidates)*3), func(document upstream.Document) string {
		return document.URL
	})

	ranked := make([]upstream.Ranked, 0, len(shortlist))
	if p.broad == nil {
		ranked = unranked(shortlist)
	} else {
		broad, err := p.broad.Rank(ctx, query, shortlist, len(shortlist))
		if err != nil {
			failures = append(failures, Failure{Stage: "flashrank-reranker", Error: err.Error()})
			ranked = unranked(shortlist)
		} else {
			ranked = broad
		}
	}

	preciseCandidates := sources.Balance(ranked, min(len(ranked), max(1, candidates)), func(item upstream.Ranked) string {
		return item.URL
	})
	reranker := "flashrank-fallback"
	if p.precise == nil {
		failures = append(failures, Failure{Stage: "voyage-reranker", Error: "voyage reranker unavailable"})
		return preciseCandidates, reranker, failures
	}

	shortlistDocuments := make([]upstream.Document, 0, len(preciseCandidates))
	for _, item := range preciseCandidates {
		shortlistDocuments = append(shortlistDocuments, upstream.Document{
			ID:      item.ID,
			Title:   item.Title,
			URL:     item.URL,
			Content: item.Text,
		})
	}
	precise, err := p.precise.Rank(ctx, query, shortlistDocuments, len(shortlistDocuments))
	if err != nil {
		failures = append(failures, Failure{Stage: "voyage-reranker", Error: err.Error()})
		return preciseCandidates, reranker, failures
	}
	return precise, "voyage-rerank-3", failures
}

// documents chunks every page, adds the section windows named in the queries,
// then interleaves sources so one page cannot fill the budget.
func (p *Pipeline) documents(pages []content.Source, variants []string, budget int) []upstream.Document {
	var documents []upstream.Document
	for _, page := range pages {
		passagesForPage := content.TargetedChunks(
			page.Markdown, variants, p.cfg.ChunkSize, p.cfg.ChunkOverlap, p.cfg.MaxDocumentChars,
		)
		for index, passage := range passagesForPage {
			documents = append(documents, upstream.Document{
				ID:      page.URL + "#" + strconv.Itoa(index),
				Title:   page.Title,
				URL:     page.URL,
				Content: passage,
			})
		}
	}
	return sources.Balance(documents, min(len(documents), budget), func(document upstream.Document) string {
		return document.URL
	})
}

// scrapeAll fetches pages concurrently and returns them in request order.
func (p *Pipeline) scrapeAll(ctx context.Context, urls []string) ([]content.Source, []Failure) {
	if len(urls) == 0 {
		return nil, nil
	}
	pages := make([]content.Source, len(urls))
	var mu sync.Mutex
	var failures []Failure

	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(max(1, p.cfg.ScrapeConcurrency))
	for index, target := range urls {
		index, target := index, target
		group.Go(func() error {
			page, err := p.scraper.Scrape(groupCtx, target)
			if err != nil {
				mu.Lock()
				failures = append(failures, Failure{Stage: "scrape", URL: target, Error: err.Error()})
				mu.Unlock()
				return nil
			}
			pages[index] = page
			return nil
		})
	}
	_ = group.Wait()

	kept := make([]content.Source, 0, len(pages))
	for _, page := range pages {
		if page.Markdown != "" || page.URL != "" {
			kept = append(kept, page)
		}
	}
	sort.Slice(failures, func(left, right int) bool { return failures[left].URL < failures[right].URL })
	return kept, failures
}

func unranked(documents []upstream.Document) []upstream.Ranked {
	ranked := make([]upstream.Ranked, 0, len(documents))
	for _, document := range documents {
		ranked = append(ranked, upstream.Ranked{
			ID:    document.ID,
			Text:  document.Content,
			Title: document.Title,
			URL:   document.URL,
		})
	}
	return ranked
}

func passages(ranked []upstream.Ranked) []Passage {
	result := make([]Passage, 0, len(ranked))
	for _, item := range ranked {
		result = append(result, Passage{Score: item.Score, URL: item.URL, Title: item.Title, Content: item.Text})
	}
	return result
}

func links(pages []content.Source) []Link {
	result := make([]Link, 0, len(pages))
	for _, page := range pages {
		result = append(result, Link{Title: page.Title, URL: page.URL})
	}
	return result
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		unique = append(unique, value)
	}
	return unique
}

func summarize(failures []Failure) string {
	if len(failures) == 0 {
		return "no candidate sources"
	}
	parts := make([]string, 0, len(failures))
	for _, failure := range failures {
		target := failure.URL
		if target == "" {
			target = failure.Query
		}
		parts = append(parts, target+": "+failure.Error)
	}
	return strings.Join(parts, "; ")
}
