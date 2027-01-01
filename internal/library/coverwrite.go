package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/simonhull/audiometa"

	"github.com/simonhull/kitsune/internal/artwork"
	"github.com/simonhull/kitsune/internal/store"
)

// A cover write embeds an image an administrator chose as the front cover of
// every song of one album, so any player shows it, even for one song copied on
// its own. It follows the ReplayGain run: it holds the claim from start to end,
// so no scan starts, and the library lock one batch at a time (at most
// [coverBatchSongs] songs), so an edit or a scan waits out at most one batch.
// For each batch it
//
//  1. checks each song is still as the store has it, and its file as the scan
//     found it, and reads the front covers the file holds (its prior);
//  2. journals the batch, planned, with each song's prior pictures, in one
//     transaction;
//  3. writes each file through audiometa, in place where no stream has it
//     open, else by the atomic rewrite;
//  4. reads each file back into the store, keeping its fingerprint and its
//     loudness measure, since only its tags changed; and
//  5. settles the journal, written or skipped with why, in one transaction.
//
// Once its batches end it gives the album the cover of its first song, which
// is now the one written: the files' cover always wins over the Cover Art
// Archive's. A server stopped anywhere in that leaves planned rows, which
// [Scanner.RecoverCovers] settles at the next start. An undo is a write of
// each song's prior pictures, byte for byte, or of none.

const (
	// coverBatchSongs is the most songs one batch writes.
	coverBatchSongs = 64
	// coverKeep and coverKeepFor are how many writes, and how long, the
	// journal keeps for Undo: whichever keeps more.
	coverKeep    = 10
	coverKeepFor = 90 * 24 * time.Hour
	// coverEvery is how often a write tells its progress, at most.
	coverEvery = 250 * time.Millisecond
	// CoverFitPixels is the longest side of a cover written with [CoverFit].
	CoverFitPixels = 1200
)

// CoverSize is how an uploaded image is written into the songs.
type CoverSize string

// How an upload is written.
const (
	CoverFit        CoverSize = "fit"      // Re-encoded as a JPEG at most CoverFitPixels on its longest side.
	CoverAsUploaded CoverSize = "original" // The bytes as sent.
)

var (
	// ErrNoSongs means an album has no live song under a configured root to
	// write a cover into.
	ErrNoSongs = errors.New("the album has no songs to write into")
	// ErrCoverFormat means an image can't be written as uploaded: a WebP,
	// which M4A can't hold and most players can't show, is written fitted.
	ErrCoverFormat = errors.New("a WebP is written as a JPEG: most players can't show one")
)

// CoverProgress is a cover write's progress, as its events carry it.
type CoverProgress struct {
	Write string // Its public ID.
	Album string // The album's public ID.
	State string // store.CoverRunning, Done, Stopped or Undone.
	// Done counts the songs dealt with, written or not, of Total.
	Done, Total int
}

// CoverRun is a cover write, or an undo, that was started: its public ID.
type CoverRun struct {
	ID string
}

// coverItem is one song a batch writes, or an undo puts back.
type coverItem struct {
	track     int64
	ord       int // Its place in the write.
	root, rel string
	size      int64 // What the store says the file is.
	mtime     int64 // Unix ms.
	// For an undo: the journal row it reverses, and the pictures it puts back.
	undoes int64
	prior  []store.CoverPicture
}

// coverTask is a write under way.
type coverTask struct {
	id         int64
	ulid, kind string
	album      string // By public ID.
	albumRow   int64  // 0 once the album is gone.
	undoOf     int64
	undoOfULID string
	// What a write writes. For an undo, hash is what the write wrote, which a
	// song must still hold for the undo to put its old pictures back.
	image   []byte
	mime    string
	hash    [32]byte
	batches [][]coverItem
	total   int

	release func() // Gives the claim back, once.

	mu       sync.Mutex
	progress CoverProgress
}

// snapshot returns the task's progress.
func (t *coverTask) snapshot() CoverProgress {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.progress
}

// update changes the task's progress.
func (t *coverTask) update(fn func(p *CoverProgress)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fn(&t.progress)
}

