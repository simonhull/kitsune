package library

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/simonhull/kitsune/internal/store"
)

// How long a finished save's journal is kept: the last keepArtSaves, or those
// started within keepArtSavesFor, whichever keeps more.
const (
	keepArtSaves    = 50
	keepArtSavesFor = 90 * 24 * time.Hour
)

// Why a file a save meant to write wasn't, as its journal and its answer say.
const (
	ArtSkipUnavailable = "unavailable"  // Neither the original nor a rendition could be had.
	ArtSkipBackupTaken = "backupTaken"  // A .kitsune-bak of a file in the way appeared.
	ArtSkipTaken       = "taken"        // A file appeared at its name.
	ArtSkipFailed      = "failed"       // The filesystem refused.
	ArtSkipInterrupted = "interrupted"  // A stop came before it was written.
	ArtSkipSourceFell  = "sourceFailed" // Written from the rendition: the source didn't give the original.
)

// The steps of a save its fault hook hears.
const (
	artStepJournaled = "journaled" // The save's files are journaled; nothing touched.
	artStepAside     = "aside"     // A file's way is clear: what was in it is moved aside.
	artStepTemp      = "temp"      // Its bytes are in the temp file beside it, synced.
	artStepWritten   = "written"   // It is at its name, and its row not yet settled.
	artStepRemoved   = "removed"   // An undo took a written file away, and hasn't put back what was there.
)

// artFault tells the fault hook a save reached step at name. A hook that
// panics stops the save there, as a crash would.
func (s *Scanner) artFault(step, name string) {
	if s.artSaveFault != nil {
		s.artSaveFault(step, name)
	}
}

// ArtSaveRequest is a save asked for: the files of the plan its confirm showed,
// by name, those of them to replace, and the originals fetched, by name.
type ArtSaveRequest struct {
	Subject   ArtSubject
	Tag       string
	Names     []string
	Replace   []string
	Originals map[string][]byte
	Fetchable Fetchable
	By        int64 // The administrator; 0 for none.
}

// ArtSaved is what a save did.
type ArtSaved struct {
	ID        string // The save's public ID: what Undo takes. "" when nothing was journaled.
	Root, Dir string
	Files     []ArtSavedFile
}

// ArtSavedFile is one file a save wrote, or left with a reason.
type ArtSavedFile struct {
	Kind    store.SaveKind
	Disc    int
	Name    string
	Written bool
	Bytes   ArtBytes // What was written: a fallen-back original is a rendition.
	Reason  string   // Why it wasn't written, or why a rendition was.
	KeptAs  []string // The .kitsune-bak names of what Replace moved aside.
}

