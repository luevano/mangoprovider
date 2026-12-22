package mangaplus

import (
	"context"
	"testing"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangoplus"
	mango "github.com/luevano/mangoprovider"
)

func TestParseChapterNumber(t *testing.T) {
	// names as MangaPlus sends them, in order
	names := []string{"#001", "#002", "ex", "#003", "#003", "#004-5"}
	want := []float32{1, 2, 2.5, 3, 3.5, 4.5}

	taken := map[float32]bool{1: true, 2: true, 3: true, 4.5: true}
	var last float32
	for i, name := range names {
		got := parseChapterNumber(name, last, taken)
		if got != want[i] {
			t.Errorf("%q after %v: wanted %v, got %v", name, last, want[i], got)
		}
		last = got
	}
}

func TestParseTSSecsIsUTC(t *testing.T) {
	local := time.Local
	time.Local = time.FixedZone("UTC+14", 14*60*60)
	defer func() { time.Local = local }()

	// 2024-01-01 12:00 UTC is already the 2nd at UTC+14
	got := parseTSSecs(time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC).Unix())
	if want := (metadata.Date{Year: 2024, Month: 1, Day: 1}); got != want {
		t.Errorf("wanted %v, got %v", want, got)
	}
	if got := parseTSSecs(0); got != (metadata.Date{}) {
		t.Errorf("no timestamp: %v", got)
	}
}

// a free device's list says which chapters need a subscription, the account's own doesn't,
// from the same cache; first-read-free ones open however often, so they stay
func TestChaptersNeedingASubscription(t *testing.T) {
	store := mango.NewMemoryStore()
	volume := mango.Volume{Manga_: &mango.Manga{ID: "100310"}}
	for _, tt := range []struct {
		secret string
		marked bool
	}{{"", true}, {paidSecret, false}} {
		p, _, _ := loadFakePlus(t, mangoplus.APIApp, tt.secret, freeSecret)
		detail, err := p.client.Manga.Get("100310")
		if err != nil {
			t.Fatal(err)
		}
		chapters, err := p.VolumeChapters(context.Background(), store, volume)
		if err != nil {
			t.Fatal(err)
		}
		marked := 0
		for i, ch := range chapters {
			want := ""
			if tt.marked {
				want = needsPlan(detail.ChapterListV2[i].ChapterType)
			}
			if got := ch.Info().Unavailable; got != want {
				t.Errorf("secret %q, chapter %v: unavailable %q, want %q", tt.secret, ch.Info().Number, got, want)
			}
			if ch.Info().Unavailable != "" {
				marked++
			}
		}
		if (marked > 0) != tt.marked {
			t.Errorf("secret %q: %d of %d marked", tt.secret, marked, len(chapters))
		}
	}
	for _, open := range []mangoplus.ChapterType{mangoplus.ChapterType_FREE, mangoplus.ChapterType_FREE_FOR_FIRST_TIME, mangoplus.ChapterType_LOCKED_AFTER_FREE_READ} {
		if got := needsPlan(open); got != "" {
			t.Errorf("%v: %q", open, got)
		}
	}
}
