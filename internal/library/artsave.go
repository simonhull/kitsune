package library

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/simonhull/kitsune/internal/artwork"
	"github.com/simonhull/kitsune/internal/store"
)

// Save artwork to folder (plan 072, Phase 6): an administrator writes what an
// artist or an album shows into its folder, as Kodi and Jellyfin name the
// files, so every player reading the folders sees the same art. A kind the
// folder already gives is left alone; a file in the way is replaced only when
// asked, and kept beside as "<name>.kitsune-bak". Each save is journaled, read
// back at once, settled at the next start when a stop interrupts it, and undone
// on request (artsavewrite.go, artsaveundo.go).

// ArtSubject names what a save is for: an artist or an album, by public ID.
type ArtSubject struct {
	Album bool // Else an artist.
	ID    string
}

func (s ArtSubject) String() string {
	if s.Album {
		return store.SaveOfAlbum
	}
	return store.SaveOfArtist
}

// ArtSaveWhy is why a save can't be made now.
type ArtSaveWhy string

// Why a save can't be made.
const (
	ArtSaveTagWritesOff      ArtSaveWhy = "tagWritesOff"      // Off, nothing under a root changes.
	ArtSaveNoFolder          ArtSaveWhy = "noFolder"          // No folder is the subject's own.
	ArtSaveFolderUnavailable ArtSaveWhy = "folderUnavailable" // Its folder can't be read now.
	ArtSaveNothing           ArtSaveWhy = "nothing"           // Nothing it shows is missing from the folder.
)

// ArtBytes is what a file's bytes are.
type ArtBytes string

// What a save writes.
const (
	// ArtOriginal is the source's own file, fetched again: the very image the
	// page shows, byte for byte.
	ArtOriginal ArtBytes = "original"
	// ArtRendition is the largest rendition Kitsune keeps, for an image whose
	// source can't be asked (an upload, a source turned off).
	ArtRendition ArtBytes = "rendition"
)

// ArtFileState says what is at a file's name in the folder now.
type ArtFileState string

// What a file meets in the folder.
const (
	ArtNew     ArtFileState = "new"     // Nothing in the way.
	ArtExists  ArtFileState = "exists"  // Files a scan would read first: written only with Replace.
	ArtBlocked ArtFileState = "blocked" // As exists, and a .kitsune-bak of one is there too: Replace would lose it.
)

// The stems a thumb is saved as: Kodi's folder.jpg, or artist.jpg in an artist
// folder holding songs, where folder.jpg is their album's cover too.
const (
	thumbAsFolder = "folder"
	thumbAsArtist = "artist"
)

// backupSuffix is what a replaced file's name gains: the organizer's, for
// rewritten playlists, too.
const backupSuffix = ".kitsune-bak"

// ArtFetch is how a file's original is fetched again from its source.
type ArtFetch struct {
	Source   string // store.ImageFromFanart, ImageFromWikimedia or ImageFromArchive.
	RemoteID string
	Kind     store.SaveKind
	Disc     int
	// MBID is what the source is asked by: the artist's for fanart.tv's artist
	// images, the release group's for its disc art, the release's for the
	// Cover Art Archive; "" for Commons, asked by file name.
	MBID string
}

// ArtSaveFile is one file a save would write.
type ArtSaveFile struct {
	Kind       store.SaveKind
	Disc       int    // [store.AllDiscs], or a disc number.
	Name       string // In the folder.
	Image      store.Picture
	Source     string // As the page credits it: a source's name, or "pinned".
	PinnedFrom string
	Credit     *store.Credit
	Bytes      ArtBytes
	// Width and Height are of the image written: the source's, or the
	// rendition's.
	Width, Height int
	State         ArtFileState
	// InTheWay are the names a scan would read as this kind before Name, which
	// Replace moves aside.
	InTheWay []string
	// Fetch says how to fetch the original; nil for a rendition.
	Fetch *ArtFetch

	was *store.SaveWas
}