// SaveArt writes the files req names into the subject's folder, holding the
// library lock: each one's original when req carries it and it is the image
// shown, else the largest rendition. A file in the way is moved aside first,
// only when req replaces it, and nothing is ever written over. Every file is
// journaled before anything is touched, and the folder is read again at once,
// so the subject shows it from the folder. It returns [ErrTagWritesOff],
// [ErrBusy], an [*ArtSaveRefusedError] when it can't be made, an
// [*ArtPlanChangedError] when what it would write isn't what req's tag says,
// an [*ArtNameError] for a name it can't write as asked, and an error wrapping
// [store.ErrNotFound] for no such subject.
func (s *Scanner) SaveArt(ctx context.Context, req *ArtSaveRequest) (*ArtSaved, error) {
	var out *ArtSaved
	err := s.exclusive(ctx, func() error {
		if !s.live().TagWrites {
			return ErrTagWritesOff
		}
		p, err := s.planArtSave(ctx, req.Subject, req.Fetchable)
		switch {
		case err != nil:
			return err
		case p.Why != "":
			return &ArtSaveRefusedError{Why: p.Why}
		case p.Tag != req.Tag:
			return &ArtPlanChangedError{Plan: p}
		}
		picks, err := p.Pick(req.Names, req.Replace)
		if err != nil {
			return err
		}
		out, err = s.saveArt(ctx, p, picks, req)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("save art: %w", err)
	}
	return out, nil
}

// pending is a file about to be journaled, with its bytes.
type pending struct {
	row  store.ArtSaveFile
	data []byte
	fell bool // The original didn't come: the rendition is written instead.
}

// saveArt journals and writes the picked files of p, then reads the folder.
func (s *Scanner) saveArt(ctx context.Context, p *ArtSavePlan, picks []int, req *ArtSaveRequest) (*ArtSaved, error) {
	s.pruneArtSaves(ctx)
	out := &ArtSaved{Root: p.Root, Dir: p.Dir}
	todo, err := s.prepareArt(p, picks, req.Originals, out)
	if err != nil || len(todo) == 0 {
		return out, err
	}
	id, err := NewID(s.now())
	if err != nil {
		return nil, err
	}
	start := &store.ArtSaveStart{
		ULID: id, Subject: p.Subject.String(), SubjectULID: p.Subject.ID, Artist: p.ArtistRow, Album: p.AlbumRow,
		Root: p.Root, Dir: p.Dir, By: req.By, At: s.now(), Files: make([]store.ArtSaveFile, len(todo)),
	}
	for i := range todo {
		start.Files[i] = todo[i].row
	}
	save, err := s.st.StartArtSave(ctx, start)
	if err != nil {
		return nil, err //nolint:wrapcheck // The store's error says what failed.
	}
	out.ID = id
	s.artFault(artStepJournaled, "")
	roots := openRoots{}
	defer roots.close()
	sums := map[string][32]byte{}
	temps := s.writeTemps(ctx, roots, p.Root, p.Dir, todo)
	for i := range todo {
		todo[i].row.ID = start.Files[i].ID
		done := s.writeArtFile(ctx, roots, p.Root, p.Dir, &todo[i].row, temps[i])
		if serr := s.st.SettleArtSaveFile(ctx, &done); serr != nil {
			return nil, serr //nolint:wrapcheck // As above.
		}
		if done.State == store.ArtFileWritten {
			sums[done.Name] = done.Sum
		}
		out.Files = append(out.Files, savedFile(&done, todo[i].fell))
	}
	if serr := s.st.SetArtSaveState(ctx, save, store.ArtSaveDone, s.now()); serr != nil {
		return nil, serr //nolint:wrapcheck // As above.
	}
	s.readArtFolder(ctx, p.Subject, p.AlbumRow, p.Root, p.Dir, sums)
	return out, nil
}

// prepareArt picks the bytes of each picked file of p; one with none to write
// goes into out as left, unavailable.
func (s *Scanner) prepareArt(p *ArtSavePlan, picks []int, originals map[string][]byte, out *ArtSaved) ([]pending, error) {
	var todo []pending
	for _, i := range picks {
		f := &p.Files[i]
		pd, err := s.bytesFor(f, originals[f.Name])
		if errors.Is(err, errNoBytes) {
			out.Files = append(out.Files, ArtSavedFile{Kind: f.Kind, Disc: f.Disc, Name: f.Name, Reason: ArtSkipUnavailable})
			continue
		}
		if err != nil {
			return nil, err
		}
		pd.row.Ord = len(todo)
		todo = append(todo, pd)
	}
	return todo, nil
}

// savedFile is what a settled row says of its file.
func savedFile(row *store.ArtSaveFile, fell bool) ArtSavedFile {
	f := ArtSavedFile{Kind: row.Kind, Disc: row.Disc, Name: row.Name, Written: row.State == store.ArtFileWritten, Bytes: ArtBytes(row.Bytes)}
	switch {
	case !f.Written:
		f.Reason = row.Reason
	case fell:
		f.Reason = ArtSkipSourceFell
	}
	if f.Written {
		for _, a := range row.Asides {
			f.KeptAs = append(f.KeptAs, a+backupSuffix)
		}
	}
	return f
}

// bytesFor picks what f is written from: the original when it came and is the
// very image shown, in the format its name says; else the largest rendition.
func (s *Scanner) bytesFor(f *ArtSaveFile, original []byte) (pending, error) {
	pd := pending{row: store.ArtSaveFile{
		Kind: f.Kind, Disc: f.Disc, Name: f.Name, Hash: f.Image.Hash, Asides: f.InTheWay, Was: f.was,
		State: store.ArtFilePlanned,
	}}
	if f.Bytes == ArtOriginal && sha256.Sum256(original) == f.Image.Hash && fitsName(f.Name, original) {
		pd.data, pd.row.Bytes = original, string(ArtOriginal)
	} else {
		data, err := s.renditionFor(f.Image.Hash, f.Name)
		if err != nil {
			return pending{}, err
		}
		pd.data, pd.row.Bytes, pd.fell = data, string(ArtRendition), f.Bytes == ArtOriginal
	}
	pd.row.Sum, pd.row.Size = sha256.Sum256(pd.data), int64(len(pd.data))
	return pd, nil
}

// writeTemps writes each file's bytes into a temp file beside its name, synced,
// all at once: a save waits about one sync, not one a file, which on a spinning
// disk is most of its time. It returns each temp's name, "" where writing it
// failed, and tells the fault hook of each once all are synced.
func (s *Scanner) writeTemps(ctx context.Context, roots openRoots, root, dir string, todo []pending) []string {
	temps := make([]string, len(todo))
	r, err := roots.root(root)
	if err != nil {
		return temps
	}
	var wg sync.WaitGroup
	for i := range todo {
		suffix, idErr := NewID(s.now())
		if idErr != nil {
			continue
		}
		name := filepath.Join(dir, "."+todo[i].row.Name+".kitsune-"+suffix+".tmp")
		wg.Go(func() {
			if werr := writeSynced(r, name, todo[i].data); werr != nil {
				_ = r.Remove(name) // Best effort: a scan sweeps one left behind.
				s.log.WarnContext(ctx, "art save: writing a file failed", "path", filepath.Join(dir, todo[i].row.Name), "err", werr)
				return
			}
			temps[i] = name
		})
	}
	wg.Wait()
	for i, tmp := range temps {
		if tmp != "" {
			s.artFault(artStepTemp, todo[i].row.Name)
		}
	}
	return temps
}

// writeArtFile puts one journaled file in place in dir under root from tmp, its
// bytes synced beside it ("" when writing them failed): what is in its way moved
// aside to its .kitsune-bak, never over anything, then tmp linked at its name,
// which fails if anything is there. A step that fails puts back what was moved
// aside and removes tmp. It returns the row settled.
func (s *Scanner) writeArtFile(ctx context.Context, roots openRoots, root, dir string, row *store.ArtSaveFile, tmp string) store.ArtSaveFile {
	done := *row
	r, err := roots.root(root)
	skip := func(reason string, moved []string) store.ArtSaveFile {
		if tmp != "" && r != nil {
			_ = r.Remove(tmp) // Best effort: a scan sweeps one left behind.
		}
		s.putAsidesBack(ctx, roots, root, dir, moved)
		done.State, done.Reason = store.ArtFileSkipped, reason
		return done
	}
	if err != nil || tmp == "" {
		return skip(ArtSkipFailed, nil)
	}
	if moved, reason := s.moveAsides(ctx, roots, root, dir, row.Asides); reason != "" {
		return skip(reason, moved)
	}
	s.artFault(artStepAside, row.Name)
	if err = roots.moveBack(root, tmp, filepath.Join(dir, row.Name)); err != nil {
		if errors.Is(err, errPathTaken) {
			return skip(ArtSkipTaken, row.Asides)
		}
		return skip(ArtSkipFailed, row.Asides)
	}
	s.artFault(artStepWritten, row.Name)
	info, err := r.Stat(filepath.Join(dir, row.Name))
	if err == nil {
		done.Size, done.MTime = info.Size(), info.ModTime()
	}
	done.State = store.ArtFileWritten
	return done
}

// moveAsides moves each of names in dir to its .kitsune-bak, never over
// anything, and returns those it moved; on a failure, with why (else "").
func (s *Scanner) moveAsides(ctx context.Context, roots openRoots, root, dir string, names []string) ([]string, string) { //nolint:gocritic // unnamedResult: the names moved and why it stopped, as the comment says; nonamedreturns forbids naming them.
	var moved []string
	for _, a := range names {
		err := roots.moveBack(root, filepath.Join(dir, a), filepath.Join(dir, a+backupSuffix))
		switch {
		case errors.Is(err, errPathTaken):
			return moved, ArtSkipBackupTaken
		case err != nil:
			s.log.WarnContext(ctx, "art save: moving a file aside failed", "path", filepath.Join(dir, a), "err", err)
			return moved, ArtSkipFailed
		}
		moved = append(moved, a)
	}
	return moved, ""
}

// putAsidesBack moves each name's .kitsune-bak back to its name in dir, never
// over anything, and returns the names left aside: one whose name is taken by
// another file stays, and is logged. A move a stop cut short (both names the
// same file) is finished by removing the backup's name.
func (s *Scanner) putAsidesBack(ctx context.Context, roots openRoots, root, dir string, names []string) []string {
	var left []string
	for _, a := range names {
		bak, at := filepath.Join(dir, a+backupSuffix), filepath.Join(dir, a)
		err := roots.moveBack(root, bak, at)
		if errors.Is(err, errPathTaken) && roots.sameFile(root, bak, at) {
			err = roots.remove(root, bak)
		}
		if err != nil && !isNotExist(err) {
			s.log.WarnContext(ctx, "art save: putting a file back failed; it stays aside", "path", bak, "err", err)
			left = append(left, a)
		}
	}
	return left
}

// sameFile reports whether a and b under root are one file, two links to it.
func (o openRoots) sameFile(root, a, b string) bool {
	r, err := o.root(root)
	if err != nil {
		return false
	}
	ia, errA := r.Lstat(a)
	ib, errB := r.Lstat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

// remove removes rel under root.
func (o openRoots) remove(root, rel string) error {
	r, err := o.root(root)
	if err != nil {
		return err
	}
	if err = r.Remove(rel); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	return nil
}

// readArtFolder reads the saved folder's images again, through the extras
// step a targeted scan runs, so the subject shows them from the folder; for an
// album with a cover written, its cover is settled from the files, and the
// Cover Art Archive's front taken off when the files give the same image. Art
// never fails a save: a failure is logged, and the next scan reads it.
func (s *Scanner) readArtFolder(ctx context.Context, subject ArtSubject, albumRow int64, root, dir string, sums map[string][32]byte) {
	sv, err := folderSurvey(root, dir)
	if err == nil {
		var stats Stats
		err = s.readExtras(ctx, []extrasSurvey{sv}, Quick, &stats)
	}
	if err != nil {
		s.log.WarnContext(ctx, "art save: reading the folder again failed", "err", err)
	}
	if !subject.Album {
		return
	}
	for name, sum := range sums {
		if rank, ok := coverRank(name); ok && rank >= 0 {
			s.settleCover(ctx, albumRow)
			if _, err = s.st.FilesGiveCover(ctx, albumRow, subject.ID, sum); err != nil {
				s.log.WarnContext(ctx, "art save: settling the album's cover failed", "err", err)
			}
		}
	}
}

// folderSurvey is the extras step's survey of the one folder dir under root,
// read whole: its image and nfo files, as a walk keeps them.
func folderSurvey(root, dir string) (extrasSurvey, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return extrasSurvey{}, fmt.Errorf("open root: %w", err)
	}
	defer r.Close() //nolint:errcheck // Only folders were opened.
	names, err := listNames(folder{root: root, dir: dir})
	if err != nil {
		return extrasSurvey{}, err
	}
	sv := extrasSurvey{root: root, listed: func(d string) bool { return d == dir }}
	for _, n := range names {
		if n[0] == '.' || !isExtraFile(n) {
			continue
		}
		rel := filepath.Join(dir, n)
		info, serr := r.Stat(rel)
		if serr == nil && info.Mode().IsRegular() {
			sv.files = append(sv.files, seenFile{rel: rel, size: info.Size(), mtime: info.ModTime()})
		}
	}
	return sv, nil
}

// pruneArtSaves drops old saves' journals. A failure is logged: it never
// stops a save.
func (s *Scanner) pruneArtSaves(ctx context.Context) {
	if _, err := s.st.PruneArtSaves(ctx, keepArtSaves, s.now().Add(-keepArtSavesFor)); err != nil {
		s.log.WarnContext(ctx, "art save: pruning old saves failed", "err", err)
	}
}
