package mangoprovider

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/philippgille/gokv"
	"github.com/philippgille/gokv/syncmap"
)

// a zero Store (e.g. in tests) caches nothing instead of panicking
func TestZeroStore(t *testing.T) {
	var s Store
	var volumes []mangadata.Volume
	var chapters []mangadata.Chapter
	if err := s.SetVolumes("id", nil); err != nil {
		t.Error(err)
	}
	if found, err := s.GetVolumes("id", Manga{}, &volumes); found || err != nil {
		t.Errorf("volumes: %v, %v", found, err)
	}
	if err := s.SetChapters("id", nil); err != nil {
		t.Error(err)
	}
	if found, err := s.GetChapters("id", Volume{}, &chapters); found || err != nil {
		t.Errorf("chapters: %v, %v", found, err)
	}
}

// one bucket per libmangal.CacheKind, of the provider
func TestBucketNames(t *testing.T) {
	var opened []string
	s, err := openStore(func(owner, bucket string) (gokv.Store, error) {
		opened = append(opened, owner+"/"+bucket)
		return syncmap.NewStore(syncmap.DefaultOptions), nil
	}, "mango-test", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := []string{"mango-test/searches", "mango-test/mangas", "mango-test/metadata", "mango-test/volumes", "mango-test/chapters", "mango-test/chapter-manga", "mango-test/mirrors", "mango-test/other"}
	if !slices.Equal(opened, want) {
		t.Errorf("opened %v, want %v", opened, want)
	}
}

// cache hits go to Options.Debug, prefixed with the provider id
func TestStoreDebug(t *testing.T) {
	var lines []string
	options := DefaultOptions()
	options.Debug = func(format string, a ...any) { lines = append(lines, fmt.Sprintf(format, a...)) }
	loader := &Loader{
		ID: "mango-test", Name: "Test", Version: "0.1.0",
		Options: options,
		F:       func(context.Context, *Logger) (Functions, error) { return Functions{}, nil },
	}
	p, err := loader.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	store := p.(*Provider).store
	var mangas []mangadata.Manga
	if found, _ := store.GetMangas("q", &mangas); found || len(lines) != 0 {
		t.Fatalf("miss: %t, %v", found, lines)
	}
	if err := store.SetMangas("q", []mangadata.Manga{&Manga{ID: "a"}}); err != nil {
		t.Fatal(err)
	}
	if found, _ := store.GetMangas("q", &mangas); !found || !slices.Equal(lines, []string{"mango-test: searches q cached"}) {
		t.Errorf("hit: %t, %v", found, lines)
	}
}

// under libmangal.Fresh the provider asks the site again and replaces the cached answer
func TestStoreFresh(t *testing.T) {
	asked := 0
	p := &Provider{store: NewMemoryStore(), log: &Logger{}}
	p.F.SearchMangas = func(_ context.Context, store Store, query string) ([]mangadata.Manga, error) {
		var mangas []mangadata.Manga
		if found, err := store.GetMangas(query, &mangas); err != nil || found {
			return mangas, err
		}
		asked++
		mangas = []mangadata.Manga{&Manga{ID: fmt.Sprint(asked)}}
		return mangas, store.SetMangas(query, mangas)
	}
	search := func(ctx context.Context) string {
		t.Helper()
		mangas, err := p.SearchMangas(ctx, "q")
		if err != nil {
			t.Fatal(err)
		}
		return mangas[0].(*Manga).ID
	}
	ctx := context.Background()
	if id := search(ctx); id != "1" {
		t.Errorf("first: %s", id)
	}
	if id := search(ctx); id != "1" || asked != 1 {
		t.Errorf("cached: %s, asked %d", id, asked)
	}
	if id := search(libmangal.Fresh(ctx)); id != "2" || asked != 2 {
		t.Errorf("fresh: %s, asked %d", id, asked)
	}
	if id := search(ctx); id != "2" || asked != 2 {
		t.Errorf("replaced: %s, asked %d", id, asked)
	}
}

// a manga, metadata and a chapter's manga id come back as they were stored
func TestStoreKinds(t *testing.T) {
	s := NewMemoryStore()
	var meta metadata.Metadata = &mangadata.Metadata{EnglishTitle: "A"}
	if err := errors.Join(s.SetManga("a", &Manga{ID: "a", Metadata_: &meta}), s.SetMetadata("a", meta), s.SetChapterManga("u", "a")); err != nil {
		t.Fatal(err)
	}
	var manga mangadata.Manga
	var gotMeta metadata.Metadata
	if found, err := s.GetManga("a", &manga); !found || err != nil || manga.Info().ID != "a" || manga.Metadata().Title() != "A" {
		t.Errorf("manga: %v, %v, %v", manga, found, err)
	}
	if found, err := s.GetMetadata("a", &gotMeta); !found || err != nil || gotMeta.Title() != "A" {
		t.Errorf("metadata: %v, %v, %v", gotMeta, found, err)
	}
	if id, found, err := s.GetChapterManga("u"); !found || err != nil || id != "a" {
		t.Errorf("chapter manga: %q, %v, %v", id, found, err)
	}
	if _, found, _ := s.forContext(libmangal.Fresh(context.Background())).GetChapterManga("u"); found {
		t.Error("found under Fresh")
	}
}
