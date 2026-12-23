package mangadex

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"

	"github.com/luevano/libmangal"
	mango "github.com/luevano/mangoprovider"
)

// MangaVolumeList is the manga's aggregate, of every language: a translation without volumes
// gets them from the others. A second request, of the set language, tells which chapters
// only the others have.
func (d *dex) MangaVolumeList(ctx context.Context, _ mango.Store, mangaID string) ([]libmangal.MangaVolume, error) {
	list, err := d.client.Volume.ListContext(ctx, mangaID, url.Values{})
	if err != nil {
		return nil, err
	}
	own := list
	if d.filter.Language != "" {
		if own, err = d.client.Volume.ListContext(ctx, mangaID, url.Values{"translatedLanguage[]": {d.filter.Language}}); err != nil {
			return nil, err
		}
	}
	out := make([]libmangal.MangaVolume, 0, len(list))
	for key, v := range list {
		// "none"
		number, err := strconv.ParseFloat(key, 32)
		if err != nil {
			number = 0
		}
		volume := libmangal.MangaVolume{Number: float32(number)}
		for chapter := range v.Chapters {
			if n, err := strconv.ParseFloat(chapter, 32); err == nil {
				volume.Chapters = append(volume.Chapters, float32(n))
				has := false
				if o := own[key]; o != nil {
					_, has = o.Chapters[chapter]
				}
				if !has {
					volume.OtherLanguages = append(volume.OtherLanguages, float32(n))
				}
			}
		}
		slices.Sort(volume.Chapters)
		slices.Sort(volume.OtherLanguages)
		out = append(out, volume)
	}
	slices.SortFunc(out, func(a, b libmangal.MangaVolume) int { return cmp.Compare(a.Number, b.Number) })
	return out, nil
}
