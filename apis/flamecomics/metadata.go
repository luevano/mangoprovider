package flamecomics

import (
	"strconv"
	"strings"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	mango "github.com/luevano/mangoprovider"
)

func toManga(s series) *mango.Manga {
	id := strconv.Itoa(s.ID)
	cover := ""
	if s.Cover != "" {
		cover = cdn + id + "/" + s.Cover
	}
	var alt []string
	for _, t := range s.AltTitles {
		if t = strings.TrimSpace(t); t != "" {
			alt = append(alt, t)
		}
	}
	var meta metadata.Metadata = &mangadata.Metadata{
		EnglishTitle:      s.Title,
		Synonyms:          alt,
		PublicationFormat: s.Type,
		Summary:           s.Description,
		AuthorList:        s.Author,
		ArtistList:        s.Artist,
		GenreList:         s.Categories,
		DateStart:         metadata.Date{Year: s.Year},
		PublicationStatus: mango.ParseStatus(s.Status),
		CountryOfOrigin:   s.Country,
	}
	return &mango.Manga{
		Title:     s.Title,
		URL:       website + "series/" + id,
		ID:        id,
		Cover:     cover,
		Metadata_: &meta,
	}
}
