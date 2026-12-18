package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"

	"github.com/simonhull/kitsune/api"
	"github.com/simonhull/kitsune/internal/library"
	"github.com/simonhull/kitsune/internal/scrape"
	"github.com/simonhull/kitsune/internal/store"
)

// Save artwork to folder (plan 072, Phase 6): an administrator writes what an
// artist or an album shows into its folder, one at a time, and undoes it.

const (
	// mostArtFiles is the most files one save may name: an artist's four, or
	// an album's cover, back and disc art.
	mostArtFiles = 100
	// originalsAtOnce is how many originals one save fetches at once; each
	// source's gate spaces them all the same.
	originalsAtOnce = 4
	// artBusyDetail is a save or an undo the library can't take now.
	artBusyDetail = "a scan, an edit or a run holds the library"
	// artOffDetail is a save or an undo with tag writes off.
	artOffDetail = "tag writes are off, and with them saving art to folders: library.tag_writes"
)

// artSubject is the save's subject from the path.
func artSubject(r *http.Request, album bool) library.ArtSubject {
	return library.ArtSubject{Album: album, ID: r.PathValue("id")}
}

// noSubjectDetail answers a save of no such artist or album.
func noSubjectDetail(subject library.ArtSubject) string {
	if subject.Album {
		return "no such album"
	}
	return "no such artist"
}

// fetchable says which sources give an original now; with no artist pass,
// none does.
func (s *Server) fetchable() library.Fetchable {
	if s.scraper == nil {
		return nil
	}
	return s.scraper.CanFetch
}

func (s *Server) getArtistArtSave(w http.ResponseWriter, r *http.Request) {
	s.getArtSave(w, r, artSubject(r, false))
}

func (s *Server) getAlbumArtSave(w http.ResponseWriter, r *http.Request) {
	s.getArtSave(w, r, artSubject(r, true))
}

func (s *Server) postArtistArtSave(w http.ResponseWriter, r *http.Request) {
	s.postArtSave(w, r, artSubject(r, false))
}

func (s *Server) postAlbumArtSave(w http.ResponseWriter, r *http.Request) {
	s.postArtSave(w, r, artSubject(r, true))
}

