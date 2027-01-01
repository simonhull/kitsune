package store

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"
	"time"
)

const (
	mimeJPEG      = "image/jpeg"
	reasonChanged = "changed"
)

// testCover is a write a test started: its row and ULID.
type testCover struct {
	row  int64
	ulid string
}

// startCover starts a write of an album at when, numbered n.
func startCover(t *testing.T, s *Store, n int, when time.Time) testCover {
	t.Helper()
	ulid := fmt.Sprintf("01J%023d", n)
	row, err := s.StartCoverWrite(t.Context(), &CoverWriteStart{
		ULID: ulid, Kind: CoverKindWrite, Album: "01JALBUM00000000000000000A", At: when, Total: 2,
		Image: &CoverImage{Hash: sha256.Sum256([]byte("new")), MIME: mimeJPEG, Width: 1200, Height: 1200, Bytes: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	return testCover{row: row, ulid: ulid}
}

// countPictures counts the pictures the journal keeps.
func countPictures(t *testing.T, s *Store) int {
	t.Helper()
	var n int
	if err := s.r.QueryRowContext(t.Context(), "SELECT count(*) FROM cover_pictures").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// journalThree journals three songs of w: two holding a shared picture, the
// first a second one too, and one skipped.
func journalThree(t *testing.T, s *Store, w testCover) []CoverSongWrite {
	t.Helper()
	old := CoverPicture{MIME: "image/png", Description: "front", Data: []byte("old picture")}
	songs := []CoverSongWrite{
		{Ord: 1, Root: testRoot, RelPath: "A/1.flac", Prior: []CoverPicture{old, {MIME: mimeJPEG, Data: []byte("second")}}},
		{Ord: 2, Root: testRoot, RelPath: "A/2.flac", Prior: []CoverPicture{old}},
		{Ord: 3, Root: testRoot, RelPath: "A/3.flac", State: CoverSkipped, Reason: "unwritable"},
	}
	if err := s.JournalCover(t.Context(), w.row, songs); err != nil {
		t.Fatal(err)
	}
	if songs[0].ID == 0 || songs[2].State != CoverSkipped {
		t.Fatalf("journaled = %+v", songs)
	}
	return songs
}

// wantPriors holds songs' priors to what journalThree journaled.
func wantPriors(t *testing.T, s *Store, songs []CoverSongWrite) {
	t.Helper()
	priors, err := s.CoverPriors(t.Context(), []int64{songs[0].ID, songs[1].ID, songs[2].ID})
	if err != nil {
		t.Fatal(err)
	}
	if got := priors[songs[0].ID]; len(got) != 2 || got[0].Description != "front" || !bytes.Equal(got[1].Data, []byte("second")) {
		t.Errorf("first song's priors = %+v", got)
	}
	if _, ok := priors[songs[2].ID]; ok {
		t.Error("a song that held none has priors")
	}
}

// wantPlanned holds s to n planned rows, each naming the image written.
func wantPlanned(t *testing.T, s *Store, n int) {
	t.Helper()
	planned, err := s.PlannedCover(t.Context())
	if err != nil || len(planned) != n {
		t.Fatalf("planned = %+v, %v; want %d", planned, err, n)
	}
	for i := range planned {
		if img := planned[i].Image; img == nil || *img != sha256.Sum256([]byte("new")) {
			t.Errorf("planned row %d names image %v", i, img)
		}
	}
}

// settle settles songs of w and adds tally, failing the test on error.
func settle(t *testing.T, s *Store, row int64, songs []CoverSettled, tally CoverTally) {
	t.Helper()
	if err := s.SettleCover(t.Context(), row, songs, tally); err != nil {
		t.Fatal(err)
	}
}

// wantWritten holds w's written rows to ids.
func wantWritten(t *testing.T, s *Store, row int64, ids ...int64) {
	t.Helper()
	written, err := s.WrittenCover(t.Context(), row)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]int64, len(written))
	for i := range written {
		got[i] = written[i].ID
	}
	if fmt.Sprint(got) != fmt.Sprint(ids) {
		t.Errorf("written = %v, want %v", got, ids)
	}
}

// A write's journal keeps each song's old front covers, each picture once, and
// reads back through its states.
func TestCoverWriteJournal(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	at := time.UnixMilli(1_700_000_000_000).UTC()
	w := startCover(t, s, 1, at)
	songs := journalThree(t, s, w)
	if n := countPictures(t, s); n != 2 {
		t.Errorf("pictures = %d, want each picture once: 2", n)
	}
	wantPlanned(t, s, 2)
	wantPriors(t, s, songs)

	settle(t, s, w.row, []CoverSettled{
		{ID: songs[0].ID, State: CoverWritten, Size: 10, MTime: at},
		{ID: songs[1].ID, State: CoverSkipped, Reason: reasonChanged},
	}, CoverTally{Written: 1, Left: 2})
	if err := s.FinishCoverWrite(t.Context(), w.row, CoverDone, at); err != nil {
		t.Fatal(err)
	}
	info, err := s.CoverWriteByULID(t.Context(), w.ulid)
	if err != nil {
		t.Fatal(err)
	}
	if got := (ran{state: info.State, written: info.Written, left: info.Left}); got != (ran{state: CoverDone, written: 1, left: 2}) || info.Image == nil {
		t.Errorf("info = %+v", info)
	}
	if left, lerr := s.LeftCover(t.Context(), w.row, 10); lerr != nil || len(left) != 2 || left[0].Reason != reasonChanged {
		t.Errorf("left = %+v, %v", left, lerr)
	}
}

// ran is what a write did, counted.
type ran struct {
	state         string
	written, left int
}

// An undo that wrote marks the row it put back undone, and names itself on
// its write.
func TestCoverUndoJournal(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	at := time.UnixMilli(1_700_000_000_000).UTC()
	w := startCover(t, s, 1, at)
	songs := journalThree(t, s, w)
	settle(t, s, w.row, []CoverSettled{{ID: songs[0].ID, State: CoverWritten, MTime: at}}, CoverTally{Written: 1})
	wantWritten(t, s, w.row, songs[0].ID)
	undoRow, err := s.StartCoverWrite(t.Context(), &CoverWriteStart{
		ULID: fmt.Sprintf("01J%023d", 2), Kind: CoverKindUndo, Album: "01JALBUM00000000000000000A", At: at, Total: 1, UndoOf: w.row,
	})
	if err != nil {
		t.Fatal(err)
	}
	undo := []CoverSongWrite{{Ord: 1, Root: testRoot, RelPath: "A/1.flac", Undoes: songs[0].ID}}
	if err = s.JournalCover(t.Context(), undoRow, undo); err != nil {
		t.Fatal(err)
	}
	settle(t, s, undoRow, []CoverSettled{{ID: undo[0].ID, State: CoverWritten, Undoes: songs[0].ID, MTime: at}}, CoverTally{Written: 1})
	if info, ierr := s.CoverWriteByULID(t.Context(), w.ulid); ierr != nil || info.UndoneBy == "" {
		t.Errorf("after the undo = %+v, %v", info, ierr)
	}
	wantWritten(t, s, w.row)
}

// An unknown write or album is not found.
func TestCoverNotFound(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	if _, err := s.CoverWriteByULID(t.Context(), "01JNOPE0000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("write: err = %v, want ErrNotFound", err)
	}
	if _, err := s.CoverAlbum(t.Context(), "01JNOPE0000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("album: err = %v, want ErrNotFound", err)
	}
}

// journalOld starts three old writes, each with a picture of its own, the
// last still running.
func journalOld(t *testing.T, s *Store, old time.Time) {
	t.Helper()
	for n := 1; n <= 3; n++ {
		w := startCover(t, s, n, old)
		songs := []CoverSongWrite{{Ord: 1, Root: "/m", RelPath: "x.flac", Prior: []CoverPicture{{MIME: mimeJPEG, Data: fmt.Appendf(nil, "p%d", n)}}}}
		if err := s.JournalCover(t.Context(), w.row, songs); err != nil {
			t.Fatal(err)
		}
		if n == 3 {
			continue
		}
		if err := s.FinishCoverWrite(t.Context(), w.row, CoverDone, old); err != nil {
			t.Fatal(err)
		}
	}
}

// Pruning keeps the last writes or the recent ones, whichever keeps more,
// takes the pictures only pruned rows named, and a stop leaves none running.
func TestPruneCoverWrites(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	ctx := t.Context()
	old := time.UnixMilli(1_600_000_000_000).UTC()
	now := old.Add(200 * 24 * time.Hour)
	journalOld(t, s, old)
	if n, err := s.PruneCoverWrites(ctx, 1, now.Add(-90*24*time.Hour)); err != nil || n != 2 {
		t.Fatalf("pruned = %d, %v; want both old finished writes", n, err)
	}
	if n := countPictures(t, s); n != 1 {
		t.Errorf("pictures = %d, want the one still named", n)
	}
	if stopped, err := s.StopRunningCoverWrites(ctx, now); err != nil || stopped != 1 {
		t.Errorf("stopped = %d, %v; want the one running", stopped, err)
	}
}

const releaseMBID = "9e1e7f4a-3c2b-4d5e-8f60-7a8b9c0d1e2f"

// After an undo the album pass asks about the album again at once, so the
// archive's cover comes back to an album left with none.
func TestAskCoverAgain(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	w := newWrite(0)
	w.Album.MBID = releaseMBID
	writeAll(t, s, w)
	album := count(t, s, "SELECT id FROM albums WHERE group_key = 'album-0'")
	now := time.UnixMilli(1_700_000_000_000).UTC()
	later := now.Add(30 * 24 * time.Hour)
	answer := AlbumAnswer{Source: ScrapeArchive, MBID: releaseMBID, State: ScrapeState{Status: ScrapeFound, FetchedAt: now, NextAt: later}}
	if _, err := s.WriteAlbumRemote(t.Context(), &AlbumRemoteWrite{AlbumID: album, Answers: []AlbumAnswer{answer}}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.AskCoverAgain(t.Context(), album, now); err != nil {
		t.Fatal(err)
	}
	if next := count(t, s, "SELECT next_at FROM scrape_state WHERE kind = 'album'"); next != now.UnixMilli() {
		t.Errorf("next ask = %d, want now %d", next, now.UnixMilli())
	}
}
