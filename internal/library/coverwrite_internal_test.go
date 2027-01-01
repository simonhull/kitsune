package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/simonhull/audiometa"

	"github.com/simonhull/kitsune/internal/artwork"
	"github.com/simonhull/kitsune/internal/store"
)

const (
	mimeCoverPNG = "image/png"
	mixed        = "Mixed"
	mixedFLAC    = "Mixed/1.flac"
	mixedMP3     = "Mixed/2.mp3"
	mixedM4A     = "Mixed/3.m4a"
)

// coverImage is a w x h PNG of one color.
func coverImage(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// oldCover is the JPEG the FLAC and the MP3 hold before any write.
func oldCover(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// coverLib is a library with tag writes on and covers rendered, of the Mixed
// album: a FLAC holding a front cover, an MP3 holding a front and a back
// cover, and an M4A holding none, scanned and fingerprinted.
func coverLib(t *testing.T) *testLib {
	t.Helper()
	l := newTestLib(t, 1)
	l.opts.TagWrites = true
	l.opts.Artwork = artwork.NewCache(t.TempDir())
	l.scanner = NewScanner(l.st, l.opts)
	root := l.roots[0]
	old := oldCover(t)
	for rel, sample := range map[string]string{mixedFLAC: sampleFLAC, mixedMP3: sampleMP3, mixedM4A: sampleM4A} {
		l.copyTo(root, rel, sample)
		err := audiometa.Write(filepath.Join(root, rel), func(f *audiometa.File) error {
			f.Tags.Album, f.Tags.Artists, f.Tags.AlbumArtist = mixed, []string{mixed}, mixed
			f.RemoveAllArtwork()
			if rel == mixedM4A {
				return nil
			}
			pics := []audiometa.Artwork{{Type: audiometa.ArtworkFrontCover, MIMEType: "image/jpeg", Description: "old", Data: old}}
			if rel == mixedMP3 {
				pics = append(pics, audiometa.Artwork{Type: audiometa.ArtworkBackCover, MIMEType: mimeCoverPNG, Data: coverImage(t, 8, 8, color.White)})
			}
			for _, p := range pics {
				if err := f.AddArtwork(p); err != nil {
					return fmt.Errorf("add artwork: %w", err)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("tag %s: %v", rel, err)
		}
	}
	l.scan(Quick)
	l.fingerprint()
	return l
}

// coverWrite writes data into Mixed as size says, to the end, and returns
// the write.
func (l *testLib) coverWrite(data []byte, size CoverSize) store.CoverWriteInfo {
	l.t.Helper()
	run, fn, err := l.scanner.StartCoverWrite(l.t.Context(), l.albumNamed(mixed).ID, data, size, 0)
	if err != nil {
		l.t.Fatalf("StartCoverWrite: %v", err)
	}
	fn(l.t.Context())
	return l.coverInfo(run.ID)
}

// coverUndo undoes the write id to the end, and returns the undo.
func (l *testLib) coverUndo(id string) store.CoverWriteInfo {
	l.t.Helper()
	run, fn, err := l.scanner.StartCoverUndo(l.t.Context(), id, 0)
	if err != nil {
		l.t.Fatalf("StartCoverUndo: %v", err)
	}
	fn(l.t.Context())
	return l.coverInfo(run.ID)
}

func (l *testLib) coverInfo(id string) store.CoverWriteInfo {
	l.t.Helper()
	info, err := l.st.CoverWriteByULID(l.t.Context(), id)
	if err != nil {
		l.t.Fatal(err)
	}
	return info
}

// pictures reads every picture of the file at rel.
func (l *testLib) pictures(rel string) []audiometa.Artwork {
	l.t.Helper()
	f, err := audiometa.Open(filepath.Join(l.roots[0], rel))
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	pics, err := f.ExtractArtwork()
	if err != nil {
		l.t.Fatal(err)
	}
	return pics
}

// fronts reads the front covers of the file at rel.
func (l *testLib) fronts(rel string) []store.CoverPicture {
	l.t.Helper()
	f, err := audiometa.Open(filepath.Join(l.roots[0], rel))
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	out, err := frontCovers(l.t.Context(), f)
	if err != nil {
		l.t.Fatal(err)
	}
	return out
}

// albumCover is the hash of Mixed's cover, or zero.
func (l *testLib) albumCover() [32]byte {
	l.t.Helper()
	d := l.albumNamed(mixed)
	if d.Cover == nil {
		return [32]byte{}
	}
	return d.Cover.Hash
}

// mixedSongs are Mixed's files.
func mixedSongs() []string { return []string{mixedFLAC, mixedMP3, mixedM4A} }

// frontsNow reads the front covers of each of Mixed's files, by path.
func (l *testLib) frontsNow() map[string][]store.CoverPicture {
	l.t.Helper()
	out := map[string][]store.CoverPicture{}
	for _, rel := range mixedSongs() {
		out[rel] = l.fronts(rel)
	}
	return out
}

// wantCoverWritten fails unless w wrote every song of Mixed with a 1200 x 750
// JPEG, which each holds as its only front cover, the MP3 keeps its back
// cover, the album shows it, and the songs keep their fingerprints and need
// no scan.
func (l *testLib) wantCoverWritten(w *store.CoverWriteInfo) {
	l.t.Helper()
	if got := (coverRan{w.State, w.Written, w.Left}); got != (coverRan{store.CoverDone, 3, 0}) || w.Image == nil {
		l.t.Fatalf("write = %+v", w)
	}
	if got := *w.Image; got.Width != CoverFitPixels || got.Height != 750 || got.MIME != "image/jpeg" {
		l.t.Errorf("image = %+v, want a 1200 x 750 JPEG", got)
	}
	for rel, now := range l.frontsNow() {
		if !holdsOnly(now, w.Image.Hash) {
			l.t.Errorf("%s: fronts after = %d pictures, want only the one written", rel, len(now))
		}
	}
	if pics := l.pictures(mixedMP3); len(pics) != 2 {
		l.t.Errorf("the MP3 holds %d pictures, want its back cover kept beside the new front", len(pics))
	}
	l.wantSettledAfter(w.Image.Hash)
}

// wantSettledAfter fails unless the album shows cover, the songs keep their
// fingerprints, and a scan finds nothing to read.
func (l *testLib) wantSettledAfter(cover [32]byte) {
	l.t.Helper()
	if got := l.albumCover(); got != cover {
		l.t.Errorf("album cover = %x, want the one written %x", got[:4], cover[:4])
	}
	if n := l.undigested(); n != 0 {
		l.t.Errorf("undigested after = %d; a write of tags alone keeps every fingerprint", n)
	}
	if st := l.scan(Quick); st.Read != 0 {
		l.t.Errorf("a scan after the write read %d files; the store should already hold them", st.Read)
	}
}

// coverRan is what a write did, counted.
type coverRan struct {
	state         string
	written, left int
}

// wantCoverUndone fails unless undo put back every song of Mixed's write id as
// before, the album shows its old cover, and the write is undone for good.
func (l *testLib) wantCoverUndone(undo *store.CoverWriteInfo, id string, before map[string][]store.CoverPicture, album [32]byte) {
	l.t.Helper()
	if got := (coverRan{undo.State, undo.Written, undo.Left}); got != (coverRan{store.CoverDone, 3, 0}) {
		l.t.Fatalf("undo = %+v", undo)
	}
	for rel, now := range l.frontsNow() {
		if !samePictures(now, before[rel]) {
			l.t.Errorf("%s: fronts after undo = %d pictures, want the %d from before", rel, len(now), len(before[rel]))
		}
	}
	if got := l.albumCover(); got != album {
		l.t.Errorf("album cover after undo = %x, want the old %x", got[:4], album[:4])
	}
	if again := l.coverInfo(id); again.State != store.CoverUndone || again.StillWritten {
		l.t.Errorf("write after its undo = %+v, want undone", again)
	}
	if _, _, err := l.scanner.StartCoverUndo(l.t.Context(), id, 0); !errors.Is(err, ErrNothingToUndo) {
		l.t.Errorf("a second undo = %v, want ErrNothingToUndo", err)
	}
}

// A write fits the upload to 1200 px, embeds it as the only front cover of
// every song whatever its format, leaves other pictures alone, keeps each
// song's fingerprint, and becomes the album's cover. Its undo puts back
// exactly what each song held, byte for byte, or nothing.
func TestCoverWriteAndUndo(t *testing.T) {
	t.Parallel()
	l := coverLib(t)
	before := l.frontsNow()
	if len(before[mixedFLAC]) != 1 || len(before[mixedM4A]) != 0 {
		t.Fatalf("fronts before = %+v", before)
	}
	oldAlbum := l.albumCover()
	if n := l.undigested(); n != 0 {
		t.Fatalf("undigested before = %d", n)
	}

	w := l.coverWrite(coverImage(t, 1600, 1000, color.RGBA{R: 200, A: 255}), CoverFit)
	l.wantCoverWritten(&w)

	undo := l.coverUndo(w.ULID)
	l.wantCoverUndone(&undo, w.ULID, before, oldAlbum)
}

// As uploaded writes the bytes sent.
func TestCoverWriteAsUploaded(t *testing.T) {
	t.Parallel()
	l := coverLib(t)
	data := coverImage(t, 300, 300, color.RGBA{G: 200, A: 255})
	w := l.coverWrite(data, CoverAsUploaded)
	if w.Image == nil || w.Image.Hash != sha256.Sum256(data) || w.Image.MIME != mimeCoverPNG || w.Written != 3 {
		t.Fatalf("write = %+v", w)
	}
	if now := l.fronts(mixedFLAC); len(now) != 1 || !bytes.Equal(now[0].Data, data) {
		t.Error("the FLAC doesn't hold the bytes sent")
	}
}

// wantLeft fails unless write left just the song, with reason.
func (l *testLib) wantLeft(write int64, reason GainReason) {
	l.t.Helper()
	left, err := l.st.LeftCover(l.t.Context(), write, 10)
	if err != nil || len(left) != 1 || left[0].Reason != string(reason) {
		l.t.Fatalf("left = %+v, %v; want one song, %s", left, err, reason)
	}
}

// retagFront gives the file at rel the front cover data, as another tool
// would, and scans it.
func (l *testLib) retagFront(rel string, data []byte) {
	l.t.Helper()
	if err := audiometa.Write(filepath.Join(l.roots[0], rel), func(f *audiometa.File) error {
		return f.ReplaceArtwork(audiometa.Artwork{Type: audiometa.ArtworkFrontCover, MIMEType: mimeCoverPNG, Data: data})
	}); err != nil {
		l.t.Fatal(err)
	}
	l.scan(Quick)
}

// A song changed on disk since the scan is left, and the rest are written; an
// undo leaves a song whose cover was changed since, and its write stays
// undoable for what is left.
func TestCoverWriteLeavesChangedSongs(t *testing.T) {
	t.Parallel()
	l := coverLib(t)
	bump(t, filepath.Join(l.roots[0], mixedM4A), 1)
	w := l.coverWrite(coverImage(t, 100, 100, color.Black), CoverFit)
	if got := (coverRan{w.State, w.Written, w.Left}); got != (coverRan{store.CoverDone, 2, 1}) {
		t.Fatalf("write = %+v, want 2 written and the changed M4A left", w)
	}
	l.wantLeft(w.ID, GainChanged)

	other := coverImage(t, 20, 20, color.White)
	l.retagFront(mixedFLAC, other)

	undo := l.coverUndo(w.ULID)
	if got := (coverRan{undo.State, undo.Written, undo.Left}); got != (coverRan{store.CoverDone, 1, 1}) {
		t.Fatalf("undo = %+v, want the MP3 put back and the retagged FLAC left", undo)
	}
	l.wantLeft(undo.ID, GainRetagged)
	if now := l.fronts(mixedFLAC); len(now) != 1 || !bytes.Equal(now[0].Data, other) {
		t.Error("the undo wrote over a cover another tool put there")
	}
	if again := l.coverInfo(w.ULID); again.State == store.CoverUndone || !again.StillWritten {
		t.Errorf("write = %+v, want still undoable for the FLAC", again)
	}
}

func TestCoverWriteRefusals(t *testing.T) {
	t.Parallel()
	l := coverLib(t)
	album := l.albumNamed(mixed).ID
	// A 1 x 1 lossless WebP.
	webp, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		album string
		data  []byte
		size  CoverSize
		want  error
	}{
		{"unknown album", "01JNOPE0000000000000000000", coverImage(t, 10, 10, color.Black), CoverFit, store.ErrNotFound},
		{"not an image", album, []byte("hello"), CoverFit, artwork.ErrBadImage},
		{"webp as uploaded", album, webp, CoverAsUploaded, ErrCoverFormat},
	} {
		if _, _, serr := l.scanner.StartCoverWrite(t.Context(), tc.album, tc.data, tc.size, 0); !errors.Is(serr, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, serr, tc.want)
		}
	}

	_, fn, err := l.scanner.StartCoverWrite(t.Context(), album, coverImage(t, 10, 10, color.Black), CoverFit, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = l.scanner.StartCoverWrite(t.Context(), album, coverImage(t, 10, 10, color.Black), CoverFit, 0); !errors.Is(err, ErrBusy) {
		t.Errorf("a second write = %v, want ErrBusy", err)
	}
	fn(t.Context())

	l.opts.TagWrites = false
	l.scanner = NewScanner(l.st, l.opts)
	if _, _, err = l.scanner.StartCoverWrite(t.Context(), album, coverImage(t, 10, 10, color.Black), CoverFit, 0); !errors.Is(err, ErrTagWritesOff) {
		t.Errorf("tag writes off = %v, want ErrTagWritesOff", err)
	}
}

// coverCrash stops a write where a server killed there would.
type coverCrash struct{}

// coverCrashAt writes Mixed, crashing at step's n-th call, and returns the
// write's ID.
func (l *testLib) coverCrashAt(step string, n int) string {
	l.t.Helper()
	run, fn, err := l.scanner.StartCoverWrite(l.t.Context(), l.albumNamed(mixed).ID, coverImage(l.t, 50, 50, color.Black), CoverFit, 0)
	if err != nil {
		l.t.Fatal(err)
	}
	calls := 0
	l.scanner.coverFault = func(at, _ string) {
		if at != step {
			return
		}
		calls++
		if calls == n {
			panic(coverCrash{})
		}
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(coverCrash); !ok {
					panic(r)
				}
			}
		}()
		fn(l.t.Context())
	}()
	return run.ID
}

// wantCoverRecovered fails unless nothing is planned, the write id ended, and
// the store reads what each file holds.
func (l *testLib) wantCoverRecovered(id string) store.CoverWriteInfo {
	l.t.Helper()
	if planned, err := l.st.PlannedCover(l.t.Context()); err != nil || len(planned) != 0 {
		l.t.Errorf("planned after recovery = %+v, %v", planned, err)
	}
	w := l.coverInfo(id)
	if w.State != store.CoverStopped && w.State != store.CoverDone {
		l.t.Errorf("write = %s, want stopped or done", w.State)
	}
	if st := l.scan(Quick); st.Read != 0 {
		l.t.Errorf("a scan after recovery read %d files", st.Read)
	}
	return w
}

// A write killed at each step is settled at the next start: nothing is
// planned, the write is stopped, the store reads what each file holds, and
// what it wrote can be undone.
func TestCoverRecoversFromACrashAtEachStep(t *testing.T) {
	t.Parallel()
	for _, step := range []struct {
		name string
		n    int
	}{{coverStepJournaled, 1}, {coverStepWritten, 1}, {coverStepWritten, 2}, {coverStepReindexed, 1}, {coverStepBatch, 1}} {
		t.Run(step.name, func(t *testing.T) {
			t.Parallel()
			l := coverLib(t)
			before := l.fronts(mixedFLAC)
			id := l.coverCrashAt(step.name, step.n)
			l.scanner = NewScanner(l.st, l.opts) // The next start.
			if err := l.scanner.RecoverCovers(t.Context()); err != nil {
				t.Fatal(err)
			}
			if w := l.wantCoverRecovered(id); w.StillWritten {
				l.coverUndo(id)
			}
			if now := l.fronts(mixedFLAC); !samePictures(now, before) {
				t.Error("the FLAC doesn't hold what it did before, after recovery and undo")
			}
		})
	}
}
