package asurascans

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	mango "github.com/luevano/mangoprovider"
	"golang.org/x/time/rate"
)

// responses are trimmed copies of the api's (checked 2026-10-11).
var responses = map[string]string{
	"/search":                                        `{"data":[{"slug":"solo-farming-in-the-tower","title":"Solo Farming In The Tower","alt_titles":["Tower Farmer"],"type":"manhwa","status":"ongoing","author":"Lim Hyeong","public_url":"/comics/solo-farming-in-the-tower-bd5bdaf8"}],"meta":{"total":1,"per_page":20,"has_more":false}}`,
	"/series/solo-farming-in-the-tower":              `{"series":{"slug":"solo-farming-in-the-tower","title":"Solo Farming In The Tower","alternative_titles":"나혼자 탑에서 농사 • Tower Farmer","type":"manhwa","status":"ongoing","public_url":"/comics/solo-farming-in-the-tower-bd5bdaf8"}}`,
	"/series/solo-farming-in-the-tower/chapters":     `{"data":[{"number":146,"slug":"chapter-146","is_premium":true,"early_access_until":"2999-01-01T00:00:00Z"},{"number":145,"slug":"chapter-145","is_premium":true,"early_access_until":"2026-10-04T12:36:06.561124Z","published_at":"2026-10-04T06:36:06.561124Z"},{"number":1.5,"slug":"66e058fe","published_at":"2025-12-25T20:41:13Z"}]}`,
	"/series/solo-farming-in-the-tower/chapters/145": `{"data":{"is_locked":false,"chapter":{"pages":[{"url":"https://cdn.asurascans.com/c/145/a.webp?v=1"},{"url":"https://cdn.asurascans.com/c/145/b.jpg?v=1"}]}}}`,
	"/series/empty":                                  `{}`,
	"/series/wrapped":                                `{"data":{"recommended_series":[{"slug":"nano-machine"}],"series":{"slug":"wrapped","title":"Wrapped"}}}`,
	"/series/solo-farming-in-the-tower/chapters/146": `{"data":{"is_locked":true,"unlock_time":"2026-10-11T09:31:27Z","chapter":{"pages":null}}}`,
}

