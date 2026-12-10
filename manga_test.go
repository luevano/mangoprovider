package mangoprovider

import (
	"testing"

	"github.com/luevano/libmangal/mangadata"
)

func TestSetMetadataWithoutMetadata(t *testing.T) {
	m := &Manga{ID: "1"}
	meta := &mangadata.Metadata{EnglishTitle: "x"}
	m.SetMetadata(meta)
	if m.Metadata() != meta {
		t.Fatalf("Metadata() = %v, want %v", m.Metadata(), meta)
	}
}
