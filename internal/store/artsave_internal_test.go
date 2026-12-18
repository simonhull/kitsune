package store

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

// startSave journals a save of two files at at and returns its row and ULID.
func startSave(t *testing.T, s *Store, n int, at time.Time) (int64, string) {
	t.Helper()
	ulid := fmt.Sprintf("01J%023d", n)
	st := &ArtSaveStart{
		ULID: ulid, Subject: SaveOfArtist, SubjectULID: "01JARTIST0000000000000000A", Root: "/music", Dir: "Band", At: at,
		Files: []ArtSaveFile{
			{Ord: 0, Kind: SaveThumb, Disc: AllDiscs, Name: "folder.jpg", Hash: sha256.Sum256([]byte("t")), Bytes: "original",
				Sum: sha256.Sum256([]byte("t")), Size: 1, Asides: []string{"artist.jpg"}, State: ArtFilePlanned,
				Was: &SaveWas{Source: ImageFromFanart, RemoteID: "42", Credit: &Credit{Author: "someone"}}},
			{Ord: 1, Kind: SaveLogo, Disc: AllDiscs, Name: "clearlogo.png", Hash: sha256.Sum256([]byte("l")), Bytes: "rendition",
				Sum: sha256.Sum256([]byte("r")), Size: 2, State: ArtFilePlanned},
		},
	}
	id, err := s.StartArtSave(t.Context(), st)
	if err != nil {
		t.Fatal(err)
	}
	if st.Files[0].ID == 0 || st.Files[1].ID == 0 {
		t.Fatal("files not given their rows")
	}
	return id, ulid
}

// A save's journal reads back as written, through its states, and a save
// running is unfinished until it ends.
func TestArtSaveJournal(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	ctx := t.Context()
	at := time.UnixMilli(1_700_000_000_000).UTC()
	id, ulid := startSave(t, s, 1, at)
	open, err := s.UnfinishedArtSaves(ctx)
	if err != nil || len(open) != 1 || open[0].ULID != ulid || open[0].State != ArtSaveRunning {
		t.Fatalf("unfinished = %+v, %v", open, err)
	}
	f := open[0].Files
	if len(f) != 2 || f[0].Name != "folder.jpg" || !slices.Equal(f[0].Asides, []string{"artist.jpg"}) || f[1].Asides == nil {
		t.Fatalf("files = %+v", f)
	}
	if f[0].Was == nil || f[0].Was.RemoteID != "42" || f[0].Was.Credit == nil || f[1].Was != nil {
		t.Errorf("was = %+v, %+v", f[0].Was, f[1].Was)
	}
	f[0].State, f[0].MTime = ArtFileWritten, at
	f[1].State, f[1].Reason = ArtFileSkipped, "taken"
	for i := range f {
		if err = s.SettleArtSaveFile(ctx, &f[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.SetArtSaveState(ctx, id, ArtSaveDone, at); err != nil {
		t.Fatal(err)
	}
	sv, err := s.ArtSaveByULID(ctx, ulid)
	if err != nil {
		t.Fatal(err)
	}
	if sv.State != ArtSaveDone || !sv.FinishedAt.Equal(at) || sv.Files[0].State != ArtFileWritten || !sv.Files[0].MTime.Equal(at) || sv.Files[1].Reason != "taken" {
		t.Errorf("save = %+v", sv)
	}
	sv.Files[0].State, sv.Files[0].UndoReason = ArtFileWritten, "changed"
	if err = s.SettleArtUndo(ctx, &sv.Files[0]); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.ArtSaveByULID(ctx, ulid); again.Files[0].UndoReason != "changed" {
		t.Errorf("undo reason = %q", again.Files[0].UndoReason)
	}
	if open, err = s.UnfinishedArtSaves(ctx); err != nil || len(open) != 0 {
		t.Errorf("unfinished after done = %+v, %v", open, err)
	}
	if _, err = s.ArtSaveByULID(ctx, "01JNONE0000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such save = %v", err)
	}
	if _, err = s.StartArtSave(ctx, &ArtSaveStart{ULID: "x", Subject: "playlist"}); !errors.Is(err, ErrInvalidWrite) {
		t.Errorf("a save of a playlist = %v", err)
	}
}

// Old saves go with their journals, past the last kept and the cutoff both;
// one running never goes.
func TestPruneArtSaves(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	ctx := t.Context()
	old := time.UnixMilli(1_600_000_000_000).UTC()
	var ids []int64
	for n := range 4 {
		id, _ := startSave(t, s, n, old)
		ids = append(ids, id)
	}
	for _, id := range ids[1:] {
		if err := s.SetArtSaveState(ctx, id, ArtSaveDone, old); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.PruneArtSaves(ctx, 1, old.Add(time.Hour))
	if err != nil || n != 2 {
		t.Fatalf("pruned %d, %v; want 2", n, err)
	}
	open, err := s.UnfinishedArtSaves(ctx)
	if err != nil || len(open) != 1 || open[0].ID != ids[0] {
		t.Errorf("unfinished = %+v, %v; want the running one kept", open, err)
	}
	if n, err = s.PruneArtSaves(ctx, 0, old); err != nil || n != 0 {
		t.Errorf("pruned %d before the cutoff, %v", n, err)
	}
}
