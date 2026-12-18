package store

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/simonhull/kitsune/internal/store/sqlcdb"
)

// Save artwork to folder (plan 072, Phase 6): what an artist or an album shows,
// as a save reads it, and the journal of saves (migration 0030). The store
// never touches a file: the library writes them and says here what it did.

// SaveKind is a kind of image a save writes: an artist's four, an album's
// cover (the Cover Art Archive's, while the files have none), back and disc art.
type SaveKind string

// The kinds a save writes.
const (
	SaveThumb      SaveKind = SaveKind(ArtistThumb)
	SaveBackground SaveKind = SaveKind(ArtistBackground)
	SaveLogo       SaveKind = SaveKind(ArtistLogo)
	SaveBanner     SaveKind = SaveKind(ArtistBanner)
	SaveCover      SaveKind = SaveKind(AlbumCover)
	SaveBack       SaveKind = SaveKind(AlbumBack)
	SaveDisc       SaveKind = SaveKind(AlbumDisc)
)

// Where an image a save reads came from: a folder's file, or a pin over the
// rows; any other source is named as its rows name it.
const (
	SavedFromFolder = "folder"
	SavedFromPin    = "pinned"
)

// SaveRow is what one key holds beneath any pin: an artist_images or an
// album_images row.
type SaveRow struct {
	Picture

	Source   string // "folder", or a source's name.
	RemoteID string
	Credit   *Credit
	FilePath string // A folder's file, relative to its root; "" for a source's.
}

// SaveShown is one image an artist or an album shows, as a save reads it.
type SaveShown struct {
	Kind SaveKind
	Disc int // [AllDiscs], or a disc number; always AllDiscs but for disc art.
	// Image is what is shown: the pin's, else Row's.
	Image Picture
	// Source is where it came from, as a page credits it: "pinned" for a pin,
	// else Row's Source.
	Source     string
	PinnedFrom string // A pin's source, one of the PinFrom names.
	RemoteID   string // The shown image's ID at its source; "" for a folder's or an upload.
	Credit     *Credit
	// Row is what the key holds beneath a pin, or the shown image itself; nil
	// for a pin with nothing beneath.
	Row *SaveRow
}

// SaveArtist is an artist a save is for.
type SaveArtist struct {
	ID   int64
	ULID string
	MBID string // Empty when unknown.
}

// SaveAlbum is an album a save is for.
type SaveAlbum struct {
	ID        int64
	ULID      string
	MBID      string // The release's; empty when unknown.
	GroupMBID string // The release group's; empty when unknown.
}