// The steps of a write its fault hook hears.
const (
	coverStepJournaled = "journaled" // A batch is journaled; no file written.
	coverStepWritten   = "written"   // A file is written, and not read back.
	coverStepReindexed = "reindexed" // A file is read back; the batch isn't settled.
	coverStepBatch     = "batch"     // A batch is settled.
)

// coverFaulted tells the fault hook a write reached step, at rel. A hook that
// panics stops the write there, as a crash would.
func (s *Scanner) coverFaulted(step, rel string) {
	if s.coverFault != nil {
		s.coverFault(step, rel)
	}
}

// CoverProgress returns the progress of the cover write going now, or nil.
func (s *Scanner) CoverProgress() *CoverProgress {
	t := s.covering.Load()
	if t == nil {
		return nil
	}
	p := t.snapshot()
	return &p
}

// StartCoverWrite claims the scanner for a write of the image data as the
// front cover of every song of the album with the public ID album, by the
// user by, as size says, and returns the write and the func that runs it. The
// caller must call that func once, on any goroutine, as the app's background
// work: it gives the claim back when the write ends. A canceled ctx ends the
// write after the batch in hand.
//
// It returns an error wrapping [store.ErrNotFound] for an album the store
// doesn't hold; [ErrTagWritesOff] while tag writes are off; the errors of
// [artwork.Inspect] for data that isn't a JPEG, PNG or WebP a cover can be;
// [ErrCoverFormat] for a WebP asked for as uploaded; [ErrNoSongs] for an
// album with nothing to write into; [ErrBusy] while a scan, an edit or
// another run holds the library; and [ErrRootDown] when a root the write
// would touch looks down.
func (s *Scanner) StartCoverWrite(ctx context.Context, album string, data []byte, size CoverSize, by int64) (CoverRun, func(context.Context), error) {
	a, err := s.st.CoverAlbum(ctx, album)
	if err != nil {
		return CoverRun{}, nil, err //nolint:wrapcheck // The store's error already says what failed.
	}
	if !s.live().TagWrites {
		return CoverRun{}, nil, ErrTagWritesOff
	}
	info, err := inspectUpload(data, size)
	if err != nil {
		return CoverRun{}, nil, err
	}
	songs, err := s.st.CoverSongs(ctx, a.ID)
	if err != nil {
		return CoverRun{}, nil, err //nolint:wrapcheck // As above.
	}
	t := &coverTask{kind: store.CoverKindWrite, album: a.ULID, albumRow: a.ID, batches: coverBatches(songs, s.live().Roots)}
	if len(t.batches) == 0 {
		return CoverRun{}, nil, ErrNoSongs
	}
	release, err := s.claimRun(ctx, "writing a cover", t.roots())
	if err != nil {
		return CoverRun{}, nil, err
	}
	if size != CoverAsUploaded {
		if data, info, err = artwork.Fit(data, CoverFitPixels); err != nil {
			release()
			return CoverRun{}, nil, fmt.Errorf("cover: %w", err)
		}
	}
	t.image, t.mime, t.hash = data, info.MIME(), sha256.Sum256(data)
	return s.startCoverTask(ctx, t, release, &store.CoverWriteStart{
		Kind: store.CoverKindWrite, By: by,
		Image: &store.CoverImage{Hash: t.hash, MIME: t.mime, Width: info.Width, Height: info.Height, Bytes: len(data)},
	})
}

// inspectUpload reads what data is, and refuses an image a cover can't be, or
// can't be written as size says.
func inspectUpload(data []byte, size CoverSize) (artwork.Info, error) {
	info, err := artwork.Inspect(data)
	if err != nil {
		return artwork.Info{}, fmt.Errorf("cover: %w", err)
	}
	if size == CoverAsUploaded && info.Format == artwork.FormatWebP {
		return artwork.Info{}, ErrCoverFormat
	}
	return info, nil
}

