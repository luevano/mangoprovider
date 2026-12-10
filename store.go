package mangoprovider

import (
	"context"
	"encoding/gob"
	"errors"
	"fmt"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/philippgille/gokv"
	"github.com/philippgille/gokv/encoding"
	"github.com/philippgille/gokv/syncmap"
)

// The buckets' names before the store opened one per libmangal.CacheKind.
//
// Deprecated: The store opens one bucket per libmangal.CacheKind it keeps, these are the
// kinds of the buckets they were.
const (
	CacheBucketNameMangas   = string(libmangal.CacheSearches)
	CacheBucketNameVolumes  = string(libmangal.CacheVolumes)
	CacheBucketNameChapters = string(libmangal.CacheChapters)
	CacheBucketNameMirrors  = string(libmangal.CacheMirrors)
)

// LegacyCacheBucketNames: The buckets' names up to v0.21.0 ("mangas", "volumes", "chapters",
// "mirrors"), e.g. for migrating old caches. Nothing reads them anymore, the cache is disposable.
var LegacyCacheBucketNames = []string{"mangas", "volumes", "chapters", "mirrors"}

// the cached slices hold interfaces, gob needs the concrete types (same names as mangal's)
func init() {
	gob.RegisterName("mango-manga", &Manga{})
	gob.RegisterName("mango-volume", &Volume{})
	gob.RegisterName("mango-chapter", &Chapter{})
	gob.RegisterName("mango-page", &Page{})
	gob.RegisterName("provider-metadata", &mangadata.Metadata{})
}

// Store is the provider's cache, one bucket per libmangal.CacheKind.
//
// Volumes and chapters get their manga (volume) set again when read, as the decoded copies
// point to another one and SetMetadata wouldn't reach it.
//
// The buckets are opened once when the provider loads and closed with it.
type Store struct {
	searches, mangas, metadata, volumes, chapters, chapterManga, mirrors, other gokv.Store
	log                                                                         *Logger
	// fresh: Get* miss so the site is asked again, Set* still replace the cached copy
	fresh bool
	// debug: Optional, see Options.Debug
	debug func(format string, a ...any)
}

// forContext: The store to use under ctx, see libmangal.Fresh.
func (s Store) forContext(ctx context.Context) Store {
	s.fresh = libmangal.IsFresh(ctx)
	return s
}

func openStore(open libmangal.CacheStoreFunc, owner string, log *Logger) (Store, error) {
	s := Store{log: log}
	for _, b := range []struct {
		kind  libmangal.CacheKind
		store *gokv.Store
	}{
		{libmangal.CacheSearches, &s.searches},
		{libmangal.CacheMangas, &s.mangas},
		{libmangal.CacheMetadata, &s.metadata},
		{libmangal.CacheVolumes, &s.volumes},
		{libmangal.CacheChapters, &s.chapters},
		{libmangal.CacheChapterManga, &s.chapterManga},
		{libmangal.CacheMirrors, &s.mirrors},
		{libmangal.CacheOther, &s.other},
	} {
		st, err := open(owner, string(b.kind))
		if err != nil {
			return Store{}, errors.Join(fmt.Errorf("open cache %s: %w", b.kind, err), s.Close())
		}
		*b.store = st
	}
	return s, nil
}

func (s Store) Close() error {
	var errs []error
	for _, st := range []gokv.Store{s.searches, s.mangas, s.metadata, s.volumes, s.chapters, s.chapterManga, s.mirrors, s.other} {
		if st != nil {
			errs = append(errs, st.Close())
		}
	}
	return errors.Join(errs...)
}

// get: v from the bucket of the kind, not found under Fresh.
func (s Store) get(st gokv.Store, kind libmangal.CacheKind, key string, v any) (bool, error) {
	if st == nil || s.fresh {
		return false, nil
	}
	found, err := st.Get(key, v)
	if err != nil || !found {
		return false, err
	}
	s.log.Log("cache: found %s %q", kind, key)
	if s.debug != nil {
		s.debug("%s %s cached", kind, key)
	}
	return true, nil
}

func set(st gokv.Store, key string, v any) error {
	if st == nil {
		return nil
	}
	return st.Set(key, v)
}

// GetMirror: the mirror that last worked for the provider, if it hasn't expired.
func (s Store) GetMirror(providerID string) (string, bool, error) {
	var mirror string
	if s.mirrors == nil {
		return "", false, nil
	}
	found, err := s.mirrors.Get(providerID, &mirror)
	return mirror, found, err
}