// SaveArtistByID returns the artist with public ID id and what it shows of
// each kind, by kind. It returns an error wrapping [ErrNotFound] for no such
// artist, and for Various Artists, whom no reader shows.
func (s *Store) SaveArtistByID(ctx context.Context, id string) (SaveArtist, []SaveShown, error) {
	r, err := s.rq.GetSaveArtist(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && isVarious(r.MatchKey, r.Mbid)) {
		return SaveArtist{}, nil, fmt.Errorf("artist %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return SaveArtist{}, nil, fmt.Errorf("artist %s: %w", id, err)
	}
	rows, err := s.rq.ListSaveArtistImages(ctx, r.ID)
	if err != nil {
		return SaveArtist{}, nil, fmt.Errorf("artist %s's images: %w", id, err)
	}
	byKind := map[ArtistImageKind]*SaveShown{}
	for i := range rows {
		addSaveArtistRow(byKind, &rows[i])
	}
	out := make([]SaveShown, 0, len(byKind))
	for _, kind := range []ArtistImageKind{ArtistThumb, ArtistBackground, ArtistLogo, ArtistBanner} {
		if sh := byKind[kind]; sh != nil {
			out = append(out, *sh)
		}
	}
	return SaveArtist{ID: r.ID, ULID: r.Ulid, MBID: strOrEmpty(r.Mbid)}, out, nil
}

// addSaveArtistRow adds one row of ListSaveArtistImages to byKind: a pin is
// what is shown, over the kind's row beneath it.
func addSaveArtistRow(byKind map[ArtistImageKind]*SaveShown, row *sqlcdb.ListSaveArtistImagesRow) {
	kind := ArtistImageKind(row.Kind)
	sh := byKind[kind]
	if sh == nil {
		sh = &SaveShown{Kind: SaveKind(kind), Disc: AllDiscs}
		byKind[kind] = sh
	}
	pic := picture(row.Hash, row.Width, row.Height, row.Accent, row.Ground, row.Alpha)
	if row.Layer == "pin" {
		sh.Image, sh.Source, sh.PinnedFrom = pic, SavedFromPin, row.Source
		sh.RemoteID, sh.Credit = strOrEmpty(row.RemoteID), credit(row.Credit)
		return
	}
	sh.Row = &SaveRow{
		Picture: pic, Source: row.Source, RemoteID: strOrEmpty(row.RemoteID),
		Credit: credit(row.Credit), FilePath: strOrEmpty(row.FilePath),
	}
	if sh.Source != SavedFromPin { // A pin read first stays what is shown.
		sh.Image, sh.Source, sh.RemoteID, sh.Credit = pic, row.Source, sh.Row.RemoteID, sh.Row.Credit
	}
}

// SaveAlbumByID returns the album with public ID id and what it shows: the
// Cover Art Archive's front while it is the album's cover, its back, and its
// disc art, every disc's first. It returns an error wrapping [ErrNotFound] for
// no such album, and for one with no live song.
func (s *Store) SaveAlbumByID(ctx context.Context, id string) (SaveAlbum, []SaveShown, error) {
	r, err := s.rq.GetSaveAlbum(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && r.Live == 0) {
		return SaveAlbum{}, nil, fmt.Errorf("album %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return SaveAlbum{}, nil, fmt.Errorf("album %s: %w", id, err)
	}
	rows, err := s.rq.ListSaveAlbumImages(ctx, r.ID)
	if err != nil {
		return SaveAlbum{}, nil, fmt.Errorf("album %s's images: %w", id, err)
	}
	out := make([]SaveShown, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		pic := picture(row.Hash, row.Width, row.Height, row.Accent, row.Ground, row.Alpha)
		sr := &SaveRow{
			Picture: pic, Source: row.Source, RemoteID: strOrEmpty(row.RemoteID),
			Credit: credit(row.Credit), FilePath: strOrEmpty(row.FilePath),
		}
		out = append(out, SaveShown{
			Kind: SaveKind(row.Kind), Disc: int(row.Disc), Image: pic, Source: row.Source,
			RemoteID: sr.RemoteID, Credit: sr.Credit, Row: sr,
		})
	}
	album := SaveAlbum{ID: r.ID, ULID: r.Ulid, MBID: strOrEmpty(r.Mbid), GroupMBID: strOrEmpty(r.ReleaseGroupMbid)}
	return album, out, nil
}

// The states of a save and of its files.
const (
	ArtSaveRunning = "running"
	ArtSaveDone    = "done"
	ArtSaveUndoing = "undoing"
	ArtSaveUndone  = "undone"

	ArtFilePlanned = "planned"
	ArtFileWritten = "written"
	ArtFileSkipped = "skipped"
	ArtFileUndone  = "undone"
)

// The subjects a save is for.
const (
	SaveOfArtist = "artist"
	SaveOfAlbum  = "album"
)

// SaveWas is the source's row a folder's file took the place of, which an undo
// puts back.
type SaveWas struct {
	Source   string  `json:"source"`
	RemoteID string  `json:"remoteId,omitzero"`
	Credit   *Credit `json:"credit,omitzero"`
}

// ArtSaveFile is a journal row: a file a save means to write, or wrote.
type ArtSaveFile struct {
	ID    int64 // 0 before it is journaled.
	Ord   int
	Kind  SaveKind
	Disc  int
	Name  string   // In the save's folder.
	Hash  [32]byte // The image shown.
	Bytes string   // "original" or "rendition".
	Sum   [32]byte // SHA-256 of the bytes written.
	Size  int64    // Of the bytes; once written, of the file.
	MTime time.Time
	// Asides are the names a Replace moves to "<name>.kitsune-bak" first.
	Asides []string
	Was    *SaveWas // Nil for none.
	// State, Reason and UndoReason are the row's state, why it was skipped, and
	// why an undo left it.
	State, Reason, UndoReason string
}

// ArtSave is a save, with its journal.
type ArtSave struct {
	ID            int64
	ULID          string
	Subject       string // SaveOfArtist or SaveOfAlbum.
	SubjectULID   string
	Artist, Album int64 // The subject's row, 0 once it is gone (or for the other subject).
	Root, Dir     string
	State         string
	StartedAt     time.Time
	FinishedAt    time.Time // Zero while running.
	Files         []ArtSaveFile
}

// ArtSaveStart is a save about to start.
type ArtSaveStart struct {
	ULID, Subject, SubjectULID string
	Artist, Album              int64 // The subject's row.
	Root, Dir                  string
	By                         int64 // 0 for none.
	At                         time.Time
	Files                      []ArtSaveFile // Journaled planned; each one's ID is set.
}

// StartArtSave records a save as running, with its files planned, in one
// transaction, and returns its row.
func (s *Store) StartArtSave(ctx context.Context, st *ArtSaveStart) (int64, error) {
	if st.Subject != SaveOfArtist && st.Subject != SaveOfAlbum {
		return 0, fmt.Errorf("start art save of %q: %w", st.Subject, ErrInvalidWrite)
	}
	var id int64
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		var err error
		id, err = q.CreateArtSave(ctx, sqlcdb.CreateArtSaveParams{
			Ulid: st.ULID, Subject: st.Subject, SubjectUlid: st.SubjectULID, ArtistID: nullID(st.Artist),
			AlbumID: nullID(st.Album), Root: st.Root, Dir: st.Dir, ByUser: nullID(st.By), StartedAt: ms(st.At),
		})
		if err != nil {
			return fmt.Errorf("save: %w", err)
		}
		for i := range st.Files {
			f := &st.Files[i]
			if f.ID, err = planArtSaveFile(ctx, q, id, f); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("start art save: %w", err)
	}
	return id, nil
}

func planArtSaveFile(ctx context.Context, q *sqlcdb.Queries, save int64, f *ArtSaveFile) (int64, error) {
	asides, err := json.Marshal(f.Asides, json.FormatNilSliceAsNull(false))
	if err != nil {
		return 0, fmt.Errorf("asides of %s: %w", f.Name, err)
	}
	var was *string
	if f.Was != nil {
		b, merr := json.Marshal(f.Was)
		if merr != nil {
			return 0, fmt.Errorf("was of %s: %w", f.Name, merr)
		}
		was = new(string(b))
	}
	id, err := q.PlanArtSaveFile(ctx, sqlcdb.PlanArtSaveFileParams{
		SaveID: save, Ord: int64(f.Ord), Kind: string(f.Kind), Disc: int64(f.Disc), Name: f.Name,
		Hash: f.Hash[:], Bytes: f.Bytes, Sum: f.Sum[:], Size: f.Size, Asides: string(asides), Was: was,
	})
	if err != nil {
		return 0, fmt.Errorf("plan %s: %w", f.Name, err)
	}
	return id, nil
}

// SettleArtSaveFile records what became of a planned file: written, with the
// file's size and mtime after, or skipped with a reason.
func (s *Store) SettleArtSaveFile(ctx context.Context, f *ArtSaveFile) error {
	var mtime *int64
	if !f.MTime.IsZero() {
		mtime = new(ms(f.MTime))
	}
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		return q.SettleArtSaveFile(ctx, sqlcdb.SettleArtSaveFileParams{
			State: f.State, Reason: orNil(f.Reason), Size: f.Size, Mtime: mtime, ID: f.ID,
		})
	})
	if err != nil {
		return fmt.Errorf("settle art save file %d: %w", f.ID, err)
	}
	return nil
}

