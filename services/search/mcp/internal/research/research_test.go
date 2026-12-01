package research

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"search-mcp/internal/config"
	"search-mcp/internal/content"
	"search-mcp/internal/upstream"
)

// Fixtures use documentation-range public IP literals so CheckURL never needs a
// DNS lookup and the tests stay offline.
const (
	urlA = "https://93.184.216.34/page-a"
	urlB = "https://93.184.216.35/page-b"
	urlC = "https://93.184.216.36/page-c"
)

func testConfig() config.Config {
	return config.Config{
		ToolDeadline:      5 * time.Second,
		HTTPTimeout:       time.Second,
		ScrapeConcurrency: 2,
		ChunkSize:         300,
		ChunkOverlap:      40,
		MaxDocumentChars:  20_000,
	}
}

// markdown builds a page with roughly one chunk per section.
func markdown(name string, sections int) string {
	var builder strings.Builder
	for index := 0; index < sections; index++ {
		fmt.Fprintf(&builder, "## %s section %d\n\n", name, index)
		fmt.Fprintf(&builder, "Paragraph %d of %s explains the topic in enough detail to fill a chunk. ", index, name)
		builder.WriteString(strings.Repeat("Detail sentence. ", 8))
		builder.WriteString("\n\n")
	}
	return builder.String()
}

type fakeSearcher struct {
	mu     sync.Mutex
	hits   map[string][]upstream.SearchResult
	errors map[string]error
	calls  []string
}

func newFakeSearcher() *fakeSearcher {
	return &fakeSearcher{hits: map[string][]upstream.SearchResult{}, errors: map[string]error{}}
}

func (f *fakeSearcher) Search(_ context.Context, query string) ([]upstream.SearchResult, error) {
	f.mu.Lock()
	f.calls = append(f.calls, query)
	f.mu.Unlock()
	if err := f.errors[query]; err != nil {
		return nil, err
	}
	return f.hits[query], nil
}

func (f *fakeSearcher) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type fakeScraper struct {
	mu     sync.Mutex
	pages  map[string]content.Source
	errors map[string]error
	seen   []string
}

func newFakeScraper() *fakeScraper {
	return &fakeScraper{pages: map[string]content.Source{}, errors: map[string]error{}}
}

func (f *fakeScraper) Scrape(_ context.Context, target string) (content.Source, error) {
	f.mu.Lock()
	f.seen = append(f.seen, target)
	f.mu.Unlock()
	if err := f.errors[target]; err != nil {
		return content.Source{}, err
	}
	page, ok := f.pages[target]
	if !ok {
		return content.Source{}, fmt.Errorf("no fixture for %s", target)
	}
	return page, nil
}

func (f *fakeScraper) scraped() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.seen...)
}

// fakeRanker preserves the incoming order unless prefer names a URL prefix that
// must be sorted first, which makes per-source caps observable.
type fakeRanker struct {
	err    error
	empty  bool
	prefer string
	base   float64
	mu     sync.Mutex
	calls  int
	seen   int
}

func (f *fakeRanker) Rank(_ context.Context, _ string, documents []upstream.Document, limit int) ([]upstream.Ranked, error) {
	f.mu.Lock()
	f.calls++
	f.seen += len(documents)
	f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	if f.empty {
		return nil, nil
	}
	ordered := append([]upstream.Document(nil), documents...)
	if f.prefer != "" {
		first := make([]upstream.Document, 0, len(ordered))
		rest := make([]upstream.Document, 0, len(ordered))
		for _, document := range ordered {
			if strings.HasPrefix(document.URL, f.prefer) {
				first = append(first, document)
			} else {
				rest = append(rest, document)
			}
		}
		ordered = append(first, rest...)
	}
	if limit > 0 && limit < len(ordered) {
		ordered = ordered[:limit]
	}
	ranked := make([]upstream.Ranked, 0, len(ordered))
	for index, document := range ordered {
		ranked = append(ranked, upstream.Ranked{
			ID:    document.ID,
			Text:  document.Content,
			Title: document.Title,
			URL:   document.URL,
			Score: f.base - float64(index)*0.001,
		})
	}
	return ranked, nil
}

func failuresByStage(result Result) map[string]int {
	counts := make(map[string]int, len(result.Errors))
	for _, failure := range result.Errors {
		counts[failure.Stage]++
	}
	return counts
}

