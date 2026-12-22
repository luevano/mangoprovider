package mangaplus

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangoplus"
	mango "github.com/luevano/mangoprovider"
)

func (p *plus) VolumeChapters(ctx context.Context, store mango.Store, volume mango.Volume) ([]mangadata.Chapter, error) {
	var chapters []mangadata.Chapter

	mangaID := volume.Manga_.ID
	cacheID := p.cacheKey(mangaID)
	if p.freeDevice() {
		// apart: a subscription added later opens what this list marks
		cacheID += "-free"
	}
	found, err := store.GetChapters(cacheID, volume, &chapters)
	if err != nil {
		return nil, err
	}
	if found {
		return chapters, nil
	}

	err = p.searchChapters(ctx, &chapters, volume, mangaID)
	if err != nil {
		return nil, err
	}

	err = store.SetChapters(cacheID, chapters)
	if err != nil {
		return nil, err
	}

	return chapters, nil
}

func (p *plus) searchChapters(ctx context.Context, chapters *[]mangadata.Chapter, volume mango.Volume, id string) error {
	mangaDetails, err := p.client.Manga.GetContext(ctx, id)
	if err != nil {
		return err
	}
	chapterList := mangaDetails.ChapterListV2

	// All chapters are assumed to come in order, there is no other way to deal
	// with extra/bonus chapters (if they don't come with a number)
	taken := map[float32]bool{}
	for _, chapter := range chapterList {
		if n, ok := mango.ParseChapterNumber(chapter.Name); ok {
			taken[n] = true
		}
	}
	lastNumber := float32(0.0)
	for _, chapter := range chapterList {
		if chapter.ChapterId == 0 {
			p.log.Log("skipping chapter %q: no id", chapter.Name)
			continue
		}
		title := chapter.Name
		if chapter.SubTitle != "" {
			title = mango.ParseChapterTitle(chapter.SubTitle)
		}
		c := mango.Chapter{
			Title:           title,
			ID:              strconv.Itoa(int(chapter.ChapterId)),
			URL:             fmt.Sprintf("%sviewer/%d", website, chapter.ChapterId),
			Number:          parseChapterNumber(chapter.Name, lastNumber, taken),
			Date:            parseTSSecs(chapter.StartTimeStamp),
			ScanlationGroup: "MangaPlus",
			Volume_:         &volume,
		}
		if p.freeDevice() {
			c.Unavailable = needsPlan(chapter.ChapterType)
		}
		*chapters = append(*chapters, &c)
		lastNumber = c.Number
	}
	return nil
}

// freeDevice: whether the app api is used without a subscription's secret.
func (p *plus) freeDevice() bool {
	return p.options.Secret == "" && !p.client.WebAPI()
}

// needsPlan: Why a free device can't open the chapter, empty if it can. The api refuses only
// these two (11301, checked 2026-12-21): it opens the first-read-free ones however often.
func needsPlan(t mangoplus.ChapterType) string {
	switch t {
	case mangoplus.ChapterType_STANDARD:
		return "needs a MangaPlus standard subscription"
	case mangoplus.ChapterType_DELUXE:
		return "needs a MangaPlus deluxe subscription"
	}
	return ""
}

// parseChapterNumber: The chapter's number, extras get a free one (added to taken) after lastNumber.
func parseChapterNumber(s string, lastNumber float32, taken map[float32]bool) float32 {
	number, ok := mango.ParseChapterNumber(s)
	// extras have no number, or repeat the last one
	if !ok || number == lastNumber {
		number = mango.NextFreeExtraNumber(lastNumber, taken)
		taken[number] = true
	}
	return number
}

// parseTSSecs: The date of the timestamp, none for 0 (not given).
func parseTSSecs(timestamp int64) metadata.Date {
	if timestamp == 0 {
		return metadata.Date{}
	}
	ts := time.Unix(timestamp, 0).UTC()
	return mango.DateOf(ts)
}
