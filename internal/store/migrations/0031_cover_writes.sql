-- Choose cover: an administrator uploads an image for an album, and Kitsune
-- writes it as the front cover embedded in every song of the album, one batch
-- at a time, journaling every song before its file is written, so a server
-- stopped midway is settled at the next start, and a write can be undone.
-- Nothing here is a value derived in Go: every table starts empty, on a new
-- database and an old.
--
-- cover_writes is one write, or an undo of one (undo_of). album is the
-- album's ULID, album_id its row while it lasts (set null when it goes, so a
-- journal outlives its album). image is the SHA-256 of the picture written
-- (NULL for an undo, which writes each song's own), with its media type and
-- pixel size; its bytes are never kept, since nothing puts them back. A write
-- is 'running' until it ends 'done' or 'stopped', and 'undone' once an undo
-- has put back everything it wrote. Its counts are what it did, kept as it
-- goes; total is how many songs it set out to write. by_user is the
-- administrator, kept while their account is.
--
-- cover_write_songs is the journal: one row per song a write means to write.
-- A row is 'planned' before its file is written, then 'written' (with the
-- file's size and mtime after) or 'skipped' with a reason; 'undone' once an
-- undo put its old pictures back. ord is its place in the write; root and
-- rel_path where its file was. track_id is set null when a track is deleted
-- for good, so a purge never breaks a journal. undoes is, for an undo's row,
-- the write's row it reverses.
--
-- cover_write_priors are the front covers a song held before a write, in the
-- file's order (none: it held none), which its undo writes back: each
-- picture's media type, description and the SHA-256 of its bytes, which
-- cover_pictures holds once however many songs held it. A picture goes when no
-- prior names it. Writes past the last ten, older than 90 days, go with their
-- rows.

CREATE TABLE cover_writes (
	id          INTEGER PRIMARY KEY,
	ulid        TEXT    NOT NULL UNIQUE CHECK (length(ulid) = 26),
	kind        TEXT    NOT NULL CHECK (kind IN ('write', 'undo')),
	album       TEXT    NOT NULL,
	album_id    INTEGER REFERENCES albums (id) ON DELETE SET NULL,
	image       BLOB    CHECK (image IS NULL OR length(image) = 32),
	mime        TEXT,
	width       INTEGER,
	height      INTEGER,
	bytes       INTEGER,
	by_user     INTEGER REFERENCES users (id) ON DELETE SET NULL,
	started_at  INTEGER NOT NULL,
	finished_at INTEGER,
	state       TEXT    NOT NULL CHECK (state IN ('running', 'done', 'stopped', 'undone')),
	total       INTEGER NOT NULL DEFAULT 0,
	written     INTEGER NOT NULL DEFAULT 0,
	left_count  INTEGER NOT NULL DEFAULT 0,
	failed      INTEGER NOT NULL DEFAULT 0,
	undo_of     INTEGER REFERENCES cover_writes (id) ON DELETE SET NULL,
	CHECK ((kind = 'write') = (image IS NOT NULL))
) STRICT;

CREATE INDEX cover_writes_undo_of ON cover_writes (undo_of) WHERE undo_of IS NOT NULL;

CREATE TABLE cover_write_songs (
	id          INTEGER PRIMARY KEY,
	write_id    INTEGER NOT NULL REFERENCES cover_writes (id) ON DELETE CASCADE,
	track_id    INTEGER REFERENCES tracks (id) ON DELETE SET NULL,
	ord         INTEGER NOT NULL,
	root        TEXT    NOT NULL,
	rel_path    TEXT    NOT NULL,
	state       TEXT    NOT NULL CHECK (state IN ('planned', 'written', 'skipped', 'undone')),
	reason      TEXT,
	size_after  INTEGER,
	mtime_after INTEGER,
	undoes      INTEGER REFERENCES cover_write_songs (id) ON DELETE SET NULL
) STRICT;

CREATE INDEX cover_write_songs_write ON cover_write_songs (write_id, state);
CREATE INDEX cover_write_songs_planned ON cover_write_songs (write_id) WHERE state = 'planned';

CREATE TABLE cover_pictures (
	hash BLOB PRIMARY KEY CHECK (length(hash) = 32),
	data BLOB NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE cover_write_priors (
	song        INTEGER NOT NULL REFERENCES cover_write_songs (id) ON DELETE CASCADE,
	pos         INTEGER NOT NULL,
	hash        BLOB    NOT NULL REFERENCES cover_pictures (hash),
	mime        TEXT    NOT NULL,
	description TEXT    NOT NULL DEFAULT '',
	PRIMARY KEY (song, pos)
) STRICT, WITHOUT ROWID;

CREATE INDEX cover_write_priors_hash ON cover_write_priors (hash);