func scrape(t *testing.T, targets ...string) *fakeScraper {
	t.Helper()
	scraper := newFakeScraper()
	for index, target := range targets {
		scraper.pages[target] = content.Source{
			URL:      target,
			Title:    fmt.Sprintf("Page %d", index),
			Markdown: markdown(fmt.Sprintf("page%d", index), 8),
		}
	}
	return scraper
}

func TestResearchHappyPath(t *testing.T) {
	searcher := newFakeSearcher()
	searcher.hits["go generics"] = []upstream.SearchResult{
		{Title: "Page 0", URL: urlA, Content: "generics snippet a"},
		{Title: "Page 1", URL: urlB, Content: "generics snippet b"},
	}
	searcher.hits["go type parameters"] = []upstream.SearchResult{
		{Title: "Page 2", URL: urlC, Content: "type parameters snippet"},
	}
	scraper := scrape(t, urlA, urlB, urlC)
	broad := &fakeRanker{base: 0.1}
	precise := &fakeRanker{base: 0.9}
	pipeline := New(searcher, scraper, broad, precise, testConfig())

	request := Request{
		Query:            "go generics",
		SearchQueries:    []string{"go type parameters"},
		Limit:            4,
		RerankCandidates: 6,
	}
	result, err := pipeline.Research(context.Background(), request, DailyBudget)
	if err != nil {
		t.Fatalf("Research: %v", err)
	}

	if result.Query != request.Query {
		t.Errorf("Query = %q, want %q", result.Query, request.Query)
	}
	wantQueries := []string{"go generics", "go type parameters"}
	if len(result.SearchQueries) != len(wantQueries) {
		t.Fatalf("SearchQueries = %v, want %v", result.SearchQueries, wantQueries)
	}
	for index, want := range wantQueries {
		if result.SearchQueries[index] != want {
			t.Fatalf("SearchQueries = %v, want %v", result.SearchQueries, wantQueries)
		}
	}
	if result.Reranker != "voyage-rerank-3" {
		t.Errorf("Reranker = %q, want voyage-rerank-3", result.Reranker)
	}
	if len(result.Errors) != 0 {
		t.Errorf("Errors = %v, want none", result.Errors)
	}
	if result.Counts == nil {
		t.Fatal("Counts is nil")
	}
	if got := result.Counts.Sources; got != 3 {
		t.Errorf("Counts.Sources = %d, want 3", got)
	}
	if result.Counts.Chunks <= 0 {
		t.Errorf("Counts.Chunks = %d, want > 0", result.Counts.Chunks)
	}
	if result.Counts.RerankCandidates <= 0 || result.Counts.RerankCandidates > result.Counts.Chunks {
		t.Errorf("Counts.RerankCandidates = %d, want 0 < n <= %d", result.Counts.RerankCandidates, result.Counts.Chunks)
	}
	if len(result.Passages) == 0 {
		t.Fatal("Passages is empty")
	}
	if len(result.Passages) > request.Limit {
		t.Errorf("len(Passages) = %d, want <= %d", len(result.Passages), request.Limit)
	}
	known := map[string]bool{urlA: true, urlB: true, urlC: true}
	for index, passage := range result.Passages {
		if passage.URL == "" || passage.Title == "" || passage.Content == "" {
			t.Errorf("Passages[%d] = %+v, want url, title and content", index, passage)
		}
		if !known[passage.URL] {
			t.Errorf("Passages[%d].URL = %q, want one of the scraped pages", index, passage.URL)
		}
		// Scores above the broad ranker's range prove the precise order won.
		if passage.Score <= 0.5 {
			t.Errorf("Passages[%d].Score = %v, want a precise reranker score", index, passage.Score)
		}
	}
	if broad.calls != 1 || precise.calls != 1 {
		t.Errorf("ranker calls = broad %d, precise %d, want 1 each", broad.calls, precise.calls)
	}
}

