package components

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// onePixelPNG is the smallest picture ui.DecodeImage can read.
var onePixelPNG, _ = base64.StdEncoding.DecodeString(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")

// TestDownloadAvatarRetriesServerError checks that a transient server error
// gets another request, as a proxy or image host can fail once and then work.
func TestDownloadAvatarRetriesServerError(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(onePixelPNG)
	}))
	defer server.Close()

	img, _ := downloadAvatar("", server.URL+"/picture.png")
	if img == nil {
		t.Fatal("downloadAvatar should retry the failed request and decode the picture")
	}
	if got := attempts.Load(); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

// TestDownloadAvatarKeepsMissingPicture checks that a missing picture is not
// retried; a 404 will answer the same way every time.
func TestDownloadAvatarKeepsMissingPicture(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		http.NotFound(w, r)
	}))
	defer server.Close()

	if img, _ := downloadAvatar("", server.URL+"/missing.png"); img != nil {
		t.Fatal("downloadAvatar should not decode a missing picture")
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("attempts = %d, want 1", got)
	}
}

// TestLoadPictureRetriesCachedFailure checks that a failure older than the
// retry window is downloaded again instead of staying broken for the session.
func TestLoadPictureRetriesCachedFailure(t *testing.T) {
	var recovered atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !recovered.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(onePixelPNG)
	}))
	defer server.Close()

	url := server.URL + "/once.png"
	t.Cleanup(func() {
		avatars.Lock()
		delete(avatars.entries, url)
		removeAvatarOrder(url)
		delete(avatars.emoticons, url)
		avatars.Unlock()
	})

	if img, err := loadPicture("", url, true, nil); err == nil || img != nil {
		t.Fatalf("first load = %v, %v; want a cached failure", img, err)
	}

	avatars.Lock()
	avatars.entries[url].failedAt = time.Now().Add(-imageFailureTTL - time.Second)
	avatars.Unlock()
	recovered.Store(true)

	img, err := loadPicture("", url, true, nil)
	if err != nil || img == nil {
		t.Fatalf("second load = %v, %v; want the picture", img, err)
	}
}
