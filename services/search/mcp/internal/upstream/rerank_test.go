package upstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestFlashRankSendsDocumentsAndMapsResults(t *testing.T) {
	var got struct {
		Query     string `json:"query"`
		Limit     int    `json:"limit"`
		Documents []struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"documents"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rerank" {
			t.Errorf("path = %s, want /rerank", r.URL.Path)
		}
		mustDecodeJSON(t, r, &got)
		_, _ = w.Write([]byte(`{"results":[
			{"id":"d2","text":"beta","score":0.91,"meta":{"title":"Doc Two","url":"https://b.example/"}},
			{"id":"d1","text":"alpha","score":0.12,"meta":{"title":"Doc One","url":"https://a.example/"}}
		]}`))
	}))
	defer server.Close()

	documents := []Document{
		{ID: "d1", Title: "Doc One", URL: "https://a.example/", Content: "alpha"},
		{ID: "d2", Title: "Doc Two", URL: "https://b.example/", Content: "beta"},
	}
	ranked, err := NewFlashRank(NewClient(time.Second), server.URL).Rank(context.Background(), "query text", documents, 2)
	if err != nil {
		t.Fatalf("Rank: %v", err)
	}

	if got.Query != "query text" {
		t.Errorf("query = %q", got.Query)
	}
	if got.Limit != 2 {
		t.Errorf("limit = %d, want 2", got.Limit)
	}
	if len(got.Documents) != 2 {
		t.Fatalf("documents = %+v, want 2", got.Documents)
	}
	first := got.Documents[0]
	if first.ID != "d1" || first.Title != "Doc One" || first.URL != "https://a.example/" || first.Content != "alpha" {
		t.Errorf("document[0] = %+v", first)
	}

	want := []Ranked{
		{ID: "d2", Text: "beta", Title: "Doc Two", URL: "https://b.example/", Score: 0.91},
		{ID: "d1", Text: "alpha", Title: "Doc One", URL: "https://a.example/", Score: 0.12},
	}
	if len(ranked) != len(want) {
		t.Fatalf("ranked = %+v, want %+v", ranked, want)
	}
	for index := range want {
		if ranked[index] != want[index] {
			t.Errorf("ranked[%d] = %+v, want %+v", index, ranked[index], want[index])
		}
	}
}

func TestVoyageSendsRequestAndMapsIndexes(t *testing.T) {
	var got struct {
		Model     string   `json:"model"`
		Query     string   `json:"query"`
		TopK      int      `json:"top_k"`
		Documents []string `json:"documents"`
	}
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("authorization")
		mustDecodeJSON(t, r, &got)
		_, _ = w.Write([]byte(`{"data":[
			{"index":1,"relevance_score":0.9},
			{"index":7,"relevance_score":0.5}
		]}`))
	}))
	defer server.Close()

	documents := []Document{
		{ID: "d1", Title: "One", URL: "https://a.example/", Content: "alpha"},
		{ID: "d2", Title: "Two", URL: "https://b.example/", Content: "beta"},
	}
	ranker := NewVoyage(NewClient(time.Second), server.URL+"/v1/rerank", "secret-key", "voyage-rerank-2")
	ranked, err := ranker.Rank(context.Background(), "which one", documents, 3)
	if err != nil {
		t.Fatalf("Rank: %v", err)
	}

	if got.Model != "voyage-rerank-2" {
		t.Errorf("model = %q", got.Model)
	}
	if got.Query != "which one" {
		t.Errorf("query = %q", got.Query)
	}
	if got.TopK != 3 {
		t.Errorf("top_k = %d, want 3", got.TopK)
	}
	if len(got.Documents) != 2 || got.Documents[0] != "alpha" || got.Documents[1] != "beta" {
		t.Errorf("documents = %v, want plain content strings", got.Documents)
	}
	if authorization != "Bearer secret-key" {
		t.Errorf("authorization = %q, want %q", authorization, "Bearer secret-key")
	}

	if len(ranked) != 1 {
		t.Fatalf("ranked = %+v, want 1 entry (index 7 is out of range)", ranked)
	}
	want := Ranked{ID: "d2", Text: "beta", Title: "Two", URL: "https://b.example/", Score: 0.9}
	if ranked[0] != want {
		t.Errorf("ranked[0] = %+v, want %+v", ranked[0], want)
	}
}

func TestVoyageEmptyKeyFailsWithoutRequest(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	ranker := NewVoyage(NewClient(time.Second), server.URL, "", "voyage-rerank-2")
	_, err := ranker.Rank(context.Background(), "query", []Document{{ID: "d1", Content: "alpha"}}, 1)
	if err == nil {
		t.Fatal("expected error for empty API key, got nil")
	}
	if got := atomic.LoadInt32(&requests); got != 0 {
		t.Fatalf("upstream requests = %d, want 0", got)
	}
}
