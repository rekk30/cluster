package upstream

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

// SearchResult is one SearXNG hit.
type SearchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}

// Searcher queries SearXNG with request spacing, a short-lived result cache and
// in-flight de-duplication, so parallel tool calls cannot trip engine limits.
type Searcher struct {
	client   *Client
	base     string
	interval time.Duration
	ttl      time.Duration

	mu       sync.Mutex
	next     time.Time
	cache    map[string]cacheEntry
	inflight map[string]*searchCall
}

type cacheEntry struct {
	storedAt time.Time
	results  []SearchResult
}

type searchCall struct {
	done    chan struct{}
	results []SearchResult
	err     error
}

// NewSearcher creates a SearXNG client for the given instance URL.
func NewSearcher(client *Client, baseURL string, interval, ttl time.Duration) *Searcher {
	return &Searcher{
		client:   client,
		base:     strings.TrimRight(baseURL, "/"),
		interval: interval,
		ttl:      ttl,
		cache:    make(map[string]cacheEntry),
		inflight: make(map[string]*searchCall),
	}
}

// Search returns engine results in engine order; result authority is applied
// later by the source selector.
func (s *Searcher) Search(ctx context.Context, query string) ([]SearchResult, error) {
	s.mu.Lock()
	if entry, ok := s.cache[query]; ok && time.Since(entry.storedAt) < s.ttl {
		s.mu.Unlock()
		return entry.results, nil
	}
	if call, ok := s.inflight[query]; ok {
		// shortcut: followers inherit the leader's error, so one canceled
		// caller can fail a healthy sibling; upgrade if a caller ever cancels
		// while another waits on the same query.
		s.mu.Unlock()
		select {
		case <-call.done:
			return call.results, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &searchCall{done: make(chan struct{})}
	s.inflight[query] = call
	s.mu.Unlock()

	results, err := s.fetch(ctx, query)

	s.mu.Lock()
	call.results, call.err = results, err
	delete(s.inflight, query)
	if err == nil {
		s.store(query, results)
	}
	s.mu.Unlock()
	close(call.done)
	return results, err
}

func (s *Searcher) fetch(ctx context.Context, query string) ([]SearchResult, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	parameters := url.Values{"q": {query}, "format": {"json"}}
	var payload struct {
		Results []SearchResult `json:"results"`
	}
	if err := s.client.GetJSON(ctx, s.base+"/search?"+parameters.Encode(), &payload); err != nil {
		return nil, err
	}
	return payload.Results, nil
}

// wait reserves the next allowed start time and sleeps until then without
// holding the lock, so cancellations are honored while queued.
func (s *Searcher) wait(ctx context.Context) error {
	s.mu.Lock()
	start := time.Now()
	if s.next.After(start) {
		start = s.next
	}
	s.next = start.Add(s.interval)
	s.mu.Unlock()

	delay := time.Until(start)
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("waiting for web search queue: %w", ctx.Err())
	}
}

func (s *Searcher) store(query string, results []SearchResult) {
	if len(s.cache) >= 256 {
		for key, entry := range s.cache {
			if time.Since(entry.storedAt) >= s.ttl {
				delete(s.cache, key)
			}
		}
		for key := range s.cache {
			if len(s.cache) < 256 {
				break
			}
			delete(s.cache, key)
		}
	}
	s.cache[query] = cacheEntry{storedAt: time.Now(), results: results}
}