// ArtInFolder is a kind the folder gives already: never written.
type ArtInFolder struct {
	Kind store.SaveKind
	Disc int
	Name string // The file's name; "" when the store doesn't say.
}

// ArtSavePlan is what a save would write now.
type ArtSavePlan struct {
	Subject   ArtSubject
	ArtistRow int64 // The subject's row, for an artist.
	AlbumRow  int64 // ...for an album.
	Root, Dir string
	Why       ArtSaveWhy // "" when it can be made.
	Files     []ArtSaveFile
	InFolder  []ArtInFolder
	// Tag is a digest of the folder and of what each file would be, which a
	// save sends back so that it writes what its confirm showed.
	Tag string

	thumbStem string
}

// Fetchable reports whether a source can be asked for an original now.
type Fetchable func(source string) bool

// PlanArtSave works out what saving subject's art would write now. fetchable
// says which sources can give an original; nil, none. It returns an error
// wrapping [store.ErrNotFound] for no such artist or album.
func (s *Scanner) PlanArtSave(ctx context.Context, subject ArtSubject, fetchable Fetchable) (*ArtSavePlan, error) {
	p, err := s.planArtSave(ctx, subject, fetchable)
	if err != nil {
		return nil, fmt.Errorf("plan art save: %w", err)
	}
	return p, nil
}

func (s *Scanner) planArtSave(ctx context.Context, subject ArtSubject, fetchable Fetchable) (*ArtSavePlan, error) {
	if fetchable == nil {
		fetchable = func(string) bool { return false }
	}
	p := &ArtSavePlan{Subject: subject, thumbStem: thumbAsFolder}
	shown, fetch, err := s.shownArt(ctx, p)
	if err != nil {
		return nil, err
	}
	l, err := s.st.FolderLayout(ctx)
	if err != nil {
		return nil, fmt.Errorf("layout: %w", err)
	}
	at, ok := s.subjectFolder(l, p)
	if !ok {
		p.Why = ArtSaveNoFolder
		p.digest()
		return p, nil
	}
	p.Root, p.Dir = at.root, at.dir
	names, readable := namesIn(at)
	if !readable {
		p.Why = ArtSaveFolderUnavailable
		p.digest()
		return p, nil
	}
	for i := range shown {
		s.planFile(p, &shown[i], names, fetch(&shown[i], fetchable))
	}
	switch {
	case !s.live().TagWrites:
		p.Why = ArtSaveTagWritesOff
	case len(p.Files) == 0:
		p.Why = ArtSaveNothing
	}
	p.digest()
	return p, nil
}

// fetchFunc says how to fetch the original of an image shown, or nil.
type fetchFunc func(sh *store.SaveShown, fetchable Fetchable) *ArtFetch

// shownArt reads what the subject shows, and notes its row in p.
func (s *Scanner) shownArt(ctx context.Context, p *ArtSavePlan) ([]store.SaveShown, fetchFunc, error) {
	if p.Subject.Album {
		a, shown, err := s.st.SaveAlbumByID(ctx, p.Subject.ID)
		if err != nil {
			return nil, nil, err //nolint:wrapcheck // The store's error says what failed.
		}
		p.AlbumRow = a.ID
		return shown, albumFetch(&a), nil
	}
	a, shown, err := s.st.SaveArtistByID(ctx, p.Subject.ID)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // As above.
	}
	p.ArtistRow = a.ID
	return shown, artistFetch(&a), nil
}

// artistFetch fetches an artist's images again: fanart.tv's by the artist's
// MBID, Commons' by file name. A folder's or an upload's has no source.
func artistFetch(a *store.SaveArtist) fetchFunc {
	return func(sh *store.SaveShown, fetchable Fetchable) *ArtFetch {
		source := sh.Source
		if source == store.SavedFromPin {
			source = sh.PinnedFrom
		}
		f := &ArtFetch{Source: source, RemoteID: sh.RemoteID, Kind: sh.Kind}
		switch {
		case sh.RemoteID == "" || !fetchable(source):
			return nil
		case source == store.ImageFromFanart && a.MBID != "":
			f.MBID = a.MBID
			return f
		case source == store.ImageFromWikimedia:
			return f
		}
		return nil
	}
}

