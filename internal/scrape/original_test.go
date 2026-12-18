package scrape_test

import (
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/simonhull/kitsune/internal/scrape"
	"github.com/simonhull/kitsune/internal/store"
)

// Save artwork to folder writes a source's own file: fetched again, it is the
// very image the pass rendered, by its hash.
func TestOriginalIsTheImageThePassRendered(t *testing.T) {
	t.Parallel()
	p := passed(t)
	r := p.rig
	d := r.artist(t, p.id)
	for _, tt := range []struct {
		kind store.SaveKind
		id   string
		img  *store.ExtraImage
	}{
		{store.SaveThumb, "11", d.Images.Thumb},
		{store.SaveBackground, "21", d.Images.Background},
		{store.SaveLogo, "31", d.Images.Logo},
		{store.SaveBanner, "41", d.Images.Banner},
	} {
		body, err := r.s.Original(t.Context(), &scrape.OriginalOf{
			Source: store.ImageFromFanart, RemoteID: tt.id, Kind: tt.kind, MBID: mbidOf(1),
		})
		if err != nil {
			t.Fatalf("%s: %v", tt.kind, err)
		}
		if tt.img == nil || sha256.Sum256(body) != tt.img.Hash {
			t.Errorf("%s: the original isn't the image shown", tt.kind)
		}
	}
}

// An image no longer listed, or a source off, gives no original.
func TestNoOriginalOfWhatCantBeAsked(t *testing.T) {
	t.Parallel()
	r := passed(t).rig
	portrait, err := r.s.Original(t.Context(), &scrape.OriginalOf{Source: store.ImageFromWikimedia, RemoteID: "Artist 1.jpg", Kind: store.SaveThumb})
	if err != nil || len(portrait) == 0 {
		t.Errorf("Commons' portrait = %d bytes, %v", len(portrait), err)
	}
	if _, err = r.s.Original(t.Context(), &scrape.OriginalOf{
		Source: store.ImageFromFanart, RemoteID: "99", Kind: store.SaveThumb, MBID: mbidOf(1),
	}); !errors.Is(err, scrape.ErrNoOriginal) {
		t.Errorf("an image no longer listed = %v, want ErrNoOriginal", err)
	}
	cfg := r.cfg
	cfg.Remote = false
	r.s.Configure(cfg)
	if r.s.CanFetch(store.ImageFromFanart) || r.s.CanFetch(store.SavedFromPin) {
		t.Error("a source can be fetched from with lookups off")
	}
	if _, err = r.s.Original(t.Context(), &scrape.OriginalOf{Source: store.ImageFromFanart, RemoteID: "11", Kind: store.SaveThumb, MBID: mbidOf(1)}); !errors.Is(err, scrape.ErrLookupsOff) {
		t.Errorf("with lookups off = %v, want ErrLookupsOff", err)
	}
}
