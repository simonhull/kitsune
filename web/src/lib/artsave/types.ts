/** Save artwork to folder's types, by the contract's names: see `api/openapi.yaml`. */

import type { Credit, Picture } from '#lib/library/source.ts';

export type ArtSaveKind = 'thumb' | 'background' | 'logo' | 'banner' | 'cover' | 'back' | 'disc';

/** Whose art is saved: an artist's, or an album's. */
export interface ArtSaveSubject {
	album: boolean;
	id: string;
	name: string;
}

/** A folder, by its root's index in `library.roots` and its path under it (`.` for the root). */
export interface ArtSaveFolder {
	root: number;
	path: string;
}

/** What stops a save. */
export type ArtSaveWhy = 'tagWritesOff' | 'noFolder' | 'folderUnavailable' | 'nothing';

/** One file a save would write. */
export interface ArtSaveFile {
	kind: ArtSaveKind;
	/** Disc art's disc; absent for every disc. */
	disc?: number;
	name: string;
	image: Picture;
	source: 'fanart' | 'wikimedia' | 'coverartarchive' | 'pinned';
	pinnedFrom?: 'folder' | 'fanart' | 'wikimedia' | 'upload';
	credit?: Credit;
	/** The source's own file, fetched again; or Kitsune's largest of it. */
	bytes: 'original' | 'rendition';
	/** Of what would be written. */
	width: number;
	height: number;
	/** `exists`: written only when replaced; `blocked`: its `.kitsune-bak` is there already. */
	state: 'new' | 'exists' | 'blocked';
	/** Names in the folder read first as this kind, which Replace keeps aside. */
	inTheWay: string[];
}

/** A kind the folder gives already, which no save offers. */
export interface ArtInFolder {
	kind: ArtSaveKind;
	disc?: number;
	name?: string;
}

/** `GET /admin/artists/{id}/save` and `GET /admin/albums/{id}/save`. */
export interface ArtSavePlan {
	folder?: ArtSaveFolder;
	why?: ArtSaveWhy;
	files: ArtSaveFile[];
	inFolder: ArtInFolder[];
	/** The plan's validator: it goes back with the save. */
	tag: string;
}

export interface ArtSaveRequest {
	files: string[];
	replace: string[];
	tag: string;
}

/** One file of a save: written, or left with why. */
export interface ArtSavedFile {
	kind: ArtSaveKind;
	disc?: number;
	name: string;
	written: boolean;
	bytes?: 'original' | 'rendition';
	/** Why it wasn't written; `sourceFailed` on one written says the rendition was. */
	reason?: 'unavailable' | 'backupTaken' | 'taken' | 'failed' | 'sourceFailed';
	/** The `.kitsune-bak` names of what it replaced. */
	keptAs?: string[];
}

export interface ArtSaved {
	/** What Undo takes; absent when nothing was written. */
	id?: string;
	folder: ArtSaveFolder;
	files: ArtSavedFile[];
}

/** One file of an undone save: taken away, or left with why. */
export interface ArtUndoneFile {
	kind: ArtSaveKind;
	disc?: number;
	name: string;
	undone: boolean;
	/** `taken` on one taken away says what it replaced couldn't come back. */
	reason?: 'changed' | 'taken' | 'notWritten' | 'gone';
	/** The names of what it had replaced, put back. */
	restored?: string[];
}

export interface ArtUndone {
	files: ArtUndoneFile[];
}

/** A refusal: the server's words, the plan as it is now when it changed, and whether it passes. */
export class ArtSaveError extends Error {
	override name = 'ArtSaveError';
	/** 0 when no answer came. */
	readonly status: number;
	readonly detail: string;
	/** The server said when to try again: the library is busy, or its folder looks down. */
	readonly retry: boolean;
	readonly plan: ArtSavePlan | undefined;

	/** Whether it can't say what was written: no answer came, or the server failed midway. */
	get unknown(): boolean {
		return this.status === 0 || this.status >= 500;
	}

	constructor(
		status: number,
		detail: string,
		{ retry = false, plan }: { retry?: boolean; plan?: ArtSavePlan | undefined } = {}
	) {
		super(detail === '' ? `art save: the server answered ${String(status)}` : detail);
		this.status = status;
		this.detail = detail;
		this.retry = retry;
		this.plan = plan;
	}
}

/** The save routes, for administrators. Each rejects with an {@link ArtSaveError}. */
export interface ArtSaveSource {
	/** What a save would write now. */
	plan(subject: ArtSaveSubject): Promise<ArtSavePlan>;
	save(subject: ArtSaveSubject, request: ArtSaveRequest): Promise<ArtSaved>;
	undo(id: string): Promise<ArtUndone>;
	/**
	 * Hears which albums a save or an undo changed, as the server's `library` events would say. Only
	 * the fixtures have it.
	 */
	changed?(heard: (albums: string[]) => void): () => void;
}
