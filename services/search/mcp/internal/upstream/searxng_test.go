package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func writeSearchResults(t *testing.T, w http.ResponseWriter, results []SearchResult) {
	t.Helper()
	w.Header().Set("content-type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{"results": results}); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

func TestSearchParsesResults(t *testing.T) {
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query().Get("q")
		writeSearchResults(t, w, []SearchResult{
			{Title: "First", URL: "https://a.example/one", Content: "alpha"},
			{Title: "Second", URL: "https://b.example/two", Content: "beta"},
		})
	}))
	defer server.Close()

	searcher := NewSearcher(NewClient(time.Second), server.URL, 0, time.Minute)
	results, err := searcher.Search(context.Background(), "golang testing")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if query != "golang testing" {
		t.Errorf("upstream q = %q, want %q", query, "golang testing")
	}
	want := []SearchResult{
		{Title: "First", URL: "https://a.example/one", Content: "alpha"},
		{Title: "Second", URL: "https://b.example/two", Content: "beta"},
	}
	if !reflect.DeepEqual(results, want) {
		t.Fatalf("results = %+v, want %+v", results, want)
	}
}

func TestSearchCachesIdenticalQuery(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		writeSearchResults(t, w, []SearchResult{{Title: "Hit", URL: "https://a.example/", Content: "x"}})
	}))
	defer server.Close()

	searcher := NewSearcher(NewClient(time.Second), server.URL, 0, time.Minute)
	first, err := searcher.Search(context.Background(), "same")
	if err != nil {
		t.Fatalf("first Search: %v", err)
	}
	second, err := searcher.Search(context.Background(), "same")
	if err != nil {
		t.Fatalf("second Search: %v", err)
	}
	if got := atomic.LoadInt32(&requests); got != 1 {
		t.Fatalf("upstream requests = %d, want 1", got)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("cached results = %+v, want %+v", second, first)
	}
}

func TestSearchSpacesDifferentQueries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSearchResults(t, w, []SearchResult{{Title: "Hit", URL: "https://a.example/", Content: "x"}})
	}))
	defer server.Close()

	const interval = 50 * time.Millisecond
	searcher := NewSearcher(NewClient(time.Second), server.URL, interval, time.Minute)

	start := time.Now()
	if _, err := searcher.Search(context.Background(), "one"); err != nil {
		t.Fatalf("first Search: %v", err)
	}
	if _, err := searcher.Search(context.Background(), "two"); err != nil {
		t.Fatalf("second Search: %v", err)
	}
	elapsed := time.Since(start)

	// 10ms of slack for timer and scheduler resolution.
	if elapsed < interval-10*time.Millisecond {
		t.Fatalf("two queries took %v, want at least %v between them", elapsed, interval)
	}
	if elapsed > time.Second {
		t.Fatalf("spacing took %v, far longer than the %v interval", elapsed, interval)
	}
}

func TestSearchDeduplicatesInFlightQueries(t *testing.T) {
	var requests int32
	arrived := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		select {
		case arrived <- struct{}{}:
		default:
		}
		<-release
		writeSearchResults(t, w, []SearchResult{{Title: "Shared", URL: "https://a.example/", Content: "same"}})
	}))
	defer server.Close()

	searcher := NewSearcher(NewClient(time.Second), server.URL, 0, time.Minute)

	results := make([][]SearchResult, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		results[0], errs[0] = searcher.Search(context.Background(), "parallel")
	}()
	<-arrived
	go func() {
		defer wg.Done()
		results[1], errs[1] = searcher.Search(context.Background(), "parallel")
	}()
	// Give the second caller time to join the in-flight call before release.
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	for index, err := range errs {
		if err != nil {
			t.Fatalf("caller %d error: %v", index, err)
		}
	}
	if got := atomic.LoadInt32(&requests); got != 1 {
		t.Fatalf("upstream requests = %d, want exactly 1", got)
	}
	if !reflect.DeepEqual(results[0], results[1]) {
		t.Fatalf("callers got different results: %+v vs %+v", results[0], results[1])
	}
	if len(results[0]) != 1 || results[0][0].Title != "Shared" {
		t.Fatalf("unexpected results: %+v", results[0])
	}
}

func TestSearchDoesNotCacheFailures(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&requests, 1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeSearchResults(t, w, []SearchResult{{Title: "Recovered", URL: "https://a.example/", Content: "ok"}})
	}))
	defer server.Close()

	searcher := NewSearcher(NewClient(time.Second), server.URL, 0, time.Minute)
	if _, err := searcher.Search(context.Background(), "flaky"); err == nil {
		t.Fatal("expected error from 503 response, got nil")
	}
	results, err := searcher.Search(context.Background(), "flaky")
	if err != nil {
		t.Fatalf("retry failed instead of refetching: %v", err)
	}
	if got := atomic.LoadInt32(&requests); got != 2 {
		t.Fatalf("upstream requests = %d, want 2", got)
	}
	if len(results) != 1 || results[0].Title != "Recovered" {
		t.Fatalf("unexpected results: %+v", results)
	}
}

func TestSearchQueueRespectsContextCancel(t *testing.T) {
	var requests int32
	arrived := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		select {
		case arrived <- struct{}{}:
		default:
		}
		<-release
		writeSearchResults(t, w, []SearchResult{{Title: "First", URL: "https://a.example/", Content: "x"}})
	}))
	defer server.Close()

	// A long interval guarantees the second query has to wait in the queue.
	searcher := NewSearcher(NewClient(time.Second), server.URL, 5*time.Second, time.Minute)

	firstErr := make(chan error, 1)
	go func() {
		_, err := searcher.Search(context.Background(), "first")
		firstErr <- err
	}()
	<-arrived

	ctx, cancel := context.WithCancel(context.Background())
	waitCancel := make(chan struct{})
	go func() {
		defer close(waitCancel)
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, err := searcher.Search(ctx, "second")
	elapsed := time.Since(start)

	close(release)
	if firstErr := <-firstErr; firstErr != nil {
		t.Fatalf("first Search: %v", firstErr)
	}
	<-waitCancel

	if err == nil {
		t.Fatal("expected queued search to fail on cancellation, got nil")
	}
	if elapsed > time.Second {
		t.Fatalf("queued search took %v to honor cancellation", elapsed)
	}
	if got := atomic.LoadInt32(&requests); got != 1 {
		t.Fatalf("upstream requests = %d, want 1", got)
	}
}

func TestSearchPreservesServerOrder(t *testing.T) {
	want := []SearchResult{
		{Title: "Zeta", URL: "https://z.example/", Content: "3"},
		{Title: "Alpha", URL: "https://a.example/", Content: "1"},
		{Title: "Mike", URL: "https://m.example/", Content: "2"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSearchResults(t, w, want)
	}))
	defer server.Close()

	searcher := NewSearcher(NewClient(time.Second), server.URL, 0, time.Minute)
	results, err := searcher.Search(context.Background(), "order")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	gotTitles := make([]string, 0, len(results))
	for _, result := range results {
		gotTitles = append(gotTitles, result.Title)
	}
	wantTitles := []string{"Zeta", "Alpha", "Mike"}
	if fmt.Sprint(gotTitles) != fmt.Sprint(wantTitles) {
		t.Fatalf("order = %v, want %v", gotTitles, wantTitles)
	}
	if !reflect.DeepEqual(results, want) {
		t.Fatalf("results = %+v, want %+v", results, want)
	}
}
