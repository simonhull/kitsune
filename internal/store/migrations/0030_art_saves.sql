-- Save artwork to folder (plan 072, Phase 6): an administrator writes the
-- images an artist or an album shows into its folder, as Kodi and Jellyfin name
-- them, one artist or album at a time. Every file is journaled before it is
-- written, so a server stopped midway is settled at the next start, and a save
-- can be undone. Nothing here is a value derived in Go: both tables start
-- empty, on a new database and an old.
--
-- art_saves is one save. subject says whether it was an artist's or an
-- album's, subject_ulid which; artist_id or album_id is its row while it lasts
-- (set null when it goes, so a journal outlives what it saved). root and dir
-- are the folder written into: the root as configured, dir relative to it. A
-- save is 'running' until it is 'done', 'undoing' while an undo goes, and
-- 'undone' once it ended. by_user is the administrator, kept while their
-- account is.
--
-- art_save_files is the journal: one row per file a save means to write. A row
-- is 'planned' before anything is touched, then 'written' (with the file's
-- size and mtime after) or 'skipped' with a reason; 'undone' once an undo took
-- it out again, else it keeps 'written' with the undo's reason. name is the
-- file's name in dir; kind and disc the image (disc 0 for every disc); hash the
-- image the subject showed, and sum the SHA-256 of the bytes written, which is
-- hash itself for a source's original and a rendition's own for a copy
-- (bytes). asides is a JSON array of the names in the folder that a Replace
-- moved to "<name>.kitsune-bak" first, which an undo moves back. was is the
-- source's row (an artist_images or album_images row: source, remote_id,
-- credit) the folder's file took the place of, as JSON, or NULL, which an undo
-- puts back while its artwork is still kept. Saves past the last 50, older
-- than 90 days, go with their rows.

CREATE TABLE art_saves (
	id           INTEGER PRIMARY KEY,
	ulid         TEXT    NOT NULL UNIQUE CHECK (length(ulid) = 26),
	subject      TEXT    NOT NULL CHECK (subject IN ('artist', 'album')),
	subject_ulid TEXT    NOT NULL,
	artist_id    INTEGER REFERENCES artists (id) ON DELETE SET NULL,
	album_id     INTEGER REFERENCES albums (id) ON DELETE SET NULL,
	root         TEXT    NOT NULL,
	dir          TEXT    NOT NULL,
	by_user      INTEGER REFERENCES users (id) ON DELETE SET NULL,
	started_at   INTEGER NOT NULL,
	finished_at  INTEGER,
	state        TEXT    NOT NULL CHECK (state IN ('running', 'done', 'undoing', 'undone')),
	CHECK (artist_id IS NULL OR subject = 'artist'),
	CHECK (album_id IS NULL OR subject = 'album')
) STRICT;

CREATE INDEX art_saves_unfinished ON art_saves (state) WHERE state IN ('running', 'undoing');

CREATE TABLE art_save_files (
	id          INTEGER PRIMARY KEY,
	save_id     INTEGER NOT NULL REFERENCES art_saves (id) ON DELETE CASCADE,
	ord         INTEGER NOT NULL,
	kind        TEXT    NOT NULL CHECK (kind IN ('thumb', 'background', 'logo', 'banner', 'cover', 'back', 'disc')),
	disc        INTEGER NOT NULL DEFAULT 0 CHECK (disc >= 0),
	name        TEXT    NOT NULL,
	hash        BLOB    NOT NULL CHECK (length(hash) = 32),
	bytes       TEXT    NOT NULL CHECK (bytes IN ('original', 'rendition')),
	sum         BLOB    NOT NULL CHECK (length(sum) = 32),
	size        INTEGER NOT NULL,
	mtime       INTEGER,
	asides      TEXT    NOT NULL DEFAULT '[]' CHECK (json_valid(asides)),
	was         TEXT    CHECK (was IS NULL OR json_valid(was)),
	state       TEXT    NOT NULL CHECK (state IN ('planned', 'written', 'skipped', 'undone')),
	reason      TEXT,
	undo_reason TEXT,
	CHECK (kind = 'disc' OR disc = 0),
	UNIQUE (save_id, ord)
) STRICT;