func TestResearchPerSourceCap(t *testing.T) {
	searcher := newFakeSearcher()
	searcher.hits["chunking"] = []upstream.SearchResult{
		{Title: "Long page", URL: urlA, Content: "chunking"},
		{Title: "Short page", URL: urlB, Content: "chunking"},
	}
	scraper := newFakeScraper()
	scraper.pages[urlA] = content.Source{URL: urlA, Title: "Long page", Markdown: markdown("long", 30)}
	scraper.pages[urlB] = content.Source{URL: urlB, Title: "Short page", Markdown: markdown("short", 3)}

	// The precise ranker puts every long-page candidate first, so only the
	// per-source cap can keep the result balanced.
	precise := &fakeRanker{base: 0.9, prefer: urlA}
	pipeline := New(searcher, scraper, &fakeRanker{base: 0.1}, precise, testConfig())

	const limit = 4
	result, err := pipeline.Research(context.Background(), Request{
		Query: "chunking", Limit: limit, RerankCandidates: 8,
	}, DailyBudget)
	if err != nil {
		t.Fatalf("Research: %v", err)
	}
	if len(result.Passages) != limit {
		t.Fatalf("len(Passages) = %d, want %d", len(result.Passages), limit)
	}
	perSource := make(map[string]int, 2)
	for _, passage := range result.Passages {
		perSource[passage.URL]++
	}
	if got := perSource[urlA]; got > 2 {
		t.Errorf("passages from %s = %d, want <= 2 (ceil(4/2 sources))", urlA, got)
	}
}

func TestResearchFlashRankFailure(t *testing.T) {
	searcher := newFakeSearcher()
	searcher.hits["q"] = []upstream.SearchResult{
		{Title: "Page 0", URL: urlA, Content: "q"},
		{Title: "Page 1", URL: urlB, Content: "q"},
	}
	scraper := scrape(t, urlA, urlB)

	t.Run("voyage unavailable too", func(t *testing.T) {
		pipeline := New(searcher, scraper, &fakeRanker{err: errors.New("flashrank down")}, nil, testConfig())
		result, err := pipeline.Research(context.Background(), Request{
			Query: "q", Limit: 3, RerankCandidates: 4,
		}, DailyBudget)
		if err != nil {
			t.Fatalf("Research: %v", err)
		}
		stages := failuresByStage(result)
		if stages["flashrank-reranker"] != 1 {
			t.Errorf("failures = %v, want one flashrank-reranker failure", result.Errors)
		}
		if stages["voyage-reranker"] != 1 {
			t.Errorf("failures = %v, want one voyage-reranker failure", result.Errors)
		}
		if result.Reranker != "flashrank-fallback" {
			t.Errorf("Reranker = %q, want flashrank-fallback", result.Reranker)
		}
		if len(result.Passages) == 0 {
			t.Error("Passages is empty, want pre-ranked passages after a broad reranker failure")
		}
	})

	// With Voyage healthy the ordering is Voyage's, so the label names it even
	// though the FlashRank failure is still reported.
	t.Run("voyage healthy", func(t *testing.T) {
		pipeline := New(searcher, scraper, &fakeRanker{err: errors.New("flashrank down")}, &fakeRanker{base: 0.9}, testConfig())
		result, err := pipeline.Research(context.Background(), Request{
			Query: "q", Limit: 3, RerankCandidates: 4,
		}, DailyBudget)
		if err != nil {
			t.Fatalf("Research: %v", err)
		}
		if failuresByStage(result)["flashrank-reranker"] != 1 {
			t.Errorf("failures = %v, want one flashrank-reranker failure", result.Errors)
		}
		if len(result.Passages) == 0 {
			t.Error("Passages is empty, want passages from the fallback order")
		}
		if result.Reranker != "voyage-rerank-3" {
			t.Errorf("Reranker = %q, want voyage-rerank-3 when Voyage succeeded", result.Reranker)
		}
	})
}

func TestResearchVoyageFailure(t *testing.T) {
	searcher := newFakeSearcher()
	searcher.hits["q"] = []upstream.SearchResult{
		{Title: "Page 0", URL: urlA, Content: "q"},
		{Title: "Page 1", URL: urlB, Content: "q"},
	}
	scraper := scrape(t, urlA, urlB)

	for name, precise := range map[string]Ranker{
		"failing ranker": &fakeRanker{err: errors.New("voyage 502")},
		"nil ranker":     nil,
	} {
		t.Run(name, func(t *testing.T) {
			pipeline := New(searcher, scraper, &fakeRanker{base: 0.1}, precise, testConfig())
			result, err := pipeline.Research(context.Background(), Request{
				Query: "q", Limit: 3, RerankCandidates: 4,
			}, DailyBudget)
			if err != nil {
				t.Fatalf("Research: %v", err)
			}
			if failuresByStage(result)["voyage-reranker"] != 1 {
				t.Errorf("failures = %v, want one voyage-reranker failure", result.Errors)
			}
			if result.Reranker != "flashrank-fallback" {
				t.Errorf("Reranker = %q, want flashrank-fallback", result.Reranker)
			}
			if len(result.Passages) == 0 {
				t.Fatal("Passages is empty, want FlashRank-ordered passages")
			}
		})
	}
}

