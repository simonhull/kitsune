package server

import (
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/simonhull/kitsune/api"
	"github.com/simonhull/kitsune/internal/events"
	"github.com/simonhull/kitsune/internal/matching"
	"github.com/simonhull/kitsune/internal/matching/musicbrainztest"
	"github.com/simonhull/kitsune/internal/scrape/fanarttv/fanarttvtest"
	"github.com/simonhull/kitsune/internal/store"
)

const (
	savedArtist = "Saved"
	savedAlbum  = "First"
	savedRel    = "Saved/First/01.flac"
)

// saveServer is a server with tag writes on over a library root holding one
// artist's album in folders of their own, whose art the sources gave.
type saveServer struct {
	*scrapeServer

	root              string
	artistID, albumID string // Public IDs.
	token             string // An administrator's.
}

func newSaveServer(t *testing.T) *saveServer {
	t.Helper()
	root := t.TempDir()
	ss := &saveServer{scrapeServer: newScrapeServerWith(t, &testServerOptions{LibraryRoot: root, TagWrites: true}), root: root}
	ss.token = ss.tokenFor(t, store.RoleAdmin)
	ss.artistID, ss.albumID = ss.savedSubject(t, 9)
	return ss
}

// savedSubject writes the i-th saved artist's album at root, with art at
// fanart.tv (a background and a logo, unless art says what) and the Cover Art
// Archive, runs the pass, and returns the artist's and the album's public IDs.
func (ss *saveServer) savedSubject(t *testing.T, i int, art ...fanarttvtest.Artist) (string, string) { //nolint:gocritic // unnamedResult: the artist's and the album's IDs, as the comment says; nonamedreturns forbids naming them.
	t.Helper()
	name, mbid := fmt.Sprintf("%s %d", savedArtist, i), musicbrainztest.ID(fmt.Sprintf("saved %d", i))
	rel := filepath.Join(name, savedAlbum, "01.flac")
	if err := os.MkdirAll(filepath.Join(ss.root, filepath.Dir(rel)), 0o750); err != nil {
		t.Fatal(err)
	}
	w := store.TrackWrite{
		ULID: fmt.Sprintf("01V%023d", i), Root: ss.root, RelPath: rel, Size: 1000,
		MTime: time.UnixMilli(1_761_000_000_000), Digest: new(sha256.Sum256([]byte(name))),
		Format: flacFormat, Codec: flacFormat, Duration: 200 * time.Second, Title: scrapedSong, SortTitle: scrapedSong,
		Album: store.AlbumWrite{
			GroupKey: "saved " + name, ULID: fmt.Sprintf("02V%023d", i), Artist: name,
			Name: savedAlbum, SortName: savedAlbum, MBID: releaseOf(100 + i),
		},
		Artists: []store.ArtistWrite{{ULID: fmt.Sprintf("%026d", 800+i), MatchKey: strings.ToLower(name), Name: name, MBID: mbid}},
	}
	if err := ss.Store.WriteBatch(t.Context(), &store.Batch{Tracks: []store.TrackWrite{w}}); err != nil {
		t.Fatal(err)
	}
	fa := fanarttvtest.Artist{Backgrounds: []fanarttvtest.Image{{ID: "7"}}, HDLogos: []fanarttvtest.Image{{ID: "8"}}}
	if len(art) > 0 {
		fa = art[0]
	}
	fa.MBID = mbid
	ss.ft.Add(fa)
	ss.mb.AddArtist(musicbrainztest.Artist{ID: mbid, Name: name})
	ss.mb.Add(matching.Release{ID: releaseOf(100 + i), Cover: true})
	ss.mb.AddBack(releaseOf(100 + i))
	ss.Scraper.Pass(t.Context())
	return w.Artists[0].ULID, w.Album.ULID
}

func artistSavePath(id string) string { return "/admin/artists/" + id + "/save" }
func albumSavePath(id string) string  { return "/admin/albums/" + id + "/save" }
func undoSavePath(id string) string   { return "/admin/artwork/saves/" + id + "/undo" }

