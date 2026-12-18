package api

// ArtSavePlan is the response to GET /admin/artists/{id}/save and GET
// /admin/albums/{id}/save: what saving the art to the folder would write now.
type ArtSavePlan struct {
	Folder   *ArtSaveFolder `json:"folder,omitzero"`
	Why      string         `json:"why,omitzero"`
	Files    []ArtSaveFile  `json:"files"`
	InFolder []ArtInFolder  `json:"inFolder"`
	Tag      string         `json:"tag"`
}

// ArtSaveFolder is a folder by its root's index in library.roots and its path
// under the root, "." for the root itself.
type ArtSaveFolder struct {
	Root int    `json:"root"`
	Path string `json:"path"`
}

// ArtSaveFile is one file a save would write.
type ArtSaveFile struct {
	Kind       string   `json:"kind"`
	Disc       int      `json:"disc,omitzero"`
	Name       string   `json:"name"`
	Image      Picture  `json:"image"`
	Source     string   `json:"source"`
	PinnedFrom string   `json:"pinnedFrom,omitzero"`
	Credit     *Credit  `json:"credit,omitzero"`
	Bytes      string   `json:"bytes"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	State      string   `json:"state"`
	InTheWay   []string `json:"inTheWay"`
}

// ArtInFolder is a kind the folder gives already.
type ArtInFolder struct {
	Kind string `json:"kind"`
	Disc int    `json:"disc,omitzero"`
	Name string `json:"name,omitzero"`
}

// ArtSaveRequest is the body of POST /admin/artists/{id}/save and POST
// /admin/albums/{id}/save.
type ArtSaveRequest struct {
	Files   []string `json:"files"`
	Replace []string `json:"replace,omitzero"`
	Tag     string   `json:"tag"`
}

// ArtSaved is what a save did.
type ArtSaved struct {
	ID     string         `json:"id,omitzero"`
	Folder ArtSaveFolder  `json:"folder"`
	Files  []ArtSavedFile `json:"files"`
}

// ArtSavedFile is one file a save wrote, or left with a reason.
type ArtSavedFile struct {
	Kind    string   `json:"kind"`
	Disc    int      `json:"disc,omitzero"`
	Name    string   `json:"name"`
	Written bool     `json:"written"`
	Bytes   string   `json:"bytes,omitzero"`
	Reason  string   `json:"reason,omitzero"`
	KeptAs  []string `json:"keptAs,omitzero"`
}

// ArtSaveChangedProblem is a save refused because what it would write changed
// since its confirm: Plan is what it would write now.
type ArtSaveChangedProblem struct {
	Problem `json:",embed"`

	Plan ArtSavePlan `json:"plan"`
}

// ArtUndone is the response to POST /admin/artwork/saves/{id}/undo.
type ArtUndone struct {
	Files []ArtUndoneFile `json:"files"`
}

// ArtUndoneFile is one file of a save, taken away or left with a reason.
type ArtUndoneFile struct {
	Kind     string   `json:"kind"`
	Disc     int      `json:"disc,omitzero"`
	Name     string   `json:"name"`
	Undone   bool     `json:"undone"`
	Reason   string   `json:"reason,omitzero"`
	Restored []string `json:"restored,omitzero"`
}
