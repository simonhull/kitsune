package store

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"time"

	"github.com/simonhull/kitsune/internal/store/sqlcdb"
)

// Choose cover writes an image an administrator uploaded into every song of an
// album, as its front cover. The store keeps a journal of every song, made
// before its file is written, the writes, and the front covers each song held
// before, whose bytes an undo writes back.

// The kinds of cover write, and their states.
const (
	CoverKindWrite = "write"
	CoverKindUndo  = "undo"

	CoverRunning = "running"
	CoverDone    = "done"
	CoverStopped = "stopped"
	CoverUndone  = "undone"
)

// The states of a journal row.
const (
	CoverPlanned = "planned"
	CoverWritten = "written"
	CoverSkipped = "skipped"
	CoverUndid   = "undone" // A write an undo put back.
)

// Where an album's cover comes from, as Choose cover says it.
const (
	CoverFromSongs   = "songs"           // A picture embedded in its songs.
	CoverFromFolder  = "folder"          // An image file in its folder.
	CoverFromArchive = "coverartarchive" // The Cover Art Archive's front.
)

// CoverAlbum is an album as Choose cover shows it.
type CoverAlbum struct {
	ID            int64
	ULID          string
	Title, Artist string
	Cover         *Cover // Nil with none.
	// Source is where Cover comes from: CoverFromSongs, Folder or Archive.
	Source string
	Songs  int // Live songs.
}

// CoverAlbum returns the album with the public ID id, or an error wrapping
// [ErrNotFound].
func (s *Store) CoverAlbum(ctx context.Context, id string) (CoverAlbum, error) {
	r, err := s.rq.GetCoverAlbum(ctx, id)
	if err != nil {
		return CoverAlbum{}, fmt.Errorf("cover album %s: %w", id, notFound(err))
	}
	out := CoverAlbum{
		ID: r.ID, ULID: r.Ulid, Title: r.Name, Artist: r.Artist, Songs: int(r.Songs),
		Cover: cover(r.ArtworkHash, r.ArtworkWidth, r.ArtworkHeight, r.ArtworkAccent, r.ArtworkGround),
	}
	switch {
	case out.Cover == nil:
	case r.FromArchive != 0:
		out.Source = CoverFromArchive
	case r.ArtworkSource != nil && *r.ArtworkSource == string(ArtworkFolder):
		out.Source = CoverFromFolder
	default:
		out.Source = CoverFromSongs
	}
	return out, nil
}

// CoverSong is a song of an album a write means to write: which file it is.
type CoverSong struct {
	ID            int64
	Root, RelPath string
	Size          int64
	MTime         time.Time
	Missing       bool // Out of the library: missing, or trashed.
	Trashed       bool
}

// CoverSongs returns the live songs of the album with row album, in the
// Library's order.
func (s *Store) CoverSongs(ctx context.Context, album int64) ([]CoverSong, error) {
	rows, err := s.rq.ListCoverSongs(ctx, album)
	if err != nil {
		return nil, fmt.Errorf("cover songs: %w", err)
	}
	out := make([]CoverSong, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = CoverSong{ID: r.ID, Root: r.Root, RelPath: r.RelPath, Size: r.Size, MTime: fromMS(r.Mtime)}
	}
	return out, nil
}

// CoverTrackStates returns the tracks ids as they are now, by row. A row that
// is gone is not in the map.
func (s *Store) CoverTrackStates(ctx context.Context, ids []int64) (map[int64]CoverSong, error) {
	rows, err := s.rq.CoverTrackStates(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("cover track states: %w", err)
	}
	out := make(map[int64]CoverSong, len(rows))
	for i := range rows {
		r := &rows[i]
		out[r.ID] = CoverSong{
			ID: r.ID, Root: r.Root, RelPath: r.RelPath, Size: r.Size, MTime: fromMS(r.Mtime),
			Missing: r.MissingSince != nil, Trashed: r.TrashedAt != nil,
		}
	}
	return out, nil
}

// CoverImage is the picture a write writes: the SHA-256 of its bytes, its
// media type, pixel size and weight.
type CoverImage struct {
	Hash          [32]byte
	MIME          string
	Width, Height int
	Bytes         int
}

// CoverWriteStart is a write about to start.
type CoverWriteStart struct {
	ULID, Kind string
	Album      string // ULID.
	AlbumRow   int64
	Image      *CoverImage // Nil for an undo.
	By         int64       // 0 for none.
	At         time.Time
	Total      int
	UndoOf     int64 // The write an undo undoes; 0 for none.
}

