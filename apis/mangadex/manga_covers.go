package mangadex

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangodex"
	mango "github.com/luevano/mangoprovider"
)

// coverLimit: The most covers a page of /cover has (api.yaml get-cover limit maximum).
const coverLimit = 100

func coverURL(mangaID, fileName string) string {
	return fmt.Sprintf("%scovers/%s/%s", website, mangaID, fileName)
}

// MangaCovers lists the manga's covers of every volume and language from /cover, those
// without a volume last.
func (d *dex) MangaCovers(ctx context.Context, _ mango.Store, mangaID string) ([]libmangal.MangaCover, error) {
	params := url.Values{}
	params.Set("manga[]", mangaID)
	params.Set("limit", strconv.Itoa(coverLimit))
	params.Set("order[createdAt]", mangodex.OrderAscending)
	var out []libmangal.MangaCover
	for offset := 0; offset+coverLimit <= maxResults; offset += coverLimit {
		params.Set("offset", strconv.Itoa(offset))
		covers, err := d.client.Cover.ListContext(ctx, params)
		if err != nil {
			return nil, err
		}
		for _, c := range covers {
			full := coverURL(mangaID, c.Attributes.FileName)
			cover := libmangal.MangaCover{URL: full, Thumbnail: full + ".512.jpg", Locale: c.Attributes.Locale}
			if c.Attributes.Volume != nil {
				cover.Volume = *c.Attributes.Volume
			}
			out = append(out, cover)
		}
		if len(covers) < coverLimit {
			break
		}
	}
	// MangaDex's order[volume] is of the text: 10 before 2
	slices.SortStableFunc(out, func(a, b libmangal.MangaCover) int {
		return cmp.Or(cmp.Compare(volumeOrder(a.Volume), volumeOrder(b.Volume)), cmp.Compare(a.Locale, b.Locale))
	})
	return out, nil
}

func volumeOrder(volume string) float64 {
	n, err := strconv.ParseFloat(volume, 64)
	if err != nil {
		return 1e9
	}
	return n
}
