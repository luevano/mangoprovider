package mangadex

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangodex"
)

// ChapterLanguages lists the chapters with the numbers in every language, a page of 100 (the
// most MangaDex gives) per request.
func (d *dex) ChapterLanguages(ctx context.Context, mangaID string, numbers []float32) ([]libmangal.ChapterLanguages, error) {
	const limit = 100
	params := url.Values{"manga": {mangaID}, "limit": {strconv.Itoa(limit)}}
	for _, n := range numbers {
		params.Add("chapter[]", strconv.FormatFloat(float64(n), 'f', -1, 32))
	}
	for _, r := range []mangodex.ContentRating{mangodex.ContentRatingSafe, mangodex.ContentRatingSuggestive, mangodex.ContentRatingErotica, mangodex.ContentRatingPorn} {
		params.Add("contentRating[]", string(r))
	}
	found := map[float32][]string{}
	for offset := 0; offset+limit <= maxResults; offset += limit {
		params.Set("offset", strconv.Itoa(offset))
		list, err := d.client.Chapter.ListContext(ctx, params)
		if err != nil {
			return nil, err
		}
		for _, ch := range list {
			n, err := strconv.ParseFloat(ch.GetChapterNum(), 32)
			if err != nil {
				continue
			}
			if l := ch.Attributes.TranslatedLanguage; !slices.Contains(found[float32(n)], l) {
				found[float32(n)] = append(found[float32(n)], l)
			}
		}
		if len(list) < limit {
			break
		}
	}
	out := make([]libmangal.ChapterLanguages, 0, len(found))
	for n, languages := range found {
		slices.Sort(languages)
		out = append(out, libmangal.ChapterLanguages{Number: n, Languages: languages})
	}
	slices.SortFunc(out, func(a, b libmangal.ChapterLanguages) int { return cmp.Compare(a.Number, b.Number) })
	return out, nil
}
