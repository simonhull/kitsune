package library

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/simonhull/audiometa"

	"github.com/simonhull/kitsune/internal/store"
)

// What id3v1Only's trailer holds.
const (
	v1Title   = "V1 Title"
	v1Artist  = "V1 Artist"
	v1Album   = "V1 Album"
	v1Year    = "2001"
	v1Comment = "V1 comment"
	v1Track   = 5
	v1Genre   = 17 // Rock.
	v1Rock    = "Rock"
	v1Len     = 128
	noGenre   = 255 // The byte of a trailer that names no genre.
)

// v1Fields are the fields an editor shows of id3v1Only's file: every value its
// trailer gives, the genre byte as its name.
func v1Fields() map[Field][]string {
	return map[Field][]string{
		FieldTitle: {v1Title}, FieldArtists: {v1Artist}, FieldAlbum: {v1Album},
		FieldDate: {v1Year}, FieldTrack: {"5"}, FieldComment: {v1Comment}, FieldGenres: {v1Rock},
	}
}

// id3v1Only rewrites the MP3 at path so its only tag is an ID3v1.1 trailer,
// as the MP3s of an old rip are: the ID3v2 tag is cut off the front, and 128
// bytes of "TAG", title, artist, album, year, comment, a zero, the track and the
// genre go on the end.
func id3v1Only(t *testing.T, path string) {
	t.Helper()
	id3v1OnlyWith(t, path, v1Genre)
}

// id3v1OnlyWith is id3v1Only with the trailer's genre byte.
func id3v1OnlyWith(t *testing.T, path string, genre byte) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const headerLen = 10
	size := 0
	for _, c := range b[6:headerLen] { // Sync-safe: seven bits a byte.
		size = size<<7 | int(c)
	}
	trailer := make([]byte, v1Len)
	copy(trailer, "TAG")
	copy(trailer[3:], v1Title)
	copy(trailer[33:], v1Artist)
	copy(trailer[63:], v1Album)
	copy(trailer[93:], v1Year)
	copy(trailer[97:], v1Comment)
	trailer[126], trailer[127] = v1Track, genre
	//nolint:gosec // G703: path is a temp file from the test.
	if err = os.WriteFile(path, append(b[headerLen+size:], trailer...), fileMode); err != nil {
		t.Fatal(err)
	}
}

// v1Trailer is the ID3v1 trailer of the file at path, as text fields.
type v1Trailer struct {
	title, artist, album, year string
	track, genre               byte
}

func trailerOf(t *testing.T, path string) v1Trailer {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tr := b[len(b)-v1Len:]
	if string(tr[:3]) != "TAG" {
		t.Fatal("no ID3v1 trailer")
	}
	text := func(from, to int) string { return string(bytes.TrimRight(tr[from:to], "\x00 ")) }
	return v1Trailer{title: text(3, 33), artist: text(33, 63), album: text(63, 93), year: text(93, 97), track: tr[126], genre: tr[127]}
}

func TestReadsID3v1(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		sample string
		v1Only bool
	}{
		{name: "ID3v2.4", sample: sampleMP3},
		{name: "ID3v2.3", sample: sampleMP3v23},
		{name: "ID3v1 only", sample: sampleMP3, v1Only: true},
		{name: formatFLAC, sample: sampleFLAC},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := copySample(t, tt.sample)
			if tt.v1Only {
				id3v1Only(t, path)
			}
			f, err := audiometa.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close() //nolint:errcheck // Read-only use is done; nothing to report.
			if got := readsID3v1(f); got != tt.v1Only {
				t.Errorf("readsID3v1 = %v, want %v", got, tt.v1Only)
			}
		})
	}
}

func TestEditorShowsWhatAnID3v1TrailerGives(t *testing.T) {
	t.Parallel()
	path := copySample(t, sampleMP3)
	id3v1Only(t, path)
	got := fieldsOf(t, path)
	if !maps.EqualFunc(got.Fields, v1Fields(), slices.Equal) {
		t.Errorf("fields = %q, want %q", got.Fields, v1Fields())
	}
	if len(got.Tags) != 0 {
		t.Errorf("raw tags = %+v, want none", got.Tags)
	}
	// A scan reads the same.
	tw := reread(t, path)
	if tw.Title != v1Title || !slices.Equal(artistNames(tw.Artists), []string{v1Artist}) || tw.Album.Name != v1Album ||
		tw.Year != 2001 || tw.TrackNo != v1Track {
		t.Errorf("scan = %q by %q on %q, %d, track %d", tw.Title, artistNames(tw.Artists), tw.Album.Name, tw.Year, tw.TrackNo)
	}
	if got := rawValues(&tw, "TCON"); !slices.Equal(got, []string{v1Rock}) {
		t.Errorf("scan's genres = %q, want %q", got, v1Rock)
	}
}

func TestATrailerThatNamesNoGenreShowsNone(t *testing.T) {
	t.Parallel()
	path := copySample(t, sampleMP3)
	id3v1OnlyWith(t, path, noGenre)
	want := v1Fields()
	delete(want, FieldGenres)
	if got := fieldsOf(t, path).Fields; !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("fields = %q, want %q", got, want)
	}
	if tw := reread(t, path); rawValues(&tw, "TCON") != nil {
		t.Errorf("scan's genres = %q, want none", rawValues(&tw, "TCON"))
	}
}

// v1Lib is a scanned library of one ID3v1-only MP3.
type v1Lib struct {
	*testLib

	path  string
	album store.AlbumDetail
}