// coverBatches cuts songs under a configured root into batches, in order.
func coverBatches(songs []store.CoverSong, roots []string) [][]coverItem {
	var batches [][]coverItem
	ord := 0
	for i := range songs {
		song := &songs[i]
		if !slices.Contains(roots, song.Root) {
			continue // A root gone from the settings: the next scan marks its songs missing.
		}
		if n := len(batches); n == 0 || len(batches[n-1]) == coverBatchSongs {
			batches = append(batches, nil)
		}
		ord++
		last := len(batches) - 1
		batches[last] = append(batches[last], coverItem{
			track: song.ID, ord: ord, root: song.Root, rel: song.RelPath, size: song.Size, mtime: song.MTime.UnixMilli(),
		})
	}
	return batches
}

// roots returns the roots t would touch, each once.
func (t *coverTask) roots() []string {
	var out []string
	for _, b := range t.batches {
		for i := range b {
			if !slices.Contains(out, b[i].root) {
				out = append(out, b[i].root)
			}
		}
	}
	return out
}

// StartCoverUndo claims the scanner for an undo of the write with the public
// ID id, by the user by: a write of what each song held before, with the same
// batches, journal and progress, so it can be recovered too. Each song is
// found by its track, wherever it is now, and gets back exactly the front
// covers it held, or none, unless it no longer holds the cover the write wrote
// (retagged since), it changed since the last scan, or it is trashed or gone:
// those stay, journaled with why. The caller runs the returned func as
// [Scanner.StartCoverWrite] says.
//
// It returns an error wrapping [store.ErrNotFound] for a write the journal
// doesn't hold; [ErrNothingToUndo] for an undo, a write still going, one
// undone, or one whose writes are all gone; and the claim's errors, as
// [Scanner.StartCoverWrite] says.
func (s *Scanner) StartCoverUndo(ctx context.Context, id string, by int64) (CoverRun, func(context.Context), error) {
	w, err := s.st.CoverWriteByULID(ctx, id)
	if err != nil {
		return CoverRun{}, nil, err //nolint:wrapcheck // The store's error already says what failed.
	}
	if !undoable(&w) {
		return CoverRun{}, nil, ErrNothingToUndo
	}
	if !s.live().TagWrites {
		return CoverRun{}, nil, ErrTagWritesOff
	}
	t, err := s.undoCoverTask(ctx, &w)
	if err != nil {
		return CoverRun{}, nil, err
	}
	if len(t.batches) == 0 {
		return CoverRun{}, nil, ErrNothingToUndo
	}
	release, err := s.claimRun(ctx, "undoing a cover", t.roots())
	if err != nil {
		return CoverRun{}, nil, err
	}
	return s.startCoverTask(ctx, t, release, &store.CoverWriteStart{Kind: store.CoverKindUndo, By: by})
}

// undoable reports whether an undo of w would put something back: it is a
// write, ended and not undone, and something it wrote is still in its file.
func undoable(w *store.CoverWriteInfo) bool {
	ended := w.State == store.CoverDone || w.State == store.CoverStopped
	return w.Kind == store.CoverKindWrite && ended && w.StillWritten && w.Image != nil
}

// undoCoverTask is the undo of w: what it wrote, with what each song held.
func (s *Scanner) undoCoverTask(ctx context.Context, w *store.CoverWriteInfo) (*coverTask, error) {
	written, err := s.st.WrittenCover(ctx, w.ID)
	if err != nil {
		return nil, err //nolint:wrapcheck // The store's error already says what failed.
	}
	rows := make([]int64, len(written))
	for i := range written {
		rows[i] = written[i].ID
	}
	priors, err := s.st.CoverPriors(ctx, rows)
	if err != nil {
		return nil, err //nolint:wrapcheck // As above.
	}
	t := &coverTask{kind: store.CoverKindUndo, album: w.Album, undoOf: w.ID, undoOfULID: w.ULID, hash: w.Image.Hash}
	if a, aerr := s.st.CoverAlbum(ctx, w.Album); aerr == nil {
		t.albumRow = a.ID
	}
	for i := range written {
		r := &written[i]
		if r.Track == 0 {
			continue // Deleted for good: nothing to put back.
		}
		if n := len(t.batches); n == 0 || len(t.batches[n-1]) == coverBatchSongs {
			t.batches = append(t.batches, nil)
		}
		last := len(t.batches) - 1
		t.batches[last] = append(t.batches[last], coverItem{
			track: r.Track, ord: r.Ord, root: r.Root, rel: r.RelPath, undoes: r.ID, prior: priors[r.ID],
		})
	}
	return t, nil
}

