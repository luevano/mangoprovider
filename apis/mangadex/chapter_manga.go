package mangadex

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/luevano/mangodex"
	mango "github.com/luevano/mangoprovider"
)

// ChapterMangaID gets the manga of a chapter (https://mangadex.org/chapter/<uuid>): each
// group's upload is its own chapter, so the uuid names one manga.
func (d *dex) ChapterMangaID(ctx context.Context, _ mango.Store, chapterURL string) (string, bool, error) {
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
