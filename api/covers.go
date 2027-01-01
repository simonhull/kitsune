package api

import "time"

// Choose cover: an administrator uploads an image, and Kitsune writes it as
// the front cover embedded in every song of an album, with Undo.

// Where an album's cover comes from, as [AlbumCover.Source] says.
const (
	CoverInSongs   = "songs"           // A picture embedded in its songs.
	CoverInFolder  = "folder"          // An image file in its folder.
	CoverOfArchive = "coverartarchive" // The Cover Art Archive's front.
)

// Why Choose cover can't write, as [AlbumCover.Why] says.
const (
	CoverWhyTagWritesOff = "tagWritesOff" // library.tag_writes is off.
	CoverWhyNoSongs      = "noSongs"      // The album has no song to write into.
)

// AlbumCover is what Choose cover shows of an album: its cover now, where it
// comes from, and how many songs a write would go into.
type AlbumCover struct {
	Album  string   `json:"album"`
	Cover  *Picture `json:"cover,omitzero"`
	Source string   `json:"source,omitzero"`
	Songs  int      `json:"songs"`
	Why    string   `json:"why,omitzero"`
	// Fit is the longest side, in pixels, of a cover written fitted.
	Fit int `json:"fit"`
}

// CoverImage is the picture a write writes.
type CoverImage struct {
	Hash   string `json:"hash"`
	MIME   string `json:"mime"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Bytes  int    `json:"bytes"`
}

// CoverWrite is a cover write, or an undo of one.
type CoverWrite struct {
	ID         string      `json:"id"`
	Kind       string      `json:"kind"`
	State      string      `json:"state"`
	Album      string      `json:"album"`
	Image      *CoverImage `json:"image,omitzero"`
	StartedAt  time.Time   `json:"startedAt"`
	FinishedAt *time.Time  `json:"finishedAt,omitzero"`
	By         string      `json:"by,omitzero"`
	Total      int         `json:"total"`
	Done       int         `json:"done"`
	Written    int         `json:"written"`
	Left       int         `json:"left"`
	Failed     int         `json:"failed"`
	Undoable   bool        `json:"undoable"`
	UndoOf     string      `json:"undoOf,omitzero"`
	UndoneBy   string      `json:"undoneBy,omitzero"`
}

// CoverLeft is a song a write left as it was, and why.
type CoverLeft struct {
	Track  string `json:"track,omitzero"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

// CoverWriteDetail is a write and the songs it left.
type CoverWriteDetail struct {
	Write CoverWrite  `json:"write"`
	Left  []CoverLeft `json:"left"`
}

// EventCover is a cover event: a write's progress, to administrators.
type EventCover struct {
	Write string `json:"write"`
	Album string `json:"album"`
	State string `json:"state"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}