// SettleArtUndo records what an undo did with a written file: undone, or left
// written with a reason.
func (s *Store) SettleArtUndo(ctx context.Context, f *ArtSaveFile) error {
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		return q.SettleArtUndo(ctx, sqlcdb.SettleArtUndoParams{State: f.State, UndoReason: orNil(f.UndoReason), ID: f.ID})
	})
	if err != nil {
		return fmt.Errorf("settle art undo %d: %w", f.ID, err)
	}
	return nil
}

// SetArtSaveState moves a save to state; one that ends (done, undone) is
// finished as of at.
func (s *Store) SetArtSaveState(ctx context.Context, save int64, state string, at time.Time) error {
	var finished *int64
	if state == ArtSaveDone || state == ArtSaveUndone {
		finished = new(ms(at))
	}
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		return q.SetArtSaveState(ctx, sqlcdb.SetArtSaveStateParams{State: state, FinishedAt: finished, ID: save})
	})
	if err != nil {
		return fmt.Errorf("art save %d to %s: %w", save, state, err)
	}
	return nil
}

// ArtSaveByULID returns the save with public ID id and its journal. It
// returns an error wrapping [ErrNotFound] for none.
func (s *Store) ArtSaveByULID(ctx context.Context, id string) (ArtSave, error) {
	r, err := s.rq.GetArtSave(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ArtSave{}, fmt.Errorf("art save %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return ArtSave{}, fmt.Errorf("art save %s: %w", id, err)
	}
	row := sqlcdb.ListUnfinishedArtSavesRow(r)
	return s.withFiles(ctx, &row)
}

// UnfinishedArtSaves returns the saves and undos a stopped server left
// midway, with their journals.
func (s *Store) UnfinishedArtSaves(ctx context.Context) ([]ArtSave, error) {
	rows, err := s.rq.ListUnfinishedArtSaves(ctx)
	if err != nil {
		return nil, fmt.Errorf("unfinished art saves: %w", err)
	}
	out := make([]ArtSave, 0, len(rows))
	for i := range rows {
		sv, ferr := s.withFiles(ctx, &rows[i])
		if ferr != nil {
			return nil, ferr
		}
		out = append(out, sv)
	}
	return out, nil
}

func (s *Store) withFiles(ctx context.Context, r *sqlcdb.ListUnfinishedArtSavesRow) (ArtSave, error) {
	sv := ArtSave{
		ID: r.ID, ULID: r.Ulid, Subject: r.Subject, SubjectULID: r.SubjectUlid, Artist: idOrZero(r.ArtistID),
		Album: idOrZero(r.AlbumID), Root: r.Root, Dir: r.Dir, State: r.State, StartedAt: fromMS(r.StartedAt),
	}
	if r.FinishedAt != nil {
		sv.FinishedAt = fromMS(*r.FinishedAt)
	}
	rows, err := s.rq.ListArtSaveFiles(ctx, r.ID)
	if err != nil {
		return ArtSave{}, fmt.Errorf("art save %s's files: %w", r.Ulid, err)
	}
	for i := range rows {
		f, ferr := artSaveFile(&rows[i])
		if ferr != nil {
			return ArtSave{}, fmt.Errorf("art save %s: %w", r.Ulid, ferr)
		}
		sv.Files = append(sv.Files, f)
	}
	return sv, nil
}

func artSaveFile(r *sqlcdb.ListArtSaveFilesRow) (ArtSaveFile, error) {
	f := ArtSaveFile{
		ID: r.ID, Ord: int(r.Ord), Kind: SaveKind(r.Kind), Disc: int(r.Disc), Name: r.Name, Hash: [32]byte(r.Hash),
		Bytes: r.Bytes, Sum: [32]byte(r.Sum), Size: r.Size, State: r.State, Reason: strOrEmpty(r.Reason),
		UndoReason: strOrEmpty(r.UndoReason),
	}
	if r.Mtime != nil {
		f.MTime = fromMS(*r.Mtime)
	}
	if err := json.Unmarshal([]byte(r.Asides), &f.Asides); err != nil {
		return ArtSaveFile{}, fmt.Errorf("asides of %s: %w", r.Name, err)
	}
	if r.Was != nil {
		f.Was = &SaveWas{}
		if err := json.Unmarshal([]byte(*r.Was), f.Was); err != nil {
			return ArtSaveFile{}, fmt.Errorf("was of %s: %w", r.Name, err)
		}
	}
	return f, nil
}

func idOrZero(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}

// PruneArtSaves deletes the finished saves, with their journals, that are
// past the latest keep and started before cutoff: whichever keeps more. It
// returns how many went.
func (s *Store) PruneArtSaves(ctx context.Context, keep int, cutoff time.Time) (int64, error) {
	var n int64
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		var err error
		n, err = q.PruneArtSaves(ctx, sqlcdb.PruneArtSavesParams{Cutoff: ms(cutoff), Keep: int64(keep)})
		return err //nolint:wrapcheck // Wrapped below.
	})
	if err != nil {
		return 0, fmt.Errorf("prune art saves: %w", err)
	}
	return n, nil
}

