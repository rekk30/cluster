package tools_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"search-mcp/internal/config"
	"search-mcp/internal/content"
	"search-mcp/internal/research"
	"search-mcp/internal/tools"
	"search-mcp/internal/upstream"
)

// Public IP literals keep CheckURL offline; httptest fakes cover the HTTP
// clients, which the tool layer only reaches through concrete types.
func pageURL(index int) string { return fmt.Sprintf("https://93.184.216.%d/page-%d", 34+index, index) }

const responseBodySecret = "SK-SECRET-RESPONSE-BODY-9f3a"

func testConfig() config.Config {
	return config.Config{
		ToolDeadline:      10 * time.Second,
		HTTPTimeout:       time.Second,
		ScrapeConcurrency: 2,
		ChunkSize:         400,
		ChunkOverlap:      40,
		MaxDocumentChars:  20_000,
	}
}

type fakeSearcher struct {
	hits []upstream.SearchResult
	err  error
}

func (f *fakeSearcher) Search(context.Context, string) ([]upstream.SearchResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.hits, nil
}

type fakeScraper struct {
	pages  map[string]content.Source
	errors map[string]error
	mu     sync.Mutex
	seen   []string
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

type fakeRanker struct{ base float64 }

func (f fakeRanker) Rank(_ context.Context, _ string, documents []upstream.Document, limit int) ([]upstream.Ranked, error) {
	if limit > 0 && limit < len(documents) {
		documents = documents[:limit]
	}
	ranked := make([]upstream.Ranked, 0, len(documents))
	for index, document := range documents {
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

// flashRankServer is a local stand-in for the private FlashRank service.
type flashRankServer struct {
	*httptest.Server
	mu        sync.Mutex
	queries   []string
	documents int
	limit     int
}

func newFlashRankServer(t *testing.T) *flashRankServer {
	t.Helper()
	fake := &flashRankServer{}
	fake.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query     string `json:"query"`
			Documents []struct {
				ID      string `json:"id"`
				Title   string `json:"title"`
				URL     string `json:"url"`
				Content string `json:"content"`
			} `json:"documents"`
			Limit int `json:"limit"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		fake.mu.Lock()
		fake.queries = append(fake.queries, body.Query)
		fake.documents = len(body.Documents)
		fake.limit = body.Limit
		fake.mu.Unlock()

		type result struct {
			ID    string  `json:"id"`
			Text  string  `json:"text"`
			Score float64 `json:"score"`
			Meta  struct {
				Title string `json:"title"`
				URL   string `json:"url"`
			} `json:"meta"`
		}
		results := make([]result, 0, len(body.Documents))
		for index, document := range body.Documents {
			item := result{ID: document.ID, Text: document.Content, Score: 0.9 - float64(index)*0.01}
			item.Meta.Title = document.Title
			item.Meta.URL = document.URL
			results = append(results, item)
		}
		if body.Limit > 0 && body.Limit < len(results) {
			results = results[:body.Limit]
		}
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}))
	t.Cleanup(fake.Close)
	return fake
}

func (f *flashRankServer) stats() (queries int, documents int, limit int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.queries), f.documents, f.limit
}

// searchHits builds hitCount hits on distinct public hosts and the matching
// scraped pages.
func fixtures(t *testing.T, hitCount int) (*fakeSearcher, *fakeScraper) {
	t.Helper()
	searcher := &fakeSearcher{}
	scraper := &fakeScraper{pages: map[string]content.Source{}, errors: map[string]error{}}
	for index := 0; index < hitCount; index++ {
		target := pageURL(index)
		searcher.hits = append(searcher.hits, upstream.SearchResult{
			Title:   fmt.Sprintf("Result %d", index),
			URL:     target,
			Content: fmt.Sprintf("Snippet %d about the topic", index),
		})
		var builder strings.Builder
		for section := 0; section < 6; section++ {
			fmt.Fprintf(&builder, "## Section %d\n\nPage %d section %d body. %s\n\n",
				section, index, section, strings.Repeat("Filler sentence. ", 10))
		}
		scraper.pages[target] = content.Source{
			URL:      target,
			Title:    fmt.Sprintf("Page %d", index),
			Markdown: builder.String(),
		}
	}
	return searcher, scraper
}

func newSession(t *testing.T) *mcp.ClientSession {
	t.Helper()
	session, _ := newSessionWithFlashRank(t)
	return session
}

func newSessionWithFlashRank(t *testing.T) (*mcp.ClientSession, *flashRankServer) {
	t.Helper()
	searcher, scraper := fixtures(t, 12)
	flashrank := newFlashRankServer(t)
	cfg := testConfig()

	server := mcp.NewServer(&mcp.Implementation{Name: "search-mcp", Version: "test"}, nil)
	tools.Register(server, tools.Deps{
		Cfg:      cfg,
		Search:   searcher,
		Scraper:  scraper,
		Reranker: upstream.NewFlashRank(upstream.NewClient(time.Second), flashrank.URL),
		Pipeline: research.New(searcher, scraper, fakeRanker{base: 0.5}, fakeRanker{base: 0.9}, cfg),
	})

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx := context.Background()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return clientSession, flashrank
}

func callTool(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%s): %v", name, err)
	}
	return result
}

func textOf(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("CallToolResult has no content")
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] = %T, want *mcp.TextContent", result.Content[0])
	}
	return text.Text
}

func decode[T any](t *testing.T, payload string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal([]byte(payload), &value); err != nil {
		t.Fatalf("unmarshal %q: %v", payload, err)
	}
	return value
}

func TestListTools(t *testing.T) {
	session := newSession(t)
	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var names []string
	for _, tool := range result.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	want := []string{"rerank_documents", "research_daily", "research_deep", "research_sources", "scrape_web", "search_web"}
	if len(names) != len(want) {
		t.Fatalf("tool names = %v, want %v", names, want)
	}
	for index, name := range want {
		if names[index] != name {
			t.Fatalf("tool names = %v, want %v", names, want)
		}
	}
}

func TestSearchWebDefaultsToTenResults(t *testing.T) {
	session := newSession(t)
	result := callTool(t, session, "search_web", map[string]any{"query": "topic"})
	if result.IsError {
		t.Fatalf("search_web failed: %s", textOf(t, result))
	}
	payload := decode[struct {
		Query   string `json:"query"`
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Snippet string `json:"snippet"`
		} `json:"results"`
	}](t, textOf(t, result))

	if payload.Query != "topic" {
		t.Errorf("query = %q, want topic", payload.Query)
	}
	// 12 hits come from the fake searcher; the schema default caps the answer.
	if len(payload.Results) != 10 {
		t.Fatalf("len(results) = %d, want 10", len(payload.Results))
	}
	for index, hit := range payload.Results {
		if hit.Title == "" || hit.URL == "" || hit.Snippet == "" {
			t.Errorf("results[%d] = %+v, want title, url and snippet", index, hit)
		}
	}
}

func TestScrapeWebRejectsPrivateURL(t *testing.T) {
	session := newSession(t)
	result := callTool(t, session, "scrape_web", map[string]any{"url": "http://127.0.0.1/x"})
	if !result.IsError {
		t.Fatalf("IsError = false, want true; content = %s", textOf(t, result))
	}
	body := decode[struct {
		Error string `json:"error"`
		Stage string `json:"stage"`
	}](t, textOf(t, result))
	if body.Error != "SEARCH_UPSTREAM_ERROR" {
		t.Errorf("error = %q, want SEARCH_UPSTREAM_ERROR", body.Error)
	}
	if body.Stage != "url" {
		t.Errorf("stage = %q, want url", body.Stage)
	}
}

func TestScrapeWebTruncatesMaxChars(t *testing.T) {
	session := newSession(t)
	result := callTool(t, session, "scrape_web", map[string]any{
		"url":       pageURL(0),
		"max_chars": 1000,
	})
	if result.IsError {
		t.Fatalf("scrape_web failed: %s", textOf(t, result))
	}
	payload := decode[struct {
		URL      string `json:"url"`
		Title    string `json:"title"`
		Markdown string `json:"markdown"`
	}](t, textOf(t, result))
	if payload.URL != pageURL(0) {
		t.Errorf("url = %q, want %q", payload.URL, pageURL(0))
	}
	if len(payload.Markdown) == 0 || len(payload.Markdown) > 1000 {
		t.Fatalf("len(markdown) = %d, want 1..1000", len(payload.Markdown))
	}
}

func TestResearchDaily(t *testing.T) {
	session := newSession(t)
	result := callTool(t, session, "research_daily", map[string]any{
		"query":          "topic",
		"search_queries": []string{"topic variant"},
	})
	if result.IsError {
		t.Fatalf("research_daily failed: %s", textOf(t, result))
	}
	payload := decode[struct {
		Reranker string             `json:"reranker"`
		Passages []research.Passage `json:"passages"`
		Errors   []research.Failure `json:"errors"`
		Counts   *research.Counts   `json:"counts"`
	}](t, textOf(t, result))

	if payload.Reranker != "voyage-rerank-3" {
		t.Errorf("reranker = %q, want voyage-rerank-3", payload.Reranker)
	}
	if len(payload.Passages) == 0 {
		t.Fatal("passages is empty")
	}
	if payload.Counts == nil || payload.Counts.Sources == 0 {
		t.Errorf("counts = %+v, want populated source count", payload.Counts)
	}
	for index, passage := range payload.Passages {
		if passage.URL == "" || passage.Title == "" || passage.Content == "" {
			t.Errorf("passages[%d] = %+v, want url, title and content", index, passage)
		}
	}
}

func TestResearchSources(t *testing.T) {
	session := newSession(t)
	result := callTool(t, session, "research_sources", map[string]any{
		"query": "topic",
		"urls":  []string{pageURL(0), pageURL(1)},
	})
	if result.IsError {
		t.Fatalf("research_sources failed: %s", textOf(t, result))
	}
	payload := decode[struct {
		Sources  []research.Link    `json:"sources"`
		Passages []research.Passage `json:"passages"`
	}](t, textOf(t, result))

	if len(payload.Sources) != 2 {
		t.Fatalf("sources = %+v, want two", payload.Sources)
	}
	for index, source := range payload.Sources {
		if source.URL == "" || source.Title == "" {
			t.Errorf("sources[%d] = %+v, want url and title", index, source)
		}
	}
	if len(payload.Passages) == 0 {
		t.Fatal("passages is empty")
	}
}

func TestRerankDocuments(t *testing.T) {
	session, flashrank := newSessionWithFlashRank(t)
	result := callTool(t, session, "rerank_documents", map[string]any{
		"query": "topic",
		"documents": []map[string]any{
			{"title": "Page 0", "url": pageURL(0), "content": "first document"},
			{"title": "Page 1", "url": pageURL(1), "content": "second document"},
		},
	})
	if result.IsError {
		t.Fatalf("rerank_documents failed: %s", textOf(t, result))
	}
	payload := decode[struct {
		Results []struct {
			ID    string  `json:"id"`
			Text  string  `json:"text"`
			Score float64 `json:"score"`
		} `json:"results"`
	}](t, textOf(t, result))

	if len(payload.Results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(payload.Results))
	}
	if payload.Results[0].Text != "first document" {
		t.Errorf("results[0].text = %q, want the first document", payload.Results[0].Text)
	}
	queries, documents, limit := flashrank.stats()
	if queries != 1 || documents != 2 {
		t.Errorf("fake FlashRank saw %d queries and %d documents, want 1 and 2", queries, documents)
	}
	if limit != 5 {
		t.Errorf("limit = %d, want the schema default 5", limit)
	}
}

func TestToolErrorEnvelopeHidesResponseBody(t *testing.T) {
	// An upstream that fails with a body the tool must not echo back.
	secret := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(responseBodySecret))
	}))
	defer secret.Close()

	cfg := testConfig()
	failing := &bodyFreeSearcher{client: upstream.NewClient(time.Second), target: secret.URL + "/search"}
	scraper := &fakeScraper{pages: map[string]content.Source{}, errors: map[string]error{}}

	server := mcp.NewServer(&mcp.Implementation{Name: "search-mcp", Version: "test"}, nil)
	tools.Register(server, tools.Deps{
		Cfg:      cfg,
		Search:   failing,
		Scraper:  scraper,
		Reranker: upstream.NewFlashRank(upstream.NewClient(time.Second), secret.URL),
		Pipeline: research.New(failing, scraper, fakeRanker{}, fakeRanker{}, cfg),
	})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx := context.Background()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer clientSession.Close()

	result := callTool(t, clientSession, "search_web", map[string]any{"query": "topic"})
	if !result.IsError {
		t.Fatalf("IsError = false, want true; content = %s", textOf(t, result))
	}
	text := textOf(t, result)
	body := decode[struct {
		Error   string `json:"error"`
		Stage   string `json:"stage"`
		Message string `json:"message"`
	}](t, text)
	if body.Error != "SEARCH_UPSTREAM_ERROR" {
		t.Errorf("error = %q, want SEARCH_UPSTREAM_ERROR", body.Error)
	}
	if body.Message == "" {
		t.Error("message is empty, want the upstream failure text")
	}
	if strings.Contains(text, responseBodySecret) {
		t.Errorf("error envelope leaked the upstream response body: %s", text)
	}
}

// bodyFreeSearcher fails the way upstream.Client does: the HTTP status is
// reported, the response body never is.
type bodyFreeSearcher struct {
	client *upstream.Client
	target string
}

func (s *bodyFreeSearcher) Search(ctx context.Context, _ string) ([]upstream.SearchResult, error) {
	var payload struct {
		Results []upstream.SearchResult `json:"results"`
	}
	if err := s.client.GetJSON(ctx, s.target, &payload); err != nil {
		return nil, err
	}
	return payload.Results, nil
}