func TestResearchSearchVariantFailure(t *testing.T) {
	searcher := newFakeSearcher()
	searcher.hits["good query"] = []upstream.SearchResult{{Title: "Page 0", URL: urlA, Content: "good query"}}
	searcher.errors["bad query"] = errors.New("searxng unavailable")
	scraper := scrape(t, urlA)
	pipeline := New(searcher, scraper, &fakeRanker{base: 0.1}, &fakeRanker{base: 0.9}, testConfig())

	result, err := pipeline.Research(context.Background(), Request{
		Query:            "good query",
		SearchQueries:    []string{"bad query"},
		Limit:            3,
		RerankCandidates: 4,
	}, DailyBudget)
	if err != nil {
		t.Fatalf("Research: %v", err)
	}
	failures := failuresByStage(result)
	if failures["search"] != 1 {
		t.Fatalf("failures = %v, want one search failure", result.Errors)
	}
	found := false
	for _, failure := range result.Errors {
		if failure.Stage == "search" && failure.Query == "bad query" {
			found = true
		}
	}
	if !found {
		t.Errorf("failures = %v, want the bad query named", result.Errors)
	}
	if len(result.Passages) == 0 {
		t.Fatal("Passages is empty, want hits from the working variant")
	}
	for _, passage := range result.Passages {
		if passage.URL != urlA {
			t.Errorf("passage URL = %q, want %q", passage.URL, urlA)
		}
	}
	if got := searcher.callCount(); got != 2 {
		t.Errorf("search calls = %d, want 2", got)
	}
}

func TestResearchEverySearchFails(t *testing.T) {
	searcher := newFakeSearcher()
	searcher.errors["q"] = errors.New("searxng down")
	searcher.errors["q2"] = errors.New("searxng down")
	scraper := scrape(t, urlA)
	pipeline := New(searcher, scraper, &fakeRanker{}, &fakeRanker{}, testConfig())

	result, err := pipeline.Research(context.Background(), Request{
		Query: "q", SearchQueries: []string{"q2"}, Limit: 3, RerankCandidates: 3,
	}, DailyBudget)
	if err == nil {
		t.Fatalf("Research error = nil, want an error; result = %+v", result)
	}
	if failures := failuresByStage(result); failures["search"] != 2 {
		t.Errorf("failures = %v, want two search failures", result.Errors)
	}
	if len(scraper.scraped()) != 0 {
		t.Errorf("scraper called for %v, want no scrape without candidates", scraper.scraped())
	}
}

func TestResearchEveryScrapeFails(t *testing.T) {
	searcher := newFakeSearcher()
	searcher.hits["q"] = []upstream.SearchResult{
		{Title: "Page 0", URL: urlA, Content: "q"},
		{Title: "Page 1", URL: urlB, Content: "q"},
	}
	scraper := newFakeScraper()
	scraper.errors[urlA] = errors.New("firecrawl 500")
	scraper.errors[urlB] = errors.New("firecrawl 500")
	pipeline := New(searcher, scraper, &fakeRanker{}, &fakeRanker{}, testConfig())

	result, err := pipeline.Research(context.Background(), Request{Query: "q", Limit: 3, RerankCandidates: 3}, DailyBudget)
	if err == nil {
		t.Fatalf("Research error = nil, want an error; result = %+v", result)
	}
	if got := StageOf(err); got != "scrape" {
		t.Errorf("StageOf(err) = %q, want scrape", got)
	}
	if failures := failuresByStage(result); failures["scrape"] != 2 {
		t.Errorf("failures = %v, want two scrape failures", result.Errors)
	}
}

