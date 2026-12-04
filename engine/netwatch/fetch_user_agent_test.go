package netwatch_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
)

func TestFetcherRequestUserAgentOverride(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("User-Agent"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer srv.Close()

	fetcher := netwatch.NewFetcher(netwatch.FetcherConfig{})

	if _, err := fetcher.Fetch(context.Background(), netwatch.FetchRequest{URL: srv.URL}); err != nil {
		t.Fatalf("Fetch default UA: %v", err)
	}
	if _, err := fetcher.Fetch(context.Background(), netwatch.FetchRequest{
		URL:       srv.URL,
		UserAgent: "Happ/3.0",
	}); err != nil {
		t.Fatalf("Fetch override UA: %v", err)
	}

	if len(seen) != 2 {
		t.Fatalf("expected 2 requests, got %d (%v)", len(seen), seen)
	}
	if seen[0] != "GungnirVPN/1.0" {
		t.Fatalf("first request User-Agent = %q, want GungnirVPN/1.0", seen[0])
	}
	if seen[1] != "Happ/3.0" {
		t.Fatalf("second request User-Agent = %q, want Happ/3.0", seen[1])
	}
}
