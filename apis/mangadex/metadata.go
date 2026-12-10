package mangadex

import (
	"fmt"
	"strings"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangodex"
	mango "github.com/luevano/mangoprovider"
)

func (d *dex) toManga(manga *mangodex.Manga) *mango.Manga {
	meta := d.toMetadata(manga)

	// Preferred language first, then english/romaji/native, then anything
	mangaTitle := manga.GetTitle(d.filter.Language, false)
	if mangaTitle == "" {
		mangaTitle = meta.Title()
	}
	if mangaTitle == "" {
		mangaTitle = manga.GetTitle(d.filter.Language, true)
	}

	var m metadata.Metadata = meta
	return &mango.Manga{
		Title:     mangaTitle,
		URL:       fmt.Sprintf("%stitle/%s", website, manga.ID),
		ID:        manga.ID,
		Cover:     meta.CoverImage,
		Metadata_: &m,
	}
}

func (d *dex) toMetadata(manga *mangodex.Manga) *mangadata.Metadata {
	// romaji/native depend on the original language, e.g. "ko-ro"/"ko" for manhwa
	original := manga.Attributes.OriginalLanguage
	englishTitle := manga.GetTitle("en", false)
	romajiTitle := manga.GetTitle(original+"-ro", false)
	nativeTitle := manga.GetTitle(original, false)

	// every other title, in the order MangaDex lists them (case-insensitive duplicates skipped)
	altTitles := []string{}
	seen := map[string]bool{}
	for _, title := range []string{englishTitle, romajiTitle, nativeTitle} {
		seen[strings.ToLower(title)] = true
	}
	for _, titles := range []mangodex.LocalisedStrings{manga.Attributes.Title, manga.Attributes.AltTitles} {
		for _, title := range titles.List {
			key := strings.ToLower(title.Value)
			if !seen[key] {
				seen[key] = true
				altTitles = append(altTitles, title.Value)
			}
		}
	}

	var covers []string
	var authors []string
	var artists []string
	for _, relationship := range manga.Relationships {
		switch relationship.Type {
		case mangodex.RelationshipTypeCoverArt:
			coverRel, _ := relationship.Attributes.(*mangodex.CoverAttributes)
			covers = append(covers, coverRel.FileName)
		case mangodex.RelationshipTypeAuthor:
			authorRel, _ := relationship.Attributes.(*mangodex.AuthorAttributes)
			authors = append(authors, authorRel.Name)
		case mangodex.RelationshipTypeArtist:
			// Same type of attribute as Author
			artistRel, _ := relationship.Attributes.(*mangodex.AuthorAttributes)
			artists = append(artists, artistRel.Name)
		default:
			continue
		}
	}

	var cover string
	if len(covers) != 0 {
		cover = fmt.Sprintf("%scovers/%s/%s", website, manga.ID, covers[0])
	}

	var tags []string
	var genres []string

	for _, tag := range manga.Attributes.Tags {
		name := tag.GetName(d.filter.Language, true)
		// content warnings (gore, sexual violence) stay tags, like the themes and formats
		if tag.Attributes.Group == mangodex.TagGroupGenre {
			genres = append(genres, name)
			continue
		}
		tags = append(tags, name)
	}

	var date metadata.Date
	if manga.Attributes.Year != nil {
		// mangadex doesn't provide start month/day
		date = metadata.Date{Year: *manga.Attributes.Year}
	}

	status := metadata.StatusUnknown
	if manga.Attributes.Status != nil {
		switch *manga.Attributes.Status {
		case mangodex.PublicationStatusOngoing:
			status = metadata.StatusReleasing
		case mangodex.PublicationStatusCompleted:
			status = metadata.StatusFinished
		case mangodex.PublicationStatusHiatus:
			status = metadata.StatusHiatus
		case mangodex.PublicationStatusCancelled:
			status = metadata.StatusCancelled
		}
	}

	var externalIDs []metadata.ID
	for _, c := range []struct {
		code   metadata.IDCode
		source metadata.IDSource
	}{
		{metadata.IDCodeAnilist, metadata.IDSourceAnilist},
		{metadata.IDCodeMyAnimeList, metadata.IDSourceMyAnimeList},
		{metadata.IDCodeKitsu, metadata.IDSourceKitsu},
		{metadata.IDCodeMangaUpdates, metadata.IDSourceMangaUpdates},
		{metadata.IDCodeAnimePlanet, metadata.IDSourceAnimePlanet},
	} {
		id := manga.Attributes.Links.GetLocalString(string(c.code), false)
		if id != "" && c.source == metadata.IDSourceMangaUpdates {
			if mu, ok := metadata.MangaUpdatesID(id); ok {
				externalIDs = append(externalIDs, mu)
			}
			continue
		}
		if id != "" {
			externalIDs = append(externalIDs, metadata.ID{
				Raw:    id,
				Code:   c.code,
				Source: c.source,
			})
		}
	}

	return &mangadata.Metadata{
		EnglishTitle:      englishTitle,
		RomajiTitle:       romajiTitle,
		NativeTitle:       nativeTitle,
		Synonyms:          altTitles,
		Summary:           manga.GetDescription(d.filter.Language, true),
		CoverImage:        cover,
		TagList:           tags,
		GenreList:         genres,
		AuthorList:        authors,
		ArtistList:        artists,
		DateStart:         date,
		PublicationStatus: status,
		OtherIDs:          externalIDs,
	}
}