func newV1Lib(t *testing.T) *v1Lib {
	t.Helper()
	l := &v1Lib{testLib: newTestLib(t, 1)}
	l.copyTo(l.roots[0], "old.mp3", sampleMP3)
	l.path = filepath.Join(l.roots[0], "old.mp3")
	id3v1Only(t, l.path)
	l.opts.TagWrites = true
	l.scanner = NewScanner(l.st, l.opts)
	l.scan(Quick)
	l.album = l.albumDetail()
	return l
}

// setArtist edits the album's artist to name, as the tag editor sends it.
func (l *v1Lib) setArtist(name string) {
	l.t.Helper()
	l.set(FieldArtists, name)
}

// set edits the album's field to value, as the tag editor sends it.
func (l *v1Lib) set(name Field, value string) {
	l.t.Helper()
	edit := AlbumEdit{All: Edit{Fields: map[Field][]string{name: {value}}}}
	if _, err := l.scanner.EditAlbum(l.t.Context(), l.album.ID, l.album.ETag, &edit); err != nil {
		l.t.Fatalf("EditAlbum: %v", err)
	}
	l.album = l.albumDetail()
}

// wantTags checks the file holds an ID3v2.4 tag with every value the trailer
// gave, the artist as artist, in the frames the editor writes, and a trailer
// that says the same.
func (l *v1Lib) wantTags(artist string) {
	l.t.Helper()
	l.wantFields(map[Field][]string{FieldArtists: {artist}}, v1Genre)
}

// wantFields checks the file holds an ID3v2.4 tag with every value the trailer
// gave but those in changed, in the frames the editor writes, and a trailer
// that says the same, its genre byte genre.
func (l *v1Lib) wantFields(changed map[Field][]string, genre byte) {
	l.t.Helper()
	b, err := os.ReadFile(l.path)
	if err != nil {
		l.t.Fatal(err)
	}
	if string(b[:3]) != "ID3" || b[3] != id3v24Major {
		l.t.Errorf("header = %q, want an ID3v2.4 tag", b[:4])
	}
	f, err := audiometa.Open(l.path)
	if err != nil {
		l.t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // Read-only use is done; nothing to report.
	if readsID3v1(f) {
		l.t.Error("the tags are still read from the trailer")
	}
	fields := v1Fields()
	maps.Copy(fields, changed)
	for name, values := range fields {
		key := fieldRows[name].mp3[0]
		if got := get(&f.Tags, key); !slices.Equal(got, values) {
			l.t.Errorf("%s = %q, want %q", key, got, values)
		}
	}
	if got := fieldsOf(l.t, l.path).Fields; !maps.EqualFunc(got, fields, slices.Equal) {
		l.t.Errorf("editor = %q, want %q", got, fields)
	}
	want := v1Trailer{
		title: v1Title, artist: fields[FieldArtists][0], album: v1Album, year: v1Year, track: v1Track, genre: genre,
	}
	if got := trailerOf(l.t, l.path); got != want {
		l.t.Errorf("trailer = %+v, want %+v", got, want)
	}
}

// wantAlbum checks the store holds the album as the file now reads.
func (l *v1Lib) wantAlbum(artist string) {
	l.t.Helper()
	tr := &l.album.Tracks[0]
	if l.album.Title != v1Album || l.album.Year != 2001 || tr.Title != v1Title || tr.TrackNo != v1Track ||
		!slices.Equal(tr.Artists, []string{artist}) {
		l.t.Errorf("album %q (%d), track %q #%d by %q", l.album.Title, l.album.Year, tr.Title, tr.TrackNo, tr.Artists)
	}
	l.wantGenres(v1Rock)
}

// wantGenres checks the library gives the album genres.
func (l *v1Lib) wantGenres(genres ...string) {
	l.t.Helper()
	if got := l.scanner.genres.Of(l.album.ID); !slices.Equal(got, genres) {
		l.t.Errorf("genres = %q, want %q", got, genres)
	}
}

func TestEditGivesAnID3v1OnlyMP3AModernTag(t *testing.T) {
	t.Parallel()
	l := newV1Lib(t)
	tags, _, err := l.scanner.AlbumTags(t.Context(), l.album.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := tags[0].Fields; !maps.EqualFunc(got, v1Fields(), slices.Equal) {
		t.Errorf("editor = %q, want %q", got, v1Fields())
	}
	before := reread(t, l.path)

	const newArtist = "New Artist"
	l.setArtist(newArtist)
	l.wantTags(newArtist)
	l.wantAlbum(newArtist)
	if got := reread(t, l.path); *got.Digest != *before.Digest {
		t.Error("the audio changed")
	}
	wantStats(t, l.scan(Full), &Stats{Seen: 1, Read: 1, Updated: 1})
	l.album = l.albumDetail()
	l.wantAlbum(newArtist)

	// Undo is the edit back, to a file that has an ID3v2 tag now.
	l.setArtist(v1Artist)
	l.wantTags(v1Artist)
	l.wantAlbum(v1Artist)
}

func TestAGenreTheTrailerCantNameClearsItsByte(t *testing.T) {
	t.Parallel()
	l := newV1Lib(t)
	l.wantGenres(v1Rock)

	// Not one of the 192 genres a trailer's byte can name.
	const vaporwave = "Vaporwave"
	l.set(FieldGenres, vaporwave)
	l.wantFields(map[Field][]string{FieldGenres: {vaporwave}}, noGenre)
	l.wantGenres(vaporwave)

	// One it can, in another case, names it again.
	const shouted = "ROCK"
	l.set(FieldGenres, shouted)
	l.wantFields(map[Field][]string{FieldGenres: {shouted}}, v1Genre)
}