// PutBack is a source's row an undone save puts back at its key.
type PutBack struct {
	Kind  SaveKind
	Disc  int
	Hash  [32]byte // The source's image.
	Wrote [32]byte // The sum of what the save wrote: for a cover, the album's cover while it is still that.
	Was   SaveWas
}

// PutBackArtistArt puts back the artist's rows an undone save's files took the
// place of, each only while its key holds no row and its artwork is still
// kept, in one transaction. It reports whether it put back any.
func (s *Store) PutBackArtistArt(ctx context.Context, artistID int64, rows []PutBack, now time.Time) (bool, error) {
	var n int64
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		n = 0
		for i := range rows {
			r := &rows[i]
			if _, ok := ParseArtistImageKind(string(r.Kind)); !ok || !remoteImage(r.Was.Source) {
				return fmt.Errorf("put back %s from %q: %w", r.Kind, r.Was.Source, ErrInvalidWrite)
			}
			put, err := q.PutBackArtistImage(ctx, sqlcdb.PutBackArtistImageParams{
				ArtistID: artistID, Kind: string(r.Kind), Source: r.Was.Source, RemoteID: orNil(r.Was.RemoteID),
				Credit: creditJSON(r.Was.Credit), FoundAt: ms(now), Hash: r.Hash[:],
			})
			if err != nil {
				return fmt.Errorf("put back %s: %w", r.Kind, err)
			}
			n += put
		}
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("put back artist %d's art: %w", artistID, err)
	}
	return n > 0, nil
}