func TestResearchPartialScrapeFailure(t *testing.T) {
	searcher := newFakeSearcher()
	// Hits arrive in reverse URL order so the recorded failures prove sorting.
	searcher.hits["q"] = []upstream.SearchResult{
		{Title: "Page 2", URL: urlC, Content: "q"},
		{Title: "Page 1", URL: urlB, Content: "q"},
		{Title: "Page 0", URL: urlA, Content: "q"},
	}
	scraper := scrape(t, urlA)
	scraper.errors[urlB] = errors.New("firecrawl 500")
	scraper.errors[urlC] = errors.New("timeout")
	pipeline := New(searcher, scraper, &fakeRanker{base: 0.1}, &fakeRanker{base: 0.9}, testConfig())

	result, err := pipeline.Research(context.Background(), Request{Query: "q", Limit: 3, RerankCandidates: 4}, DailyBudget)
	if err != nil {
		t.Fatalf("Research: %v", err)
	}
	if len(result.Errors) != 2 {
		t.Fatalf("Errors = %v, want two scrape failures", result.Errors)
	}
	if result.Errors[0].URL != urlB || result.Errors[1].URL != urlC {
		t.Errorf("failure order = %q, %q; want %q, %q", result.Errors[0].URL, result.Errors[1].URL, urlB, urlC)
	}
	for _, failure := range result.Errors {
		if failure.Stage != "scrape" {
			t.Errorf("failure stage = %q, want scrape", failure.Stage)
		}
	}
	if len(result.Passages) == 0 {
		t.Fatal("Passages is empty, want passages from the page that scraped")
	}
	for _, passage := range result.Passages {
		if passage.URL != urlA {
			t.Errorf("passage URL = %q, want %q", passage.URL, urlA)
		}
	}
	if got := result.Counts.Sources; got != 1 {
		t.Errorf("Counts.Sources = %d, want 1", got)
	}
}

func TestResearchRejectsPrivateURL(t *testing.T) {
	const private = "http://127.0.0.1/x"
	searcher := newFakeSearcher()
	searcher.hits["q"] = []upstream.SearchResult{
		{Title: "Internal", URL: private, Content: "q"},
		{Title: "Page 0", URL: urlA, Content: "q"},
	}
	scraper := scrape(t, urlA)
	pipeline := New(searcher, scraper, &fakeRanker{base: 0.1}, &fakeRanker{base: 0.9}, testConfig())

	result, err := pipeline.Research(context.Background(), Request{Query: "q", Limit: 3, RerankCandidates: 4}, DailyBudget)
	if err != nil {
		t.Fatalf("Research: %v", err)
	}
	var found bool
	for _, failure := range result.Errors {
		if failure.Stage == "url" && strings.HasPrefix(failure.URL, private) {
			found = true
		}
	}
	if !found {
		t.Fatalf("failures = %v, want a url failure for %s", result.Errors, private)
	}
	for _, target := range scraper.scraped() {
		if strings.Contains(target, "127.0.0.1") {
			t.Errorf("scraper fetched private URL %q", target)
		}
	}
	if len(result.Passages) == 0 {
		t.Fatal("Passages is empty, want passages from the public page")
	}
	for _, passage := range result.Passages {
		if passage.URL != urlA {
			t.Errorf("passage URL = %q, want %q", passage.URL, urlA)
		}
	}
}

type blockingSearcher struct{}