// startCoverTask records t, whose claim release gives back, and returns its
// run func.
func (s *Scanner) startCoverTask(ctx context.Context, t *coverTask, release func(), start *store.CoverWriteStart) (CoverRun, func(context.Context), error) {
	for _, b := range t.batches {
		t.total += len(b)
	}
	ulid, err := NewID(s.now())
	if err != nil {
		release()
		return CoverRun{}, nil, err
	}
	start.ULID, start.At, start.Total, start.UndoOf = ulid, s.now(), t.total, t.undoOf
	start.Album, start.AlbumRow = t.album, t.albumRow
	if t.id, err = s.st.StartCoverWrite(ctx, start); err != nil {
		release()
		return CoverRun{}, nil, err //nolint:wrapcheck // The store's error already says what failed.
	}
	t.ulid = ulid
	t.progress = CoverProgress{Write: ulid, Album: t.album, State: store.CoverRunning, Total: t.total}
	s.covering.Store(t)
	s.notifyCover(t, true)
	return CoverRun{ID: ulid}, func(ctx context.Context) {
		t.release = sync.OnceFunc(release)
		defer t.release()
		s.runCoverTask(ctx, t)
	}, nil
}

// runCoverTask runs t's batches, then finishes it.
func (s *Scanner) runCoverTask(ctx context.Context, t *coverTask) {
	start := time.Now()
	state := store.CoverDone
	for i := range t.batches {
		if ctx.Err() != nil {
			state = store.CoverStopped
			break
		}
		if err := s.runCoverBatch(ctx, t, t.batches[i]); err != nil {
			if ctx.Err() == nil {
				s.log.ErrorContext(ctx, "a cover write stopped", "write", t.ulid, "err", err)
			}
			state = store.CoverStopped
			break
		}
		s.coverFaulted(coverStepBatch, "")
		s.notifyCover(t, false)
	}
	s.finishCoverTask(context.WithoutCancel(ctx), t, state, time.Since(start))
}

// finishCoverTask gives the album the cover its songs now hold, records how t
// ended and tells everyone.
func (s *Scanner) finishCoverTask(ctx context.Context, t *coverTask, state string, took time.Duration) {
	if t.albumRow != 0 && s.lock.lock(ctx, heldByPass) == nil {
		s.settleCover(ctx, t.albumRow)
		s.lock.unlock()
	}
	t.update(func(p *CoverProgress) { p.State = state })
	s.covering.CompareAndSwap(t, nil)
	t.release() // The library is whole: a scan or the next run may go.
	if t.kind == store.CoverKindUndo {
		s.settleCoverUndone(ctx, t) // First, so the undo is never seen done before its write is undone.
		if err := s.st.AskCoverAgain(ctx, t.albumRow, s.now()); err != nil {
			s.log.WarnContext(ctx, "asking about an undone cover's album again failed", "write", t.ulid, "err", err)
		}
	}
	if err := s.st.FinishCoverWrite(ctx, t.id, state, s.now()); err != nil {
		s.log.ErrorContext(ctx, "recording the end of a cover write failed", "write", t.ulid, "err", err)
	}
	if _, err := s.st.PruneCoverWrites(ctx, coverKeep, s.now().Add(-coverKeepFor)); err != nil {
		s.log.WarnContext(ctx, "pruning old cover writes failed", "err", err)
	}
	s.notifyCover(t, true)
	s.notifyLibrary(true)
	p := t.snapshot()
	s.log.InfoContext(ctx, "cover write ended", "write", t.ulid, "kind", t.kind, "state", state,
		"songs", p.Done, "of", p.Total, "duration", took)
}

// settleCoverUndone marks the write an undo reversed undone once nothing it
// wrote is left to put back.
func (s *Scanner) settleCoverUndone(ctx context.Context, t *coverTask) {
	w, err := s.st.CoverWriteByULID(ctx, t.undoOfULID)
	if err != nil {
		s.log.WarnContext(ctx, "reading the write an undo reversed failed", "err", err)
		return
	}
	if w.StillWritten {
		return // Some songs stayed: what is left can be tried again.
	}
	if err = s.st.SetCoverWriteState(ctx, w.ID, store.CoverUndone); err != nil {
		s.log.WarnContext(ctx, "marking a cover write undone failed", "err", fmt.Errorf("write %s: %w", w.ULID, err))
	}
}

