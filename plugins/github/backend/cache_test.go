package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/Tangerg/flame/plugins/github/internal/contract"
	"github.com/Tangerg/flame/plugins/github/internal/wire"
)

func TestConditionalResponseEvictionCountsUTF8HeaderBytes(t *testing.T) {
	const tag = `"中"`
	pages := maxCacheBytes / maxResponseBytes
	// Each row is one byte over its share of the budget. Counting characters
	// in the ETag instead of bytes makes all pages appear to fit.
	bodySize := maxCacheBytes/pages - len((credential{}).cacheKey("")) - len(tag) + 1
	body := []byte("[]" + strings.Repeat(" ", bodySize-2))
	conditional := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		previous := r.Header.Get("If-None-Match")
		conditional <- previous
		w.Header().Set("ETag", tag)
		if previous == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write(body)
	}))
	defer upstream.Close()
	session, _ := reviewProcess(t, upstream.URL, filepath.Join(t.TempDir(), "github.db"), "")
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	read := func(page int) string {
		input := wire.ListInput{Repository: "owner/repo", State: "open", Page: int64(page), Limit: 1}
		reviewRequest(t, session, contracts, contracts.List, "list", input)
		return <-conditional
	}
	for page := 1; page <= pages; page++ {
		if previous := read(page); previous != "" {
			t.Fatalf("new page %d used ETag %q", page, previous)
		}
	}
	if previous := read(pages); previous != tag {
		t.Fatalf("newest page lost its ETag: %q", previous)
	}
	if previous := read(1); previous != "" {
		t.Fatalf("oldest page still cached over the byte budget: %q", previous)
	}
}
