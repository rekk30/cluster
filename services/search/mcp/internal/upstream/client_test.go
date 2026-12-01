package upstream

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func mustDecodeJSON(t *testing.T, r *http.Request, out any) {
	t.Helper()
	if err := json.NewDecoder(r.Body).Decode(out); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
}

func TestGetJSONDecodesBody(t *testing.T) {
	type payload struct {
		Name  string   `json:"name"`
		Items []string `json:"items"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"box","items":["a","b"]}`))
	}))
	defer server.Close()

	var out payload
	if err := NewClient(time.Second).GetJSON(context.Background(), server.URL+"/thing", &out); err != nil {
		t.Fatalf("GetJSON: %v", err)
	}
	if out.Name != "box" || len(out.Items) != 2 || out.Items[1] != "b" {
		t.Fatalf("unexpected payload: %+v", out)
	}
}

func TestPostJSONSendsJSONAndHeaders(t *testing.T) {
	type request struct {
		Query string `json:"query"`
	}
	var got struct {
		Query string `json:"query"`
	}
	var contentType, authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		contentType = r.Header.Get("content-type")
		authorization = r.Header.Get("authorization")
		mustDecodeJSON(t, r, &got)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	var out struct {
		OK bool `json:"ok"`
	}
	headers := map[string]string{"authorization": "Bearer test-token"}
	err := NewClient(time.Second).PostJSON(context.Background(), server.URL+"/echo", request{Query: "golang"}, &out, headers)
	if err != nil {
		t.Fatalf("PostJSON: %v", err)
	}
	if contentType != "application/json" {
		t.Errorf("content-type = %q, want application/json", contentType)
	}
	if authorization != "Bearer test-token" {
		t.Errorf("authorization = %q, want %q", authorization, "Bearer test-token")
	}
	if got.Query != "golang" {
		t.Errorf("body query = %q, want golang", got.Query)
	}
	if !out.OK {
		t.Errorf("response not decoded: %+v", out)
	}
}

func TestNon2xxErrorHidesBody(t *testing.T) {
	const secret = "fake-body-value-DO-NOT-LEAK-4242"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"upstream exploded","key":"` + secret + `"}`))
	}))
	defer server.Close()

	var out map[string]any
	err := NewClient(time.Second).GetJSON(context.Background(), server.URL+"/fail", &out)
	if err == nil {
		t.Fatal("expected error for HTTP 503, got nil")
	}
	if !strings.Contains(err.Error(), "HTTP 503") {
		t.Errorf("error = %q, want it to mention HTTP 503", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error leaks response body secret: %q", err)
	}
}

func TestInvalidJSONReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"truncated":`))
	}))
	defer server.Close()

	var out map[string]any
	err := NewClient(time.Second).GetJSON(context.Background(), server.URL+"/bad", &out)
	if err == nil {
		t.Fatal("expected error for invalid JSON, got nil")
	}
	if !strings.Contains(err.Error(), "invalid JSON") {
		t.Errorf("error = %q, want invalid JSON diagnosis", err)
	}
}

func TestPerRequestTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	start := time.Now()
	err := NewClient(30*time.Millisecond).GetJSON(context.Background(), server.URL+"/slow", nil)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
	if elapsed >= 150*time.Millisecond {
		t.Fatalf("timeout took %v, want well under 150ms", elapsed)
	}
}

func TestContextDeadlineBeatsClientTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := NewClient(5*time.Second).GetJSON(ctx, server.URL+"/slow", nil)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected deadline error, got nil")
	}
	if elapsed >= 150*time.Millisecond {
		t.Fatalf("deadline took %v, want well under 150ms", elapsed)
	}
}

func TestContextCancelAbortsRequest(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		<-started
		cancel()
	}()

	err := NewClient(5*time.Second).GetJSON(ctx, server.URL+"/hang", nil)
	if err == nil {
		t.Fatal("expected cancellation error, got nil")
	}
}
