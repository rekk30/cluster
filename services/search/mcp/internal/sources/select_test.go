package sources_test

import (
	"slices"
	"testing"

	"search-mcp/internal/sources"
)

func hits(urls ...string) []sources.Candidate {
	candidates := make([]sources.Candidate, len(urls))
	for i, url := range urls {
		candidates[i] = sources.Candidate{Result: sources.Result{URL: url}}
	}
	return candidates
}

func selectedURLs(candidates []sources.Candidate) []string {
	urls := make([]string, len(candidates))
	for i, candidate := range candidates {
		urls[i] = candidate.URL
	}
	return urls
}

func TestSelect(t *testing.T) {
	tests := []struct {
		name      string
		results   []string
		max       int
		preferred []string
		want      []string
	}{
		{
			name:      "promotes preferred domain to front",
			results:   []string{"https://news.test/story", "https://docs.example.com/guide"},
			max:       10,
			preferred: []string{"example.com"},
			want:      []string{"https://docs.example.com/guide", "https://news.test/story"},
		},
		{
			name:    "edu outranks generic domain",
			results: []string{"https://random.test/x", "https://www.mit.edu/paper"},
			max:     10,
			want:    []string{"https://www.mit.edu/paper", "https://random.test/x"},
		},
		{
			name:    "gov outranks generic domain",
			results: []string{"https://random.test/x", "https://www.nasa.gov/report"},
			max:     10,
			want:    []string{"https://www.nasa.gov/report", "https://random.test/x"},
		},
		{
			name:    "blog hosts sort last",
			results: []string{"https://blog.example.test/post", "https://medium.com/story", "https://news.test/a"},
			max:     10,
			want:    []string{"https://news.test/a", "https://blog.example.test/post", "https://medium.com/story"},
		},
		{
			name:    "html beats pdf on equal score",
			results: []string{"https://a.test/file.pdf", "https://b.test/page"},
			max:     10,
			want:    []string{"https://b.test/page", "https://a.test/file.pdf"},
		},
		{
			name:    "drops duplicates by normalized url",
			results: []string{"https://a.test/x?utm_source=1", "https://a.test/x"},
			max:     10,
			want:    []string{"https://a.test/x"},
		},
		{
			name:    "caps two candidates per host",
			results: []string{"https://a.test/1", "https://a.test/2", "https://a.test/3", "https://a.test/4"},
			max:     10,
			want:    []string{"https://a.test/1", "https://a.test/2"},
		},
		{
			name:    "respects max",
			results: []string{"https://a.test/x", "https://b.test/x", "https://c.test/x", "https://d.test/x", "https://e.test/x"},
			max:     3,
			want:    []string{"https://a.test/x", "https://b.test/x", "https://c.test/x"},
		},
		{
			name:    "skips empty and invalid urls",
			results: []string{"", "/relative", "https://ok.test/x"},
			max:     10,
			want:    []string{"https://ok.test/x"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := selectedURLs(sources.Select(hits(test.results...), test.max, test.preferred))
			if !slices.Equal(got, test.want) {
				t.Errorf("Select() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestBalance(t *testing.T) {
	source := func(item string) string { return item[:1] }
	items := []string{"a1", "b1", "a2", "c1", "b2"}

	tests := []struct {
		name string
		max  int
		want []string
	}{
		{"interleaves in first-seen order", 5, []string{"a1", "b1", "c1", "a2", "b2"}},
		{"respects max", 2, []string{"a1", "b1"}},
		{"zero max returns nil", 0, nil},
		{"negative max returns nil", -1, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := sources.Balance(items, test.max, source)
			if !slices.Equal(got, test.want) {
				t.Errorf("Balance() = %q, want %q", got, test.want)
			}
		})
	}

	t.Run("deterministic across runs", func(t *testing.T) {
		first := sources.Balance(items, 5, source)
		for run := 0; run < 5; run++ {
			if got := sources.Balance(items, 5, source); !slices.Equal(got, first) {
				t.Fatalf("run %d = %q, want %q", run, got, first)
			}
		}
	})
}

func TestCapPerSource(t *testing.T) {
	source := func(item string) string { return item[:1] }

	tests := []struct {
		name  string
		items []string
		limit int
		want  []string
	}{
		{
			name:  "allows ceil limit per group",
			items: []string{"a1", "a2", "a3", "b1", "b2", "c1"},
			limit: 4,
			want:  []string{"a1", "a2", "b1", "b2"},
		},
		{
			name:  "floor of one per group when limit is small",
			items: []string{"a1", "b1", "c1", "d1", "e1"},
			limit: 2,
			want:  []string{"a1", "b1"},
		},
		{
			name:  "zero limit returns nil",
			items: []string{"a1", "b1"},
			limit: 0,
			want:  nil,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := sources.CapPerSource(test.items, test.limit, source)
			if !slices.Equal(got, test.want) {
				t.Errorf("CapPerSource() = %q, want %q", got, test.want)
			}
			if test.limit > 0 && len(got) > test.limit {
				t.Errorf("CapPerSource() returned %d items, want <= %d", len(got), test.limit)
			}
		})
	}

	t.Run("deterministic across runs", func(t *testing.T) {
		items := []string{"a1", "a2", "b1", "b2", "c1", "c2"}
		first := sources.CapPerSource(items, 5, source)
		for run := 0; run < 5; run++ {
			if got := sources.CapPerSource(items, 5, source); !slices.Equal(got, first) {
				t.Fatalf("run %d = %q, want %q", run, got, first)
			}
		}
	})
}
