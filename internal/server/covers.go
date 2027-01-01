package server

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/simonhull/kitsune/api"
	"github.com/simonhull/kitsune/internal/artwork"
	"github.com/simonhull/kitsune/internal/library"
	"github.com/simonhull/kitsune/internal/store"
)

// Choose cover: an album's cover, an upload written as the front cover of
// every song of the album, and its undo.

// coverOffDetail is what a write is told while tag writes are off.
const coverOffDetail = "tag writes are off, so no song changes: library.tag_writes"

// getAlbumCover answers what Choose cover shows of an album.
func (s *Server) getAlbumCover(w http.ResponseWriter, r *http.Request) {
	a, err := s.library.CoverAlbum(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeProblem(w, r, http.StatusNotFound, "no album has that ID")
		return
	}
	if err != nil {
		if r.Context().Err() == nil {
			s.internalError(w, r, "read an album's cover", err)
		}
		return
	}
	body := api.AlbumCover{Album: a.ULID, Source: a.Source, Songs: a.Songs, Fit: library.CoverFitPixels}
	if a.Cover != nil {
		body.Cover = &api.Picture{
			Hash: hex.EncodeToString(a.Cover.Hash[:]), Accent: a.Cover.Accent, Ground: a.Cover.Ground,
			Width: a.Cover.Width, Height: a.Cover.Height,
		}
	}
	switch {
	case !s.scanner.TagWrites():
		body.Why = api.CoverWhyTagWritesOff
	case a.Songs == 0:
		body.Why = api.CoverWhyNoSongs
	}
	writeBody(w, http.StatusOK, api.JSONMediaType, &body)
}

// postAlbumCover starts writing the image sent, as the body itself, into every
// song of an album.
func (s *Server) postAlbumCover(w http.ResponseWriter, r *http.Request) {
	size := library.CoverSize(r.URL.Query().Get("size"))
	if size == "" {
		size = library.CoverFit
	}
	if size != library.CoverFit && size != library.CoverAsUploaded {
		writeProblem(w, r, http.StatusBadRequest, "size is fit or original")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !isUploadType(mediaType) {
		writeProblem(w, r, http.StatusUnsupportedMediaType, "send the image itself, as image/jpeg, image/png or image/webp")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpload))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		writeProblem(w, r, http.StatusRequestEntityTooLarge, "an image may weigh at most 32 MiB")
		return
	}
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "the image didn't arrive whole")
		return
	}
	user, _ := currentUser(r.Context())
	//nolint:contextcheck // A write outlives its request on purpose, as a ReplayGain run does; see Config.Context.
	run, fn, err := s.scanner.StartCoverWrite(s.editContext, r.PathValue("id"), data, size, user.ID)
	if err != nil {
		s.coverFailed(w, r, "start a cover write", err)
		return
	}
	s.startCoverWrite(w, r, run.ID, fn)
}

// startCoverWrite hands fn to the server's background work and answers 202
// with the write.
func (s *Server) startCoverWrite(w http.ResponseWriter, r *http.Request, id string, fn func(context.Context)) {
	if err := s.work(fn); err != nil {
		s.internalError(w, r, "start a cover write", err)
		return
	}
	info, err := s.library.CoverWriteByULID(r.Context(), id)
	if err != nil {
		s.internalError(w, r, "read a cover write", err)
		return
	}
	body := s.apiCoverWrite(&info)
	writeBody(w, http.StatusAccepted, api.JSONMediaType, &body)
}

// coverUnwritable is why an upload can't be written, or "".
func coverUnwritable(err error) string {
	switch {
	case errors.Is(err, artwork.ErrTooLarge):
		return "that image has too many pixels: at most 64 million"
	case errors.Is(err, artwork.ErrBadImage):
		return "that isn't a JPEG, PNG or WebP image that can be read"
	case errors.Is(err, library.ErrCoverFormat):
		return "a WebP is written fitted, as a JPEG: most players can't show one"
	case errors.Is(err, library.ErrNoSongs):
		return "the album has no song to write a cover into"
	}
	return ""
}

