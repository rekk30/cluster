// Package sources ranks search hits, keeps source diversity, and caps how much
// of one page reaches the model.
package sources

import (
	"sort"
	"strings"

	"search-mcp/internal/content"
)

// Result is one search-engine hit.
type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}

// Candidate is a hit plus the query that produced it, kept for relevance
// scoring.
type Candidate struct {
	Result
	Query string
}

// Select sorts hits by authority and query relevance, promotes preferred
// domains, then drops duplicates, limits to two hits per host and cuts to max.
func Select(results []Candidate, max int, preferred []string) []Candidate {
	if max <= 0 {
		return nil
	}
	type scored struct {
		candidate  Candidate
		url        string
		host       string
		authority  int
		relevance  int
		pdf        bool
		sourceRank int
	}
	items := make([]scored, 0, len(results))
	for index, result := range results {
		if result.URL == "" {
			continue
		}
		normalized, err := content.NormalizeURL(result.URL)
		if err != nil {
			continue
		}
		items = append(items, scored{
			candidate: Candidate{
				Result: Result{Title: result.Title, URL: normalized, Content: result.Content},
				Query:  result.Query,
			},
			url:        normalized,
			host:       content.Hostname(normalized),
			authority:  authority(result.URL, preferred),
			relevance:  relevance(result),
			pdf:        content.LooksLikePDF(normalized),
			sourceRank: index,
		})
	}

	sort.SliceStable(items, func(left, right int) bool {
		leftScore := items[left].authority + items[left].relevance
		rightScore := items[right].authority + items[right].relevance
		if leftScore != rightScore {
			return leftScore > rightScore
		}
		if items[left].pdf != items[right].pdf {
			return !items[left].pdf
		}
		return items[left].sourceRank < items[right].sourceRank
	})

	ordered := make([]scored, 0, len(items))
	used := make([]bool, len(items))
	for _, domain := range preferred {
		for index, item := range items {
			if used[index] {
				continue
			}
			if item.host == domain || strings.HasSuffix(item.host, "."+domain) {
				ordered = append(ordered, item)
				used[index] = true
				break
			}
		}
	}
	for index, item := range items {
		if !used[index] {
			ordered = append(ordered, item)
		}
	}

	seenURL := make(map[string]bool, len(ordered))
	seenHost := make(map[string]int, len(ordered))
	selected := make([]Candidate, 0, min(max, len(ordered)))
	for _, item := range ordered {
		if seenURL[item.url] || seenHost[item.host] >= 2 {
			continue
		}
		seenURL[item.url] = true
		seenHost[item.host]++
		selected = append(selected, item.candidate)
		if len(selected) == max {
			break
		}
	}
	return selected
}

// Balance interleaves sources so one long page cannot fill the whole budget.
func Balance[T any](items []T, max int, source func(T) string) []T {
	if max <= 0 || len(items) == 0 {
		return nil
	}
	groups := make(map[string][]T, len(items))
	var order []string
	for _, item := range items {
		key := source(item)
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], item)
	}
	balanced := make([]T, 0, min(max, len(items)))
	for index := 0; len(balanced) < max; index++ {
		added := false
		for _, key := range order {
			if index >= len(groups[key]) {
				continue
			}
			balanced = append(balanced, groups[key][index])
			added = true
			if len(balanced) == max {
				break
			}
		}
		if !added {
			break
		}
	}
	return balanced
}

// CapPerSource keeps at most ceil(limit/sources) items per source group, then
// cuts to limit.
func CapPerSource[T any](items []T, limit int, source func(T) string) []T {
	if limit <= 0 || len(items) == 0 {
		return nil
	}
	groups := make(map[string]bool, len(items))
	for _, item := range items {
		groups[source(item)] = true
	}
	perSource := max(1, (limit+len(groups)-1)/len(groups))
	seen := make(map[string]int, len(groups))
	capped := make([]T, 0, limit)
	for _, item := range items {
		key := source(item)
		if seen[key] >= perSource {
			continue
		}
		seen[key]++
		capped = append(capped, item)
		if len(capped) == limit {
			break
		}
	}
	return capped
}

func authority(rawURL string, preferred []string) int {
	host := content.Hostname(rawURL)
	for _, domain := range preferred {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return 100
		}
	}
	switch {
	case strings.HasSuffix(host, ".gov"), strings.HasSuffix(host, ".edu"):
		return 30
	case strings.HasPrefix(host, "docs."), strings.HasPrefix(host, "developer."):
		return 20
	case strings.Contains(host, "blog"), strings.Contains(host, "medium"), strings.Contains(host, "substack"):
		return -10
	}
	return 0
}

func relevance(candidate Candidate) int {
	text := strings.ToLower(candidate.Title + " " + candidate.Content)
	terms := make(map[string]bool)
	for _, term := range strings.FieldsFunc(strings.ToLower(candidate.Query), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-')
	}) {
		if len(term) >= 5 {
			terms[term] = true
		}
	}
	matches := 0
	for term := range terms {
		if strings.Contains(text, term) {
			matches++
		}
	}
	return matches
}
