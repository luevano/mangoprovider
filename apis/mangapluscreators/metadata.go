package mangapluscreators

import (
	"fmt"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangoplus/creators"
	mango "github.com/luevano/mangoprovider"
)

func (c *mpc) toManga(title creators.Title) *mango.Manga {
	meta := c.toMetadata(title)
	var m metadata.Metadata = meta
	return &mango.Manga{
		Title:     meta.Title(),
		URL:       fmt.Sprintf("%stitles/%s", website, title.TitleID),
		ID:        title.TitleID,
		Cover:     meta.Cover(),
		Metadata_: &m,
	}
}

func (c *mpc) toMetadata(title creators.Title) *mangadata.Metadata {
	// TODO: decide if an id should be parsed from the provided string,
	// usually coming with "fm" in front
	//
	// Assume it is in english, there are no alternate titles
	// There is really not much info...
	return &mangadata.Metadata{
		EnglishTitle:      title.Title,
		Summary:           title.Description,
		CoverImage:        title.ThumbnailURL,
		AuthorList:        []string{title.HandleName},
		ArtistList:        []string{title.HandleName},
		DateStart:         parseTSMilli(title.FirstPublishDate),
		PublicationStatus: metadata.StatusUnknown, // mpc doesn't provide a status
	}
}