// notifyCover tells the notifier t's progress, at most every coverEvery unless
// force is set.
func (s *Scanner) notifyCover(t *coverTask, force bool) {
	if s.coverNote.dueEvery(force, coverEvery) {
		p := t.snapshot()
		s.notify.CoverChanged(&p)
	}
}

// coverLeft is a song a batch leaves as it was, and why.
type coverLeft struct {
	item   coverItem
	reason GainReason
}

// coverReady is a song a batch may write: the file it writes, and the front
// covers it holds now.
type coverReady struct {
	item   coverItem
	path   string // Resolved under its root.
	fronts []store.CoverPicture
}

// runCoverBatch writes one batch, holding the library lock. Once its files
// start changing it finishes, whatever ctx does.
func (s *Scanner) runCoverBatch(ctx context.Context, t *coverTask, items []coverItem) error {
	if err := s.lock.lock(ctx, heldByPass); err != nil {
		return err
	}
	defer s.lock.unlock()
	if !s.live().TagWrites {
		return ErrTagWritesOff
	}
	if err := batchRootDown(items); err != nil {
		return err
	}
	bg := context.WithoutCancel(ctx)
	ready, left, err := s.checkCover(bg, t, items)
	if err != nil {
		return err
	}
	rows := coverRows(t.kind, ready, left)
	if jerr := s.st.JournalCover(bg, t.id, rows); jerr != nil {
		return jerr //nolint:wrapcheck // The store's error already says what failed.
	}
	s.coverFaulted(coverStepJournaled, "")
	settled, tally, err := s.writeCoverBatch(bg, t, ready, rows)
	for i := range left {
		settled = append(settled, store.CoverSettled{ID: rows[len(ready)+i].ID, State: store.CoverSkipped, Reason: string(left[i].reason)})
		tally.Left++
	}
	if settleErr := s.st.SettleCover(bg, t.id, settled, tally); settleErr != nil {
		return errors.Join(err, settleErr)
	}
	t.update(func(p *CoverProgress) { p.Done += len(items) })
	return err
}

// batchRootDown returns [ErrRootDown] when a root of items looks down.
func batchRootDown(items []coverItem) error {
	for _, root := range (&coverTask{batches: [][]coverItem{items}}).roots() {
		if rootLooksDown(root) {
			return fmt.Errorf("%w: %s", ErrRootDown, root)
		}
	}
	return nil
}

// coverRows are a batch's journal rows: the songs it writes, planned, then
// those it leaves, skipped with why.
func coverRows(kind string, ready []coverReady, left []coverLeft) []store.CoverSongWrite {
	rows := make([]store.CoverSongWrite, 0, len(ready)+len(left))
	for i := range ready {
		rows = append(rows, ready[i].journal(kind))
	}
	for i := range left {
		w := left[i].item.row()
		w.State, w.Reason = store.CoverSkipped, string(left[i].reason)
		rows = append(rows, w)
	}
	return rows
}

// row is the item's journal row.
func (it *coverItem) row() store.CoverSongWrite {
	return store.CoverSongWrite{Track: it.track, Ord: it.ord, Root: it.root, RelPath: it.rel, Undoes: it.undoes}
}

// journal is the ready song's journal row: for a write, with the front covers
// the file holds now, which an undo puts back.
func (r *coverReady) journal(kind string) store.CoverSongWrite {
	w := r.item.row()
	if kind == store.CoverKindWrite {
		w.Prior = r.fronts
	}
	return w
}