// StartCoverWrite records a write as running and returns its row.
func (s *Store) StartCoverWrite(ctx context.Context, w *CoverWriteStart) (int64, error) {
	p := sqlcdb.CreateCoverWriteParams{
		Ulid: w.ULID, Kind: w.Kind, Album: w.Album, AlbumID: nullID(w.AlbumRow), ByUser: nullID(w.By),
		StartedAt: ms(w.At), Total: int64(w.Total), UndoOf: nullID(w.UndoOf),
	}
	if img := w.Image; img != nil {
		p.Image, p.Mime = img.Hash[:], &img.MIME
		p.Width, p.Height, p.Bytes = new(int64(img.Width)), new(int64(img.Height)), new(int64(img.Bytes))
	}
	var id int64
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		var err error
		id, err = q.CreateCoverWrite(ctx, p)
		return err //nolint:wrapcheck // Wrapped below.
	})
	if err != nil {
		return 0, fmt.Errorf("start cover write: %w", err)
	}
	return id, nil
}

// CoverPicture is a front cover a song held: its bytes, media type and
// description, as the file stored them.
type CoverPicture struct {
	MIME        string
	Description string
	Data        []byte
}

// CoverSongWrite is a journal row: a song a write means to write, or wrote.
type CoverSongWrite struct {
	ID            int64 // 0 before it is journaled.
	Write         int64
	Track         int64 // 0 once the track is deleted for good.
	Ord           int   // Its place in the write.
	Root, RelPath string
	// Prior is the front covers the file held before a write, in its order,
	// which an undo writes back; none for an undo's own row.
	Prior []CoverPicture
	// Undoes is, for an undo, the row of the write it puts back.
	Undoes int64
	// State and Reason are a row's state, and why it was skipped.
	State, Reason string
}

// JournalCover writes rows to write's journal in one transaction, each in its
// State (planned, or skipped with its Reason) with its prior pictures, and
// sets each one's ID.
func (s *Store) JournalCover(ctx context.Context, write int64, rows []CoverSongWrite) error {
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		for i := range rows {
			w := &rows[i]
			state := cmp.Or(w.State, CoverPlanned)
			id, err := q.PlanCoverSong(ctx, sqlcdb.PlanCoverSongParams{
				WriteID: write, TrackID: nullID(w.Track), Ord: int64(w.Ord), Root: w.Root, RelPath: w.RelPath,
				State: state, Reason: nullStr(w.Reason), Undoes: nullID(w.Undoes),
			})
			if err != nil {
				return fmt.Errorf("%s: %w", w.RelPath, err)
			}
			for pos, pic := range w.Prior {
				hash := sha256.Sum256(pic.Data)
				if err = q.PutCoverPicture(ctx, sqlcdb.PutCoverPictureParams{Hash: hash[:], Data: pic.Data}); err != nil {
					return fmt.Errorf("%s: %w", w.RelPath, err)
				}
				if err = q.AddCoverPrior(ctx, sqlcdb.AddCoverPriorParams{
					Song: id, Pos: int64(pos), Hash: hash[:], Mime: pic.MIME, Description: pic.Description,
				}); err != nil {
					return fmt.Errorf("%s: %w", w.RelPath, err)
				}
			}
			w.ID, w.Write, w.State = id, write, state
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("journal cover: %w", err)
	}
	return nil
}

// CoverSettled is how one journaled song ended.
type CoverSettled struct {
	ID     int64
	State  string // CoverWritten or CoverSkipped.
	Reason string // Why it was skipped.
	// Size and MTime are the file's after the write.
	Size  int64
	MTime time.Time
	// Undoes is, for an undo that wrote, the row whose write it put back:
	// that row becomes undone.
	Undoes int64
}

// CoverTally is what a batch adds to its write's counts.
type CoverTally struct{ Written, Left, Failed int }

// SettleCover settles a batch of write's journal in one transaction, and adds
// t to its counts.
func (s *Store) SettleCover(ctx context.Context, write int64, settled []CoverSettled, t CoverTally) error {
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		for i := range settled {
			if err := settled[i].store(ctx, q); err != nil {
				return err
			}
		}
		return q.CountCoverWrite(ctx, sqlcdb.CountCoverWriteParams{
			Written: int64(t.Written), LeftCount: int64(t.Left), Failed: int64(t.Failed), ID: write,
		})
	})
	if err != nil {
		return fmt.Errorf("settle cover: %w", err)
	}
	return nil
}

