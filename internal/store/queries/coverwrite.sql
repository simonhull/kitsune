-- Choose cover: see migrations/0031_cover_writes.sql.

-- name: GetCoverAlbum :one
-- An album by its public ID, for Choose cover: its cover now, where that came
-- from (the Cover Art Archive's while its front row is the album's cover, else
-- the artwork's own source), and how many live songs it has.
SELECT al.id, al.ulid, al.name, al.artist,
    al.artwork_hash, w.width AS artwork_width, w.height AS artwork_height,
    w.accent AS artwork_accent, w.ground AS artwork_ground, w.source AS artwork_source,
    CAST(EXISTS (SELECT 1 FROM album_images ai
                 WHERE ai.album_id = al.id AND ai.kind = 'cover' AND ai.artwork_hash = al.artwork_hash)
         AS INTEGER) AS from_archive,
    CAST((SELECT count(*) FROM tracks t WHERE t.album_id = al.id AND t.missing_since IS NULL) AS INTEGER) AS songs
FROM albums al
LEFT JOIN artwork w ON w.hash = al.artwork_hash
WHERE al.ulid = ?;

-- name: ListCoverSongs :many
-- An album's live songs, in the Library's order, for a write.
SELECT t.id, t.root, t.rel_path, t.size, t.mtime
FROM tracks t
WHERE t.album_id = ? AND t.missing_since IS NULL
ORDER BY t.disc_no NULLS LAST, t.track_no NULLS LAST, t.title, t.rel_path, t.id;

-- name: CoverTrackStates :many
-- The songs a batch is about to write, or an undo to put back, as they are now.
SELECT t.id, t.root, t.rel_path, t.size, t.mtime, t.missing_since, t.trashed_at
FROM tracks t
WHERE t.id IN (sqlc.slice(ids));

-- name: CreateCoverWrite :one
INSERT INTO cover_writes (ulid, kind, album, album_id, image, mime, width, height, bytes, by_user, started_at, state, total, undo_of)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'running', ?, ?)
RETURNING id;

-- name: PlanCoverSong :one
-- Planned, or skipped at once with its reason: a song the batch leaves.
INSERT INTO cover_write_songs (write_id, track_id, ord, root, rel_path, state, reason, undoes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: PutCoverPicture :exec
INSERT INTO cover_pictures (hash, data) VALUES (?, ?) ON CONFLICT (hash) DO NOTHING;

-- name: AddCoverPrior :exec
INSERT INTO cover_write_priors (song, pos, hash, mime, description) VALUES (?, ?, ?, ?, ?);

-- name: SettleCoverSong :exec
UPDATE cover_write_songs SET state = ?, reason = ?, size_after = ?, mtime_after = ? WHERE id = ?;

-- name: SetCoverSongState :exec
UPDATE cover_write_songs SET state = ? WHERE id = ?;

-- name: CountCoverWrite :exec
UPDATE cover_writes
SET written = written + sqlc.arg(written), left_count = left_count + sqlc.arg(left_count),
    failed = failed + sqlc.arg(failed)
WHERE id = sqlc.arg(id);

-- name: FinishCoverWrite :exec
UPDATE cover_writes SET state = ?, finished_at = ? WHERE id = ?;

-- name: SetCoverWriteState :exec
UPDATE cover_writes SET state = ? WHERE id = ?;

-- name: GetCoverWrite :one
-- A write by its public ID. undoable says a file it wrote is still as it left
-- it, as far as the journal knows.
SELECT c.id, c.ulid, c.kind, c.album, c.image, c.mime, c.width, c.height, c.bytes, u.name AS by_name,
    c.started_at, c.finished_at, c.state, c.total, c.written, c.left_count, c.failed, o.ulid AS undo_of,
    CAST(COALESCE((SELECT x.ulid FROM cover_writes x WHERE x.undo_of = c.id ORDER BY x.id DESC LIMIT 1), '') AS TEXT) AS undone_by,
    EXISTS (SELECT 1 FROM cover_write_songs s WHERE s.write_id = c.id AND s.state = 'written' AND s.track_id IS NOT NULL) AS undoable
FROM cover_writes c
LEFT JOIN users u ON u.id = c.by_user
LEFT JOIN cover_writes o ON o.id = c.undo_of
WHERE c.ulid = ?;

-- name: PlannedCoverSongs :many
-- Songs a write journaled and never settled: what a server stopped midway
-- left, with the image its write wrote (NULL for an undo's).
SELECT s.id, s.write_id, s.track_id, s.ord, s.root, s.rel_path, s.undoes, c.image
FROM cover_write_songs s
JOIN cover_writes c ON c.id = s.write_id
WHERE s.state = 'planned'
ORDER BY s.id;

-- name: WrittenCoverSongs :many
-- What a write wrote and no undo put back, for its undo.
SELECT s.id, s.track_id, s.ord, s.root, s.rel_path
FROM cover_write_songs s
WHERE s.write_id = ? AND s.state = 'written'
ORDER BY s.ord, s.id;

-- name: CoverPriors :many
-- The front covers the journal rows held before their write, in their order.
SELECT p.song, p.pos, p.mime, p.description, p.hash, cp.data
FROM cover_write_priors p
JOIN cover_pictures cp ON cp.hash = p.hash
WHERE p.song IN (sqlc.slice(songs))
ORDER BY p.song, p.pos;

-- name: LeftCoverSongs :many
-- The songs a write left as they were, and why.
SELECT COALESCE(t.ulid, '') AS track_ulid, COALESCE(t.title, '') AS title, s.reason
FROM cover_write_songs s
LEFT JOIN tracks t ON t.id = s.track_id
WHERE s.write_id = ? AND s.state = 'skipped'
ORDER BY s.ord, s.id
LIMIT ?;

-- name: PruneCoverWrites :execrows
-- Writes past the last kept, and older than the cutoff, go with their journals.
DELETE FROM cover_writes
WHERE cover_writes.state <> 'running' AND cover_writes.started_at < sqlc.arg(cutoff)
  AND id NOT IN (SELECT k.id FROM cover_writes k ORDER BY k.id DESC LIMIT sqlc.arg(keep));

-- name: PruneCoverPictures :execrows
-- Pictures no prior names any more.
DELETE FROM cover_pictures
WHERE NOT EXISTS (SELECT 1 FROM cover_write_priors p WHERE p.hash = cover_pictures.hash);

-- name: StopRunningCoverWrites :execrows
-- Writes a stopped server left running: stopped.
UPDATE cover_writes SET state = 'stopped', finished_at = ? WHERE state = 'running';