// plan reads what a save of path would write, and holds it to naming no root.
func (ss *saveServer) plan(t *testing.T, path string) api.ArtSavePlan {
	t.Helper()
	r := ss.send(t, call{method: http.MethodGet, path: path, header: bearer(ss.token)})
	if r.Status != http.StatusOK {
		t.Fatalf("plan: status %d: %s", r.Status, r.Body)
	}
	if strings.Contains(string(r.Body), ss.root) {
		t.Errorf("the plan names the root: %s", r.Body)
	}
	var p api.ArtSavePlan
	if err := json.Unmarshal(r.Body, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// saveBody is a save of every file p offers.
func saveBody(p *api.ArtSavePlan, tag string) string {
	names := make([]string, 0, len(p.Files))
	for i := range p.Files {
		names = append(names, p.Files[i].Name)
	}
	b, err := json.Marshal(api.ArtSaveRequest{Files: names, Tag: tag})
	if err != nil {
		panic(err) // Strings marshal.
	}
	return string(b)
}

func (ss *saveServer) post(t *testing.T, path, body string) response {
	t.Helper()
	h := bearer(ss.token)
	if body != "" {
		h = jsonHeader(ss.token)
	}
	return ss.send(t, call{method: http.MethodPost, path: path, body: body, header: h})
}

// Save artwork to folder writes the artist's images as the sources' own files,
// tells of the artist, and Undo takes them away again.
func TestSaveArtistArtToFolder(t *testing.T) {
	t.Parallel()
	ss := newSaveServer(t)
	p := ss.plan(t, artistSavePath(ss.artistID))
	wantArtistPlan(t, &p)
	ss.wantStale(t, &p)

	saved := ss.saveAll(t, &p)
	if again := ss.plan(t, artistSavePath(ss.artistID)); again.Why != "nothing" || len(again.InFolder) != 2 {
		t.Errorf("plan after = %+v", again)
	}
	if r := ss.post(t, artistSavePath(ss.artistID), saveBody(&p, p.Tag)); r.Status != http.StatusConflict {
		t.Errorf("a save of nothing = %d", r.Status)
	}
	ss.wantUndoWaitsForTheRoot(t, saved.ID)
	ss.undoAll(t, saved.ID, p.Folder.Path)
	ss.post(t, undoSavePath(saved.ID), "").problem(t, http.StatusConflict)
	ss.post(t, undoSavePath("01JZZZZZZZZZZZZZZZZZZZZZZZ"), "").problem(t, http.StatusNotFound)
}

// wantArtistPlan holds p to the saved artist's background and logo, new
// originals, in their folder on the first root.
func wantArtistPlan(t *testing.T, p *api.ArtSavePlan) {
	t.Helper()
	got := make([]string, 0, len(p.Files))
	for i := range p.Files {
		f := &p.Files[i]
		got = append(got, f.Name+":"+f.Bytes+":"+f.State)
	}
	want := []string{"clearlogo.png:original:new", "fanart.jpg:original:new"}
	if !slices.Equal(slices.Sorted(slices.Values(got)), want) || p.Folder == nil || p.Folder.Root != 0 || p.Folder.Path != savedArtist+" 9" || p.Why != "" {
		t.Fatalf("plan = %v in %+v, why %q", got, p.Folder, p.Why)
	}
}

// wantStale holds a save of p with a stale tag to a 409 carrying p.
func (ss *saveServer) wantStale(t *testing.T, p *api.ArtSavePlan) {
	t.Helper()
	changed := ss.post(t, artistSavePath(ss.artistID), saveBody(p, "stale"))
	var problem api.ArtSaveChangedProblem
	if err := json.Unmarshal(changed.Body, &problem); changed.Status != http.StatusConflict || err != nil || problem.Plan.Tag != p.Tag {
		t.Errorf("a stale tag = %d %s, want a 409 with the plan now", changed.Status, changed.Body)
	}
}

// saveAll saves every file of the artist's plan p, holds each to written from
// its original, and to an artists event told.
func (ss *saveServer) saveAll(t *testing.T, p *api.ArtSavePlan) api.ArtSaved {
	t.Helper()
	tap := ss.Events.Subscribe(events.Viewer{UserID: 99}, "")
	defer ss.Events.Unsubscribe(tap)
	<-tap.C() // Ready.
	r := ss.post(t, artistSavePath(ss.artistID), saveBody(p, p.Tag))
	var saved api.ArtSaved
	if err := json.Unmarshal(r.Body, &saved); r.Status != http.StatusOK || err != nil {
		t.Fatalf("save: status %d: %s", r.Status, r.Body)
	}
	for _, f := range saved.Files {
		if _, err := os.Stat(filepath.Join(ss.root, p.Folder.Path, f.Name)); err != nil || !f.Written || f.Bytes != "original" {
			t.Errorf("%s: %+v (%v)", f.Name, f, err)
		}
	}
	if heard := drainTap(tap); !slices.ContainsFunc(heard, func(h string) bool { return strings.HasPrefix(h, "artists") && strings.Contains(h, ss.artistID) }) {
		t.Errorf("events = %q, want artists", heard)
	}
	return saved
}

// wantUndoWaitsForTheRoot holds an undo of the save id, while the root is an
// empty mount point, to a 409 with Retry-After, and mounts it again.
func (ss *saveServer) wantUndoWaitsForTheRoot(t *testing.T, id string) {
	t.Helper()
	away := ss.root + ".away"
	if err := os.Rename(ss.root, away); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(ss.root, 0o750); err != nil {
		t.Fatal(err)
	}
	r := ss.post(t, undoSavePath(id), "")
	r.problem(t, http.StatusConflict)
	if r.Header.Get("Retry-After") == "" {
		t.Error("an undo with the root down has no Retry-After")
	}
	if err := os.Remove(ss.root); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(away, ss.root); err != nil {
		t.Fatal(err)
	}
}

// undoAll undoes the save id and holds the folder at dir to holding only the
// album's folder again.
func (ss *saveServer) undoAll(t *testing.T, id, dir string) {
	t.Helper()
	r := ss.post(t, undoSavePath(id), "")
	var undone api.ArtUndone
	if err := json.Unmarshal(r.Body, &undone); r.Status != http.StatusOK || err != nil || len(undone.Files) != 2 || !undone.Files[0].Undone {
		t.Fatalf("undo = %d %s", r.Status, r.Body)
	}
	if left, _ := os.ReadDir(filepath.Join(ss.root, dir)); len(left) != 1 {
		t.Errorf("after undo the folder holds %d entries, want the album's folder alone", len(left))
	}
}

// An album's save writes the archive's front and back; the files give its
// cover from then on.
func TestSaveAlbumArtToFolder(t *testing.T) {
	t.Parallel()
	ss := newSaveServer(t)
	user := ss.tokenFor(t, store.RoleUser)
	if a := ss.album(t, user, ss.albumID); a.Extras.CoverSource != api.CoverFromArchive {
		t.Fatalf("cover from %q, want the archive", a.Extras.CoverSource)
	}
	p := ss.plan(t, albumSavePath(ss.albumID))
	if len(p.Files) != 2 || p.Folder == nil || p.Folder.Path != savedArtist+" 9/"+savedAlbum {
		t.Fatalf("plan = %+v", p)
	}
	r := ss.post(t, albumSavePath(ss.albumID), saveBody(&p, p.Tag))
	if r.Status != http.StatusOK {
		t.Fatalf("save: status %d: %s", r.Status, r.Body)
	}
	if a := ss.album(t, user, ss.albumID); a.Extras.CoverSource != api.CoverFromFiles || a.Extras.Back == nil || a.Extras.Back.Source != store.SavedFromFolder {
		t.Errorf("after the save: cover from %q, back %+v", a.Extras.CoverSource, a.Extras.Back)
	}
}

// Every refusal is a problem that names no root.
func TestArtSaveRefusals(t *testing.T) {
	t.Parallel()
	ss := newSaveServer(t)
	p := ss.plan(t, artistSavePath(ss.artistID))
	pa := ss.plan(t, albumSavePath(ss.albumID))
	user := ss.tokenFor(t, store.RoleUser)
	const none = "01JZZZZZZZZZZZZZZZZZZZZZZZ"
	notOffered := `{"files":["cover.jpg"],"tag":"` + p.Tag + `"}`
	for _, tc := range []struct {
		name   string
		c      call
		status int
	}{
		{"artist without credentials", call{method: http.MethodGet, path: artistSavePath(ss.artistID), invalid: true}, http.StatusUnauthorized},
		{"artist as a user", call{method: http.MethodGet, path: artistSavePath(ss.artistID), header: bearer(user)}, http.StatusForbidden},
		{"no such artist", call{method: http.MethodGet, path: artistSavePath(none), header: bearer(ss.token)}, http.StatusNotFound},
		{"album without credentials", call{method: http.MethodGet, path: albumSavePath(ss.albumID), invalid: true}, http.StatusUnauthorized},
		{"album as a user", call{method: http.MethodGet, path: albumSavePath(ss.albumID), header: bearer(user)}, http.StatusForbidden},
		{"no such album", call{method: http.MethodGet, path: albumSavePath(none), header: bearer(ss.token)}, http.StatusNotFound},
		{"save without credentials", call{method: http.MethodPost, path: artistSavePath(ss.artistID), body: saveBody(&p, p.Tag), header: jsonOnly(), invalid: true}, http.StatusUnauthorized},
		{"save as a user", call{method: http.MethodPost, path: artistSavePath(ss.artistID), body: saveBody(&p, p.Tag), header: jsonHeader(user)}, http.StatusForbidden},
		{"save of no such artist", call{method: http.MethodPost, path: artistSavePath(none), body: saveBody(&p, p.Tag), header: jsonHeader(ss.token)}, http.StatusNotFound},
		{"save naming nothing", call{method: http.MethodPost, path: artistSavePath(ss.artistID), body: `{"files":[],"tag":"x"}`, header: jsonHeader(ss.token), invalid: true}, http.StatusBadRequest},
		{"save of a name not offered", call{method: http.MethodPost, path: artistSavePath(ss.artistID), body: notOffered, header: jsonHeader(ss.token)}, http.StatusUnprocessableEntity},
		{"album save without credentials", call{method: http.MethodPost, path: albumSavePath(ss.albumID), body: saveBody(&pa, pa.Tag), header: jsonOnly(), invalid: true}, http.StatusUnauthorized},
		{"album save as a user", call{method: http.MethodPost, path: albumSavePath(ss.albumID), body: saveBody(&pa, pa.Tag), header: jsonHeader(user)}, http.StatusForbidden},
		{"save of no such album", call{method: http.MethodPost, path: albumSavePath(none), body: saveBody(&pa, pa.Tag), header: jsonHeader(ss.token)}, http.StatusNotFound},
		{"album save naming nothing", call{method: http.MethodPost, path: albumSavePath(ss.albumID), body: `{"tag":"x"}`, header: jsonHeader(ss.token), invalid: true}, http.StatusBadRequest},
		{"album save of a name not offered", call{method: http.MethodPost, path: albumSavePath(ss.albumID), body: `{"files":["fanart.jpg"],"tag":"` + pa.Tag + `"}`, header: jsonHeader(ss.token)}, http.StatusUnprocessableEntity},
		{"album save with a stale tag", call{method: http.MethodPost, path: albumSavePath(ss.albumID), body: saveBody(&pa, "stale"), header: jsonHeader(ss.token)}, http.StatusConflict},
		{"undo without credentials", call{method: http.MethodPost, path: undoSavePath(none), invalid: true}, http.StatusUnauthorized},
		{"undo as a user", call{method: http.MethodPost, path: undoSavePath(none), header: bearer(user)}, http.StatusForbidden},
	} {
		r := ss.send(t, tc.c)
		if r.Status != tc.status {
			t.Errorf("%s: status = %d, want %d: %s", tc.name, r.Status, tc.status, r.Body)
		}
		if strings.Contains(string(r.Body), ss.root) {
			t.Errorf("%s: names the root: %s", tc.name, r.Body)
		}
	}
}

// A save holds the library: another meets a 409 with Retry-After.
func TestArtSaveWhileBusy(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	root := t.TempDir()
	ss := &saveServer{root: root, scrapeServer: newScrapeServerWith(t, &testServerOptions{
		LibraryRoot: root, TagWrites: true,
		ArtSaveStep: func(step, _ string) {
			if step == "journaled" {
				once.Do(func() { close(entered); <-release })
			}
		},
	})}
	ss.token = ss.tokenFor(t, store.RoleAdmin)
	ss.artistID, ss.albumID = ss.savedSubject(t, 9)
	p, pa := ss.plan(t, artistSavePath(ss.artistID)), ss.plan(t, albumSavePath(ss.albumID))
	first := make(chan error, 1)
	go func() {
		_, err := ss.trySend(t, call{method: http.MethodPost, path: artistSavePath(ss.artistID), body: saveBody(&p, p.Tag), header: jsonHeader(ss.token)})
		first <- err
	}()
	<-entered
	r := ss.post(t, albumSavePath(ss.albumID), saveBody(&pa, pa.Tag))
	r.problem(t, http.StatusConflict)
	if r.Header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
}

// jsonOnly is a JSON body's header with no credential.
func jsonOnly() http.Header { return http.Header{contentType: {api.JSONMediaType}} }