func newTest(t *testing.T) *asura {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/limited" {
			w.Header().Set("Retry-After", "3")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		body, ok := responses[r.URL.Path]
		if !ok {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return &asura{client: server.Client(), limiter: rate.NewLimiter(rate.Inf, 0), base: server.URL + "/"}
}

func TestSearch(t *testing.T) {
	a := newTest(t)
	p := &mango.Provider{ProviderInfo: providerInfo, F: mango.Functions{SearchMangas: a.SearchMangas}}
	mangas, err := p.SearchMangas(context.Background(), "solo")
	if err != nil || len(mangas) != 1 {
		t.Fatalf("got %v, %v", mangas, err)
	}
	m := mangas[0].(*mango.Manga)
	meta := *m.Metadata_
	if m.ID != "solo-farming-in-the-tower" || m.URL != website+"comics/solo-farming-in-the-tower-bd5bdaf8" || meta.Country() != "KR" || len(meta.AlternateTitles()) != 1 ||
		meta.ID().Code != "asurascans" || meta.ID().Raw != m.ID || meta.URL() != m.URL || meta.Cover() != m.Cover {
		t.Errorf("got %+v, %+v", m, meta)
	}
}

func TestMangaByIDAltTitles(t *testing.T) {
	a := newTest(t)
	manga, found, err := a.MangaByID(context.Background(), mango.Store{}, "solo-farming-in-the-tower")
	if err != nil || !found {
		t.Fatalf("got %v, %v, %v", manga, found, err)
	}
	if alt := (*manga.(*mango.Manga).Metadata_).AlternateTitles(); len(alt) != 2 || alt[1] != "Tower Farmer" {
		t.Errorf("alt titles %q, want the joined ones split", alt)
	}

	if manga, found, err := a.MangaByID(context.Background(), mango.Store{}, "nope"); err != nil || found {
		t.Errorf("unknown id: %v, %v, %v, want not found", manga, found, err)
	}
}

func TestMangaByID(t *testing.T) {
	a := newTest(t)
	manga, found, err := a.MangaByID(context.Background(), mango.Store{}, "solo-farming-in-the-tower")
	if err != nil || !found || manga.Info().Title != "Solo Farming In The Tower" {
		t.Fatalf("got %v, %v, %v", manga, found, err)
	}
	if manga, found, err := a.MangaByID(context.Background(), mango.Store{}, "nope"); err != nil || found {
		t.Errorf("unknown id: %v, %v, %v, want not found", manga, found, err)
	}
	if manga, found, err := a.MangaByID(context.Background(), mango.Store{}, "wrapped"); err != nil || !found || manga.Info().Title != "Wrapped" {
		t.Errorf("series under data: %v, %v, %v", manga, found, err)
	}
	if manga, found, err := a.MangaByID(context.Background(), mango.Store{}, "empty"); !errors.Is(err, mango.ErrBadResponse) || found {
		t.Errorf("no series: %v, %v, %v, want an error", manga, found, err)
	}
}

func TestChapters(t *testing.T) {
	a := newTest(t)
	manga := &mango.Manga{ID: "solo-farming-in-the-tower", URL: website + "comics/solo-farming-in-the-tower-bd5bdaf8"}
	chapters, err := a.VolumeChapters(context.Background(), mango.Store{}, mango.Volume{Manga_: manga})
	if err != nil || len(chapters) != 2 {
		t.Fatalf("got %v, %v, want 2 without the early access one", chapters, err)
	}
	first := chapters[0].(*mango.Chapter)
	if first.Number != 1.5 || first.ID != "66e058fe" || first.URL != manga.URL+"/chapter/1.5" || first.Date.Year != 2025 {
		t.Errorf("first chapter %+v, want 1.5 (oldest first)", first)
	}

	a.filter.ShowUnavailableChapters = true
	chapters, err = a.VolumeChapters(context.Background(), mango.Store{}, mango.Volume{Manga_: manga})
	if err != nil || len(chapters) != 3 {
		t.Fatalf("got %v, %v, want 3 when showing unavailable ones", chapters, err)
	}
	if c := chapters[2].(*mango.Chapter); c.Number != 146 || c.Unavailable != "early access until "+time.Date(2999, 1, 1, 0, 0, 0, 0, time.UTC).Local().Format(time.DateTime) || chapters[1].(*mango.Chapter).Unavailable != "" {
		t.Errorf("got %+v, want only 146 unavailable", chapters)
	}

	// the cached list: 146 is free once its early access ends
	a.filter.ShowUnavailableChapters = false
	all, err := a.chapters(context.Background(), mango.Volume{Manga_: manga})
	if err != nil {
		t.Fatal(err)
	}
	if got := a.available(all, time.Date(3000, 1, 1, 0, 0, 0, 0, time.UTC)); len(got) != 3 || got[2].(*mango.Chapter).Unavailable != "" {
		t.Errorf("got %+v, want 146 available after its early access", got)
	}
}

func TestThrottle(t *testing.T) {
	a := newTest(t)
	a.limiter = rate.NewLimiter(rate.Every(100*time.Millisecond), 2)
	a.client = newClient(a.client, a.limiter, nil)
	start := time.Now()
	for range 4 {
		if _, err := a.search(context.Background(), "solo"); err != nil {
			t.Fatal(err)
		}
	}
	// 2 right away, then one every 100ms
	if took := time.Since(start); took < 200*time.Millisecond {
		t.Errorf("4 requests took %v, want at least 200ms", took)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.search(ctx, "solo"); err == nil {
		t.Error("cancelled while throttled: no error")
	}
}

func TestChapterPages(t *testing.T) {
	a := newTest(t)
	volume := &mango.Volume{Manga_: &mango.Manga{ID: "solo-farming-in-the-tower"}}
	pages, err := a.ChapterPages(context.Background(), mango.Store{}, mango.Chapter{ID: "145", Volume_: volume})
	if err != nil || len(pages) != 2 {
		t.Fatalf("got %v, %v", pages, err)
	}
	if p := pages[0].(*mango.Page); p.Ext != ".webp" {
		t.Errorf("ext %q, want .webp without the query", p.Ext)
	}

	if _, err := a.ChapterPages(context.Background(), mango.Store{}, mango.Chapter{ID: "146", Volume_: volume}); err == nil {
		t.Error("locked chapter: no error")
	}
}

func TestGetRateLimited(t *testing.T) {
	a := newTest(t)
	var v any
	err := a.get(context.Background(), "limited", &v)
	var rateLimit *mango.RateLimitError
	if !errors.As(err, &rateLimit) || rateLimit.RetryAfter != 3*time.Second {
		t.Errorf("wanted a rate limit error, got %v", err)
	}
}

func TestClientRetries(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	a := &asura{client: newClient(server.Client(), rate.NewLimiter(rate.Inf, 0), nil), base: server.URL + "/"}
	var v struct{ OK bool }
	if err := a.get(context.Background(), "x", &v); err != nil || !v.OK || hits.Load() != 2 {
		t.Errorf("got %v %v after %d requests", v, err, hits.Load())
	}
}
