package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/simonhull/kitsune/internal/store"
)

// ErrNotUndoable means a save was asked to be undone that is undone already.
var ErrNotUndoable = errors.New("the save is undone already")

// Why an undo left a file, as its journal and its answer say.
const (
	ArtUndoChanged    = "changed"    // The file isn't what the save wrote: it stays.
	ArtUndoTaken      = "taken"      // What it replaced can't come back: something is at its name. It stays aside.
	ArtUndoNotWritten = "notWritten" // The save never wrote it.
	ArtUndoGone       = "gone"       // It isn't where the save wrote it: moved or removed since. What it replaced stays aside.
)

// ArtUndone is what an undo did.
type ArtUndone struct {
	Files []ArtUndoneFile
}

// ArtUndoneFile is one file of a save, taken away or left with a reason.
type ArtUndoneFile struct {
	Kind     store.SaveKind
	Disc     int
	Name     string
	Undone   bool
	Reason   string
	Restored []string // The names of what it had replaced, put back.
}

// UndoArtSave undoes the save with public ID id, holding the library lock:
// each file it wrote is taken away when it is still exactly what was written,
// and what it replaced is put back from its .kitsune-bak, never over anything.
// The folder is read again at once, and a source's image the save's file took
// the place of is put back while Kitsune keeps it. A file not where the save
// wrote it is left, gone, with what it replaced. It returns [ErrTagWritesOff],
// [ErrBusy], [ErrNotUndoable], [ErrRootDown] while the save's root looks down
// (a file it can't see is never one it took away), and an error wrapping
// [store.ErrNotFound] for no such save.
func (s *Scanner) UndoArtSave(ctx context.Context, id string) (*ArtUndone, error) {
	var out *ArtUndone
	err := s.exclusive(ctx, func() error {
		if !s.live().TagWrites {
			return ErrTagWritesOff
		}
		sv, err := s.st.ArtSaveByULID(ctx, id)
		if err != nil {
			return err //nolint:wrapcheck // The store's error says what failed.
		}
		if sv.State != store.ArtSaveDone {
			return ErrNotUndoable
		}
		if rootLooksDown(sv.Root) {
			s.log.WarnContext(ctx, "not undoing an art save: its library root looks down", "root", sv.Root)
			return ErrRootDown
		}
		out, err = s.undoArtSave(ctx, &sv)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("undo art save: %w", err)
	}
	return out, nil
}

// undoArtSave undoes sv's written files, then reads its folder and puts back
// what the sources gave.
func (s *Scanner) undoArtSave(ctx context.Context, sv *store.ArtSave) (*ArtUndone, error) {
	if err := s.st.SetArtSaveState(ctx, sv.ID, store.ArtSaveUndoing, s.now()); err != nil {
		return nil, err //nolint:wrapcheck // The store's error says what failed.
	}
	roots := openRoots{}
	defer roots.close()
	out := &ArtUndone{}
	for i := range sv.Files {
		f := &sv.Files[i]
		if f.State != store.ArtFileWritten {
			out.Files = append(out.Files, ArtUndoneFile{Kind: f.Kind, Disc: f.Disc, Name: f.Name, Reason: ArtUndoNotWritten})
			continue
		}
		done := s.undoArtFile(ctx, roots, sv, f, false)
		if err := s.st.SettleArtUndo(ctx, f); err != nil {
			return nil, err //nolint:wrapcheck // As above.
		}
		out.Files = append(out.Files, done)
	}
	if err := s.st.SetArtSaveState(ctx, sv.ID, store.ArtSaveUndone, s.now()); err != nil {
		return nil, err //nolint:wrapcheck // As above.
	}
	s.afterUndo(ctx, sv)
	return out, nil
}

// undoArtFile takes away one written file and puts back what it replaced, and
// sets f's state and undo reason. A file not at its name is gone, and what it
// replaced stays aside: the organizer may have moved it, and its backups with
// it. Only for an undo a stop cut short (stopped) does it count as taken away,
// since that undo may have removed it: a backup moved along is then not found,
// and nothing is put back.
func (s *Scanner) undoArtFile(ctx context.Context, roots openRoots, sv *store.ArtSave, f *store.ArtSaveFile, stopped bool) ArtUndoneFile {
	out := ArtUndoneFile{Kind: f.Kind, Disc: f.Disc, Name: f.Name}
	why := s.takeAway(ctx, roots, sv, f)
	if why == ArtUndoGone && stopped {
		why = ""
	}
	if why != "" {
		f.UndoReason, out.Reason = why, why
		return out
	}
	s.artFault(artStepRemoved, f.Name)
	left := s.putAsidesBack(ctx, roots, sv.Root, sv.Dir, f.Asides)
	for _, a := range f.Asides {
		if !slices.Contains(left, a) {
			out.Restored = append(out.Restored, a)
		}
	}
	f.State, out.Undone = store.ArtFileUndone, true
	if len(left) > 0 {
		f.UndoReason, out.Reason = ArtUndoTaken, ArtUndoTaken
	}
	return out
}

// takeAway removes f's file when it is exactly what the save wrote, and
// returns why it didn't: "" when it did, [ArtUndoGone] when nothing is at its
// name, [ArtUndoChanged] when something else is, or it won't go.
func (s *Scanner) takeAway(ctx context.Context, roots openRoots, sv *store.ArtSave, f *store.ArtSaveFile) string {
	rel := filepath.Join(sv.Dir, f.Name)
	r, err := roots.root(sv.Root)
	if err != nil {
		return ArtUndoChanged
	}
	same, err := isWritten(r, rel, f)
	switch {
	case isNotExist(err):
		return ArtUndoGone
	case err != nil:
		s.log.WarnContext(ctx, "art undo: reading a saved file failed", "path", rel, "err", err)
		return ArtUndoChanged
	case !same:
		return ArtUndoChanged
	}
	if err = r.Remove(rel); err != nil && !isNotExist(err) {
		s.log.WarnContext(ctx, "art undo: removing a saved file failed", "path", rel, "err", err)
		return ArtUndoChanged
	}
	return ""
}

// isWritten reports whether the file at rel under r is exactly what f's save
// wrote: its size, then its bytes' sum.
func isWritten(r *os.Root, rel string, f *store.ArtSaveFile) (bool, error) {
	file, err := r.Open(rel)
	if err != nil {
		return false, fmt.Errorf("open: %w", err)
	}
	defer file.Close() //nolint:errcheck // Read-only.
	info, err := file.Stat()
	if err != nil {
		return false, fmt.Errorf("stat: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() != f.Size {
		return false, nil
	}
	h := sha256.New()
	if _, err = io.Copy(h, file); err != nil {
		return false, fmt.Errorf("read: %w", err)
	}
	return bytes.Equal(h.Sum(nil), f.Sum[:]), nil
}

// afterUndo reads an undone save's folder again, settles an album's cover, and
// puts back what the sources gave that its files took the place of.
func (s *Scanner) afterUndo(ctx context.Context, sv *store.ArtSave) {
	subject := ArtSubject{Album: sv.Subject == store.SaveOfAlbum, ID: sv.SubjectULID}
	s.readArtFolder(ctx, subject, sv.Album, sv.Root, sv.Dir, nil)
	if sv.Album != 0 && slices.ContainsFunc(sv.Files, func(f store.ArtSaveFile) bool {
		return f.Kind == store.SaveCover && f.State == store.ArtFileUndone
	}) {
		s.settleCover(ctx, sv.Album)
	}
	if err := s.putBack(ctx, sv); err != nil {
		s.log.WarnContext(ctx, "art undo: putting back a source's image failed", "err", err)
	}
}

// putBack puts back the sources' rows sv's undone files took the place of.
func (s *Scanner) putBack(ctx context.Context, sv *store.ArtSave) error {
	var back []store.PutBack
	for i := range sv.Files {
		if f := &sv.Files[i]; f.State == store.ArtFileUndone && f.Was != nil {
			back = append(back, store.PutBack{Kind: f.Kind, Disc: f.Disc, Hash: f.Hash, Wrote: f.Sum, Was: *f.Was})
		}
	}
	switch {
	case len(back) == 0:
	case sv.Album != 0:
		_, err := s.st.PutBackAlbumArt(ctx, sv.Album, sv.SubjectULID, back, s.now())
		return err //nolint:wrapcheck // The store's error says what failed.
	case sv.Artist != 0:
		put, err := s.st.PutBackArtistArt(ctx, sv.Artist, back, s.now())
		if put {
			s.notify.ArtistsChanged([]string{sv.SubjectULID})
		}
		return err //nolint:wrapcheck // As above.
	}
	return nil
}

// RecoverArtSaves settles what a server stopped in the middle of a save or an
// undo left. A save's file is written when its name holds exactly its bytes;
// any other is skipped "interrupted", and what it moved aside is put back. An
// undo goes on to its end. Each folder is read again. A save whose root looks
// down stays as it is, for a start that finds it up. Call it at start, before
// anything scans: it takes the claim and the library lock.
func (s *Scanner) RecoverArtSaves(ctx context.Context) error {
	if err := s.claim.lock(ctx, heldByScan); err != nil {
		return err
	}
	defer s.claim.unlock()
	if err := s.lock.lock(ctx, heldByScan); err != nil {
		return err
	}
	defer s.lock.unlock()
	saves, err := s.st.UnfinishedArtSaves(ctx)
	if err != nil {
		return err //nolint:wrapcheck // The store's error says what failed.
	}
	roots := openRoots{}
	defer roots.close()
	settled := 0
	for i := range saves {
		sv := &saves[i]
		if rootLooksDown(sv.Root) {
			s.log.WarnContext(ctx, "an interrupted art save waits for its library root", "root", sv.Root)
			continue
		}
		if rerr := s.recoverArtSave(ctx, roots, sv); rerr != nil {
			return rerr
		}
		settled++
	}
	if settled > 0 {
		s.log.WarnContext(ctx, "settled an art save a stop interrupted", "saves", settled)
	}
	s.notifyLibrary(true)
	return nil
}

func (s *Scanner) recoverArtSave(ctx context.Context, roots openRoots, sv *store.ArtSave) error {
	if sv.State == store.ArtSaveUndoing {
		return s.recoverUndo(ctx, roots, sv)
	}
	sums := map[string][32]byte{}
	for i := range sv.Files {
		f := &sv.Files[i]
		if f.State == store.ArtFilePlanned {
			s.recoverPlanned(ctx, roots, sv, f)
			if err := s.st.SettleArtSaveFile(ctx, f); err != nil {
				return err //nolint:wrapcheck // The store's error says what failed.
			}
		}
		if f.State == store.ArtFileWritten {
			sums[f.Name] = f.Sum
		}
	}
	if err := s.st.SetArtSaveState(ctx, sv.ID, store.ArtSaveDone, s.now()); err != nil {
		return err //nolint:wrapcheck // As above.
	}
	s.readArtFolder(ctx, ArtSubject{Album: sv.Subject == store.SaveOfAlbum, ID: sv.SubjectULID}, sv.Album, sv.Root, sv.Dir, sums)
	return nil
}

// recoverUndo takes an undo a stop interrupted to its end.
func (s *Scanner) recoverUndo(ctx context.Context, roots openRoots, sv *store.ArtSave) error {
	for i := range sv.Files {
		if f := &sv.Files[i]; f.State == store.ArtFileWritten {
			s.undoArtFile(ctx, roots, sv, f, true)
			if err := s.st.SettleArtUndo(ctx, f); err != nil {
				return err //nolint:wrapcheck // The store's error says what failed.
			}
		}
	}
	if err := s.st.SetArtSaveState(ctx, sv.ID, store.ArtSaveUndone, s.now()); err != nil {
		return err //nolint:wrapcheck // As above.
	}
	s.afterUndo(ctx, sv)
	return nil
}

// recoverPlanned settles a file a stop left planned: written when its name
// holds exactly its bytes, else skipped, with what was moved aside put back.
func (s *Scanner) recoverPlanned(ctx context.Context, roots openRoots, sv *store.ArtSave, f *store.ArtSaveFile) {
	rel := filepath.Join(sv.Dir, f.Name)
	if r, err := roots.root(sv.Root); err == nil {
		if same, werr := isWritten(r, rel, f); werr == nil && same {
			if info, serr := r.Stat(rel); serr == nil {
				f.MTime = info.ModTime()
			}
			f.State = store.ArtFileWritten
			return
		}
	}
	s.putAsidesBack(ctx, roots, sv.Root, sv.Dir, f.Asides)
	f.State, f.Reason = store.ArtFileSkipped, ArtSkipInterrupted
}