// albumFetch fetches an album's images again: the Cover Art Archive's by the
// release, fanart.tv's disc art by the release group.
func albumFetch(a *store.SaveAlbum) fetchFunc {
	return func(sh *store.SaveShown, fetchable Fetchable) *ArtFetch {
		f := &ArtFetch{Source: sh.Source, RemoteID: sh.RemoteID, Kind: sh.Kind, Disc: sh.Disc}
		switch {
		case sh.RemoteID == "" || !fetchable(sh.Source):
			return nil
		case sh.Source == store.ImageFromArchive && a.MBID != "":
			f.MBID = a.MBID
			return f
		case sh.Source == store.ImageFromFanart && a.GroupMBID != "":
			f.MBID = a.GroupMBID
			return f
		}
		return nil
	}
}

// subjectFolder is the subject's own folder, as the scan reads its extras: an
// album's one folder, an artist's first. An artist folder that holds songs of
// its own takes its thumb as artist.jpg, since folder.jpg there is also the
// cover of those songs' album: songs in it or in its disc folders, which the
// cover search reads it for.
func (s *Scanner) subjectFolder(l *store.Layout, p *ArtSavePlan) (folder, bool) {
	albums := albumFolders(l.Tracks)
	if p.Subject.Album {
		at, ok := albums[p.AlbumRow]
		return at, ok
	}
	folders := artistFolders(l, albums, s.live().Roots)[p.ArtistRow]
	if len(folders) == 0 {
		return folder{}, false
	}
	at := folders[0]
	for i := range l.Tracks {
		if t := &l.Tracks[i]; t.Root == at.root && albumDir(t.RelPath) == at.dir {
			p.thumbStem = thumbAsArtist
			break
		}
	}
	return at, true
}