func (s Store) SetMirror(providerID, mirror string) error {
	return set(s.mirrors, providerID, mirror)
}

func (s Store) DeleteMirror(providerID string) error {
	if s.mirrors == nil {
		return nil
	}
	return s.mirrors.Delete(providerID)
}

// SetMangas: The results of a search, by what identifies it (the query and what else
// changes the results).
func (s Store) SetMangas(key string, mangas []mangadata.Manga) error {
	return set(s.searches, key, mangas)
}

func (s Store) GetMangas(key string, mangas *[]mangadata.Manga) (bool, error) {
	return s.get(s.searches, libmangal.CacheSearches, key, mangas)
}

// SetManga: A manga by its id (and what else changes it, e.g. the language).
func (s Store) SetManga(key string, manga mangadata.Manga) error {
	return set(s.mangas, key, &manga)
}

func (s Store) GetManga(key string, manga *mangadata.Manga) (bool, error) {
	found, err := s.get(s.mangas, libmangal.CacheMangas, key, manga)
	return found && *manga != nil, err
}

// SetMetadata: A manga's metadata, by manga id.
func (s Store) SetMetadata(mangaID string, meta metadata.Metadata) error {
	return set(s.metadata, mangaID, &meta)
}

func (s Store) GetMetadata(mangaID string, meta *metadata.Metadata) (bool, error) {
	found, err := s.get(s.metadata, libmangal.CacheMetadata, mangaID, meta)
	return found && *meta != nil, err
}

// SetChapterManga: The manga id of the chapter at the URL.
func (s Store) SetChapterManga(chapterURL, mangaID string) error {
	return set(s.chapterManga, chapterURL, mangaID)
}

func (s Store) GetChapterManga(chapterURL string) (string, bool, error) {
	var id string
	found, err := s.get(s.chapterManga, libmangal.CacheChapterManga, chapterURL, &id)
	return id, found && id != "", err
}

// Set: Anything else the provider keeps (libmangal.CacheOther).
func (s Store) Set(key string, v any) error {
	return set(s.other, key, v)
}

func (s Store) Get(key string, v any) (bool, error) {
	return s.get(s.other, libmangal.CacheOther, key, v)
}

// SetVolumes: A manga's volumes, by its id (and what else changes them).
func (s Store) SetVolumes(key string, volumes []mangadata.Volume) error {
	return set(s.volumes, key, volumes)
}

func (s Store) GetVolumes(key string, manga Manga, volumes *[]mangadata.Volume) (bool, error) {
	var foundVolumes []mangadata.Volume
	found, err := s.get(s.volumes, libmangal.CacheVolumes, key, &foundVolumes)
	if err != nil {
		return false, err
	}
	if found {
		// Need to re-set the manga, as the read data will point to a different address
		var updatedVolumes []mangadata.Volume
		for _, v := range foundVolumes {
			v, ok := v.(*Volume)
			if !ok {
				// e.g. written by an older version, fetch it again
				return false, nil
			}
			v.Manga_ = &manga
			updatedVolumes = append(updatedVolumes, v)
		}
		*volumes = updatedVolumes
		return true, nil
	}
	return false, nil
}

// SetChapters: A volume's chapters, by its manga's id (and what else changes them).
func (s Store) SetChapters(key string, chapters []mangadata.Chapter) error {
	return set(s.chapters, key, chapters)
}

func (s Store) GetChapters(key string, volume Volume, chapters *[]mangadata.Chapter) (bool, error) {
	var foundChapters []mangadata.Chapter
	found, err := s.get(s.chapters, libmangal.CacheChapters, key, &foundChapters)
	if err != nil {
		return false, err
	}
	if found {
		// Need to re-set the volume, as the read data will point to a different address
		var updatedChapters []mangadata.Chapter
		for _, c := range foundChapters {
			c, ok := c.(*Chapter)
			if !ok {
				// e.g. written by an older version, fetch it again
				return false, nil
			}
			c.Volume_ = &volume
			updatedChapters = append(updatedChapters, c)
		}
		*chapters = updatedChapters
		return true, nil
	}
	return false, nil
}

// NewMemoryStore: A Store in memory, like DefaultOptions' CacheStore (e.g. for tests).
func NewMemoryStore() Store {
	s, _ := openStore(func(string, string) (gokv.Store, error) {
		return syncmap.NewStore(syncmap.Options{Codec: encoding.Gob}), nil
	}, "", nil)
	return s
}