// store writes how the row ended, and marks the row an undo put back undone.
func (c *CoverSettled) store(ctx context.Context, q *sqlcdb.Queries) error {
	p := sqlcdb.SettleCoverSongParams{State: c.State, Reason: nullStr(c.Reason), ID: c.ID}
	written := c.State == CoverWritten
	if written {
		p.SizeAfter, p.MtimeAfter = &c.Size, new(ms(c.MTime))
	}
	if err := q.SettleCoverSong(ctx, p); err != nil {
		return fmt.Errorf("row %d: %w", c.ID, err)
	}
	if c.Undoes == 0 || !written {
		return nil
	}
	if err := q.SetCoverSongState(ctx, sqlcdb.SetCoverSongStateParams{State: CoverUndid, ID: c.Undoes}); err != nil {
		return fmt.Errorf("row %d: %w", c.Undoes, err)
	}
	return nil
}

// FinishCoverWrite ends write in state at the time given.
func (s *Store) FinishCoverWrite(ctx context.Context, write int64, state string, at time.Time) error {
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		return q.FinishCoverWrite(ctx, sqlcdb.FinishCoverWriteParams{State: state, FinishedAt: new(ms(at)), ID: write})
	})
	if err != nil {
		return fmt.Errorf("finish cover write: %w", err)
	}
	return nil
}

// SetCoverWriteState sets a write's state: an undo that put back everything
// makes its write undone.
func (s *Store) SetCoverWriteState(ctx context.Context, write int64, state string) error {
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		return q.SetCoverWriteState(ctx, sqlcdb.SetCoverWriteStateParams{State: state, ID: write})
	})
	if err != nil {
		return fmt.Errorf("set cover write state: %w", err)
	}
	return nil
}

// CoverWriteInfo is a write as its routes show it.
type CoverWriteInfo struct {
	ID                    int64
	ULID, Kind, State     string
	Album                 string      // ULID.
	Image                 *CoverImage // Nil for an undo.
	By                    string      // Empty once their account is gone.
	StartedAt             time.Time
	FinishedAt            *time.Time
	Total                 int
	Written, Left, Failed int
	UndoOf, UndoneBy      string // ULIDs.
	// StillWritten says a song the write wrote still holds its cover, as far
	// as the journal knows, so an undo would put something back.
	StillWritten bool
}

// CoverWriteByULID returns the write with the public ID id, or an error
// wrapping [ErrNotFound].
func (s *Store) CoverWriteByULID(ctx context.Context, id string) (CoverWriteInfo, error) {
	r, err := s.rq.GetCoverWrite(ctx, id)
	if err != nil {
		return CoverWriteInfo{}, fmt.Errorf("cover write %s: %w", id, notFound(err))
	}
	info := CoverWriteInfo{
		ID: r.ID, ULID: r.Ulid, Kind: r.Kind, State: r.State, Album: r.Album, By: strOrEmpty(r.ByName),
		StartedAt: fromMS(r.StartedAt), Total: int(r.Total), Written: int(r.Written), Left: int(r.LeftCount),
		Failed: int(r.Failed), UndoOf: strOrEmpty(r.UndoOf), UndoneBy: r.UndoneBy, StillWritten: r.Undoable,
	}
	if len(r.Image) == sha256.Size && r.Mime != nil {
		info.Image = &CoverImage{
			Hash: [32]byte(r.Image), MIME: *r.Mime, Width: intOr0(r.Width), Height: intOr0(r.Height), Bytes: intOr0(r.Bytes),
		}
	}
	if r.FinishedAt != nil {
		info.FinishedAt = new(fromMS(*r.FinishedAt))
	}
	return info, nil
}

// CoverPending is a journal row still planned, with the image its write wrote
// (nil for an undo's row).
type CoverPending struct {
	CoverSongWrite

	Image *[32]byte
}

// PlannedCover returns every journal row still planned, oldest first: the
// songs of writes a stopped server never settled.
func (s *Store) PlannedCover(ctx context.Context) ([]CoverPending, error) {
	rows, err := s.rq.PlannedCoverSongs(ctx)
	if err != nil {
		return nil, fmt.Errorf("planned cover songs: %w", err)
	}
	out := make([]CoverPending, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = CoverPending{
			ID: r.ID, Write: r.WriteID, Track: int64OrZero(r.TrackID), Ord: int(r.Ord), Root: r.Root,
			RelPath: r.RelPath, Undoes: int64OrZero(r.Undoes), State: CoverPlanned,
		}
		if len(r.Image) == sha256.Size {
			out[i].Image = new([32]byte(r.Image))
		}
	}
	return out, nil
}