// checkCover reads the songs of a batch as they are now, in the store and on
// disk, and returns those it may write and those it leaves, with why. An
// undo's songs are found wherever they are now, and must still hold the cover
// their write wrote.
func (s *Scanner) checkCover(ctx context.Context, t *coverTask, items []coverItem) ([]coverReady, []coverLeft, error) {
	ids := make([]int64, len(items))
	for i := range items {
		ids[i] = items[i].track
	}
	states, err := s.st.CoverTrackStates(ctx, ids)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // The store's error already says what failed.
	}
	probed := map[string]error{}
	var ready []coverReady
	var left []coverLeft
	for i := range items {
		st, ok := states[items[i].track]
		r, reason := s.checkCoverItem(ctx, t, &items[i], &st, ok, probed)
		if reason != "" {
			left = append(left, coverLeft{item: r.item, reason: reason})
			continue
		}
		ready = append(ready, r)
	}
	return ready, left, nil
}

// checkCoverItem checks one song of a batch, which the store holds as st (ok
// false: gone): the song as it would be written, or why it stays.
func (s *Scanner) checkCoverItem(ctx context.Context, t *coverTask, item *coverItem, st *store.CoverSong, ok bool, probed map[string]error) (coverReady, GainReason) {
	it := *item // Its own copy: an undo finds the song where it is now.
	if reason := coverStoreReason(st, ok); reason != "" {
		return coverReady{item: it}, reason
	}
	moved := st.Root != it.root || st.RelPath != it.rel || st.Size != it.size || st.MTime.UnixMilli() != it.mtime
	switch {
	case t.kind == store.CoverKindUndo:
		// Where the song is now: the organizer may have moved it since.
		it.root, it.rel, it.size, it.mtime = st.Root, st.RelPath, st.Size, st.MTime.UnixMilli()
	case moved:
		return coverReady{item: it}, GainChanged
	}
	r, reason := s.checkCoverFile(ctx, &it, probed)
	if reason == "" && t.kind == store.CoverKindUndo && !holdsOnly(r.fronts, t.hash) {
		reason = GainRetagged
	}
	r.item = it
	return r, reason
}

// coverStoreReason is why a song the store holds as st (ok false: gone) can't
// be written or put back, or "".
func coverStoreReason(st *store.CoverSong, ok bool) GainReason {
	switch {
	case !ok:
		return GainMissing
	case st.Trashed:
		return GainTrashed
	case st.Missing:
		return GainMissing
	}
	return ""
}

// checkCoverFile checks the file of it on disk: under its root, as the store
// has it, writable, and read by audiometa, whose front covers it returns.
// probed keeps each folder's write probe, so a batch probes a folder once.
func (s *Scanner) checkCoverFile(ctx context.Context, it *coverItem, probed map[string]error) (coverReady, GainReason) {
	file := &store.EditFile{Root: it.root, RelPath: it.rel, Size: it.size, MTime: time.UnixMilli(it.mtime)}
	reason := func(err error) GainReason {
		return s.songReason(ctx, it.track, it.root, "a cover write failed; the file stays as it was", err)
	}
	path, err := s.resolve(file)
	if err != nil {
		return coverReady{}, reason(err)
	}
	if err = checkDrift(file); err != nil {
		return coverReady{}, reason(err)
	}
	if err = checkWritableOnce(path, probed); err != nil {
		return coverReady{}, reason(err)
	}
	f, err := audiometa.OpenContext(ctx, path)
	if err != nil {
		return coverReady{}, reason(err)
	}
	defer func() { _ = f.Close() }() // Only read.
	if err = f.WritableContext(ctx); err != nil {
		return coverReady{}, reason(err)
	}
	fronts, err := frontCovers(ctx, f)
	if err != nil {
		// What it holds can't be read, so it couldn't be put back.
		return coverReady{}, reason(fmt.Errorf("%w: %w", ErrUnsupportedEdit, err))
	}
	return coverReady{item: *it, path: path, fronts: fronts}, ""
}

// frontCovers returns the front covers f holds, in its order, as stored. M4A
// has no picture types: there every picture is a front cover.
func frontCovers(ctx context.Context, f *audiometa.File) ([]store.CoverPicture, error) {
	pics, err := f.ExtractArtworkContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read its pictures: %w", err)
	}
	var out []store.CoverPicture
	for i := range pics {
		if pics[i].Type == audiometa.ArtworkFrontCover {
			out = append(out, store.CoverPicture{MIME: pics[i].MIMEType, Description: pics[i].Description, Data: pics[i].Data})
		}
	}
	return out, nil
}

