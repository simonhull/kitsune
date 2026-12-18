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
	bandMBID = "0383dadf-2a4e-4d10-a46a-e9e041da8eb3"
	oneMBID  = "a1e5c7a6-3a55-4f8c-9a36-5d2f0c3b1e01"
	oneGroup = "b2f6d8b7-4b66-4a9d-8b47-6e3a1d4c2f02"
	noSave   = "01JZZZZZZZZZZZZZZZZZZZZZZZ"

	// The names a save writes, as Kodi names them.
	thumbName  = "folder.jpg"
	fanartName = "fanart.jpg"
	logoName   = "clearlogo.png"
	bannerName = "banner.jpg"
	backName   = "back.jpg"
	discName   = "discart.png"
	artistName = "artist.jpg"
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
		tagged{bandAlbum + "/02.flac", bandName, bandTitle, "2nd", 2001, 2},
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
	u, err := l.st.CreateUser(t.Context(), store.NewUser{Name: "root", PasswordHash: "x", Role: store.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	l.admin = u.ID
	l.exec("UPDATE artists SET mbid = ? WHERE name = ?", bandMBID, bandName)
	l.exec("UPDATE albums SET mbid = ?, release_group_mbid = ? WHERE name = ?", oneMBID, oneGroup, bandTitle)
	a, _, err := l.st.SaveArtistByID(t.Context(), l.band().ID)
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
// Archive's front and back and fanart.tv's disc art, each small, so that the
// renders a race-detected run makes stay cheap.
func (l *artSaveLib) fromSources() {
	l.t.Helper()
	ctx := l.t.Context()
	artist := []struct {
		kind  store.ArtistImageKind
		art   artwork.Kind
		name  string
		bytes []byte
	}{
		{store.ArtistThumb, artwork.Thumb, thumbName, photo(l.t, 240, 240, shade(1))},
		{store.ArtistBackground, artwork.Background, fanartName, photo(l.t, 320, 180, shade(2))},
		{store.ArtistLogo, artwork.Logo, logoName, picture(l.t, 200, 78, shade(3), true)},
		{store.ArtistBanner, artwork.Banner, bannerName, photo(l.t, 400, 74, shade(4))},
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
		{store.AlbumCover, artwork.Cover, store.ImageFromArchive, coverJPG, photo(l.t, 240, 240, shade(5))},
		{store.AlbumBack, artwork.Back, store.ImageFromArchive, backName, photo(l.t, 240, 240, shade(6))},
		{store.AlbumDisc, artwork.Disc, store.ImageFromFanart, discName, picture(l.t, 240, 240, shade(7), true)},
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

// anySource says every source can give an original.
func anySource(string) bool { return true }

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

// mustSave is save, failing the test on an error.
func (l *artSaveLib) mustSave(p *ArtSavePlan, files, replace []string, originals map[string][]byte) *ArtSaved {
	l.t.Helper()
	saved, err := l.save(p, files, replace, originals)
	if err != nil {
		l.t.Fatal(err)
	}
	return saved
}

// undo undoes the save id, failing the test on an error.
func (l *artSaveLib) undo(id string) *ArtUndone {
	l.t.Helper()
	done, err := l.scanner.UndoArtSave(l.t.Context(), id)
	if err != nil {
		l.t.Fatal(err)
	}
	return done
}

// wantWritten holds every file of saved to written as bytes, with reason, and
// when they are originals, to the source's own file in dir.
func (l *artSaveLib) wantWritten(saved *ArtSaved, dir string, bytesOf ArtBytes, reason string) {
	l.t.Helper()
	for _, f := range saved.Files {
		if !f.Written || f.Bytes != bytesOf || f.Reason != reason {
			l.t.Errorf("%s: %+v, want written from the %s (%q)", f.Name, f, bytesOf, reason)
		}
		if bytesOf == ArtOriginal && !bytes.Equal(l.read(filepath.Join(dir, f.Name)), l.originals[f.Name]) {
			l.t.Errorf("%s isn't the source's file", f.Name)
		}
	}
}

// wantAllUndone holds every file of done to undone.
func (l *artSaveLib) wantAllUndone(done *ArtUndone) {
	l.t.Helper()
	for _, f := range done.Files {
		if !f.Undone {
			l.t.Errorf("%s left: %s", f.Name, f.Reason)
		}
	}
}

// wantPlan holds p to offering want, in dir, every one a new original by mbid.
func wantPlan(t *testing.T, p *ArtSavePlan, dir, mbid string, want ...string) {
	t.Helper()
	if got := slices.Sorted(slices.Values(names(p))); !slices.Equal(got, slices.Sorted(slices.Values(want))) || p.Why != "" || p.Dir != dir {
		t.Fatalf("plan = %v in %q, why %q; want %v in %s", got, p.Dir, p.Why, want, dir)
	}
	for i := range p.Files {
		if f := &p.Files[i]; !newOriginal(f, mbid) {
			t.Errorf("%s: %s %s fetch %+v; want a new original", f.Name, f.Bytes, f.State, f.Fetch)
		}
	}
}

// newOriginal reports whether f is a new file from its source's original,
// fetched by mbid ("" for any).
func newOriginal(f *ArtSaveFile, mbid string) bool {
	return f.Bytes == ArtOriginal && f.State == ArtNew && f.Fetch != nil && f.Fetch.MBID != "" && (mbid == "" || f.Fetch.MBID == mbid)
}

// wantNothingToSave holds subject to a plan with nothing left to write.
func (l *artSaveLib) wantNothingToSave(subject ArtSubject, inFolder int) {
	l.t.Helper()
	if again := l.plan(subject); again.Why != ArtSaveNothing || len(again.InFolder) != inFolder {
		l.t.Errorf("plan after = why %q, in folder %+v; want nothing to save", again.Why, again.InFolder)
	}
}

// An artist's save writes each image the sources gave as the source's own
// file under Kodi's name; the folder then gives them, so nothing changes on
// the page, and Undo takes them away and puts back the sources' rows.
func TestSaveArtWritesTheArtistsOriginals(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	before := l.band()
	p := l.plan(l.bandSubject())
	wantPlan(t, p, bandFolder, bandMBID, bannerName, logoName, fanartName, thumbName)
	saved := l.mustSave(p, names(p), nil, l.originals)
	if saved.ID == "" || len(saved.Files) != 4 {
		t.Fatalf("saved = %+v", saved)
	}
	l.wantWritten(saved, bandFolder, ArtOriginal, "")
	l.wantBandFromFolder(&before)
	l.wantNothingToSave(l.bandSubject(), 4)
	l.wantAllUndone(l.undo(saved.ID))
	l.wantBandFromSources(&before)
	if _, err := l.scanner.UndoArtSave(t.Context(), saved.ID); !errors.Is(err, ErrNotUndoable) {
		t.Errorf("undo again = %v, want ErrNotUndoable", err)
	}
}

// wantBandFromFolder holds Band to showing what it showed before, now from
// its folder, and to an artists event told.
func (l *artSaveLib) wantBandFromFolder(before *store.ArtistDetail) {
	l.t.Helper()
	after := l.band()
	if summary(&after) != summary(before) || after.Images.Thumb.Hash != before.Images.Thumb.Hash {
		l.t.Errorf("Band = %s, want it as before: %s", summary(&after), summary(before))
	}
	if logo := after.Images.Logo; logo.Source != folderIs || logo.Credit != nil {
		l.t.Errorf("logo from %q, want the folder", logo.Source)
	}
	if notes := l.heard.take(); len(notes.artists) == 0 {
		l.t.Error("no artists event")
	}
}

// wantBandFromSources holds Band's folder empty and Band to showing what it
// showed before, from the sources again.
func (l *artSaveLib) wantBandFromSources(before *store.ArtistDetail) {
	l.t.Helper()
	if got := l.left(bandFolder); len(got) != 0 {
		l.t.Errorf("left in the folder: %v", got)
	}
	back := l.band()
	if th := back.Images.Thumb; th == nil || th.Source != store.ImageFromFanart || th.Credit == nil {
		l.t.Errorf("thumb after undo = %+v, want fanart.tv's again, with its credit", th)
	}
	if summary(&back) != summary(before) {
		l.t.Errorf("Band after undo = %s, want %s", summary(&back), summary(before))
	}
}

// Without the original, the largest rendition is written, in its own format:
// a logo stays a transparent PNG.
func TestSaveArtFallsBackToTheRendition(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	p := l.plan(l.bandSubject())
	wrong := map[string][]byte{thumbName: photo(t, 10, 10, shade(9))} // Not the image shown.
	l.wantWritten(l.mustSave(p, names(p), nil, wrong), bandFolder, ArtRendition, ArtSkipSourceFell)
	if !bytes.HasPrefix(l.read(filepath.Join(bandFolder, logoName)), []byte(pngMagic)) || !l.band().Images.Logo.Alpha {
		t.Error("the logo's rendition isn't a transparent PNG")
	}
}

// With every source off, a plan writes renditions, and says so.
func TestSaveArtPlansRenditionsWithSourcesOff(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	off, err := l.scanner.PlanArtSave(t.Context(), l.oneSubject(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range off.Files {
		if f := &off.Files[i]; f.Bytes != ArtRendition || f.Fetch != nil || f.Width > artwork.Size1024 {
			t.Errorf("%s: %s %dx%d; want the 1024 rendition", f.Name, f.Bytes, f.Width, f.Height)
		}
	}
}

// pinOverFolder writes mine as Band's artist.jpg, scans it, then pins
// fanart.tv's thumb over it, as Choose artwork does, and returns the thumb's
// file in the plan.
func (l *artSaveLib) pinOverFolder(mine []byte) (*ArtSavePlan, ArtSaveFile) {
	l.t.Helper()
	l.write(l.t, l.roots[0], bandFolder+"/"+artistName, mine)
	l.scan(Quick)
	if th := l.band().Images.Thumb; th == nil || th.Source != folderIs {
		l.t.Fatalf("thumb = %+v, want the folder's", th)
	}
	img := l.put(artwork.Thumb, l.originals[thumbName])
	err := l.st.PinArtistImage(l.t.Context(), &store.PinWrite{
		ArtistID: l.artist, Kind: store.ArtistThumb, Source: store.PinFromFanart, RemoteID: "fa-" + thumbName, Image: *img, By: l.admin,
	}, l.clock.Now())
	if err != nil {
		l.t.Fatal(err)
	}
	return l.thumbPlan()
}

// thumbPlan plans Band's save and returns its thumb's file.
func (l *artSaveLib) thumbPlan() (*ArtSavePlan, ArtSaveFile) {
	l.t.Helper()
	p := l.plan(l.bandSubject())
	i := slices.IndexFunc(p.Files, func(f ArtSaveFile) bool { return f.Kind == store.SaveThumb })
	if i < 0 {
		l.t.Fatalf("no thumb offered: %+v", p.Files)
	}
	return p, p.Files[i]
}

// A file in the way is written over only when replaced: it is kept as its
// .kitsune-bak, and Undo puts it back exactly.
func TestSaveArtReplaceKeepsABackup(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	mine := photo(t, 300, 300, shade(10))
	p, f := l.pinOverFolder(mine)
	if f.State != ArtExists || !slices.Equal(f.InTheWay, []string{artistName}) || f.Source != store.SavedFromPin || f.PinnedFrom != store.PinFromFanart {
		t.Fatalf("thumb = %s in the way of %v from %s/%s; want exists, artist.jpg, a pin of fanart.tv's", f.State, f.InTheWay, f.Source, f.PinnedFrom)
	}
	var nameErr *ArtNameError
	if _, err := l.save(p, []string{f.Name}, nil, l.originals); !errors.As(err, &nameErr) {
		t.Errorf("save without replace = %v, want an ArtNameError", err)
	}
	saved := l.mustSave(p, []string{f.Name}, []string{f.Name}, l.originals)
	l.wantKeptAside(saved, mine)
	l.undo(saved.ID)
	if !bytes.Equal(l.read(bandFolder+"/"+artistName), mine) || !slices.Equal(l.left(bandFolder), []string{artistName}) {
		t.Errorf("after undo the folder holds %v, want artist.jpg as it was", l.left(bandFolder))
	}
}

// wantKeptAside holds saved to having kept mine, Band's artist.jpg, aside.
func (l *artSaveLib) wantKeptAside(saved *ArtSaved, mine []byte) {
	l.t.Helper()
	if got := saved.Files[0]; !got.Written || !slices.Equal(got.KeptAs, []string{artistName + backupSuffix}) {
		l.t.Errorf("saved = %+v, want written with artist.jpg kept", got)
	}
	if !bytes.Equal(l.read(bandFolder+"/"+artistName+backupSuffix), mine) || l.read(bandFolder+"/"+artistName) != nil {
		l.t.Error("artist.jpg wasn't kept aside")
	}
}

// A .kitsune-bak there already blocks a replace that would lose it.
func TestSaveArtNeverLosesABackup(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	l.pinOverFolder(photo(t, 300, 300, shade(10)))
	l.write(t, l.roots[0], bandFolder+"/"+artistName+backupSuffix, []byte("older"))
	p, f := l.thumbPlan()
	if f.State != ArtBlocked {
		t.Errorf("thumb = %s, want blocked", f.State)
	}
	var nameErr *ArtNameError
	if _, err := l.save(p, []string{f.Name}, []string{f.Name}, l.originals); !errors.As(err, &nameErr) {
		t.Errorf("save over a backup = %v, want an ArtNameError", err)
	}
}

// A save refuses what its confirm didn't show, and writes nothing.
func TestSaveArtRefusesNamesNotOffered(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	p := l.plan(l.bandSubject())
	var nameErr *ArtNameError
	for _, tt := range []struct {
		name           string
		files, replace []string
	}{
		{"not offered", []string{coverJPG}, nil},
		{"replace not saved", []string{fanartName}, []string{bannerName}},
		{"replace of nothing", []string{fanartName}, []string{fanartName}},
	} {
		if _, err := l.save(p, tt.files, tt.replace, l.originals); !errors.As(err, &nameErr) {
			t.Errorf("%s: %v, want an ArtNameError", tt.name, err)
		}
	}
	if got := l.left(bandFolder); len(got) != 0 {
		t.Errorf("a refused save wrote %v", got)
	}
}

// A save whose confirm is out of date is refused with the plan now.
func TestSaveArtRefusesAStalePlan(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	p := l.plan(l.bandSubject())
	stale := *p
	stale.Tag = "stale"
	var changed *ArtPlanChangedError
	if _, err := l.save(&stale, names(p), nil, l.originals); !errors.As(err, &changed) || changed.Plan.Tag != p.Tag {
		t.Errorf("stale tag = %v, want ArtPlanChangedError with the plan now", err)
	}
	l.write(t, l.roots[0], bandFolder+"/"+fanartName, photo(t, 100, 100, shade(11)))
	if _, err := l.save(p, names(p), nil, l.originals); !errors.As(err, &changed) {
		t.Errorf("after the folder changed = %v, want ArtPlanChangedError", err)
	}
	if _, err := l.scanner.SaveArt(t.Context(), &ArtSaveRequest{Subject: ArtSubject{ID: noSave}, Tag: "x", Names: []string{"a"}}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("no such artist = %v, want ErrNotFound", err)
	}
}

// With tag writes off nothing is written, and the plan says why.
func TestSaveArtWithTagWritesOff(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	l.opts.TagWrites = false
	l.scanner = NewScanner(l.st, l.opts)
	p := l.plan(l.bandSubject())
	if p.Why != ArtSaveTagWritesOff {
		t.Errorf("why = %q with tag writes off", p.Why)
	}
	if _, err := l.save(p, names(p), nil, l.originals); !errors.Is(err, ErrTagWritesOff) {
		t.Errorf("save = %v, want ErrTagWritesOff", err)
	}
	if _, err := l.scanner.UndoArtSave(t.Context(), noSave); !errors.Is(err, ErrTagWritesOff) {
		t.Errorf("undo = %v, want ErrTagWritesOff", err)
	}
}

// Undo leaves a file changed since the save, and says so.
func TestUndoLeavesAChangedFile(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	p := l.plan(l.bandSubject())
	saved := l.mustSave(p, names(p), nil, l.originals)
	edited := photo(t, 640, 360, shade(12))
	l.write(t, l.roots[0], bandFolder+"/"+fanartName, edited)
	for _, f := range l.undo(saved.ID).Files {
		if want := f.Name != fanartName; f.Undone != want || (!want && f.Reason != ArtUndoChanged) {
			t.Errorf("%s: undone %v (%s)", f.Name, f.Undone, f.Reason)
		}
	}
	if !bytes.Equal(l.read(bandFolder+"/"+fanartName), edited) || !slices.Equal(l.left(bandFolder), []string{fanartName}) {
		t.Errorf("folder = %v, want the edited fanart.jpg alone", l.left(bandFolder))
	}
	if _, err := l.scanner.UndoArtSave(t.Context(), noSave); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("undo of no save = %v, want ErrNotFound", err)
	}
}

// wantArchiveExtras holds One to the sources' cover, back and disc art.
func (l *artSaveLib) wantArchiveExtras() {
	l.t.Helper()
	ex := l.album().Extras
	if ex.Cover == nil || ex.Cover.Source != store.ImageFromArchive || ex.Back == nil || ex.Back.Source != store.ImageFromArchive {
		l.t.Errorf("extras = %+v, want the archive's", ex)
	}
	if len(ex.Discs) != 1 || ex.Discs[0].Source != store.ImageFromFanart {
		l.t.Errorf("discs = %+v, want fanart.tv's", ex.Discs)
	}
}

// An album's save writes the archive's front and back and fanart.tv's disc
// art; cover.jpg makes the files the album's cover, and Undo gives it back to
// the archive.
func TestSaveArtWritesAnAlbumsArt(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	l.wantArchiveExtras()
	cover := l.album().Cover.Hash
	p := l.plan(l.oneSubject())
	wantPlan(t, p, bandAlbum, "", backName, coverJPG, discName)
	l.wantWritten(l.mustSave(p, names(p), nil, l.originals), bandAlbum, ArtOriginal, "")
	a := l.album()
	if a.Extras.Cover != nil || a.Cover.Hash != cover {
		t.Errorf("cover = %+v (%x), want the files' own, the same image", a.Extras.Cover, a.Cover.Hash)
	}
	if ex := a.Extras; ex.Back == nil || ex.Back.Source != folderIs || len(ex.Discs) != 1 || ex.Discs[0].Source != folderIs {
		t.Errorf("extras = %+v, want the folder's", ex)
	}
	if notes := l.heard.take(); !slices.Contains(notes.changedAlbums(), a.ID) {
		t.Errorf("albums heard = %v, want One", notes.changedAlbums())
	}
	l.wantNothingToSave(l.oneSubject(), 2) // The cover is the files' own now, not an extra.
	l.undo(l.lastSave())
	l.wantArchiveExtras()
}

// A copy of the archive's cover (its rendition) becomes the album's cover from
// the files, and Undo puts the archive's back.
func TestSaveArtCoverFromARendition(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	cover := l.album().Cover.Hash
	p := l.plan(l.oneSubject())
	l.mustSave(p, []string{coverJPG}, nil, nil)
	a := l.album()
	if sum := sha256.Sum256(l.read(bandAlbum + "/" + coverJPG)); a.Cover.Hash != sum || a.Extras.Cover != nil {
		t.Fatalf("cover = %x, archive's %+v; want the file's own, %x", a.Cover.Hash, a.Extras.Cover, sum)
	}
	l.undo(l.lastSave())
	if a = l.album(); a.Cover.Hash != cover || a.Extras.Cover == nil {
		t.Errorf("cover after undo = %x, archive's %+v; want the archive's back", a.Cover.Hash, a.Extras.Cover)
	}
}

// artCrash stops a save where a server killed there would.
type artCrash struct{}

// crashAt runs fn, crashing at step's first call, then starts again and
// recovers.
func (l *artSaveLib) crashAt(step string, fn func()) {
	l.t.Helper()
	l.cutAt(step, fn)
	l.scanner = NewScanner(l.st, l.opts) // The next start.
	if err := l.scanner.RecoverArtSaves(l.t.Context()); err != nil {
		l.t.Fatal(err)
	}
	if saves, err := l.st.UnfinishedArtSaves(l.t.Context()); err != nil || len(saves) != 0 {
		l.t.Fatalf("unfinished after recovery = %+v, %v", saves, err)
	}
}

// cutAt runs fn, crashing at step's first call.
func (l *artSaveLib) cutAt(step string, fn func()) {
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
}

// backInTheWay writes mine as One's back.jpg, scanned, and shows the
// archive's back over it again, so a save replaces it.
func (l *artSaveLib) backInTheWay(mine []byte) *ArtSavePlan {
	l.t.Helper()
	l.write(l.t, l.roots[0], bandAlbum+"/"+backName, mine)
	l.scan(Quick)
	l.exec("DELETE FROM album_images WHERE source = 'folder'")
	l.fromSources()
	return l.plan(l.oneSubject())
}

// wantBack holds One's folder to back.jpg holding back, its backup bak (nil
// for none), and no temp file.
func (l *artSaveLib) wantBack(back, bak []byte) {
	l.t.Helper()
	if !bytes.Equal(l.read(bandAlbum+"/"+backName), back) || !bytes.Equal(l.read(bandAlbum+"/"+backName+backupSuffix), bak) {
		l.t.Errorf("folder = %v", l.left(bandAlbum))
	}
	if slices.ContainsFunc(l.left(bandAlbum), func(n string) bool { return strings.HasSuffix(n, ".tmp") }) {
		l.t.Errorf("a temp file is left: %v", l.left(bandAlbum))
	}
}

// A save killed at each step is settled at the next start: what it moved
// aside is back, what it wrote is journaled as written and can be undone, and
// the next scan sweeps a temp file.
func TestArtSaveRecoversFromACrashAtEachStep(t *testing.T) {
	t.Parallel()
	mine := photo(t, 300, 300, shade(10))
	for _, step := range []string{artStepJournaled, artStepAside, artStepTemp} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			l := newArtSaveLib(t)
			p := l.backInTheWay(mine)
			l.crashAt(step, func() { _, _ = l.save(p, []string{backName}, []string{backName}, l.originals) })
			l.scan(Quick)
			l.wantBack(mine, nil)
		})
	}
	t.Run(artStepWritten, func(t *testing.T) {
		t.Parallel()
		l := newArtSaveLib(t)
		p := l.backInTheWay(mine)
		l.crashAt(artStepWritten, func() { _, _ = l.save(p, []string{backName}, []string{backName}, l.originals) })
		l.scan(Quick)
		l.wantBack(l.originals[backName], mine)
		l.undo(l.lastSave())
		l.wantBack(mine, nil)
	})
}

// An undo killed after taking a file away goes on to its end at the next
// start.
func TestArtUndoRecoversFromACrash(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	p := l.plan(l.bandSubject())
	saved := l.mustSave(p, names(p), nil, l.originals)
	l.crashAt(artStepRemoved, func() { _, _ = l.scanner.UndoArtSave(t.Context(), saved.ID) })
	if got := l.left(bandFolder); len(got) != 0 {
		t.Errorf("after the undo's recovery the folder holds %v", got)
	}
	if th := l.band().Images.Thumb; th == nil || th.Source != store.ImageFromFanart {
		t.Errorf("thumb = %+v, want fanart.tv's back", th)
	}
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
	l.songs(tagged{"Mixed/01.flac", otherName, "Shared", "Mine", 2003, 1}, tagged{"Mixed/02.flac", bandName, "Shared", "Yours", 2003, 2})
	l.scan(Quick)
	artists, err := l.st.Artists(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(artists, func(a store.ArtistEntry) bool { return a.Name == otherName })
	if i < 0 {
		t.Fatal("no other artist")
	}
	if p := l.plan(ArtSubject{ID: artists[i].ID}); p.Why != ArtSaveNoFolder || p.Root != "" {
		t.Errorf("why = %q, root %q; want noFolder", p.Why, p.Root)
	}
}

// An album whose files hold a cover is never offered one.
func TestSaveArtOffersNoCoverOverTheFiles(t *testing.T) {
	t.Parallel()
	l := newArtLib(t)
	l.opts.TagWrites = true
	l.scanner = NewScanner(l.st, l.opts)
	l.copyTo(l.roots[0], "a.flac", sampleFLAC)
	embed(t, filepath.Join(l.roots[0], "a.flac"), pic(testPNG(t, red()), audiometa.ArtworkFrontCover))
	l.scan(Quick)
	p, err := l.scanner.PlanArtSave(t.Context(), ArtSubject{Album: true, ID: l.testLib.albumOf("a.flac")}, anySource)
	if err != nil {
		t.Fatal(err)
	}
	if p.Why != ArtSaveNothing || slices.Contains(names(p), coverJPG) {
		t.Errorf("plan = %v (%q), want no cover offered", names(p), p.Why)
	}
}

// unmount empties the root as an unmounted disk leaves its mount point, and
// returns what mounts it again.
func (l *artSaveLib) unmount() func() {
	l.t.Helper()
	root := l.roots[0]
	away := root + ".away"
	if err := os.Rename(root, away); err != nil {
		l.t.Fatal(err)
	}
	if err := os.Mkdir(root, dirMode); err != nil {
		l.t.Fatal(err)
	}
	return func() {
		l.t.Helper()
		if err := os.Remove(root); err != nil {
			l.t.Fatal(err)
		}
		if err := os.Rename(away, root); err != nil {
			l.t.Fatal(err)
		}
	}
}

// An undo while the root looks down is refused, and the save stays undoable:
// a file it can't see isn't one it took away.
func TestUndoWaitsForARootThatLooksDown(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	p := l.plan(l.bandSubject())
	saved := l.mustSave(p, names(p), nil, l.originals)
	mount := l.unmount()
	if _, err := l.scanner.UndoArtSave(t.Context(), saved.ID); !errors.Is(err, ErrRootDown) {
		t.Errorf("undo with the root down = %v, want ErrRootDown", err)
	}
	mount()
	l.wantAllUndone(l.undo(saved.ID))
	if got := l.left(bandFolder); len(got) != 0 {
		t.Errorf("after the undo the folder holds %v", got)
	}
}

// A save or an undo a stop cut short waits, unsettled, while its root looks
// down, and is settled at the first start that finds it up.
func TestArtRecoveryWaitsForARootThatLooksDown(t *testing.T) {
	t.Parallel()
	mine := photo(t, 300, 300, shade(10))
	for _, tt := range []struct {
		name  string
		state string
		cut   func(l *artSaveLib)
		want  func(l *artSaveLib)
	}{
		{"save", store.ArtSaveRunning, func(l *artSaveLib) {
			p := l.backInTheWay(mine)
			l.cutAt(artStepJournaled, func() { _, _ = l.save(p, []string{backName}, []string{backName}, l.originals) })
		}, func(l *artSaveLib) { l.wantBack(mine, nil) }},
		{"undo", store.ArtSaveUndoing, func(l *artSaveLib) {
			p := l.backInTheWay(mine)
			saved := l.mustSave(p, []string{backName}, []string{backName}, l.originals)
			l.cutAt(artStepRemoved, func() { _, _ = l.scanner.UndoArtSave(l.t.Context(), saved.ID) })
		}, func(l *artSaveLib) { l.wantBack(mine, nil) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newArtSaveLib(t)
			tt.cut(l)
			mount := l.unmount()
			l.scanner = NewScanner(l.st, l.opts) // A start with the disk away.
			if err := l.scanner.RecoverArtSaves(t.Context()); err != nil {
				t.Fatal(err)
			}
			if saves, err := l.st.UnfinishedArtSaves(t.Context()); err != nil || len(saves) != 1 || saves[0].State != tt.state {
				t.Fatalf("unfinished with the root down = %+v, %v; want the save still %s", saves, err, tt.state)
			}
			mount()
			l.scanner = NewScanner(l.st, l.opts) // A start with it back.
			if err := l.scanner.RecoverArtSaves(t.Context()); err != nil {
				t.Fatal(err)
			}
			if saves, err := l.st.UnfinishedArtSaves(t.Context()); err != nil || len(saves) != 0 {
				t.Fatalf("unfinished after recovery = %+v, %v", saves, err)
			}
			tt.want(l)
		})
	}
}

// An artist folder holding an album's disc folders is that album's folder:
// its folder.jpg would be the album's cover, so the thumb is artist.jpg.
func TestSaveArtThumbBesideDiscFolders(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	l.songs(
		tagged{bandFolder + "/CD1/01.flac", bandName, "Discs", "Third", 2002, 1},
		tagged{"Elsewhere/Else/01.flac", otherName, "Else", "Theirs", 2002, 1}, // So the root is nobody's.
	)
	l.scan(Quick)
	p, f := l.thumbPlan()
	if p.Dir != bandFolder || f.Name != artistName {
		t.Errorf("thumb = %s in %q, want artist.jpg in %s", f.Name, p.Dir, bandFolder)
	}
}

// A file the organizer moved since its save is gone from where the save wrote
// it: undo leaves it, and the original it replaced, which went along with it.
func TestUndoAfterOrganizeLeavesWhatMoved(t *testing.T) {
	t.Parallel()
	l := newArtSaveLib(t)
	mine := photo(t, 300, 300, shade(10))
	p := l.backInTheWay(mine)
	saved := l.mustSave(p, []string{backName}, []string{backName}, l.originals)
	l.run(l.preview(OrganizeScope{}))
	moved := l.albumFolder()
	if moved == bandAlbum {
		t.Fatalf("the organizer left One in %s", moved)
	}
	done := l.undo(saved.ID)
	if f := done.Files[0]; f.Undone || f.Reason != ArtUndoGone {
		t.Errorf("undo = %+v, want back.jpg left, gone", f)
	}
	if !bytes.Equal(l.read(moved+"/"+backName), l.originals[backName]) || !bytes.Equal(l.read(moved+"/"+backName+backupSuffix), mine) {
		t.Errorf("%s holds %v; want back.jpg as saved, and its backup beside it", moved, l.left(moved))
	}
	if _, err := os.Stat(filepath.Join(l.roots[0], bandAlbum)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is still there: %v", bandAlbum, err)
	}
}

// albumFolder is where One's songs are now.
func (l *artSaveLib) albumFolder() string {
	l.t.Helper()
	layout, err := l.st.FolderLayout(l.t.Context())
	if err != nil {
		l.t.Fatal(err)
	}
	f, ok := albumFolders(layout.Tracks)[l.albumRow]
	if !ok {
		l.t.Fatal("One has no folder")
	}
	return f.dir
}
