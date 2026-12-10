package asurascans

import (
	"strings"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	mango "github.com/luevano/mangoprovider"
)

func toManga(s series) *mango.Manga {
	var alt, genres, authors, artists []string
	if len(s.AltTitles) == 0 && s.AlternativeTitles != "" {
		s.AltTitles = strings.Split(s.AlternativeTitles, " • ")
	}
	for _, t := range s.AltTitles {
		if t = strings.TrimSpace(t); t != "" {
			alt = append(alt, t)
		}
	}
	for _, g := range s.Genres {
		genres = append(genres, g.Name)
	}
	if s.Author != "" {
		authors = []string{s.Author}
	}
	if s.Artist != "" {
		artists = []string{s.Artist}
	}
	// the public url has a "-<hash>" suffix the api doesn't need
	mangaURL := website + "comics/" + s.Slug
	if s.PublicURL != "" {
		mangaURL = strings.TrimSuffix(website, "/") + s.PublicURL
	}
	var meta metadata.Metadata = &mangadata.Metadata{
		EnglishTitle:      s.Title,
		Synonyms:          alt,
		PublicationFormat: s.Type,
		Summary:           s.Description,
		AuthorList:        authors,
		ArtistList:        artists,
		GenreList:         genres,
		PublicationStatus: mango.ParseStatus(s.Status),
		CountryOfOrigin:   mango.CountryOfType(s.Type),
	}
	return &mango.Manga{
		Title:     s.Title,
		URL:       mangaURL,
		ID:        s.Slug,
		Cover:     s.Cover,
		Metadata_: &meta,
	}
}
