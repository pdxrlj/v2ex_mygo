package api

import "testing"

// TestNewSearchReusesClientPerProxy checks that searches with the same proxy
// share one HTTP client and its connection pool.
func TestNewSearchReusesClientPerProxy(t *testing.T) {
	directA, directB := NewSearch("").Client, NewSearch("").Client
	if directA == nil || directA != directB {
		t.Fatalf("direct search clients differ: %p vs %p", directA, directB)
	}
	proxied := NewSearch("http://127.0.0.1:7890").Client
	if proxied == nil || proxied == directA {
		t.Fatalf("proxied client should be separate from the direct client")
	}
	if again := NewSearch("http://127.0.0.1:7890").Client; again != proxied {
		t.Fatalf("proxied search client was not reused")
	}
}