// PutBackAlbumArt is [Store.PutBackArtistArt] for an album, whose public ID
// is noted as changed when it puts back any; the Cover Art Archive's front
// only while it is still the album's cover.
func (s *Store) PutBackAlbumArt(ctx context.Context, albumID int64, albumULID string, rows []PutBack, now time.Time) (bool, error) {
	var n int64
	err := s.inLibraryTxIf(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) (bool, error) {
		n = 0
		for i := range rows {
			put, err := putBackAlbumRow(ctx, q, albumID, &rows[i], now)
			if err != nil {
				return false, err
			}
			n += put
		}
		return n > 0, nil
	})
	if err != nil {
		return false, fmt.Errorf("put back album %d's art: %w", albumID, err)
	}
	if n > 0 {
		s.changed.add([]string{albumULID})
	}
	return n > 0, nil
}

// putBackAlbumRow puts back one of an album's rows; a cover the save wrote as
// a copy goes back to the archive's own while it is still the copy.
func putBackAlbumRow(ctx context.Context, q *sqlcdb.Queries, albumID int64, r *PutBack, now time.Time) (int64, error) {
	if !remoteAlbumSource(r.Was.Source) || (r.Kind != SaveDisc && r.Disc != AllDiscs) {
		return 0, fmt.Errorf("put back %s %d from %q: %w", r.Kind, r.Disc, r.Was.Source, ErrInvalidWrite)
	}
	var n int64
	if r.Kind == SaveCover && r.Wrote != r.Hash {
		set, err := q.SetArchiveCover(ctx, sqlcdb.SetArchiveCoverParams{Hash: r.Hash[:], ID: albumID, Was: r.Wrote[:]})
		if err != nil {
			return 0, fmt.Errorf("put back the cover: %w", err)
		}
		n += set
	}
	put, err := q.PutBackAlbumImage(ctx, sqlcdb.PutBackAlbumImageParams{
		Kind: string(r.Kind), Disc: int64(r.Disc), Source: r.Was.Source, RemoteID: orNil(r.Was.RemoteID),
		Credit: creditJSON(r.Was.Credit), FoundAt: ms(now), Hash: r.Hash[:], AlbumID: albumID,
	})
	if err != nil {
		return 0, fmt.Errorf("put back %s %d: %w", r.Kind, r.Disc, err)
	}
	return n + put, nil
}

// FilesGiveCover takes the Cover Art Archive's front off the album while its
// cover is hash, now that its files give it, and reports whether it did; the
// album's public ID is then noted as changed. A cover.jpg holding the archive's
// own bytes leaves the album's cover as it was, so albums_cover_from_files
// doesn't take the row.
func (s *Store) FilesGiveCover(ctx context.Context, albumID int64, albumULID string, hash [32]byte) (bool, error) {
	var n int64
	err := s.inLibraryTxIf(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) (bool, error) {
		var err error
		n, err = q.DeleteArchiveCoverFor(ctx, sqlcdb.DeleteArchiveCoverForParams{AlbumID: albumID, Hash: hash[:]})
		return n > 0, err //nolint:wrapcheck // Wrapped below.
	})
	if err != nil {
		return false, fmt.Errorf("files give album %d's cover: %w", albumID, err)
	}
	if n > 0 {
		s.changed.add([]string{albumULID})
	}
	return n > 0, nil
}
