package store

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

// fanartAuthor is who a test image's credit names.
const fanartAuthor = "an artist of fanart"

// testSave is a save a test journaled: its row and ULID.
type testSave struct {
	row  int64
	ulid string
}

// startSave journals a save of two files at when.
func startSave(t *testing.T, s *Store, n int, when time.Time) testSave {
	t.Helper()
	ulid := fmt.Sprintf("01J%023d", n)
	st := &ArtSaveStart{
		ULID: ulid, Subject: SaveOfArtist, SubjectULID: "01JARTIST0000000000000000A", Root: "/music", Dir: "Band", At: when,
		Files: []ArtSaveFile{
			{
				Ord: 0, Kind: SaveThumb, Disc: AllDiscs, Name: "folder.jpg", Hash: sha256.Sum256([]byte("t")), Bytes: "original",
				Sum: sha256.Sum256([]byte("t")), Size: 1, Asides: []string{"artist.jpg"}, State: ArtFilePlanned,
				Was: &SaveWas{Source: ImageFromFanart, RemoteID: "42", Credit: &Credit{Author: fanartAuthor}},
			},
			{
				Ord: 1, Kind: SaveLogo, Disc: AllDiscs, Name: "clearlogo.png", Hash: sha256.Sum256([]byte("l")), Bytes: "rendition",
				Sum: sha256.Sum256([]byte("r")), Size: 2, State: ArtFilePlanned,
			},
		},
	}
	row, err := s.StartArtSave(t.Context(), st)
	if err != nil {
		t.Fatal(err)
	}
	if st.Files[0].ID == 0 || st.Files[1].ID == 0 {
		t.Fatal("files not given their rows")
	}
	return testSave{row: row, ulid: ulid}
}

// wantUnfinished holds s to the saves unfinished, by ULID, and returns them.
func wantUnfinished(t *testing.T, s *Store, ulids ...string) []ArtSave {
	t.Helper()
	open, err := s.UnfinishedArtSaves(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(open))
	for i := range open {
		got = append(got, open[i].ULID)
	}
	if !slices.Equal(got, ulids) {
		t.Fatalf("unfinished = %v, want %v", got, ulids)
	}
	return open
}

// wantJournaled holds files to what startSave journaled.
func wantJournaled(t *testing.T, f []ArtSaveFile) {
	t.Helper()
	if len(f) != 2 || f[0].Name != "folder.jpg" || !slices.Equal(f[0].Asides, []string{"artist.jpg"}) || f[1].Asides == nil {
		t.Fatalf("files = %+v", f)
	}
	if f[0].Was == nil || f[0].Was.RemoteID != "42" || f[0].Was.Credit == nil || f[1].Was != nil {
		t.Errorf("was = %+v, %+v", f[0].Was, f[1].Was)
	}
}

// A save's journal reads back as written, through its states, and a save
// running is unfinished until it ends.
func TestArtSaveJournal(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	ctx := t.Context()
	at := time.UnixMilli(1_700_000_000_000).UTC()
	sv1 := startSave(t, s, 1, at)
	row, ulid := sv1.row, sv1.ulid
	open := wantUnfinished(t, s, ulid)
	f := open[0].Files
	wantJournaled(t, f)
	f[0].State, f[0].MTime = ArtFileWritten, at
	f[1].State, f[1].Reason = ArtFileSkipped, "taken"
	for i := range f {
		must(t, s.SettleArtSaveFile(ctx, &f[i]))
	}
	must(t, s.SetArtSaveState(ctx, row, ArtSaveDone, at))
	sv, err := s.ArtSaveByULID(ctx, ulid)
	if err != nil {
		t.Fatal(err)
	}
	if sv.State != ArtSaveDone || !sv.FinishedAt.Equal(at) || sv.Files[0].State != ArtFileWritten || !sv.Files[0].MTime.Equal(at) || sv.Files[1].Reason != "taken" {
		t.Errorf("save = %+v", sv)
	}
	sv.Files[0].UndoReason = "changed"
	must(t, s.SettleArtUndo(ctx, &sv.Files[0]))
	if again, _ := s.ArtSaveByULID(ctx, ulid); again.Files[0].UndoReason != "changed" {
		t.Errorf("undo reason = %q", again.Files[0].UndoReason)
	}
	wantUnfinished(t, s)
}

// A save of no subject or of no such ID is refused.
func TestArtSaveRefusals(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	if _, err := s.ArtSaveByULID(t.Context(), "01JNONE0000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such save = %v", err)
	}
	if _, err := s.StartArtSave(t.Context(), &ArtSaveStart{ULID: "x", Subject: "playlist"}); !errors.Is(err, ErrInvalidWrite) {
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
	rows := make([]int64, 0, 4)
	ulids := make([]string, 0, 4)
	for n := range 4 {
		sv := startSave(t, s, n, old)
		rows, ulids = append(rows, sv.row), append(ulids, sv.ulid)
	}
	for _, row := range rows[1:] {
		must(t, s.SetArtSaveState(ctx, row, ArtSaveDone, old))
	}
	if n, err := s.PruneArtSaves(ctx, 1, old.Add(time.Hour)); err != nil || n != 2 {
		t.Fatalf("pruned %d, %v; want 2", n, err)
	}
	wantUnfinished(t, s, ulids[0])
	if n, err := s.PruneArtSaves(ctx, 0, old); err != nil || n != 0 {
		t.Errorf("pruned %d before the cutoff, %v", n, err)
	}
}

// must fails the test on err.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