// holdsOnly reports whether fronts is one picture, whose bytes hash to hash.
func holdsOnly(fronts []store.CoverPicture, hash [32]byte) bool {
	return len(fronts) == 1 && sha256.Sum256(fronts[0].Data) == hash
}

// samePictures reports whether a and b are the same pictures in the same
// order, byte for byte.
func samePictures(a, b []store.CoverPicture) bool {
	return slices.EqualFunc(a, b, func(x, y store.CoverPicture) bool {
		return x.MIME == y.MIME && bytes.Equal(x.Data, y.Data)
	})
}

// writeCoverBatch writes each ready song, whose journal rows are rows, and
// reads it back into the store. It returns how each ended and what they add to
// the write's counts. A file that was written but not read back stops the
// batch with the error, its row left planned for recovery.
func (s *Scanner) writeCoverBatch(ctx context.Context, t *coverTask, ready []coverReady, rows []store.CoverSongWrite) ([]store.CoverSettled, store.CoverTally, error) {
	settled := make([]store.CoverSettled, 0, len(rows))
	var tally store.CoverTally
	for i := range ready {
		r := &ready[i]
		err := s.write(ctx, r.path, t.edit(&r.item), s.writeMode(filepath.Join(r.item.root, r.item.rel))...)
		if err != nil {
			reason := s.songReason(ctx, r.item.track, r.item.root, "a cover write failed; the file stays as it was", err)
			if reason == GainChanged && t.kind == store.CoverKindUndo {
				reason = GainRetagged
			}
			settled = append(settled, store.CoverSettled{ID: rows[i].ID, State: store.CoverSkipped, Reason: string(reason)})
			if reason == GainFailed {
				tally.Failed++
			} else {
				tally.Left++
			}
			continue
		}
		s.coverFaulted(coverStepWritten, r.item.rel)
		info, err := s.reindexFile(ctx, r.item.track, r.item.root, r.item.rel, true)
		if err != nil {
			return settled, tally, fmt.Errorf("read back %s: %w", StripRoot(r.item.rel, r.item.root), err)
		}
		s.coverFaulted(coverStepReindexed, r.item.rel)
		settled = append(settled, store.CoverSettled{
			ID: rows[i].ID, State: store.CoverWritten, Size: info.Size(), MTime: info.ModTime(), Undoes: r.item.undoes,
		})
		tally.Written++
	}
	return settled, tally, nil
}

// edit is the audiometa edit that writes it: a write's image as the front
// cover, or for an undo the front covers the song held before, or none.
func (t *coverTask) edit(it *coverItem) func(*audiometa.File) error {
	if t.kind == store.CoverKindWrite {
		return func(f *audiometa.File) error {
			return f.ReplaceArtwork(audiometa.Artwork{Type: audiometa.ArtworkFrontCover, MIMEType: t.mime, Data: t.image})
		}
	}
	return putBack(it.prior)
}

// putBack is the edit that gives a file exactly the front covers prior, in
// their order, or none.
func putBack(prior []store.CoverPicture) func(*audiometa.File) error {
	return func(f *audiometa.File) error {
		f.RemoveArtwork(audiometa.ArtworkFrontCover)
		for _, p := range prior {
			if err := f.AddArtwork(audiometa.Artwork{
				Type: audiometa.ArtworkFrontCover, MIMEType: p.MIME, Description: p.Description, Data: p.Data,
			}); err != nil {
				return err //nolint:wrapcheck // Classified by songReason.
			}
		}
		return nil
	}
}

