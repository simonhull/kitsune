package library

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/simonhull/audiometa"

	"github.com/simonhull/kitsune/internal/artwork"
	"github.com/simonhull/kitsune/internal/store"
)

const (
	bandMBID  = "0383dadf-2a4e-4d10-a46a-e9e041da8eb3"
	oneMBID   = "a1e5c7a6-3a55-4f8c-9a36-5d2f0c3b1e01"
	oneGroup  = "b2f6d8b7-4b66-4a9d-8b47-6e3a1d4c2f02"
)

// photo returns a w x h JPEG of one color.
func photo(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// artSaveLib is a library with tag writes on and one artist's album, Band's
// One, scanned with no art in its folders: what Band and One show comes from
// the sources, whose own files are originals.
type artSaveLib struct {
	*extrasLib

	originals map[string][]byte // By the name a save writes them as.
	admin     int64
	artist    int64
	albumRow  int64
}

func newArtSaveLib(t *testing.T) *artSaveLib {
	t.Helper()
	l := &artSaveLib{extrasLib: &extrasLib{artLib: newArtLib(t), heard: &heard{}}, originals: map[string][]byte{}}
	l.opts.Notify, l.opts.TagWrites = l.heard, true
	l.scanner = NewScanner(l.st, l.opts)
	l.songs(
		tagged{bandAlbum + "/01.flac", bandName, bandTitle, "First", 2001, 1},
		tagged{bandAlbum + "/02.flac", bandName, bandTitle, "Second", 2001, 2},
	)
	for _, rel := range []string{bandAlbum + "/01.flac", bandAlbum + "/02.flac"} {
		err := audiometa.Write(filepath.Join(l.roots[0], rel), func(f *audiometa.File) error {
			f.RemoveAllArtwork() // The files give no cover: the archive's is the album's.
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	l.scan(Quick)
	u, err := l.st.CreateUser(t.Context(), store.NewUser{Name: "admin", PasswordHash: "x", Role: store.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	l.admin = u.ID
	l.exec("UPDATE artists SET mbid = ? WHERE name = ?", bandMBID, bandName)
	l.exec("UPDATE albums SET mbid = ?, release_group_mbid = ? WHERE name = ?", oneMBID, oneGroup, bandTitle)
	a, _, err := l.st.SaveArtistByID(t.Context(), l.band().ID) //nolint:govet // Shadows nothing kept.
	if err != nil {
		t.Fatal(err)
	}
	l.artist = a.ID
	al, _, err := l.st.SaveAlbumByID(t.Context(), l.album().ID)
	if err != nil {
		t.Fatal(err)
	}
	l.albumRow = al.ID
	l.fromSources()
	l.heard.take()
	return l
}

// exec runs a statement on the database, as a later phase or an old server
// would have written it.
func (l *artSaveLib) exec(query string, args ...any) {
	l.t.Helper()
	db, err := sql.Open("sqlite3", "file:"+l.dbPath)
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err = db.ExecContext(l.t.Context(), query, args...); err != nil {
		l.t.Fatal(err)
	}
}

// put renders data as kind and returns its artwork row, from a source.
func (l *artSaveLib) put(kind artwork.Kind, data []byte) *store.ArtworkWrite {
	l.t.Helper()
	img, err := l.cache.Put(l.t.Context(), kind, data)
	if err != nil {
		l.t.Fatal(err)
	}
	return &store.ArtworkWrite{
		Hash: img.Hash, Width: img.Width, Height: img.Height, Accent: img.Accent, Ground: img.Ground,
		Source: store.ArtworkRemote, Alpha: img.Alpha,
	}
}

// fromSources gives Band fanart.tv's four images and One the Cover Art
// Archive's front and back and fanart.tv's disc art.
func (l *artSaveLib) fromSources() {
	l.t.Helper()
	ctx := l.t.Context()
	artist := []struct {
		kind  store.ArtistImageKind
		art   artwork.Kind
		name  string
		bytes []byte
	}{
		{store.ArtistThumb, artwork.Thumb, "folder.jpg", photo(l.t, 600, 600, shade(1))},
		{store.ArtistBackground, artwork.Background, "fanart.jpg", photo(l.t, 1280, 720, shade(2))},
		{store.ArtistLogo, artwork.Logo, "clearlogo.png", picture(l.t, 800, 310, shade(3), true)},
		{store.ArtistBanner, artwork.Banner, "banner.jpg", photo(l.t, 1000, 185, shade(4))},
	}
	w := &store.RemoteWrite{ArtistID: l.artist, MBID: bandMBID}
	for _, a := range artist {
		w.Images = append(w.Images, store.RemoteImage{
			Kind: a.kind, Source: store.ImageFromFanart, RemoteID: "fa-" + a.name, Image: l.put(a.art, a.bytes),
			Credit: &store.Credit{Author: "someone"},
		})
		l.originals[a.name] = a.bytes
	}
	if _, err := l.st.WriteRemote(ctx, w, l.clock.Now()); err != nil {
		l.t.Fatal(err)
	}
	album := []struct {
		kind   store.AlbumImageKind
		art    artwork.Kind
		source string
		name   string
		bytes  []byte
	}{
		{store.AlbumCover, artwork.Cover, store.ImageFromArchive, "cover.jpg", photo(l.t, 1200, 1200, shade(5))},
		{store.AlbumBack, artwork.Back, store.ImageFromArchive, "back.jpg", photo(l.t, 1200, 1200, shade(6))},
		{store.AlbumDisc, artwork.Disc, store.ImageFromFanart, "discart.png", picture(l.t, 1000, 1000, shade(7), true)},
	}
	aw := &store.AlbumRemoteWrite{AlbumID: l.albumRow}
	for _, a := range album {
		aw.Images = append(aw.Images, store.RemoteAlbumImage{
			Kind: a.kind, Disc: store.AllDiscs, Source: a.source, RemoteID: "id-" + a.name, Image: l.put(a.art, a.bytes),
		})
		l.originals[a.name] = a.bytes
	}
	if _, err := l.st.WriteAlbumRemote(ctx, aw, l.clock.Now()); err != nil {
		l.t.Fatal(err)
	}
}

var anySource Fetchable = func(string) bool { return true }

// plan plans a save of subject, with every source fetchable.
func (l *artSaveLib) plan(subject ArtSubject) *ArtSavePlan {
	l.t.Helper()
	p, err := l.scanner.PlanArtSave(l.t.Context(), subject, anySource)
	if err != nil {
		l.t.Fatal(err)
	}
	return p
}

func (l *artSaveLib) bandSubject() ArtSubject { return ArtSubject{ID: l.band().ID} }
func (l *artSaveLib) oneSubject() ArtSubject  { return ArtSubject{Album: true, ID: l.album().ID} }

// names is every file name p offers.
func names(p *ArtSavePlan) []string {
	out := make([]string, 0, len(p.Files))
	for i := range p.Files {
		out = append(out, p.Files[i].Name)
	}
	return out
}

// save saves the files named of p with the originals given, replacing those
// in replace.
func (l *artSaveLib) save(p *ArtSavePlan, files, replace []string, originals map[string][]byte) (*ArtSaved, error) {
	l.t.Helper()
	return l.scanner.SaveArt(l.t.Context(), &ArtSaveRequest{
		Subject: p.Subject, Tag: p.Tag, Names: files, Replace: replace, Originals: originals, Fetchable: anySource, By: l.admin,
	})
}

// read returns the file at rel under the root, or nil when there is none.
func (l *artSaveLib) read(rel string) []byte {
	l.t.Helper()
	data, err := os.ReadFile(filepath.Join(l.roots[0], rel))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		l.t.Fatal(err)
	}
	return data
}

// left lists what is in dir under the root, sorted.
func (l *artSaveLib) left(dir string) []string {
	l.t.Helper()
	entries, err := os.ReadDir(filepath.Join(l.roots[0], dir))
	if err != nil {
		l.t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && !strings.HasSuffix(e.Name(), ".flac") {
			out = append(out, e.Name())
		}
	}
	return out
}

// An artist's save writes each image the sources gave as the source's own
// file under Kodi's name; the folder then gives them, so nothing changes on
// the page, and Undo takes them away and puts back the sources' rows.
func TestSaveArtWritesTheArtistsOriginals(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	before := l.band()
	p := l.plan(l.bandSubject())
	want := []string{"banner.jpg", "clearlogo.png", "fanart.jpg", "folder.jpg"}
	if got := names(p); !slices.Equal(slices.Sorted(slices.Values(got)), want) || p.Why != "" || p.Dir != bandFolder {
		t.Fatalf("plan = %v in %q, why %q; want %v in %s", got, p.Dir, p.Why, want, bandFolder)
	}
	for i := range p.Files {
		if f := &p.Files[i]; f.Bytes != ArtOriginal || f.State != ArtNew || f.Fetch == nil || f.Fetch.MBID != bandMBID {
			t.Errorf("%s: %s %s fetch %+v; want a new original by Band's MBID", f.Name, f.Bytes, f.State, f.Fetch)
		}
	}
	saved, err := l.save(p, names(p), nil, l.originals)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || len(saved.Files) != 4 {
		t.Fatalf("saved = %+v", saved)
	}
	for _, f := range saved.Files {
		if !f.Written || f.Bytes != ArtOriginal || f.Reason != "" {
			t.Errorf("%s: %+v, want written from the original", f.Name, f)
		}
		if !bytes.Equal(l.read(filepath.Join(bandFolder, f.Name)), l.originals[f.Name]) {
			t.Errorf("%s isn't the source's file", f.Name)
		}
	}
	after := l.band()
	if summary(&after) != summary(&before) || after.Images.Thumb.Hash != before.Images.Thumb.Hash {
		t.Errorf("Band = %s, want it as before: %s", summary(&after), summary(&before))
	}
	if after.Images.Logo.Source != folderIs || after.Images.Logo.Credit != nil {
		t.Errorf("logo from %q, want the folder", after.Images.Logo.Source)
	}
	if notes := l.heard.take(); len(notes.artists) == 0 {
		t.Error("no artists event")
	}
	again := l.plan(l.bandSubject())
	if again.Why != ArtSaveNothing || len(again.InFolder) != 4 {
		t.Errorf("plan after = why %q, in folder %+v; want nothing to save", again.Why, again.InFolder)
	}

	done, err := l.scanner.UndoArtSave(t.Context(), saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range done.Files {
		if !f.Undone {
			t.Errorf("%s left: %s", f.Name, f.Reason)
		}
	}
	if got := l.left(bandFolder); len(got) != 0 {
		t.Errorf("left in the folder: %v", got)
	}
	back := l.band()
	if back.Images.Thumb == nil || back.Images.Thumb.Source != store.ImageFromFanart || back.Images.Thumb.Credit == nil {
		t.Errorf("thumb after undo = %+v, want fanart.tv's again, with its credit", back.Images.Thumb)
	}
	if summary(&back) != summary(&before) {
		t.Errorf("Band after undo = %s, want %s", summary(&back), summary(&before))
	}
	if _, err = l.scanner.UndoArtSave(t.Context(), saved.ID); !errors.Is(err, ErrNotUndoable) {
		t.Errorf("undo again = %v, want ErrNotUndoable", err)
	}
}

// Without the original, the largest rendition is written, in its own format:
// a logo stays a transparent PNG.
func TestSaveArtFallsBackToTheRendition(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	p := l.plan(l.bandSubject())
	wrong := map[string][]byte{"folder.jpg": photo(t, 10, 10, shade(9))} // Not the image shown.
	saved, err := l.save(p, names(p), nil, wrong)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range saved.Files {
		if !f.Written || f.Bytes != ArtRendition || f.Reason != ArtSkipSourceFell {
			t.Errorf("%s: %+v, want the rendition, said so", f.Name, f)
		}
	}
	logo := l.read(filepath.Join(bandFolder, "clearlogo.png"))
	if !bytes.HasPrefix(logo, []byte(pngMagic)) {
		t.Error("the logo's rendition isn't a PNG")
	}
	if l.band().Images.Logo.Alpha != true {
		t.Error("the logo read back lost its transparency")
	}
	// A plan whose sources are all off writes renditions and says so.
	off, err := l.scanner.PlanArtSave(t.Context(), l.oneSubject(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range off.Files {
		if f := &off.Files[i]; f.Bytes != ArtRendition || f.Fetch != nil || f.Width > 1024 {
			t.Errorf("%s: %s %dx%d; want the 1024 rendition", f.Name, f.Bytes, f.Width, f.Height)
		}
	}
}

// A file in the way is written over only when replaced: it is kept as its
// .kitsune-bak, and Undo puts it back exactly.
func TestSaveArtReplaceKeepsABackup(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	mine := photo(t, 300, 300, shade(10))
	l.write(t, l.roots[0], bandFolder+"/artist.jpg", mine)
	l.scan(Quick)
	if th := l.band().Images.Thumb; th == nil || th.Source != folderIs {
		t.Fatalf("thumb = %+v, want the folder's", th)
	}
	// Pin fanart.tv's back over it, as Choose artwork does.
	img := l.put(artwork.Thumb, l.originals["folder.jpg"])
	img.Source = store.ArtworkRemote
	if err := l.st.PinArtistImage(t.Context(), &store.PinWrite{
		ArtistID: l.artist, Kind: store.ArtistThumb, Source: store.PinFromFanart, RemoteID: "fa-folder.jpg", Image: *img, By: l.admin,
	}, l.clock.Now()); err != nil {
		t.Fatal(err)
	}
	p := l.plan(l.bandSubject())
	i := slices.IndexFunc(p.Files, func(f ArtSaveFile) bool { return f.Kind == store.SaveThumb })
	if i < 0 {
		t.Fatalf("no thumb offered: %+v", p.Files)
	}
	f := p.Files[i]
	if f.State != ArtExists || !slices.Equal(f.InTheWay, []string{"artist.jpg"}) || f.Source != store.SavedFromPin || f.PinnedFrom != store.PinFromFanart {
		t.Fatalf("thumb = %s in the way of %v from %s/%s; want exists, artist.jpg, a pin of fanart.tv's", f.State, f.InTheWay, f.Source, f.PinnedFrom)
	}
	var nameErr *ArtNameError
	if _, err := l.save(p, []string{f.Name}, nil, l.originals); !errors.As(err, &nameErr) {
		t.Errorf("save without replace = %v, want an ArtNameError", err)
	}
	saved, err := l.save(p, []string{f.Name}, []string{f.Name}, l.originals)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Files[0]; !got.Written || !slices.Equal(got.KeptAs, []string{"artist.jpg.kitsune-bak"}) {
		t.Errorf("saved = %+v, want written with artist.jpg kept", got)
	}
	if !bytes.Equal(l.read(bandFolder+"/artist.jpg.kitsune-bak"), mine) || l.read(bandFolder+"/artist.jpg") != nil {
		t.Error("artist.jpg wasn't kept aside")
	}
	if _, err = l.scanner.UndoArtSave(t.Context(), saved.ID); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(l.read(bandFolder+"/artist.jpg"), mine) || !slices.Equal(l.left(bandFolder), []string{"artist.jpg"}) {
		t.Errorf("after undo the folder holds %v, want artist.jpg as it was", l.left(bandFolder))
	}
	// A .kitsune-bak there already blocks a replace that would lose it.
	l.write(t, l.roots[0], bandFolder+"/artist.jpg.kitsune-bak", []byte("older"))
	p = l.plan(l.bandSubject())
	i = slices.IndexFunc(p.Files, func(f ArtSaveFile) bool { return f.Kind == store.SaveThumb })
	if p.Files[i].State != ArtBlocked {
		t.Errorf("thumb = %s, want blocked", p.Files[i].State)
	}
	if _, err = l.save(p, []string{p.Files[i].Name}, []string{p.Files[i].Name}, l.originals); !errors.As(err, &nameErr) {
		t.Errorf("save over a backup = %v, want an ArtNameError", err)
	}
}

// A save refuses what its confirm didn't show, and writes nothing.
func TestSaveArtRefuses(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	p := l.plan(l.bandSubject())
	var nameErr *ArtNameError
	for _, tt := range []struct {
		name           string
		files, replace []string
	}{
		{"not offered", []string{"cover.jpg"}, nil},
		{"replace not saved", []string{"fanart.jpg"}, []string{"banner.jpg"}},
		{"replace of nothing", []string{"fanart.jpg"}, []string{"fanart.jpg"}},
	} {
		if _, err := l.save(p, tt.files, tt.replace, l.originals); !errors.As(err, &nameErr) {
			t.Errorf("%s: %v, want an ArtNameError", tt.name, err)
		}
	}
	stale := *p
	stale.Tag = "stale"
	var changed *ArtPlanChangedError
	if _, err := l.save(&stale, names(p), nil, l.originals); !errors.As(err, &changed) || changed.Plan.Tag != p.Tag {
		t.Errorf("stale tag = %v, want ArtPlanChangedError with the plan now", err)
	}
	l.write(t, l.roots[0], bandFolder+"/fanart.jpg", photo(t, 100, 100, shade(11)))
	if _, err := l.save(p, names(p), nil, l.originals); !errors.As(err, &changed) {
		t.Errorf("after the folder changed = %v, want ArtPlanChangedError", err)
	}
	remove(t, l.roots[0], bandFolder+"/fanart.jpg")
	if _, err := l.scanner.SaveArt(t.Context(), &ArtSaveRequest{Subject: ArtSubject{ID: "01JZZZZZZZZZZZZZZZZZZZZZZZ"}, Tag: "x", Names: []string{"a"}}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("no such artist = %v, want ErrNotFound", err)
	}
	l.opts.TagWrites = false
	l.scanner = NewScanner(l.st, l.opts)
	if p = l.plan(l.bandSubject()); p.Why != ArtSaveTagWritesOff {
		t.Errorf("why = %q with tag writes off", p.Why)
	}
	if _, err := l.save(p, names(p), nil, l.originals); !errors.Is(err, ErrTagWritesOff) {
		t.Errorf("save = %v, want ErrTagWritesOff", err)
	}
	if got := l.left(bandFolder); len(got) != 0 {
		t.Errorf("a refused save wrote %v", got)
	}
}

// Undo leaves a file changed since the save, and says so.
func TestUndoLeavesAChangedFile(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	p := l.plan(l.bandSubject())
	saved, err := l.save(p, names(p), nil, l.originals)
	if err != nil {
		t.Fatal(err)
	}
	edited := photo(t, 640, 360, shade(12))
	l.write(t, l.roots[0], bandFolder+"/fanart.jpg", edited)
	done, err := l.scanner.UndoArtSave(t.Context(), saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range done.Files {
		if want := f.Name != "fanart.jpg"; f.Undone != want || (!want && f.Reason != ArtUndoChanged) {
			t.Errorf("%s: undone %v (%s)", f.Name, f.Undone, f.Reason)
		}
	}
	if !bytes.Equal(l.read(bandFolder+"/fanart.jpg"), edited) || !slices.Equal(l.left(bandFolder), []string{"fanart.jpg"}) {
		t.Errorf("folder = %v, want the edited fanart.jpg alone", l.left(bandFolder))
	}
	if _, err = l.scanner.UndoArtSave(t.Context(), "01JZZZZZZZZZZZZZZZZZZZZZZZ"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("undo of no save = %v, want ErrNotFound", err)
	}
}

// An album's save writes the archive's front and back and fanart.tv's disc
// art; cover.jpg makes the files the album's cover, and Undo gives it back to
// the archive.
func TestSaveArtWritesAnAlbumsArt(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	if c := l.album().Extras.Cover; c == nil || c.Source != store.ImageFromArchive {
		t.Fatalf("cover = %+v, want the archive's", c)
	}
	cover := l.album().Cover.Hash
	p := l.plan(l.oneSubject())
	if got, want := slices.Sorted(slices.Values(names(p))), []string{"back.jpg", "cover.jpg", "discart.png"}; !slices.Equal(got, want) || p.Dir != bandAlbum {
		t.Fatalf("plan = %v in %s, want %v in %s", got, p.Dir, want, bandAlbum)
	}
	saved, err := l.save(p, names(p), nil, l.originals)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range saved.Files {
		if !f.Written || f.Bytes != ArtOriginal {
			t.Errorf("%s: %+v", f.Name, f)
		}
	}
	a := l.album()
	if a.Extras.Cover != nil || a.Cover.Hash != cover {
		t.Errorf("cover = %+v (%x), want the files' own, the same image", a.Extras.Cover, a.Cover.Hash)
	}
	if a.Extras.Back == nil || a.Extras.Back.Source != folderIs || len(a.Extras.Discs) != 1 || a.Extras.Discs[0].Source != folderIs {
		t.Errorf("extras = %+v, want the folder's", a.Extras)
	}
	if notes := l.heard.take(); !slices.Contains(notes.changedAlbums(), a.ID) {
		t.Errorf("albums heard = %v, want One", notes.changedAlbums())
	}
	if again := l.plan(l.oneSubject()); again.Why != ArtSaveNothing {
		t.Errorf("plan after = %q, %+v", again.Why, again.Files)
	}
	if _, err = l.scanner.UndoArtSave(t.Context(), saved.ID); err != nil {
		t.Fatal(err)
	}
	a = l.album()
	if a.Extras.Cover == nil || a.Extras.Cover.Source != store.ImageFromArchive || a.Extras.Back == nil || a.Extras.Back.Source != store.ImageFromArchive {
		t.Errorf("extras after undo = %+v, want the archive's again", a.Extras)
	}
	if len(a.Extras.Discs) != 1 || a.Extras.Discs[0].Source != store.ImageFromFanart {
		t.Errorf("discs after undo = %+v, want fanart.tv's", a.Extras.Discs)
	}
}

// A copy of the archive's cover (its rendition) becomes the album's cover from
// the files, and Undo puts the archive's back.
func TestSaveArtCoverFromARendition(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	cover := l.album().Cover.Hash
	p := l.plan(l.oneSubject())
	if _, err := l.save(p, []string{"cover.jpg"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	a := l.album()
	if a.Cover.Hash == cover || a.Extras.Cover != nil {
		t.Fatalf("cover = %x, archive's %+v; want the file's own", a.Cover.Hash, a.Extras.Cover)
	}
	saves, err := l.st.UnfinishedArtSaves(t.Context())
	if err != nil || len(saves) != 0 {
		t.Fatalf("unfinished = %v, %v", saves, err)
	}
	sum := sha256.Sum256(l.read(bandAlbum + "/cover.jpg"))
	if a.Cover.Hash != sum {
		t.Errorf("cover = %x, want the file's %x", a.Cover.Hash, sum)
	}
}

// artCrash stops a save where a server killed there would.
type artCrash struct{}

// crashAt runs fn, crashing at step's first call.
func (l *artSaveLib) crashAt(step string, fn func()) {
	l.t.Helper()
	l.scanner.artSaveFault = func(at, _ string) {
		if at == step {
			panic(artCrash{})
		}
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(artCrash); !ok {
					panic(r)
				}
			}
		}()
		fn()
	}()
	l.scanner = NewScanner(l.st, l.opts) // The next start.
	if err := l.scanner.RecoverArtSaves(l.t.Context()); err != nil {
		l.t.Fatal(err)
	}
	if saves, err := l.st.UnfinishedArtSaves(l.t.Context()); err != nil || len(saves) != 0 {
		l.t.Fatalf("unfinished after recovery = %+v, %v", saves, err)
	}
}

// A save or an undo killed at each step is settled at the next start: what it
// moved aside is back, what it wrote is journaled as written, and an undo goes
// to its end. Nothing is lost, and the next scan sweeps a temp file.
func TestArtSaveRecoversFromACrashAtEachStep(t *testing.T) {
	t.Parallel()
	mine := photo(t, 300, 300, shade(10))
	for _, step := range []string{artStepJournaled, artStepAside, artStepTemp, artStepWritten} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			l := newArtSaveLib(t)
			l.write(t, l.roots[0], bandAlbum+"/back.jpg", mine)
			l.scan(Quick)
			l.exec("DELETE FROM album_images WHERE source = 'folder'") // Show the archive's back again over it.
			l.fromSources()
			p := l.plan(l.oneSubject())
			l.crashAt(step, func() { _, _ = l.save(p, []string{"back.jpg"}, []string{"back.jpg"}, l.originals) })
			l.scan(Quick)
			written := step == artStepWritten
			want, bak := mine, []byte(nil)
			if written {
				want, bak = l.originals["back.jpg"], mine
			}
			if !bytes.Equal(l.read(bandAlbum+"/back.jpg"), want) || !bytes.Equal(l.read(bandAlbum+"/back.jpg.kitsune-bak"), bak) {
				t.Errorf("folder = %v; want back.jpg written %v", l.left(bandAlbum), written)
			}
			if slices.ContainsFunc(l.left(bandAlbum), func(n string) bool { return strings.HasSuffix(n, ".tmp") }) {
				t.Errorf("a temp file is left: %v", l.left(bandAlbum))
			}
			if !written {
				return
			}
			if _, err := l.scanner.UndoArtSave(t.Context(), l.lastSave()); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(l.read(bandAlbum+"/back.jpg"), mine) || !slices.Equal(l.left(bandAlbum), []string{"back.jpg"}) {
				t.Errorf("after undo the folder holds %v", l.left(bandAlbum))
			}
		})
	}
	t.Run(artStepRemoved, func(t *testing.T) {
		t.Parallel()
		l := newArtSaveLib(t)
		p := l.plan(l.bandSubject())
		saved, err := l.save(p, names(p), nil, l.originals)
		if err != nil {
			t.Fatal(err)
		}
		l.crashAt(artStepRemoved, func() { _, _ = l.scanner.UndoArtSave(t.Context(), saved.ID) })
		if got := l.left(bandFolder); len(got) != 0 {
			t.Errorf("after the undo's recovery the folder holds %v", got)
		}
		if th := l.band().Images.Thumb; th == nil || th.Source != store.ImageFromFanart {
			t.Errorf("thumb = %+v, want fanart.tv's back", th)
		}
	})
}

// lastSave is the public ID of the newest save.
func (l *artSaveLib) lastSave() string {
	l.t.Helper()
	db, err := sql.Open("sqlite3", "file:"+l.dbPath)
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var id string
	if err = db.QueryRowContext(l.t.Context(), "SELECT ulid FROM art_saves ORDER BY id DESC LIMIT 1").Scan(&id); err != nil {
		l.t.Fatal(err)
	}
	return id
}

// An artist with no folder of their own can't be saved.
func TestSaveArtNeedsAFolder(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	l.songs(tagged{"Mixed/01.flac", "Other", "Shared", "Mine", 2003, 1}, tagged{"Mixed/02.flac", bandName, "Shared", "Yours", 2003, 2})
	l.scan(Quick)
	artists, err := l.st.Artists(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(artists, func(a store.ArtistEntry) bool { return a.Name == "Other" })
	if i < 0 {
		t.Fatal("no Other")
	}
	if p := l.plan(ArtSubject{ID: artists[i].ID}); p.Why != ArtSaveNoFolder || p.Root != "" {
		t.Errorf("why = %q, root %q; want noFolder", p.Why, p.Root)
	}
}
