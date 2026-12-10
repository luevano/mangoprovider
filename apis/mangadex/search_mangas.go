package mangadex

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangodex"
	mango "github.com/luevano/mangoprovider"
)

func (d *dex) SearchMangas(ctx context.Context, store mango.Store, query string) ([]mangadata.Manga, error) {
	var mangas []mangadata.Manga
	limit := 100
	params := d.getSearchMangasParams(query, limit)
	cacheID := fmt.Sprintf("%s-%s", params.Encode(), d.filter.String())

	found, err := store.GetMangas(cacheID, query, &mangas)
	if err != nil {
		return nil, err
	}
	if found {
		return mangas, nil
	}

	if err := d.searchMangas(ctx, &mangas, params, limit); err != nil {
		return nil, err
	}

	err = store.SetMangas(cacheID, mangas)
	if err != nil {
		return nil, err
	}

	return mangas, nil
}

// MangaByID gets the manga by its uuid.
func (d *dex) MangaByID(ctx context.Context, store mango.Store, id string) (mangadata.Manga, bool, error) {
	cacheID := "mid:" + id
	var mangas []mangadata.Manga
	if found, err := store.GetMangas(cacheID, cacheID, &mangas); err != nil {
		return nil, false, err
	} else if found && len(mangas) == 1 {
		return mangas[0], true, nil
	}

	params := url.Values{}
	params.Add("includes[]", string(mangodex.RelationshipTypeCoverArt))
	params.Add("includes[]", string(mangodex.RelationshipTypeAuthor))
	params.Add("includes[]", string(mangodex.RelationshipTypeArtist))
	manga, err := d.client.Manga.GetContext(ctx, id, params)
	if errors.Is(err, mangodex.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if manga == nil || manga.ID == "" {
		return nil, false, fmt.Errorf("GET manga %q: no manga in the response: %w", id, mango.ErrBadResponse)
	}
	m := d.toManga(manga)
	return m, true, store.SetMangas(cacheID, []mangadata.Manga{m})
}

// searchPages caps the search (100 results each, the most followed first), a short query
// matches thousands of mangas (and MangaDex refuses an offset+limit over 10000)
const searchPages = 5

// search of mangas by query and populate the list
func (d *dex) searchMangas(ctx context.Context, mangas *[]mangadata.Manga, params url.Values, limit int) error {
	offset := 0
	for page := 1; page <= searchPages; page++ {
		if page > 1 {
			d.log.Progress(ctx, 0, 0, "%d results so far, getting page %d", len(*mangas), page)
		}
		params.Set("offset", strconv.Itoa(offset))
		mangaList, total, err := d.client.Manga.ListWithTotalContext(ctx, params)
		if err != nil {
			return err
		}
		for _, manga := range mangaList {
			// a null in the list
			if manga == nil {
				continue
			}
			*mangas = append(*mangas, d.toManga(manga))
		}
		offset += limit
		// got them all
		if len(mangaList) < limit || offset >= total {
			break
		}
	}
	return nil
}

func (d *dex) getSearchMangasParams(query string, limit int) url.Values {
	params := url.Values{}
	params.Set("title", query)
	params.Set("limit", strconv.Itoa(limit))
	params.Set("order[followedCount]", mangodex.OrderDescending)
	params.Add("includes[]", string(mangodex.RelationshipTypeCoverArt))
	params.Add("includes[]", string(mangodex.RelationshipTypeAuthor))
	params.Add("includes[]", string(mangodex.RelationshipTypeArtist))

	ratings := []mangodex.ContentRating{mangodex.ContentRatingSafe, mangodex.ContentRatingSuggestive}
	if d.filter.NSFW {
		ratings = append(ratings, mangodex.ContentRatingPorn)
		ratings = append(ratings, mangodex.ContentRatingErotica)
	}
	for _, rating := range ratings {
		params.Add("contentRating[]", string(rating))
	}

	return params
}
