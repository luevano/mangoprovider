package mangapluscreators

import (
	"context"
	"fmt"

	"github.com/luevano/libmangal/mangadata"
	mango "github.com/luevano/mangoprovider"
)

func (c *mpc) SearchMangas(ctx context.Context, store mango.Store, query string) ([]mangadata.Manga, error) {
	var mangas []mangadata.Manga

	cacheID := fmt.Sprintf("%s-%s", query, c.filter.Language)
	found, err := store.GetMangas(cacheID, query, &mangas)
	if err != nil {
		return nil, err
	}
	if found {
		return mangas, nil
	}

	err = c.searchMangas(ctx, &mangas, query)
	if err != nil {
		return nil, err
	}

	err = store.SetMangas(cacheID, mangas)
	if err != nil {
		return nil, err
	}

	return mangas, nil
}

func (c *mpc) searchMangas(ctx context.Context, mangas *[]mangadata.Manga, query string) error {
	page := 1
	for {
		// Will default to english or the only available language
		titlesDTO, err := c.client.Manga.ListContext(ctx, query, c.filter.Language, page)
		if err != nil {
			return err
		}
		// no results may come without a list or pagination
		if titlesDTO.TitleList == nil || len(*titlesDTO.TitleList) == 0 {
			break
		}
		for _, title := range *titlesDTO.TitleList {
			*mangas = append(*mangas, c.toManga(title))
		}
		if titlesDTO.Pagination == nil || !titlesDTO.Pagination.HasNextPage() {
			break
		}
		page++
	}
	return nil
}
