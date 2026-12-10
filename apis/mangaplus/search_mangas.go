package mangaplus

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"

	"github.com/lithammer/fuzzysearch/fuzzy"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangoplus"
	mango "github.com/luevano/mangoprovider"
)

func (p *plus) SearchMangas(ctx context.Context, store mango.Store, query string) ([]mangadata.Manga, error) {
	var mangas []mangadata.Manga
	cacheID := p.cacheKey(fmt.Sprintf("%s-%s-%s", query, p.filter.Language, p.options.Quality))

	found, err := store.GetMangas(cacheID, query, &mangas)
	if err != nil {
		return nil, err
	}
	if found {
		return mangas, nil
	}

	if err := p.searchMangas(ctx, &mangas, query); err != nil {
		return nil, err
	}

	err = store.SetMangas(cacheID, mangas)
	if err != nil {
		return nil, err
	}

	return mangas, nil
}

// MangaByID gets the title by its number.
func (p *plus) MangaByID(ctx context.Context, store mango.Store, id string) (mangadata.Manga, bool, error) {
	cacheID := p.cacheKey("mid:" + id)
	var mangas []mangadata.Manga
	if found, err := store.GetMangas(cacheID, cacheID, &mangas); err != nil {
		return nil, false, err
	} else if found && len(mangas) == 1 {
		return mangas[0], true, nil
	}

	titleDetail, err := p.client.Manga.GetContext(ctx, id)
	if errors.Is(err, mangoplus.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	m, err := p.toManga(titleDetail)
	if err != nil {
		return nil, false, fmt.Errorf("title %s: %w", id, err)
	}
	return m, true, store.SetMangas(cacheID, []mangadata.Manga{m})
}

const maxSearchResults = 20

func (p *plus) searchMangas(ctx context.Context, mangas *[]mangadata.Manga, query string) error {
	// Will default to english
	prefLang := mangoplus.StringToLanguage(p.filter.Language)
	titles, err := p.client.Manga.AllContext(ctx, prefLang)
	if err != nil {
		return err
	}

	type match struct {
		title *mangoplus.Title
		rank  int // lower is a closer match
	}
	var matches []match
	for _, title := range titles {
		rank := fuzzy.RankMatchNormalizedFold(query, title.Name)
		if rank != -1 {
			matches = append(matches, match{title, rank})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].rank < matches[j].rank
	})

	// Each match needs its own request for the details, too slow for broad queries
	if len(matches) > maxSearchResults {
		p.log.Log("%d mangas found for %q, only using the best %d", len(matches), query, maxSearchResults)
		matches = matches[:maxSearchResults]
	}

	for i, m := range matches {
		if len(matches) > 1 {
			p.log.Progress(ctx, i+1, len(matches), "getting the details of the results:")
		}
		// Search for the titleDetail details and use that instead (contains more data)
		titleDetail, err := p.client.Manga.GetContext(ctx, strconv.Itoa(int(m.title.TitleId)))
		if err != nil {
			return err
		}
		if titleDetail.GetTitle() == nil {
			titleDetail.Title = m.title
		}
		manga, err := p.toManga(titleDetail)
		if err != nil {
			return fmt.Errorf("title %d: %w", m.title.GetTitleId(), err)
		}
		*mangas = append(*mangas, manga)
	}
	return nil
}
