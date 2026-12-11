package mangadex

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/mangodex"
	mango "github.com/luevano/mangoprovider"
)

// MangaIDByChapterURL gets the manga of a chapter (https://mangadex.org/chapter/<uuid>): each
// group's upload is its own chapter, so the uuid names one manga.
func (d *dex) MangaIDByChapterURL(ctx context.Context, _ mango.Store, chapterURL string) (string, bool, error) {
	id, ok := chapterUUID(chapterURL)
	if !ok {
		return "", false, nil
	}
	chapter, err := d.client.Chapter.GetContext(ctx, id, url.Values{})
	if errors.Is(err, mangodex.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	for _, rel := range chapter.Relationships {
		if rel.Type == mangodex.RelationshipTypeManga {
			return rel.ID.String(), true, nil
		}
	}
	return "", false, nil
}

// chapterIDsLimit: The most chapters a /chapter request takes (api.yaml get-chapter: ids[]
// "limited to 100 per request", limit maximum 100).
const chapterIDsLimit = 100

// MangaIDsByChapterURLs gets the manga of chapters (https://mangadex.org/chapter/<uuid>) 100 at
// a time from the chapter list (/chapter), with the same filters off as ChapterURLsByMangaID.
func (d *dex) MangaIDsByChapterURLs(ctx context.Context, _ mango.Store, chapterURLs []string) (map[string]string, error) {
	urls := map[string][]string{}
	var pending []string
	for _, chapterURL := range chapterURLs {
		id, ok := chapterUUID(chapterURL)
		if !ok {
			continue
		}
		id = strings.ToLower(id)
		if urls[id] == nil {
			pending = append(pending, id)
		}
		urls[id] = append(urls[id], chapterURL)
	}
	ids := map[string]string{}
	// without includeFuturePublishAt the chapters published later are hidden and with 1
	// they're all it lists (see ChapterURLsByMangaID): the ones still missing are asked again
	for _, future := range []bool{false, true} {
		var missing []string
		for batch := range slices.Chunk(pending, chapterIDsLimit) {
			params := url.Values{"ids[]": batch}
			params.Set("limit", strconv.Itoa(chapterIDsLimit))
			unfiltered(params)
			if future {
				params.Set("includeFuturePublishAt", "1")
			}
			chapters, err := d.client.Chapter.ListContext(ctx, params)
			if err != nil {
				return ids, err
			}
			found := map[string]bool{}
			for _, chapter := range chapters {
				for _, rel := range chapter.Relationships {
					if rel.Type == mangodex.RelationshipTypeManga {
						found[chapter.ID] = true
						for _, chapterURL := range urls[chapter.ID] {
							ids[chapterURL] = rel.ID.String()
						}
					}
				}
			}
			for _, id := range batch {
				if !found[id] {
					missing = append(missing, id)
				}
			}
		}
		pending = missing
	}
	return ids, nil
}

// unfiltered sets params to list chapters of any content rating (the default leaves out
// pornographic) and unavailable ones (includeUnavailable defaults to 0): api.yaml
// get-chapter and get-manga-id-feed, checked live 2026-12-02. includeEmptyPages and
// includeExternalUrl left out list both kinds.
func unfiltered(params url.Values) {
	for _, rating := range []mangodex.ContentRating{mangodex.ContentRatingSafe, mangodex.ContentRatingSuggestive, mangodex.ContentRatingErotica, mangodex.ContentRatingPorn} {
		params.Add("contentRating[]", string(rating))
	}
	params.Set("includeUnavailable", "1")
	params.Set("includeFutureUpdates", "1")
}

// feedLimit: The most chapters a feed page has (api.yaml feedParameters limit maximum).
const feedLimit = 500

// ChapterURLsByMangaID lists every chapter of the manga from its feed (/manga/{id}/feed): any
// language, group or content rating, retired, external, empty and future ones too.
func (d *dex) ChapterURLsByMangaID(ctx context.Context, _ mango.Store, mangaID string) ([]string, error) {
	params := url.Values{}
	params.Set("limit", strconv.Itoa(feedLimit))
	// oldest first: chapters uploaded while paging go at the end instead of moving the pages
	params.Set("order[createdAt]", mangodex.OrderAscending)
	unfiltered(params)
	// includeEmptyPages and includeExternalUrl left out list both kinds, but without
	// includeFuturePublishAt the future ones are hidden and with 1 they're all it lists
	// (checked 2026-12-02): a second listing for them
	var urls []string
	for _, future := range []bool{false, true} {
		if future {
			params.Set("includeFuturePublishAt", "1")
		}
		for offset := 0; ; offset += feedLimit {
			// MangaDex refuses an offset+limit over 10000, the rest are looked up one by one
			if offset+feedLimit > maxResults {
				d.log.Log("manga %s: chapter list cut at %d, MangaDex lists at most %d", mangaID, len(urls), maxResults)
				break
			}
			params.Set("offset", strconv.Itoa(offset))
			chapters, err := d.client.Chapter.GetMangaChaptersContext(ctx, mangaID, params)
			if err != nil {
				return nil, err
			}
			for _, chapter := range chapters {
				urls = append(urls, fmt.Sprintf("%schapter/%s", website, chapter.ID))
			}
			if len(chapters) < feedLimit {
				break
			}
		}
	}
	return urls, nil
}

// chapterUUID: The uuid of a mangadex.org/chapter/<uuid>[/<page>] URL.
func chapterUUID(chapterURL string) (string, bool) {
	u, err := url.Parse(chapterURL)
	if err != nil || !strings.HasSuffix(u.Hostname(), "mangadex.org") {
		return "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "chapter" || len(parts[1]) != 36 {
		return "", false
	}
	return parts[1], true
}