// getArtSave says what saving the subject's art would write now.
func (s *Server) getArtSave(w http.ResponseWriter, r *http.Request, subject library.ArtSubject) {
	p, err := s.scanner.PlanArtSave(r.Context(), subject, s.fetchable())
	if err != nil {
		s.artSaveFailed(w, r, subject, "plan an art save", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeBody(w, http.StatusOK, api.JSONMediaType, s.toAPIArtSavePlan(p))
}

// postArtSave writes the files the confirm ticked.
func (s *Server) postArtSave(w http.ResponseWriter, r *http.Request, subject library.ArtSubject) {
	var req api.ArtSaveRequest
	if err := readJSON(w, r, &req); err != nil || len(req.Files) == 0 || len(req.Files) > mostArtFiles || req.Tag == "" {
		writeProblem(w, r, http.StatusBadRequest, fmt.Sprintf("send JSON naming from 1 to %d files to save, those of them to replace, and the plan's tag", mostArtFiles))
		return
	}
	if !s.scanner.TagWrites() {
		writeProblem(w, r, http.StatusConflict, artOffDetail)
		return
	}
	p, picks, err := s.checkArtSave(r.Context(), subject, &req)
	if err != nil {
		s.artSaveFailed(w, r, subject, "save art", err)
		return
	}
	originals := s.fetchOriginals(r.Context(), p, picks)
	if r.Context().Err() != nil {
		return // The client went before anything was written.
	}
	user, _ := currentUser(r.Context()) // Always there, behind authenticate.
	//nolint:contextcheck // A save outlives its request on purpose, as an edit does; see Config.Context.
	saved, err := s.scanner.SaveArt(s.editContext, &library.ArtSaveRequest{
		Subject: subject, Tag: req.Tag, Names: req.Files, Replace: req.Replace, Originals: originals,
		Fetchable: s.fetchable(), By: user.ID,
	})
	if err != nil {
		s.artSaveFailed(w, r, subject, "save art", err)
		return
	}
	writeBody(w, http.StatusOK, api.JSONMediaType, s.toAPIArtSaved(saved))
}

// checkArtSave works out the plan now and the files req picks of it, before
// any original is fetched; the save checks both again under the library lock.
func (s *Server) checkArtSave(ctx context.Context, subject library.ArtSubject, req *api.ArtSaveRequest) (*library.ArtSavePlan, []int, error) {
	p, err := s.scanner.PlanArtSave(ctx, subject, s.fetchable())
	switch {
	case err != nil:
		return nil, nil, err //nolint:wrapcheck // artSaveFailed reads its sentinels.
	case p.Why != "":
		return nil, nil, &library.ArtSaveRefusedError{Why: p.Why}
	case p.Tag != req.Tag:
		return nil, nil, &library.ArtPlanChangedError{Plan: p}
	}
	picks, err := p.Pick(req.Files, req.Replace)
	return p, picks, err //nolint:wrapcheck // As above.
}

// fetchOriginals fetches the originals of the picked files of p, by name, at
// a person's priority. One that doesn't come is left out: the save writes the
// rendition instead, and says so.
func (s *Server) fetchOriginals(ctx context.Context, p *library.ArtSavePlan, picks []int) map[string][]byte {
	out := map[string][]byte{}
	if s.scraper == nil {
		return out
	}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		slots = make(chan struct{}, originalsAtOnce)
	)
	for _, i := range picks {
		f := &p.Files[i]
		if f.Fetch == nil {
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			body, err := s.scraper.Original(ctx, &scrape.OriginalOf{
				Source: f.Fetch.Source, RemoteID: f.Fetch.RemoteID, Kind: f.Fetch.Kind, Disc: f.Fetch.Disc, MBID: f.Fetch.MBID,
			})
			if err != nil {
				s.log.WarnContext(ctx, "art save: an original didn't come; its rendition is written instead", "name", f.Name, "err", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			out[f.Name] = body
		})
	}
	wg.Wait()
	return out
}

// postArtSaveUndo undoes a save.
func (s *Server) postArtSaveUndo(w http.ResponseWriter, r *http.Request) {
	//nolint:contextcheck // An undo outlives its request on purpose, as a save does.
	done, err := s.scanner.UndoArtSave(s.editContext, r.PathValue("id"))
	switch {
	case err == nil:
		writeBody(w, http.StatusOK, api.JSONMediaType, toAPIArtUndone(done))
	case errors.Is(err, store.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "no such save")
	case errors.Is(err, library.ErrNotUndoable):
		writeProblem(w, r, http.StatusConflict, "that save is undone already")
	default:
		s.artSaveFailed(w, r, library.ArtSubject{}, "undo an art save", err)
	}
}

// artSaveFailed answers what a save, its plan or an undo refused, or the
// server's error.
func (s *Server) artSaveFailed(w http.ResponseWriter, r *http.Request, subject library.ArtSubject, what string, err error) {
	if r.Context().Err() != nil {
		return // The client went: no one hears an answer.
	}
	if changed, ok := errors.AsType[*library.ArtPlanChangedError](err); ok {
		body := api.ArtSaveChangedProblem{
			Problem: newProblem(r, http.StatusConflict, "the folder or the art changed since the confirm: here is what the save would write now"),
			Plan:    *s.toAPIArtSavePlan(changed.Plan),
		}
		writeBody(w, http.StatusConflict, api.ProblemMediaType, &body)
		return
	}
	if refused, ok := errors.AsType[*library.ArtSaveRefusedError](err); ok {
		writeProblem(w, r, http.StatusConflict, whyDetail(refused.Why))
		return
	}
	if named, ok := errors.AsType[*library.ArtNameError](err); ok {
		writeProblem(w, r, http.StatusUnprocessableEntity, named.Name+" "+named.Why)
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, noSubjectDetail(subject))
	case errors.Is(err, library.ErrTagWritesOff):
		writeProblem(w, r, http.StatusConflict, artOffDetail)
	case errors.Is(err, library.ErrBusy):
		w.Header().Set("Retry-After", retryAfterSeconds)
		writeProblem(w, r, http.StatusConflict, artBusyDetail)
	case errors.Is(err, library.ErrRootDown):
		w.Header().Set("Retry-After", retryAfterSeconds)
		writeProblem(w, r, http.StatusConflict, "the save's library folder looks down: missing, unreadable or empty")
	default:
		s.internalError(w, r, what, err)
	}
}

// whyDetail words why a save can't be made.
func whyDetail(why library.ArtSaveWhy) string {
	switch why {
	case library.ArtSaveTagWritesOff:
		return artOffDetail
	case library.ArtSaveNoFolder:
		return "no folder is its own: an artist's is the one above its albums' folders, holding nobody else's; an album's, the one its songs are in"
	case library.ArtSaveFolderUnavailable:
		return "its folder can't be read now"
	case library.ArtSaveNothing:
	}
	return "its folder has everything it shows already"
}

func (s *Server) toAPIArtSavePlan(p *library.ArtSavePlan) *api.ArtSavePlan {
	out := &api.ArtSavePlan{
		Why: string(p.Why), Files: make([]api.ArtSaveFile, 0, len(p.Files)),
		InFolder: make([]api.ArtInFolder, 0, len(p.InFolder)), Tag: p.Tag,
	}
	if p.Root != "" {
		out.Folder = &api.ArtSaveFolder{Root: rootIndex(s.scanner.Roots(), p.Root), Path: filepath.ToSlash(p.Dir)}
	}
	for i := range p.Files {
		f := &p.Files[i]
		out.Files = append(out.Files, api.ArtSaveFile{
			Kind: string(f.Kind), Disc: f.Disc, Name: f.Name, Image: *toAPIPicture(&f.Image), Source: f.Source,
			PinnedFrom: f.PinnedFrom, Credit: toAPICredit(f.Credit), Bytes: string(f.Bytes), Width: f.Width,
			Height: f.Height, State: string(f.State), InTheWay: nonNil(f.InTheWay),
		})
	}
	for _, in := range p.InFolder {
		out.InFolder = append(out.InFolder, api.ArtInFolder{Kind: string(in.Kind), Disc: in.Disc, Name: in.Name})
	}
	return out
}

func (s *Server) toAPIArtSaved(saved *library.ArtSaved) *api.ArtSaved {
	out := &api.ArtSaved{
		ID: saved.ID, Folder: api.ArtSaveFolder{Root: rootIndex(s.scanner.Roots(), saved.Root), Path: filepath.ToSlash(saved.Dir)},
		Files: make([]api.ArtSavedFile, 0, len(saved.Files)),
	}
	for _, f := range saved.Files {
		out.Files = append(out.Files, api.ArtSavedFile{
			Kind: string(f.Kind), Disc: f.Disc, Name: f.Name, Written: f.Written, Bytes: string(f.Bytes),
			Reason: f.Reason, KeptAs: f.KeptAs,
		})
	}
	return out
}

func toAPIArtUndone(done *library.ArtUndone) *api.ArtUndone {
	out := &api.ArtUndone{Files: make([]api.ArtUndoneFile, 0, len(done.Files))}
	for _, f := range done.Files {
		out.Files = append(out.Files, api.ArtUndoneFile{
			Kind: string(f.Kind), Disc: f.Disc, Name: f.Name, Undone: f.Undone, Reason: f.Reason, Restored: f.Restored,
		})
	}
	return out
}

// nonNil is s, or an empty slice for nil, so a list is never null on the wire.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
