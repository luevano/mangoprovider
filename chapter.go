package mangoprovider

import (
	"encoding/json"
	"strconv"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangodex"
)

var _ mangadata.Chapter = (*Chapter)(nil)

type Chapter struct {
	Title           string        `json:"title"`
	ID              string        `json:"id"`
	URL             string        `json:"url"`
	Number          float32       `json:"number"`
	Date            metadata.Date `json:"date"`
	ScanlationGroup string        `json:"scanlation_group"`
	// Unavailable is the reason it can't be downloaded, see mangadata.ChapterInfo.
	Unavailable string `json:"unavailable,omitempty"`
	// ExternalURL is the other site's page of an external chapter, see mangadata.ChapterInfo.
	ExternalURL string `json:"external_url,omitempty"`

	// AtHome is only required for mangadex
	AtHome  *mangodex.AtHomeServer `json:"-"`
	Volume_ *Volume                `json:"-"`
}

func (c *Chapter) String() string {
	if c.Title == "" {
		return strconv.FormatFloat(float64(c.Number), 'f', -1, 32)
	}
	return c.Title
}

func (c *Chapter) Info() mangadata.ChapterInfo {
	return mangadata.ChapterInfo{
		Title:           c.Title,
		URL:             c.URL,
		Number:          c.Number,
		Date:            c.Date,
		ScanlationGroup: c.ScanlationGroup,
		Unavailable:     c.Unavailable,
		ExternalURL:     c.ExternalURL,
	}
}

func (c *Chapter) Volume() mangadata.Volume {
	return c.Volume_
}

func (c *Chapter) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.Info())
}
