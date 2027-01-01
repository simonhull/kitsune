import type { Picture } from '#lib/library/source.ts';

/** Where the cover an album shows comes from. */
export type CoverFrom = 'songs' | 'folder' | 'coverartarchive';

/** Why no cover can be written now. */
export type CoverWhy = 'tagWritesOff' | 'noSongs';

/** How an upload is written: fitted to 1200 px as a JPEG, or the bytes as sent. */
export type CoverSize = 'fit' | 'original';

/** `GET /admin/albums/{id}/cover`: what the album shows, and what a write would touch. */
export interface AlbumCover {
	album: string;
	cover?: Picture;
	source?: CoverFrom;
	/** The live songs a write would touch. */
	songs: number;
	why?: CoverWhy;
	/** The long side Fit makes. */
	fit: number;
}

/** The image a write puts in the songs. */
export interface CoverImage {
	hash: string;
	mime: string;
	width: number;
	height: number;
	bytes: number;
}

/** Why a song was left: the ReplayGain run's reasons, as the server spells them. */
export type CoverLeftReason =
	'changed' | 'unwritable' | 'trashed' | 'missing' | 'retagged' | 'interrupted' | 'failed';

/** A write, or its undo. */
export interface CoverWrite {
	id: string;
	kind: 'write' | 'undo';
	state: 'running' | 'done' | 'stopped' | 'undone';
	album: string;
	/** A write's image; an undo has none. */
	image?: CoverImage;
	startedAt: string;
	finishedAt?: string;
	by?: string;
	total: number;
	done: number;
	written: number;
	left: number;
	failed: number;
	undoable: boolean;
	undoOf?: string;
	undoneBy?: string;
}

export interface CoverLeft {
	track?: string;
	title: string;
	reason: CoverLeftReason;
}

/** `GET /admin/artwork/covers/{id}`. */
export interface CoverWriteDetail {
	write: CoverWrite;
	left: CoverLeft[];
}

/** The `cover` event: a write's progress, to administrators. */
export interface CoverEvent {
	write: string;
	album: string;
	state: CoverWrite['state'];
	done: number;
	total: number;
}

/** A refusal: the server's words, and whether it passes. */
export class CoverError extends Error {
	override name = 'CoverError';
	/** 0 when no answer came. */
	readonly status: number;
	readonly detail: string;
	/** The server said when to try again: the library is busy, or a folder looks down. */
	readonly retry: boolean;

	constructor(status: number, detail: string, retry = false) {
		super(detail === '' ? `cover: the server answered ${String(status)}` : detail);
		this.status = status;
		this.detail = detail;
		this.retry = retry;
	}
}

/** Choose cover's routes, for administrators. Each rejects with a {@link CoverError}. */
export interface CoverSource {
	cover(album: string): Promise<AlbumCover>;
	/** Writes the image into every song of the album: the write, started. */
	write(album: string, image: Blob, size: CoverSize): Promise<CoverWrite>;
	detail(id: string): Promise<CoverWriteDetail>;
	undo(id: string): Promise<CoverWrite>;
	/** Only the fixtures: hears each write's progress on their own clock. Returns what stops it. */
	listen?(heard: (event: CoverEvent) => void): () => void;
	/** Only the fixtures: hears which albums a write changed, as `library` events say. */
	changed?(heard: (albums: string[]) => void): () => void;
}