// RecoverCovers settles what a server stopped in the middle of a cover write
// left: every journal row still planned, by what its file holds now. It runs
// at start, before the first scan and the watcher, holding the claim and the
// library lock.
//
//   - A write's row whose file holds just the cover it planned: the write
//     landed, so the file is read back into the store, keeping its fingerprint
//     and measure, and the row is written.
//   - An undo's row whose file holds exactly the pictures from before: the
//     same.
//   - Anything else: the write never happened, and the row is skipped,
//     interrupted; a file gone, missing.
//
// A row whose root looks down stays planned for the next start. The albums of
// the songs it read back get the cover their songs hold, and every write still
// marked running is then stopped.
func (s *Scanner) RecoverCovers(ctx context.Context) error {
	if err := s.claim.lock(ctx, heldByScan); err != nil {
		return err
	}
	defer s.claim.unlock()
	if err := s.lock.lock(ctx, heldByScan); err != nil {
		return err
	}
	defer s.lock.unlock()
	planned, err := s.st.PlannedCover(ctx)
	if err != nil {
		return err //nolint:wrapcheck // The store's error already says what failed.
	}
	read, err := s.recoverPlannedCovers(ctx, planned)
	if err != nil {
		return err
	}
	stopped, err := s.st.StopRunningCoverWrites(ctx, s.now())
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}
	if len(planned) > 0 || stopped > 0 {
		s.log.WarnContext(ctx, "settled a cover write a stop interrupted", "songs", len(planned), "writes", stopped)
	}
	albums, err := s.st.TrackAlbumRows(ctx, read)
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}
	for _, album := range albums {
		s.settleCover(ctx, album)
	}
	s.notifyLibrary(true)
	return nil
}

// recoverPlannedCovers settles the planned rows, and returns the tracks whose
// files it read back.
func (s *Scanner) recoverPlannedCovers(ctx context.Context, planned []store.CoverPending) ([]int64, error) {
	undoes := make([]int64, 0, len(planned))
	for i := range planned {
		if planned[i].Undoes != 0 {
			undoes = append(undoes, planned[i].Undoes)
		}
	}
	priors, err := s.st.CoverPriors(ctx, undoes)
	if err != nil {
		return nil, err //nolint:wrapcheck // The store's error already says what failed.
	}
	var read []int64
	for i := range planned {
		w := &planned[i]
		landed, recErr := s.recoverCoverWrite(ctx, w, priors[w.Undoes])
		if recErr != nil {
			return nil, recErr
		}
		if landed {
			read = append(read, w.Track)
		}
	}
	return read, nil
}

// recoverCoverWrite settles one planned row by what its file holds now, whose
// pictures before were prior (for an undo's row), and reports whether the
// write had landed and its file was read back. A row whose root looks down
// stays planned.
func (s *Scanner) recoverCoverWrite(ctx context.Context, w *store.CoverPending, prior []store.CoverPicture) (bool, error) {
	if rootLooksDown(w.Root) {
		s.log.WarnContext(ctx, "an interrupted cover write waits for its library root", "root", w.Root)
		return false, nil
	}
	landed, reason := coverLanded(ctx, w, prior)
	if !landed || w.Track == 0 {
		return false, s.st.SettleCover(ctx, w.Write, //nolint:wrapcheck // The store's error already says what failed.
			[]store.CoverSettled{{ID: w.ID, State: store.CoverSkipped, Reason: string(reason)}}, store.CoverTally{Left: 1})
	}
	info, err := s.reindexFile(ctx, w.Track, w.Root, w.RelPath, true)
	if err != nil {
		return false, fmt.Errorf("recover a cover write: %w", err)
	}
	return true, s.st.SettleCover(ctx, w.Write, //nolint:wrapcheck // As above.
		[]store.CoverSettled{{ID: w.ID, State: store.CoverWritten, Size: info.Size(), MTime: info.ModTime(), Undoes: w.Undoes}},
		store.CoverTally{Written: 1})
}

// coverLanded reports whether w's write landed in its file, and if not, why
// it stays.
func coverLanded(ctx context.Context, w *store.CoverPending, prior []store.CoverPicture) (bool, GainReason) {
	f, err := audiometa.OpenContext(ctx, filepath.Join(w.Root, w.RelPath))
	if err != nil {
		return false, GainMissing
	}
	defer func() { _ = f.Close() }() // Only read.
	fronts, err := frontCovers(ctx, f)
	if err != nil {
		return false, GainInterrupted
	}
	if w.Image != nil {
		return holdsOnly(fronts, *w.Image), GainInterrupted
	}
	return samePictures(fronts, prior), GainInterrupted
}