// listNames lists the names of the files in the folder at, which a scan reads:
// none starting with a dot.
func listNames(at folder) ([]string, error) {
	r, err := os.OpenRoot(at.root)
	if err != nil {
		return nil, fmt.Errorf("open root: %w", err)
	}
	defer r.Close() //nolint:errcheck // Only folders were opened.
	d, err := r.Open(at.dir)
	if err != nil {
		return nil, fmt.Errorf("open folder: %w", err)
	}
	defer d.Close() //nolint:errcheck // Read-only.
	entries, err := d.ReadDir(-1)
	if err != nil {
		return nil, fmt.Errorf("read folder: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// namesIn is listNames that reports only whether the folder could be read:
// one that can't is a plan's why, not its error.
func namesIn(at folder) ([]string, bool) {
	names, err := listNames(at)
	return names, err == nil
}

// planFile adds what saving sh would do to p: a kind the folder gives already
// is in the folder; any other is a file, written from fetch's original, else
// from the largest rendition, if the cache has one.
func (s *Scanner) planFile(p *ArtSavePlan, sh *store.SaveShown, names []string, fetch *ArtFetch) {
	if inFolder(sh) {
		p.InFolder = append(p.InFolder, ArtInFolder{Kind: sh.Kind, Disc: sh.Disc, Name: filepath.Base(sh.Row.FilePath)})
		return
	}
	f := ArtSaveFile{
		Kind: sh.Kind, Disc: sh.Disc, Image: sh.Image, Source: sh.Source, PinnedFrom: sh.PinnedFrom, Credit: sh.Credit,
		Bytes: ArtOriginal, Width: sh.Image.Width, Height: sh.Image.Height, Fetch: fetch,
	}
	png := sh.Kind == store.SaveLogo || sh.Kind == store.SaveDisc
	if fetch == nil {
		if s.artwork == nil {
			return
		}
		r, err := s.artwork.Largest(sh.Image.Hash)
		if err != nil {
			return // Nothing to write it from.
		}
		f.Bytes, f.Width, f.Height, png = ArtRendition, r.Width, r.Height, r.PNG
	}
	f.Name = saveName(p.thumbStem, sh.Kind, sh.Disc, png)
	f.InTheWay = inTheWay(sh.Kind, sh.Disc, f.Name, names)
	f.State = stateOf(f.InTheWay, names)
	if sh.Row != nil && sh.Row.Source != store.SavedFromFolder {
		f.was = &store.SaveWas{Source: sh.Row.Source, RemoteID: sh.Row.RemoteID, Credit: sh.Row.Credit}
	}
	p.Files = append(p.Files, f)
}

// inFolder reports whether the folder gives what sh shows: its row is a
// folder's file, and the same image.
func inFolder(sh *store.SaveShown) bool {
	return sh.Row != nil && sh.Row.Source == store.SavedFromFolder && sh.Row.Hash == sh.Image.Hash
}

// saveName is the file a kind is saved as, as Kodi names it: folder.jpg (or
// artist.jpg), fanart.jpg, clearlogo.png, banner.jpg, cover.jpg, back.jpg,
// discart.png, and cd2.png for one disc's art. png says the bytes are PNG.
func saveName(thumbStem string, kind store.SaveKind, disc int, png bool) string {
	ext := extJPG
	if png {
		ext = extPNG
	}
	switch kind {
	case store.SaveThumb:
		return thumbStem + ext
	case store.SaveBackground:
		return "fanart" + ext
	case store.SaveLogo:
		return "clearlogo" + ext
	case store.SaveBanner:
		return "banner" + ext
	case store.SaveCover:
		return "cover" + ext
	case store.SaveBack:
		return "back" + ext
	case store.SaveDisc:
	}
	if disc == store.AllDiscs {
		return "discart" + ext
	}
	return "cd" + strconv.Itoa(disc) + ext
}

// rankAs is how good name is as kind (and disc), lower being better, as the
// scan reads it, and false when the scan doesn't read it as that.
func rankAs(kind store.SaveKind, disc int, name string) (int, bool) {
	switch kind {
	case store.SaveCover:
		return coverRank(name)
	case store.SaveBack:
		return backKind.rank(name)
	case store.SaveDisc:
		d, ok := discOf(name)
		return d.rank, ok && d.disc == disc
	case store.SaveThumb, store.SaveBackground, store.SaveLogo, store.SaveBanner:
	}
	k, ok := artistKinds[store.ArtistImageKind(kind)]
	if !ok {
		return 0, false
	}
	return k.rank(name)
}

// inTheWay lists the names a scan would read as kind before name, or in its
// place: what must move aside for name to be what the folder gives.
func inTheWay(kind store.SaveKind, disc int, name string, names []string) []string {
	want, ok := rankAs(kind, disc, name)
	if !ok {
		return nil // A name the scan doesn't read: never planned.
	}
	var out []string
	for _, n := range names {
		r, reads := rankAs(kind, disc, n)
		if reads && !strings.HasPrefix(n, ".") && cmp.Or(cmp.Compare(r, want), strings.Compare(n, name)) <= 0 {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// stateOf is what a file meets: nothing, files in the way, or one whose
// backup's name is taken too.
func stateOf(way, names []string) ArtFileState {
	switch {
	case len(way) == 0:
		return ArtNew
	case slices.ContainsFunc(way, func(n string) bool { return slices.Contains(names, n+backupSuffix) }):
		return ArtBlocked
	}
	return ArtExists
}

// ArtNameError is a save that names a file the plan can't write as asked.
type ArtNameError struct {
	Name string
	Why  string // In words.
}

func (e *ArtNameError) Error() string { return "art save: " + e.Name + ": " + e.Why }

// Pick returns the files names asks of p, in p's order, or an
// [*ArtNameError]: a name p doesn't offer, a file in the way not in replace, a
// replace of one with nothing in the way or one whose backup's name is taken.
func (p *ArtSavePlan) Pick(names, replace []string) ([]int, error) {
	for _, n := range replace {
		if !slices.Contains(names, n) {
			return nil, &ArtNameError{Name: n, Why: "is replaced but not saved"}
		}
	}
	for _, n := range names {
		if !slices.ContainsFunc(p.Files, func(f ArtSaveFile) bool { return f.Name == n }) {
			return nil, &ArtNameError{Name: n, Why: "isn't a file this save offers"}
		}
	}
	var out []int
	for i := range p.Files {
		f := &p.Files[i]
		if !slices.Contains(names, f.Name) {
			continue
		}
		if err := f.writable(slices.Contains(replace, f.Name)); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, nil
}

// writable is why f can't be written as asked, replacing or not, or nil.
func (f *ArtSaveFile) writable(replacing bool) error {
	switch {
	case f.State == ArtBlocked:
		return &ArtNameError{Name: f.Name, Why: "can't replace what is there: a .kitsune-bak of it is there already"}
	case f.State == ArtExists && !replacing:
		return &ArtNameError{Name: f.Name, Why: "is in the way of a file already there: send it in replace"}
	case f.State == ArtNew && replacing:
		return &ArtNameError{Name: f.Name, Why: "has nothing in its way to replace"}
	}
	return nil
}

// digest sets p's tag from what its confirm shows.
func (p *ArtSavePlan) digest() {
	type file struct {
		Kind     store.SaveKind `json:"k"`
		Disc     int            `json:"d"`
		Name     string         `json:"n"`
		Hash     string         `json:"h"`
		Bytes    ArtBytes       `json:"b"`
		State    ArtFileState   `json:"s"`
		InTheWay []string       `json:"w"`
	}
	v := struct {
		Root  string `json:"r"`
		Dir   string `json:"d"`
		Files []file `json:"f"`
	}{Root: p.Root, Dir: p.Dir}
	for i := range p.Files {
		f := &p.Files[i]
		v.Files = append(v.Files, file{f.Kind, f.Disc, f.Name, hex.EncodeToString(f.Image.Hash[:]), f.Bytes, f.State, f.InTheWay})
	}
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("art save: a plan always marshals: %v", err))
	}
	sum := sha256.Sum256(b)
	p.Tag = hex.EncodeToString(sum[:16])
}

// ArtPlanChangedError is a save refused because what it would write changed
// since its confirm: Plan is what it would write now.
type ArtPlanChangedError struct {
	Plan *ArtSavePlan
}

func (*ArtPlanChangedError) Error() string { return "art save: the plan changed since its confirm" }

// ArtSaveRefusedError is a save that can't be made now, and why.
type ArtSaveRefusedError struct {
	Why ArtSaveWhy
}

func (e *ArtSaveRefusedError) Error() string { return "art save: refused: " + string(e.Why) }

// errNoBytes is a file with neither its original nor a rendition to write.
var errNoBytes = errors.New("no bytes to write")

// isNotExist reports whether err says a file isn't there.
func isNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }

// The first bytes of every PNG, and of every JPEG.
const (
	pngMagic  = "\x89PNG\r\n\x1a\n"
	jpegMagic = "\xff\xd8\xff"
)

// fitsName reports whether data's format is the one name's extension says:
// what the name promises a player.
func fitsName(name string, data []byte) bool {
	if strings.EqualFold(filepath.Ext(name), extPNG) {
		return bytes.HasPrefix(data, []byte(pngMagic))
	}
	return bytes.HasPrefix(data, []byte(jpegMagic))
}

// renditionFor reads the largest rendition of hash, when its format fits name.
func (s *Scanner) renditionFor(hash [32]byte, name string) ([]byte, error) {
	if s.artwork == nil {
		return nil, errNoBytes
	}
	r, err := s.artwork.Largest(hash)
	if errors.Is(err, artwork.ErrNotFound) {
		return nil, errNoBytes
	}
	if err != nil {
		return nil, fmt.Errorf("rendition: %w", err)
	}
	data, err := os.ReadFile(r.Path)
	if err != nil {
		return nil, fmt.Errorf("rendition: %w", err)
	}
	if !fitsName(name, data) {
		return nil, errNoBytes
	}
	return data, nil
}