func (blockingSearcher) Search(ctx context.Context, _ string) ([]upstream.SearchResult, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestResearchContextCancellation(t *testing.T) {
	pipeline := New(blockingSearcher{}, newFakeScraper(), &fakeRanker{}, &fakeRanker{}, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()

	started := time.Now()
	result, err := pipeline.Research(ctx, Request{Query: "slow", Limit: 3, RerankCandidates: 3}, DailyBudget)
	elapsed := time.Since(started)

	if err == nil {
		t.Fatalf("Research error = nil, want an error after cancellation; result = %+v", result)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("Research took %v, want prompt return after cancellation", elapsed)
	}
	if failures := failuresByStage(result); failures["search"] != 1 {
		t.Errorf("failures = %v, want one search failure", result.Errors)
	}
}

func TestFromURLs(t *testing.T) {
	scraper := newFakeScraper()
	scraper.pages[urlA] = content.Source{URL: urlA, Title: "Page 0", Markdown: markdown("a", 12)}
	scraper.pages[urlB] = content.Source{URL: urlB, Title: "Page 1", Markdown: markdown("b", 8)}
	pipeline := New(newFakeSearcher(), scraper, &fakeRanker{base: 0.1}, &fakeRanker{base: 0.9}, testConfig())

	const limit = 8
	result, err := pipeline.FromURLs(context.Background(), "q", []string{urlA, urlB}, limit)
	if err != nil {
		t.Fatalf("FromURLs: %v", err)
	}
	if len(result.Sources) != 2 {
		t.Fatalf("Sources = %+v, want two", result.Sources)
	}
	seen := make(map[string]bool, 2)
	for _, source := range result.Sources {
		if source.URL == "" || source.Title == "" {
			t.Errorf("Source = %+v, want url and title", source)
		}
		seen[source.URL] = true
	}
	if !seen[urlA] || !seen[urlB] {
		t.Errorf("Sources = %+v, want %s and %s", result.Sources, urlA, urlB)
	}
	if len(result.Passages) == 0 {
		t.Fatal("Passages is empty")
	}
	if len(result.Passages) > limit {
		t.Errorf("len(Passages) = %d, want <= %d", len(result.Passages), limit)
	}
	perSource := make(map[string]int, 2)
	for _, passage := range result.Passages {
		perSource[passage.URL]++
	}
	if got := perSource[urlA]; got > 4 {
		t.Errorf("passages from %s = %d, want <= 4 (ceil(8/2 sources))", urlA, got)
	}
}

func TestFromURLsAllScrapesFail(t *testing.T) {
	scraper := newFakeScraper()
	scraper.errors[urlA] = errors.New("firecrawl 500")
	pipeline := New(newFakeSearcher(), scraper, &fakeRanker{}, &fakeRanker{}, testConfig())

	result, err := pipeline.FromURLs(context.Background(), "q", []string{urlA}, 4)
	if err == nil {
		t.Fatalf("FromURLs error = nil, want an error; result = %+v", result)
	}
	if got := StageOf(err); got != "scrape" {
		t.Errorf("StageOf(err) = %q, want scrape", got)
	}
}

func TestFromURLsRerankError(t *testing.T) {
	scraper := scrape(t, urlA)
	// An empty broad result plus a failing precise ranker leaves nothing to
	// return, so the rerank stage becomes fatal.
	pipeline := New(newFakeSearcher(), scraper,
		&fakeRanker{empty: true},
		&fakeRanker{err: errors.New("voyage 502")},
		testConfig())

	result, err := pipeline.FromURLs(context.Background(), "q", []string{urlA}, 4)
	if err == nil {
		t.Fatalf("FromURLs error = nil, want a rerank error; result = %+v", result)
	}
	if got := StageOf(err); got != "rerank" {
		t.Errorf("StageOf(err) = %q, want rerank", got)
	}
}

func TestResearchBalanceInteraction(t *testing.T) {
	searcher := newFakeSearcher()
	searcher.hits["q"] = []upstream.SearchResult{
		{Title: "Page 0", URL: urlA, Content: "q"},
		{Title: "Page 1", URL: urlB, Content: "q"},
	}
	scraper := newFakeScraper()
	scraper.pages[urlA] = content.Source{URL: urlA, Title: "Page 0", Markdown: markdown("a", 10)}
	scraper.pages[urlB] = content.Source{URL: urlB, Title: "Page 1", Markdown: markdown("b", 10)}
	pipeline := New(searcher, scraper, &fakeRanker{base: 0.1}, &fakeRanker{base: 0.9}, testConfig())

	result, err := pipeline.Research(context.Background(), Request{Query: "q", Limit: 4, RerankCandidates: 6}, DailyBudget)
	if err != nil {
		t.Fatalf("Research: %v", err)
	}
	if len(result.Passages) < 4 {
		t.Fatalf("len(Passages) = %d, want 4 balanced passages", len(result.Passages))
	}
	for index := 0; index < len(result.Passages)-1; index++ {
		if result.Passages[index].URL == result.Passages[index+1].URL {
			t.Fatalf("Passages[%d] and [%d] both from %s, want alternating sources",
				index, index+1, result.Passages[index].URL)
		}
	}
}
