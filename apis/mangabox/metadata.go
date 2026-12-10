package mangabox

import (
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	mango "github.com/luevano/mangoprovider"
)

func (m *mangabox) toManga(slug, url, title, cover string, details *mangaDetails) *mango.Manga {
	meta := &mangadata.Metadata{
		EnglishTitle:      title,
		PublicationStatus: metadata.StatusUnknown,
	}
	if details != nil {
		meta.AuthorList = details.authors
		meta.GenreList = details.genres
		meta.Synonyms = details.alt
		meta.Summary = details.summary
		meta.PublicationStatus = mango.ParseStatus(details.status)
	}
	var md metadata.Metadata = meta
	return &mango.Manga{
		Title:     title,
		URL:       url,
		ID:        slug,
		Cover:     cover,
		Metadata_: &md,
	}
}
