package scrape

import (
	"context"
	"errors"
	"fmt"

	"github.com/simonhull/kitsune/internal/store"
)

// Save artwork to folder (plan 072, Phase 6) writes a source's image as the
// source gave it, not one of Kitsune's renditions: the pass keeps no source
// bytes, so each is fetched again here, at a person's priority, through the
// source's gate. The library checks that what comes is the very image shown.

// ErrNoOriginal means the source no longer lists the image by its ID.
var ErrNoOriginal = errors.New("the source no longer has the image")

// OriginalOf names an image a source gave, to fetch its own file again.
type OriginalOf struct {
	Source   string // store.ImageFromFanart, store.ImageFromWikimedia or store.ImageFromArchive.
	RemoteID string
	Kind     store.SaveKind
	Disc     int
	// MBID is what the source is asked by: the artist's for fanart.tv's artist
	// images, the release group's for its disc art, the release's for the
	// Cover Art Archive. Commons is asked by file name alone.
	MBID string
}

// scrapeSourceOf is the pass's name for the source images name source.
func scrapeSourceOf(source string) (store.ScrapeSource, bool) {
	switch source {
	case store.ImageFromFanart:
		return store.ScrapeFanart, true
	case store.ImageFromWikimedia:
		return store.ScrapeWikimedia, true
	case store.ImageFromArchive:
		return store.ScrapeArchive, true
	}
	return "", false
}

// CanFetch reports whether an image from source, as images name it, can be
// fetched again now: lookups are on, and so is the source, with what it needs.
func (s *Scraper) CanFetch(source string) bool {
	src, ok := scrapeSourceOf(source)
	cfg := s.config.Load()
	return ok && cfg.Remote && s.on(cfg, src)
}

// Original fetches the source's own file of the image o names, at a person's
// priority. It returns [ErrLookupsOff] when it can't be fetched now,
// [ErrNoOriginal] when the source no longer lists it, and the source's error
// otherwise; never one that quotes a key or a URL.
func (s *Scraper) Original(ctx context.Context, o *OriginalOf) ([]byte, error) {
	if !s.CanFetch(o.Source) {
		return nil, ErrLookupsOff
	}
	var (
		body []byte
		err  error
	)
	switch {
	case o.Source == store.ImageFromWikimedia:
		body, err = s.commonsOriginal(ctx, o.RemoteID)
	case o.Source == store.ImageFromArchive:
		body, err = s.archiveOriginal(ctx, o)
	case o.Kind == store.SaveDisc:
		body, err = s.discOriginal(ctx, o)
	default:
		body, err = s.fanartOriginal(ctx, o)
	}
	if err != nil {
		return nil, fmt.Errorf("original from %s: %w", o.Source, err)
	}
	return body, nil
}

// commonsOriginal fetches a Commons file at the width the pass took it.
func (s *Scraper) commonsOriginal(ctx context.Context, name string) ([]byte, error) {
	f, err := s.o.Wikimedia.File(ctx, name, portraitWidth)
	if err != nil {
		return nil, err //nolint:wrapcheck // It names Commons.
	}
	return s.o.Wikimedia.Download(ctx, f.URL) //nolint:wrapcheck // As above.
}

// archiveOriginal fetches the release's front or back from the Cover Art
// Archive, while it is still the one with o's ID.
func (s *Scraper) archiveOriginal(ctx context.Context, o *OriginalOf) ([]byte, error) {
	art, err := s.o.MusicBrainz.CoverArt(ctx, o.MBID)
	if err != nil {
		return nil, err //nolint:wrapcheck // It names the archive.
	}
	img := art.Front
	if o.Kind == store.SaveBack {
		img = art.Back
	}
	if img == nil || img.ID != o.RemoteID {
		return nil, ErrNoOriginal
	}
	return s.o.MusicBrainz.DownloadArt(ctx, img.URL) //nolint:wrapcheck // As above.
}

// discOriginal fetches fanart.tv's disc art with o's ID, by the release group.
func (s *Scraper) discOriginal(ctx context.Context, o *OriginalOf) ([]byte, error) {
	discs, err := s.o.Fanart.Album(ctx, s.config.Load().Keys, o.MBID)
	if err != nil {
		return nil, err //nolint:wrapcheck // It names fanart.tv.
	}
	for i := range discs {
		if discs[i].ID == o.RemoteID {
			return s.o.Fanart.Download(ctx, discs[i].URL) //nolint:wrapcheck // As above.
		}
	}
	return nil, ErrNoOriginal
}

// fanartOriginal fetches fanart.tv's artist image with o's ID: from what the
// pass or the picker kept of its answer within the day, else asked again.
func (s *Scraper) fanartOriginal(ctx context.Context, o *OriginalOf) ([]byte, error) {
	kind := store.ArtistImageKind(o.Kind)
	if images, ok := s.keptOffers(ctx, store.ScrapeFanart, o.MBID); ok {
		if c := candidateByID(images[kind], o.RemoteID); c != nil {
			return s.o.Fanart.Download(ctx, c.URL) //nolint:wrapcheck // It names fanart.tv.
		}
	}
	images, err := s.askOffers(ctx, s.config.Load(), store.ScrapeFanart, o.MBID)
	if err != nil {
		return nil, err
	}
	if c := candidateByID(images[kind], o.RemoteID); c != nil {
		return s.o.Fanart.Download(ctx, c.URL) //nolint:wrapcheck // As above.
	}
	return nil, ErrNoOriginal
}

// candidateByID is the candidate with the source's ID id, or nil.
func candidateByID(cands []Candidate, id string) *Candidate {
	for i := range cands {
		if cands[i].ID == id {
			return &cands[i]
		}
	}
	return nil
}
