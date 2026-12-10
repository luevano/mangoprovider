// Package scrapertest runs a scraper against html fixtures served locally.
package scrapertest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/luevano/libmangal"
	mango "github.com/luevano/mangoprovider"
	"github.com/luevano/mangoprovider/scraper"
)

// New serves files (url path -> file in testdata/) and returns the scraper for config with its
// BaseURL set to the server's (ends with "/"). A key with a query ("/search?page=2") is
// only for requests with those params (in the url or a POSTed form), and wins over its path
// alone. A file "redirect:<path>" answers a 301 to that path. Any other path is a test
// error and a 404.
func New(t *testing.T, config *scraper.Configuration, files map[string]string) (*scraper.Scraper, string) {
	t.Helper()
	s, base, _ := NewCounted(t, config, files)
	return s, base
}

// NewCounted is New, and how many requests a path got so far.
func NewCounted(t *testing.T, config *scraper.Configuration, files map[string]string) (*scraper.Scraper, string, func(path string) int) {
	t.Helper()
	var mu sync.Mutex
	requests := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests[r.URL.Path]++
		mu.Unlock()
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		file, ok := match(files, r.URL.Path, r.Form)
		if !ok {
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		if to, ok := strings.CutPrefix(file, "redirect:"); ok {
			http.Redirect(w, r, to, http.StatusMovedPermanently)
			return
		}
		html, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Error(err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(html)
	}))
	t.Cleanup(server.Close)

	config.BaseURL = server.URL + "/"
	s, err := scraper.NewScraper(context.Background(), config, Options(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return s, config.BaseURL, func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return requests[path]
	}
}

// Options are mango.DefaultOptions: they reach the local test servers.
func Options() mango.Options {
	return mango.DefaultOptions()
}

// match: The file for the request, the key with the most matching params.
func match(files map[string]string, path string, params url.Values) (string, bool) {
	file, ok := files[path]
	best := 0
	for key, f := range files {
		keyPath, rawQuery, hasQuery := strings.Cut(key, "?")
		if !hasQuery || keyPath != path {
			continue
		}
		want, err := url.ParseQuery(rawQuery)
		if err != nil {
			continue
		}
		matches := true
		for k := range want {
			if params.Get(k) != want.Get(k) {
				matches = false
			}
		}
		if matches && len(want) > best {
			file, ok, best = f, true, len(want)
		}
	}
	return file, ok
}

// Provider is s as its provider (with the id), which fills the metadata every site shares,
// with a cache in memory.
func Provider(t *testing.T, s *scraper.Scraper, id string) *mango.Provider {
	t.Helper()
	loader := &mango.Loader{ProviderInfo: libmangal.ProviderInfo{ID: id, Name: id}, Options: Options(),
		F: func(context.Context, *mango.Logger) (mango.Functions, error) {
			return mango.Functions{SearchMangas: s.SearchMangas, MangaByID: s.MangaByID, MangaVolumes: s.MangaVolumes, VolumeChapters: s.VolumeChapters, ChapterPages: s.ChapterPages}, nil
		}}
	p, err := loader.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p.(*mango.Provider)
}
