package mangaplus

import (
	"testing"

	"github.com/luevano/mangoplus"
)

func TestPlusToMangoMangaNoTitle(t *testing.T) {
	p := &plus{}
	if _, err := p.plusToMangoManga(&mangoplus.TitleDetailView{}); err == nil {
		t.Error("wanted an error for details without a title")
	}
	if _, err := p.plusToMangoManga(&mangoplus.TitleDetailView{Title: &mangoplus.Title{Name: "A"}}); err == nil {
		t.Error("wanted an error for a title without an id")
	}
	m, err := p.plusToMangoManga(&mangoplus.TitleDetailView{Title: &mangoplus.Title{TitleId: 1, Name: "A"}})
	if err != nil || m.ID != "1" || m.Title != "A" {
		t.Errorf("got %+v, %v", m, err)
	}
}

func TestViewerChapterID(t *testing.T) {
	for in, want := range map[string]string{
		"https://mangaplus.shueisha.co.jp/viewer/1000486": "1000486",
		"https://mangaplus.shueisha.co.jp/titles/100020":  "",
		"https://example.com/viewer/1000486":              "",
		"https://mangaplus.shueisha.co.jp/viewer/x":       "",
	} {
		if got, ok := viewerChapterID(in); got != want || ok != (want != "") {
			t.Errorf("viewerChapterID(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}
