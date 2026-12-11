package mangaplus

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/lithammer/fuzzysearch/fuzzy"
	"github.com/luevano/mangoplus"
	mango "github.com/luevano/mangoprovider"
)

// maxTitleIDs: The most titles MangaIDsByTitle names, each costs its caller a request.
const maxTitleIDs = 3

// MangaIDByChapterURL gets the title of a chapter (https://mangaplus.shueisha.co.jp/viewer/<id>)
// from its viewer, the request reading it makes: the free client's, the subscription's
// only for a chapter the free one can't open.
func (p *plus) MangaIDByChapterURL(ctx context.Context, _ mango.Store, chapterURL string) (string, bool, error) {
	id, ok := viewerChapterID(chapterURL)
	if !ok {
		return "", false, nil
	}
	titleID, err := p.free.Page.TitleIDContext(ctx, id)
	if errors.Is(err, mangoplus.ErrSubscriptionRequired) && p.free != p.client {
		p.log.Log("chapter %s: subscription required, asking with the subscription", id)
		titleID, err = p.client.Page.TitleIDContext(ctx, id)
	}
	if errors.Is(err, mangoplus.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if titleID == 0 {
		return "", false, nil
	}
	return strconv.Itoa(int(titleID)), true, nil
}

// ChapterURLsByMangaID lists every chapter of the title's details (title_detailV3), with the
// free client: the app's chapter_list_v2 and the web api's chapter_list_group, the mid
// lists (what the website hides) too.
func (p *plus) ChapterURLsByMangaID(ctx context.Context, _ mango.Store, mangaID string) ([]string, error) {
	detail, err := p.free.Manga.GetContext(ctx, mangaID)
	if err != nil {
		return nil, err
	}
	chapters := slices.Clone(detail.ChapterListV2)
	for _, group := range detail.ChapterListGroup {
		chapters = slices.Concat(chapters, group.FirstChapterList, group.MidChapterList, group.LastChapterList)
	}
	seen := map[int32]bool{}
	var urls []string
	for _, chapter := range chapters {
		if id := chapter.GetChapterId(); id != 0 && !seen[id] {
			seen[id] = true
			urls = append(urls, fmt.Sprintf("%sviewer/%d", website, id))
		}
	}
	return urls, nil
}

// MangaIDsByTitle names the titles in the user's language closest to title (a case
// insensitive match first) from the free client's list of every title, cached.
func (p *plus) MangaIDsByTitle(ctx context.Context, store mango.Store, title string) ([]string, error) {
	language := mangoplus.StringToLanguage(p.filter.Language)
	cacheID := "titles-" + language.String()
	if p.free.WebAPI() {
		cacheID += "-web"
	}
	var titles []titleName
	found, err := store.Get(cacheID, &titles)
	if err != nil {
		return nil, err
	}
	if !found {
		all, err := p.free.Manga.AllContext(ctx, language)
		if err != nil {
			return nil, err
		}
		for _, t := range all {
			titles = append(titles, titleName{ID: strconv.Itoa(int(t.TitleId)), Title: t.Name})
		}
		if err := store.Set(cacheID, titles); err != nil {
			return nil, err
		}
	}

	type match struct {
		id   string
		rank int
	}
	var matches []match
	for _, info := range titles {
		switch {
		case strings.EqualFold(strings.TrimSpace(info.Title), strings.TrimSpace(title)):
			matches = append(matches, match{info.ID, -1})
		default:
			if rank := fuzzy.RankMatchNormalizedFold(title, info.Title); rank != -1 {
				matches = append(matches, match{info.ID, rank})
			}
		}
	}
	slices.SortStableFunc(matches, func(a, b match) int { return a.rank - b.rank })
	var ids []string
	for _, m := range matches[:min(len(matches), maxTitleIDs)] {
		ids = append(ids, m.id)
	}
	return ids, nil
}

// titleName: A title of the list of every title, as cached.
type titleName struct {
	ID, Title string
}

// viewerChapterID: The chapter id of a mangaplus.shueisha.co.jp/viewer/<id> URL.
func viewerChapterID(chapterURL string) (string, bool) {
	u, err := url.Parse(chapterURL)
	if err != nil || !strings.HasSuffix(u.Hostname(), "mangaplus.shueisha.co.jp") {
		return "", false
	}
	id, ok := strings.CutPrefix(strings.Trim(u.Path, "/"), "viewer/")
	if _, err := strconv.Atoi(id); !ok || err != nil {
		return "", false
	}
	return id, true
}
