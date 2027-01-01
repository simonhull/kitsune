package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/simonhull/kitsune/api"
	"github.com/simonhull/kitsune/internal/artwork"
	"github.com/simonhull/kitsune/internal/events"
	"github.com/simonhull/kitsune/internal/store"
)

const (
	coverWritesPath = "/admin/artwork/covers/"
	unknownWrite    = "01JNOPE0000000000000000000"
)

// albumCoverPath is the album's Choose cover route.
func albumCoverPath(id string) string { return "/admin/albums/" + id + "/cover" }

// pngCover is a w x h PNG of one color.
func pngCover(t *testing.T, w, h int, c color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 0xFF
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// coverFixture is two FLACs on one album, with covers rendered, on a server
// with tag writes as asked.
func coverFixture(t *testing.T, tagWrites bool) *editFixture {
	t.Helper()
	return newEditFixture(t, &testServerOptions{TagWrites: tagWrites, Artwork: artwork.NewCache(t.TempDir())}, twoFLACs())
}

// albumCover reads GET /admin/albums/{id}/cover.
func (fx *editFixture) albumCover(t *testing.T) api.AlbumCover {
	t.Helper()
	var c api.AlbumCover
	fx.getJSON(t, fx.token, albumCoverPath(fx.album.ID), &c)
	return c
}

// postCover posts data as mediaType to the album's cover route with query.
func (fx *editFixture) postCover(t *testing.T, query, data, mediaType string) response {
	t.Helper()
	return fx.send(t, call{method: http.MethodPost, path: albumCoverPath(fx.album.ID) + query, body: data, header: uploadHeader(fx.token, mediaType)})
}

// startCover posts to path, wants a 202, and returns the write.
func startCover(t *testing.T, r *response) api.CoverWrite {
	t.Helper()
	var w api.CoverWrite
	if err := json.Unmarshal(r.Body, &w); err != nil || r.Status != http.StatusAccepted {
		t.Fatalf("= %d: %s", r.Status, r.Body)
	}
	return w
}

// waitCover waits for the write id to end, and returns how it did.
func (fx *editFixture) waitCover(t *testing.T, id string) api.CoverWriteDetail {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		var d api.CoverWriteDetail
		fx.getJSON(t, fx.token, coverWritesPath+id, &d)
		if d.Write.State != store.CoverRunning {
			return d
		}
		if time.Now().After(deadline) {
			t.Fatalf("write %s still running: %+v", id, d.Write)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// wantCoverWritten fails unless w, done, wrote both songs with a JPEG the
// album now shows as its cover from its songs.
func (fx *editFixture) wantCoverWritten(t *testing.T, w *api.CoverWrite, done *api.CoverWriteDetail) {
	t.Helper()
	if d := done.Write; d.State != store.CoverDone || d.Written != 2 || d.Done != 2 || !d.Undoable {
		t.Fatalf("done = %+v", done)
	}
	after := fx.albumCover(t)
	if after.Cover == nil || after.Cover.Hash != w.Image.Hash || after.Source != api.CoverInSongs {
		t.Errorf("cover after = %+v, want the one written, in the songs", after)
	}
	fx.reload(t)
	if fx.album.Artwork == nil || fx.album.Artwork.Hash != w.Image.Hash {
		t.Errorf("album artwork = %+v, want the one written", fx.album.Artwork)
	}
}

// undoCover posts an undo of the write id.
func (fx *editFixture) undoCover(t *testing.T, id string) response {
	t.Helper()
	return fx.send(t, call{method: http.MethodPost, path: coverWritesPath + id + "/undo", header: jsonHeader(fx.token)})
}

// wantCoverUndone fails unless undo put back both songs of w and the album
// shows the cover it did before.
func (fx *editFixture) wantCoverUndone(t *testing.T, w, undo *api.CoverWrite, before *api.Picture) {
	t.Helper()
	undone := fx.waitCover(t, undo.ID)
	if u := undone.Write; u.Kind != store.CoverKindUndo || u.UndoOf != w.ID || u.Written != 2 || u.Image != nil {
		t.Errorf("undo = %+v", u)
	}
	if again := fx.waitCover(t, w.ID).Write; again.State != store.CoverUndone || again.Undoable || again.UndoneBy != undo.ID {
		t.Errorf("write after its undo = %+v", again)
	}
	if now := fx.albumCover(t); now.Cover == nil || now.Cover.Hash != before.Hash {
		t.Errorf("cover after the undo = %+v, want %+v, as before", now.Cover, before)
	}
}

// A write fits the upload and puts it in both songs, which the album then
// shows as its cover from its songs; Undo puts back what they held.
func TestCoverWriteAndUndo(t *testing.T) {
	t.Parallel()
	fx := coverFixture(t, true)
	before := fx.albumCover(t)
	if before.Songs != 2 || before.Why != "" || before.Cover == nil || before.Source != api.CoverInSongs {
		t.Fatalf("cover before = %+v", before)
	}

	// Small, so a race build renders it quickly: Fit's scaling is the library's and artwork's to test.
	tap := fx.Events.Subscribe(events.Viewer{UserID: 99}, "")
	defer fx.Events.Unsubscribe(tap)
	<-tap.C() // Ready.
	resp := fx.postCover(t, "", pngCover(t, 300, 300, color.RGBA{R: 180}), "image/png")
	w := startCover(t, &resp)
	if w.Kind != store.CoverKindWrite || w.Total != 2 || w.Image == nil || w.Image.Width != 300 || w.Image.MIME != "image/jpeg" {
		t.Fatalf("write = %+v", w)
	}
	done := fx.waitCover(t, w.ID)
	fx.wantCoverWritten(t, &w, &done)
	wantLibraryEvent(t, tap, fx.album.ID)

	undoResp := fx.undoCover(t, w.ID)
	undo := startCover(t, &undoResp)
	fx.wantCoverUndone(t, &w, &undo, before.Cover)
	fx.undoCover(t, w.ID).problem(t, http.StatusConflict)
}

// As uploaded writes the bytes sent.
func TestCoverWriteAsUploaded(t *testing.T) {
	t.Parallel()
	fx := coverFixture(t, true)
	resp := fx.postCover(t, "?size=original", pngCover(t, 40, 30, color.RGBA{G: 90}), "image/png")
	w := startCover(t, &resp)
	if w.Image == nil || w.Image.MIME != "image/png" || w.Image.Width != 40 {
		t.Errorf("write = %+v, want the PNG as sent", w)
	}
	fx.waitCover(t, w.ID)
}

// With tag writes off, Choose cover says why, and a write or an undo is a 409.
func TestCoverNeedsTagWrites(t *testing.T) {
	t.Parallel()
	fx := coverFixture(t, false)
	if c := fx.albumCover(t); c.Why != api.CoverWhyTagWritesOff {
		t.Errorf("cover = %+v, want why tagWritesOff", c)
	}
	fx.postCover(t, "", pngCover(t, 10, 10, color.RGBA{}), "image/png").problem(t, http.StatusConflict)
	fx.send(t, call{method: http.MethodPost, path: coverWritesPath + unknownWrite + "/undo", header: jsonHeader(fx.token)}).problem(t, http.StatusNotFound)
}

// A write while a scan holds the library is a 409 with Retry-After.
func TestCoverWriteWhileBusy(t *testing.T) {
	t.Parallel()
	fx := coverFixture(t, true)
	release, err := fx.Scanner.Claim(0)
	if err != nil {
		t.Fatal(err)
	}
	resp := fx.postCover(t, "", pngCover(t, 10, 10, color.RGBA{}), "image/png")
	if resp.Status != http.StatusConflict || resp.Header.Get("Retry-After") == "" {
		t.Errorf("a write during a scan = %d %v, want a 409 with Retry-After", resp.Status, resp.Header)
	}
	if _, err = release(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// Every refusal: bodies that can't be a cover, albums and writes that aren't
// there, and callers who may not.
func TestCoverRefusals(t *testing.T) {
	t.Parallel()
	fx := coverFixture(t, true)
	data := pngCover(t, 10, 10, color.RGBA{})
	webp, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	fx.postCover(t, "", "not an image", "image/png").problem(t, http.StatusUnprocessableEntity)
	fx.postCover(t, "?size=original", string(webp), "image/webp").problem(t, http.StatusUnprocessableEntity)
	fx.send(t, call{method: http.MethodPost, path: albumCoverPath(fx.album.ID), body: "GIF89a", header: uploadHeader(fx.token, "image/gif"), invalid: true}).
		problem(t, http.StatusUnsupportedMediaType)
	fx.postCover(t, "", strings.Repeat("x", maxUpload+1), "image/jpeg").problem(t, http.StatusRequestEntityTooLarge)
	fx.send(t, call{method: http.MethodPost, path: albumCoverPath(fx.album.ID) + "?size=huge", body: data, header: uploadHeader(fx.token, "image/png"), invalid: true}).
		problem(t, http.StatusBadRequest)
	fx.send(t, call{method: http.MethodPost, path: albumCoverPath(unknownWrite), body: data, header: uploadHeader(fx.token, "image/png")}).
		problem(t, http.StatusNotFound)
	fx.send(t, call{method: http.MethodGet, path: albumCoverPath(unknownWrite), header: bearer(fx.token)}).problem(t, http.StatusNotFound)
	fx.send(t, call{method: http.MethodGet, path: coverWritesPath + unknownWrite, header: bearer(fx.token)}).problem(t, http.StatusNotFound)

	user := fx.tokenFor(t, store.RoleUser)
	for _, c := range []call{
		{method: http.MethodGet, path: albumCoverPath(fx.album.ID)},
		{method: http.MethodPost, path: albumCoverPath(fx.album.ID), body: data},
		{method: http.MethodGet, path: coverWritesPath + unknownWrite},
		{method: http.MethodPost, path: coverWritesPath + unknownWrite + "/undo"},
	} {
		c.header = bearer(user)
		if c.method == http.MethodPost && c.body != "" {
			c.header = uploadHeader(user, "image/png")
		}
		fx.send(t, c).problem(t, http.StatusForbidden)
		c.header, c.invalid = nil, true
		fx.send(t, c).problem(t, http.StatusUnauthorized)
	}
}

// An album whose songs are all gone has nothing to write into: Choose cover
// says so, and a write is a 422.
func TestCoverOfAnAlbumWithNoSongs(t *testing.T) {
	t.Parallel()
	fx := coverFixture(t, true)
	fx.send(t, fx.trashCall(trashPath, tracksBody(fx.album.Tracks[0].ID, fx.album.Tracks[1].ID)))
	if c := fx.albumCover(t); c.Why != api.CoverWhyNoSongs || c.Songs != 0 {
		t.Errorf("cover = %+v, want why noSongs", c)
	}
	fx.postCover(t, "", pngCover(t, 10, 10, color.RGBA{}), "image/png").problem(t, http.StatusUnprocessableEntity)
}

// wantLibraryEvent waits for a library event naming album, as any write the
// page shows publishes: it is how the album page learns its cover changed.
func wantLibraryEvent(t *testing.T, tap *events.Subscription, album string) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ev := <-tap.C():
			if ev.Kind == events.Library && strings.Contains(string(ev.Data), album) {
				return
			}
		case <-deadline:
			t.Fatalf("no library event for album %s", album)
		}
	}
}
