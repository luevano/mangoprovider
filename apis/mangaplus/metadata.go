package mangaplus

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangoplus"
	mango "github.com/luevano/mangoprovider"
)

func (p *plus) toManga(titleDetail *mangoplus.TitleDetailView) (*mango.Manga, error) {
	if titleDetail.GetTitle().GetTitleId() == 0 {
		return nil, errors.New("no title in the details")
	}
	meta := p.toMetadata(titleDetail)
	var m metadata.Metadata = meta
	return &mango.Manga{
		Title:     meta.Title(),
		URL:       fmt.Sprintf("%stitles/%d", website, titleDetail.GetTitle().GetTitleId()),
		ID:        strconv.Itoa(int(titleDetail.GetTitle().GetTitleId())),
		Cover:     meta.Cover(),
		Banner:    meta.Banner(),
		Metadata_: &m,
	}, nil
}

func (p *plus) toMetadata(titleDetail *mangoplus.TitleDetailView) *mangadata.Metadata {
	title := titleDetail.GetTitle()

	var status metadata.Status
	switch titleDetail.GetTitleLabels().GetReleaseSchedule() {
	case mangoplus.ReleaseSchedule_COMPLETED, mangoplus.ReleaseSchedule_ONE_SHOT:
		status = metadata.StatusFinished
	// TODO: check what DISABLED is used for, maybe cancelled or not yet released
	case mangoplus.ReleaseSchedule_DISABLED, mangoplus.ReleaseSchedule_HIATUS:
		status = metadata.StatusHiatus
	default:
		status = metadata.StatusReleasing
	}
	// Only way to look at the start date is by looking at the very first chapter,
	// but there is no guarantee that the date of the first chapter is that of the
	// manga start date, as the chapter could've been released much later in time
	var date metadata.Date
	if chapters := titleDetail.GetChapterListV2(); len(chapters) != 0 {
		date = parseTSSecs(chapters[0].GetStartTimeStamp())
	}

	// Assume it is in english, there are no alternate titles (unless many other requests where to be performed).
	// Also using author as aritsts too, not much data provided, and there is no tag/genre data
	return &mangadata.Metadata{
		EnglishTitle:      title.GetName(),
		Summary:           titleDetail.GetOverview(),
		CoverImage:        title.GetPortraitImageUrl(),
		BannerImage:       titleDetail.GetTitleImageUrl(),
		AuthorList:        []string{title.GetAuthor()},
		ArtistList:        []string{title.GetAuthor()},
		DateStart:         date,
		PublicationStatus: status,
	}
}
