-- Save artwork to folder: see migrations/0030_art_saves.sql.

-- name: GetSaveArtist :one
-- An artist by its public ID, for a save.
SELECT id, ulid, match_key, mbid FROM artists WHERE ulid = ?;

-- name: GetSaveAlbum :one
-- An album by its public ID, for a save, with the MBIDs its sources are asked
-- by and whether it has a live track.
SELECT al.id, al.ulid, al.mbid, al.release_group_mbid,
    CAST(EXISTS (SELECT 1 FROM tracks t WHERE t.album_id = al.id AND t.missing_since IS NULL) AS INTEGER) AS live
FROM albums al WHERE al.ulid = ?;

-- name: ListSaveArtistImages :many
-- What an artist holds of each kind: its artist_images rows ('row'), from the
-- folders and the sources, and its pins ('pin'), which lie over them.
SELECT 'row' AS layer, ai.kind, ai.source, ai.remote_id, ai.credit, ai.file_path,
    w.hash, w.width, w.height, w.accent, w.ground, w.alpha
FROM artist_images ai
JOIN artwork w ON w.hash = ai.artwork_hash
WHERE ai.artist_id = sqlc.arg(artist_id)
UNION ALL
SELECT 'pin' AS layer, p.kind, p.source, p.remote_id, p.credit, NULL AS file_path,
    w.hash, w.width, w.height, w.accent, w.ground, w.alpha
FROM artist_pins p
JOIN artwork w ON w.hash = p.artwork_hash
WHERE p.artist_id = sqlc.arg(artist_id);

-- name: ListSaveAlbumImages :many
-- What an album holds: its extras, and the Cover Art Archive's front while it
-- is the album's cover.
SELECT ai.kind, ai.disc, ai.source, ai.remote_id, ai.credit, ai.file_path,
    w.hash, w.width, w.height, w.accent, w.ground, w.alpha
FROM album_images ai
JOIN albums al ON al.id = ai.album_id
JOIN artwork w ON w.hash = ai.artwork_hash
WHERE ai.album_id = ? AND (ai.kind <> 'cover' OR al.artwork_hash = ai.artwork_hash)
ORDER BY ai.kind, ai.disc;

-- name: CreateArtSave :one
INSERT INTO art_saves (ulid, subject, subject_ulid, artist_id, album_id, root, dir, by_user, started_at, state)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'running')
RETURNING id;

-- name: PlanArtSaveFile :one
INSERT INTO art_save_files (save_id, ord, kind, disc, name, hash, bytes, sum, size, asides, was, state)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'planned')
RETURNING id;

-- name: SettleArtSaveFile :exec
UPDATE art_save_files SET state = ?, reason = ?, size = ?, mtime = ? WHERE id = ?;

-- name: SettleArtUndo :exec
UPDATE art_save_files SET state = ?, undo_reason = ? WHERE id = ?;

-- name: SetArtSaveState :exec
UPDATE art_saves SET state = ?, finished_at = ? WHERE id = ?;

-- name: GetArtSave :one
SELECT id, ulid, subject, subject_ulid, artist_id, album_id, root, dir, started_at, finished_at, state
FROM art_saves WHERE ulid = ?;

-- name: ListUnfinishedArtSaves :many
-- Saves and undos a stopped server left midway.
SELECT id, ulid, subject, subject_ulid, artist_id, album_id, root, dir, started_at, finished_at, state
FROM art_saves WHERE state IN ('running', 'undoing') ORDER BY id;

-- name: ListArtSaveFiles :many
SELECT id, ord, kind, disc, name, hash, bytes, sum, size, mtime, asides, was, state, reason, undo_reason
FROM art_save_files WHERE save_id = ? ORDER BY ord;

-- name: PruneArtSaves :execrows
-- Saves past the last kept, and older than the cutoff, go with their journals.
DELETE FROM art_saves
WHERE art_saves.state IN ('done', 'undone') AND art_saves.started_at < sqlc.arg(cutoff)
  AND id NOT IN (SELECT k.id FROM art_saves k ORDER BY k.id DESC LIMIT sqlc.arg(keep));

-- name: PutBackArtistImage :execrows
-- A source's image an undone save's file took the place of, back while the
-- kind holds nothing else and its artwork is still kept.
INSERT INTO artist_images (artist_id, kind, artwork_hash, source, remote_id, credit, found_at)
SELECT sqlc.arg(artist_id), sqlc.arg(kind), w.hash, sqlc.arg(source), sqlc.narg(remote_id), sqlc.narg(credit), sqlc.arg(found_at)
FROM artwork w WHERE w.hash = sqlc.arg(hash)
ON CONFLICT (artist_id, kind) DO NOTHING;

-- name: PutBackAlbumImage :execrows
-- As PutBackArtistImage, for an album's extra; the Cover Art Archive's front
-- only while it is still the album's cover.
INSERT INTO album_images (album_id, kind, disc, artwork_hash, source, remote_id, credit, found_at)
SELECT al.id, sqlc.arg(kind), sqlc.arg(disc), w.hash, sqlc.arg(source), sqlc.narg(remote_id), sqlc.narg(credit), sqlc.arg(found_at)
FROM albums al JOIN artwork w ON w.hash = sqlc.arg(hash)
WHERE al.id = sqlc.arg(album_id) AND (sqlc.arg(kind) <> 'cover' OR al.artwork_hash = w.hash)
ON CONFLICT (album_id, kind, disc) DO NOTHING;

-- name: DeleteArchiveCoverFor :execrows
-- The Cover Art Archive's front goes once the album's cover, hash, comes from
-- its files: a saved cover.jpg the same image leaves the album's cover as it
-- was, so albums_cover_from_files doesn't take it.
DELETE FROM album_images
WHERE album_images.album_id = sqlc.arg(album_id) AND album_images.kind = 'cover'
  AND EXISTS (SELECT 1 FROM albums al WHERE al.id = album_images.album_id AND al.artwork_hash = sqlc.arg(hash));
