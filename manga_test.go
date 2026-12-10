package mangoprovider

import (
	"context"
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

func TestSingleVolume(t *testing.T) {
	volumes, err := SingleVolume(context.Background(), Store{}, Manga{ID: "1"})
	if err != nil || len(volumes) != 1 || !volumes[0].(*Volume).None || volumes[0].Manga().Info().ID != "1" {
		t.Errorf("wanted the \"no volumes\" volume, got %v, %v", volumes, err)
	}
}
