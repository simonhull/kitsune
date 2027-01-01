package server

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/simonhull/audiometa"

	"github.com/simonhull/kitsune/internal/artwork"
	"github.com/simonhull/kitsune/internal/library"
	"github.com/simonhull/kitsune/internal/store"
)

const (
	// coverSongs is how many songs the cover write's budget times: an album's.
	coverSongs = 12
	// coverArtist is whose album it is.
	coverArtist = "Covers Band"
)

// TestCoverWriteSpeed times Choose cover over an album of 12 real FLACs: a
// 1500 px JPEG upload fitted to 1200 px, each song's old front cover read and
// journaled, the new one written in place as no stream has them, each read
// back, and the album's cover settled (rendered). Writes and undos take turns,
// so each writes all twelve.
func TestCoverWriteSpeed(t *testing.T) { //nolint:paralleltest // Timed: a speed test measures a server alone, never beside another.
	b, limit := speedBudget(t, "cover-write")
	root := t.TempDir()
	sine, err := os.ReadFile(filepath.Join("..", "pcm", "testdata", "sine_24.flac"))
	if err != nil {
		t.Fatal(err)
	}
	for n := range coverSongs {
		path := filepath.Join(root, "album", string(rune('a'+n))+".flac")
		writeFile(t, path, sine)
		if err = audiometa.Write(path, func(f *audiometa.File) error {
			f.Tags.Album, f.Tags.AlbumArtist, f.Tags.Artists = "Covered", coverArtist, []string{coverArtist}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	ts := newTestServer(t, testServerOptions{LibraryRoot: root, TagWrites: true, Artwork: artwork.NewCache(t.TempDir())})
	if _, err = ts.Scanner.Scan(t.Context(), library.Quick); err != nil {
		t.Fatal(err)
	}
	page, err := ts.Store.Albums(t.Context(), store.SortAdded, 2, "")
	if err != nil || len(page.Albums) != 1 {
		t.Fatalf("albums = %+v, %v", page, err)
	}
	album := page.Albums[0].ID
	var upload bytes.Buffer
	if err = jpeg.Encode(&upload, speedNoise(1500), &jpeg.Options{Quality: 92}); err != nil {
		t.Fatal(err)
	}
	took := make([]time.Duration, speedRuns+1)
	last := ""
	for i := range took {
		start := time.Now()
		id := ts.coverOrUndo(t, album, upload.Bytes(), last)
		took[i] = time.Since(start)
		if last == "" {
			last = id
		} else {
			last = ""
		}
	}
	holdSpeed(t, b, limit, took)
}

// coverOrUndo writes data into the album's songs, or with last undoes that
// write, waits for it, and returns its ID.
func (ts *testServer) coverOrUndo(t *testing.T, album string, data []byte, last string) string {
	t.Helper()
	var run library.CoverRun
	var fn func(context.Context)
	var err error
	if last == "" {
		run, fn, err = ts.Scanner.StartCoverWrite(t.Context(), album, data, library.CoverFit, 0)
	} else {
		run, fn, err = ts.Scanner.StartCoverUndo(t.Context(), last, 0)
	}
	if err != nil {
		t.Fatal(err)
	}
	fn(t.Context())
	info, err := ts.Store.CoverWriteByULID(t.Context(), run.ID)
	if err != nil || info.Written != coverSongs {
		t.Fatalf("write = %+v, %v; want all %d written", info, err, coverSongs)
	}
	return run.ID
}

// speedNoise is a side x side image of noisy light, as hard on JPEG as a
// photo, and always the same.
func speedNoise(side int) *image.YCbCr {
	img := image.NewYCbCr(image.Rect(0, 0, side, side), image.YCbCrSubsampleRatio420)
	rng := rand.NewChaCha8([32]byte{})
	_, _ = rng.Read(img.Y) // A ChaCha8 never fails.
	for i := range img.Cb {
		img.Cb[i], img.Cr[i] = 128, 128
	}
	return img
}