// WrittenCover returns what write wrote and no undo put back, in its order.
func (s *Store) WrittenCover(ctx context.Context, write int64) ([]CoverSongWrite, error) {
	rows, err := s.rq.WrittenCoverSongs(ctx, write)
	if err != nil {
		return nil, fmt.Errorf("written cover: %w", err)
	}
	out := make([]CoverSongWrite, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = CoverSongWrite{
			ID: r.ID, Write: write, Track: int64OrZero(r.TrackID), Ord: int(r.Ord), Root: r.Root, RelPath: r.RelPath,
			State: CoverWritten,
		}
	}
	return out, nil
}

// CoverPriors returns the front covers the journal rows songs held before
// their write, by row, in each file's order. A row that held none is not in
// the map.
func (s *Store) CoverPriors(ctx context.Context, songs []int64) (map[int64][]CoverPicture, error) {
	if len(songs) == 0 {
		return map[int64][]CoverPicture{}, nil
	}
	rows, err := s.rq.CoverPriors(ctx, songs)
	if err != nil {
		return nil, fmt.Errorf("cover priors: %w", err)
	}
	out := make(map[int64][]CoverPicture)
	for i := range rows {
		r := &rows[i]
		out[r.Song] = append(out[r.Song], CoverPicture{MIME: r.Mime, Description: r.Description, Data: r.Data})
	}
	return out, nil
}

// CoverLeft is a song a write left as it was.
type CoverLeft struct {
	ULID, Title string // Empty once the song is deleted for good.
	Reason      string
}

// LeftCover returns up to limit songs write left as they were, in its order.
func (s *Store) LeftCover(ctx context.Context, write int64, limit int) ([]CoverLeft, error) {
	rows, err := s.rq.LeftCoverSongs(ctx, sqlcdb.LeftCoverSongsParams{WriteID: write, Limit: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("left cover: %w", err)
	}
	out := make([]CoverLeft, len(rows))
	for i := range rows {
		out[i] = CoverLeft{ULID: rows[i].TrackUlid, Title: rows[i].Title, Reason: strOrEmpty(rows[i].Reason)}
	}
	return out, nil
}

// PruneCoverWrites deletes the writes, with their journals, that are past the
// latest keep and started before cutoff, whichever keeps more, and then every
// picture no journal row names. It returns how many writes went.
func (s *Store) PruneCoverWrites(ctx context.Context, keep int, cutoff time.Time) (int64, error) {
	var n int64
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		var err error
		if n, err = q.PruneCoverWrites(ctx, sqlcdb.PruneCoverWritesParams{Cutoff: ms(cutoff), Keep: int64(keep)}); err != nil {
			return err //nolint:wrapcheck // Wrapped below.
		}
		_, err = q.PruneCoverPictures(ctx)
		return err //nolint:wrapcheck // As above.
	})
	if err != nil {
		return 0, fmt.Errorf("prune cover writes: %w", err)
	}
	return n, nil
}

// StopRunningCoverWrites marks every write still running stopped, as of at:
// what a server stopped midway left. It returns how many there were.
func (s *Store) StopRunningCoverWrites(ctx context.Context, at time.Time) (int64, error) {
	var n int64
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		var err error
		n, err = q.StopRunningCoverWrites(ctx, new(ms(at)))
		return err //nolint:wrapcheck // Wrapped below.
	})
	if err != nil {
		return 0, fmt.Errorf("stop running cover writes: %w", err)
	}
	return n, nil
}

// AskCoverAgain brings every source's next ask about the album forward, so
// the album pass asks the Cover Art Archive again for the cover an undo may
// have left it without (the songs' cover, once written, took the archive's
// place).
func (s *Store) AskCoverAgain(ctx context.Context, albumRow int64, now time.Time) error {
	err := s.inPreparedTx(ctx, func(q *sqlcdb.Queries, _ *sql.Tx) error {
		return q.AskAgainForAlbum(ctx, sqlcdb.AskAgainForAlbumParams{Now: ms(now), AlbumID: albumRow})
	})
	if err != nil {
		return fmt.Errorf("ask about album %d again: %w", albumRow, err)
	}
	return nil
}
