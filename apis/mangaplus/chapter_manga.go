package mangaplus

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/luevano/mangoplus"
	mango "github.com/luevano/mangoprovider"
)

// ChapterMangaID gets the title of a chapter (https://mangaplus.shueisha.co.jp/viewer/<id>)
// from its viewer, the request reading it makes.
func (p *plus) ChapterMangaID(ctx context.Context, _ mango.Store, chapterURL string) (string, bool, error) {
	id, ok := viewerChapterID(chapterURL)
	if !ok {
		return "", false, nil
	}
	titleID, err := p.client.Page.TitleIDContext(ctx, id)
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