// coverFailed answers a write or an undo that didn't start.
func (s *Server) coverFailed(w http.ResponseWriter, r *http.Request, what string, err error) {
	if detail := coverUnwritable(err); detail != "" {
		writeProblem(w, r, http.StatusUnprocessableEntity, detail)
		return
	}
	switch {
	case errors.Is(err, library.ErrTagWritesOff):
		writeProblem(w, r, http.StatusConflict, coverOffDetail)
	case errors.Is(err, library.ErrBusy):
		w.Header().Set("Retry-After", retryAfterSeconds)
		writeProblem(w, r, http.StatusConflict, "a run, a scan or an edit is holding the library")
	case errors.Is(err, library.ErrRootDown):
		w.Header().Set("Retry-After", retryAfterSeconds)
		writeProblem(w, r, http.StatusConflict, "a library folder the write would touch looks down: missing, unreadable or empty")
	case errors.Is(err, library.ErrNothingToUndo):
		writeProblem(w, r, http.StatusConflict, "nothing that write wrote is left to put back, or it is running or an undo")
	case errors.Is(err, store.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "nothing has that ID")
	default:
		s.internalError(w, r, what, err)
	}
}

// getCoverWrite reads one write and the songs it left.
func (s *Server) getCoverWrite(w http.ResponseWriter, r *http.Request) {
	info, err := s.library.CoverWriteByULID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeProblem(w, r, http.StatusNotFound, "no cover write has that ID")
		return
	}
	if err != nil {
		s.internalError(w, r, "read a cover write", err)
		return
	}
	left, err := s.library.LeftCover(r.Context(), info.ID, mostLeft)
	if err != nil {
		s.internalError(w, r, "read a cover write", err)
		return
	}
	body := api.CoverWriteDetail{Write: s.apiCoverWrite(&info), Left: make([]api.CoverLeft, len(left))}
	for i := range left {
		body.Left[i] = api.CoverLeft{Track: left[i].ULID, Title: left[i].Title, Reason: left[i].Reason}
	}
	writeBody(w, http.StatusOK, api.JSONMediaType, &body)
}

// postCoverUndo starts an undo of a write.
func (s *Server) postCoverUndo(w http.ResponseWriter, r *http.Request) {
	user, _ := currentUser(r.Context())
	//nolint:contextcheck // As postAlbumCover.
	run, fn, err := s.scanner.StartCoverUndo(s.editContext, r.PathValue("id"), user.ID)
	if err != nil {
		s.coverFailed(w, r, "undo a cover write", err)
		return
	}
	s.startCoverWrite(w, r, run.ID, fn)
}

// apiCoverWrite builds the API's view of a write, with a running one's live
// progress.
func (s *Server) apiCoverWrite(info *store.CoverWriteInfo) api.CoverWrite {
	out := api.CoverWrite{
		ID: info.ULID, Kind: info.Kind, State: info.State, Album: info.Album, StartedAt: info.StartedAt,
		FinishedAt: info.FinishedAt, By: info.By, Total: info.Total, Written: info.Written, Left: info.Left,
		Failed: info.Failed, UndoOf: info.UndoOf, UndoneBy: info.UndoneBy,
		Undoable: info.Kind == store.CoverKindWrite && info.StillWritten &&
			(info.State == store.CoverDone || info.State == store.CoverStopped),
	}
	if img := info.Image; img != nil {
		out.Image = &api.CoverImage{
			Hash: hex.EncodeToString(img.Hash[:]), MIME: img.MIME, Width: img.Width, Height: img.Height, Bytes: img.Bytes,
		}
	}
	out.Done = info.Written + info.Left + info.Failed
	if p := s.scanner.CoverProgress(); p != nil && p.Write == info.ULID && info.State == store.CoverRunning {
		out.Done = p.Done
	}
	return out
}
