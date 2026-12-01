package upstream

import (
	"context"
	"errors"
	"strings"
)

// Document is one passage offered to a reranker.
type Document struct {
	ID      string
	Title   string
	URL     string
	Content string
}

// Ranked is a passage with its relevance score, in the reranker's order.
type Ranked struct {
	ID    string
	Text  string
	Title string
	URL   string
	Score float64
}

// Ranker scores passages against a query.
type Ranker interface {
	Rank(ctx context.Context, query string, documents []Document, limit int) ([]Ranked, error)
}

// FlashRank scores passages locally on CPU.
type FlashRank struct {
	client *Client
	base   string
}

// NewFlashRank creates a FlashRank client for the private reranker service.
func NewFlashRank(client *Client, baseURL string) *FlashRank {
	return &FlashRank{client: client, base: strings.TrimRight(baseURL, "/")}
}

// Rank implements Ranker.
func (f *FlashRank) Rank(ctx context.Context, query string, documents []Document, limit int) ([]Ranked, error) {
	request := map[string]any{
		"query": query,
		"documents": mapDocuments(documents, func(document Document) map[string]any {
			return map[string]any{
				"id":      document.ID,
				"title":   document.Title,
				"url":     document.URL,
				"content": document.Content,
			}
		}),
		"limit": limit,
	}
	var payload struct {
		Results []struct {
			ID    string  `json:"id"`
			Text  string  `json:"text"`
			Score float64 `json:"score"`
			Meta  struct {
				Title string `json:"title"`
				URL   string `json:"url"`
			} `json:"meta"`
		} `json:"results"`
	}
	if err := f.client.PostJSON(ctx, f.base+"/rerank", request, &payload, nil); err != nil {
		return nil, err
	}
	ranked := make([]Ranked, 0, len(payload.Results))
	for _, item := range payload.Results {
		ranked = append(ranked, Ranked{
			ID:    item.ID,
			Text:  item.Text,
			Title: item.Meta.Title,
			URL:   item.Meta.URL,
			Score: item.Score,
		})
	}
	return ranked, nil
}

// Voyage is the remote cross-encoder used for the final ordering.
type Voyage struct {
	client *Client
	url    string
	key    string
	model  string
}

// NewVoyage creates a Voyage rerank client; an empty key makes Rank fail, which
// the pipeline reports as a fallback to FlashRank order.
func NewVoyage(client *Client, endpoint, key, model string) *Voyage {
	return &Voyage{client: client, url: endpoint, key: key, model: model}
}

// Rank implements Ranker.
func (v *Voyage) Rank(ctx context.Context, query string, documents []Document, limit int) ([]Ranked, error) {
	if v.key == "" {
		return nil, errors.New("voyage reranker API key unavailable")
	}
	request := map[string]any{
		"model": v.model,
		"query": query,
		"documents": mapDocuments(documents, func(document Document) string {
			return document.Content
		}),
		"top_k": limit,
	}
	var payload struct {
		Data []struct {
			Index int     `json:"index"`
			Score float64 `json:"relevance_score"`
		} `json:"data"`
	}
	header := map[string]string{"authorization": "Bearer " + v.key}
	if err := v.client.PostJSON(ctx, v.url, request, &payload, header); err != nil {
		return nil, err
	}
	ranked := make([]Ranked, 0, len(payload.Data))
	for _, item := range payload.Data {
		if item.Index < 0 || item.Index >= len(documents) {
			continue
		}
		document := documents[item.Index]
		ranked = append(ranked, Ranked{
			ID:    document.ID,
			Text:  document.Content,
			Title: document.Title,
			URL:   document.URL,
			Score: item.Score,
		})
	}
	return ranked, nil
}

// FlashRankResponse is the pass-through result of the rerank_documents tool.
type FlashRankResponse struct {
	Results []struct {
		ID    string  `json:"id"`
		Text  string  `json:"text"`
		Score float64 `json:"score"`
		Meta  struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"meta"`
	} `json:"results"`
}

// Rerank exposes the raw FlashRank response for the pass-through tool.
func (f *FlashRank) Rerank(ctx context.Context, query string, documents []Document, limit int) (FlashRankResponse, error) {
	var payload FlashRankResponse
	request := map[string]any{
		"query": query,
		"documents": mapDocuments(documents, func(document Document) map[string]any {
			return map[string]any{
				"id":      document.ID,
				"title":   document.Title,
				"url":     document.URL,
				"content": document.Content,
			}
		}),
		"limit": limit,
	}
	err := f.client.PostJSON(ctx, f.base+"/rerank", request, &payload, nil)
	return payload, err
}

func mapDocuments[T any](documents []Document, convert func(Document) T) []T {
	mapped := make([]T, 0, len(documents))
	for _, document := range documents {
		mapped = append(mapped, convert(document))
	}
	return mapped
}
