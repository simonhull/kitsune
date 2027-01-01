/** What Choose cover says: the menu's item, the picker, the confirm and the toast. Pure. */

import { fitBytes, fitted, keepable, type CoverUpload } from './size.ts';
import type { AlbumCover, CoverFrom, CoverSize, CoverWhy, CoverWrite } from './types.ts';

const n = (count: number): string => count.toLocaleString('en-US');
const plural = (count: number, one: string, many: string): string =>
	`${n(count)} ${count === 1 ? one : many}`;
const songs = (count: number): string => plural(count, 'song', 'songs');

/** The item's line while the menu looks, and when it couldn't. */
export const lookingNote = 'LOOKING AT ITS SONGS…';
export const unreadNote = 'COULDN’T LOOK AT ITS SONGS · TRY AGAIN';

/** The item's line: "INTO ITS 12 SONGS · UNDO PUTS THE OLD ONES BACK". */
export function menuNote({ songs: count }: Pick<AlbumCover, 'songs'>): string {
	return `INTO ITS ${plural(count, 'SONG', 'SONGS')} · UNDO PUTS THE OLD ONES BACK`;
}

/** Why no cover can be written, under the dimmed item. */
export function whyWords(why: CoverWhy): string {
	switch (why) {
		case 'tagWritesOff':
			return 'Writing to the library is off in Server › Settings.';
		case 'noSongs':
			return 'It has no songs left to write a cover into.';
	}
}

const fromWords: Record<CoverFrom, string> = {
	songs: 'IN THE SONGS',
	folder: 'FROM THE FOLDER',
	coverartarchive: 'FROM THE COVER ART ARCHIVE'
};

/** The current cover's caption: "IN THE SONGS · 1200 × 1200", or none. */
export function currentCaption(cover: Pick<AlbumCover, 'cover' | 'source'>): string {
	if (cover.cover === undefined) {
		return 'NONE IN THE SONGS OR THE FOLDER';
	}
	const from = cover.source === undefined ? '' : fromWords[cover.source];
	const size = `${n(cover.cover.width)} × ${n(cover.cover.height)}`;
	return from === '' ? size : `${from} · ${size}`;
}

/** The current cover's second line: what a write does to it. */
export function currentNote(cover: Pick<AlbumCover, 'source'>): string {
	switch (cover.source) {
		case 'songs':
			return 'UNDO PUTS IT BACK';
		case 'folder':
			return 'THE SONGS’ OWN COVER WINS OVER IT';
		case 'coverartarchive':
			return 'YOURS REPLACES IT';
		case undefined:
			return 'KITSUNE DRAWS THIS ONE UNTIL THEN';
	}
}

/** The upload tile's caption. */
export const uploadCaption = 'JPEG, PNG OR WEBP · UP TO 32 MB';
export const uploadWords = 'Upload an image…';
export const dropWords = 'Drop it to use it';

/** A file the server wouldn't take. */
export function refusedFileWords(why: 'type' | 'size' | 'unreadable'): string {
	switch (why) {
		case 'type':
			return 'That isn’t a JPEG, PNG or WebP image.';
		case 'size':
			return 'That image is over 32 MB.';
		case 'unreadable':
			return 'That image can’t be read.';
	}
}

/** "2.4 MB", "310 KB". */
export function bytesWords(bytes: number): string {
	if (bytes >= 1_000_000) {
		return `${(bytes / 1_000_000).toFixed(1)} MB`;
	}
	return `${n(Math.max(1, Math.round(bytes / 1000)))} KB`;
}

/** "1600 × 1000 PX · PNG · 2.4 MB". */
export function uploadLine(upload: CoverUpload): string {
	return `${n(upload.width)} × ${n(upload.height)} PX · ${formatOf(upload.type)} · ${bytesWords(upload.bytes)}`;
}

function formatOf(type: string): string {
	return type
		.replace(/^image\//, '')
		.replace('jpeg', 'jpg')
		.toUpperCase();
}

/** The confirm's sentence. */
export function confirmBody(count: number): string {
	return `Writes this cover into ${songs(count)}. Undo puts their old pictures back.`;
}

/** The confirm's button. */
export function writeButton(count: number): string {
	return `Write into ${songs(count)}`;
}

/** A size choice: its name, and what it makes and adds to each song. */
export interface SizeChoice {
	size: CoverSize;
	label: string;
	note: string;
	/** It can't be chosen, and the note says why. */
	off: boolean;
}

/** The two sizes, as the confirm offers them. */
export function sizeChoices(upload: CoverUpload, longest: number): SizeChoice[] {
	const fit = fitted(upload, longest);
	const same = fit.width === upload.width && fit.height === upload.height;
	const keep = keepable(upload);
	return [
		{
			size: 'fit',
			label: same ? 'As a JPEG' : `Fit to ${n(longest)} px`,
			note: `${n(fit.width)} × ${n(fit.height)} · JPG · ABOUT ${bytesWords(fitBytes(upload, longest))} A SONG`,
			off: false
		},
		{
			size: 'original',
			label: 'As uploaded',
			note: keep
				? `${n(upload.width)} × ${n(upload.height)} · ${formatOf(upload.type)} · ${bytesWords(upload.bytes)} A SONG`
				: 'MOST PLAYERS CAN’T SHOW A WEBP: IT IS WRITTEN AS A JPG',
			off: !keep
		}
	];
}

/** The toast while a write goes: "Writing the cover into 3 of 12 songs of". */
export function writingToast(write: Pick<CoverWrite, 'kind' | 'done' | 'total'>): string {
	if (write.kind === 'undo') {
		return `Putting the old pictures back · ${n(write.done)} of ${songs(write.total)} of`;
	}
	return `Writing the cover into ${n(write.done)} of ${songs(write.total)} of`;
}

/** What a write did, its toast's words. */
export function wroteToast(write: Pick<CoverWrite, 'written' | 'left' | 'failed'>): string {
	const missed = write.left + write.failed;
	if (write.written === 0) {
		return missed === 0
			? 'No cover was written into'
			: `${songs(missed)} couldn’t be written: nothing changed on`;
	}
	const wrote = `Wrote the cover into ${songs(write.written)}`;
	return missed === 0 ? `${wrote} of` : `${wrote} · ${songs(missed)} couldn’t be written · on`;
}

/** What an undo did. */
export function undidToast(write: Pick<CoverWrite, 'written' | 'left' | 'failed'>): string {
	const stayed = write.left + write.failed;
	if (write.written === 0) {
		return 'Every song changed since: nothing was put back on';
	}
	const back = `Put the old pictures back in ${songs(write.written)}`;
	return stayed === 0
		? `${back} of`
		: `${back} · ${songs(stayed)} changed since, and ${stayed === 1 ? 'stays' : 'stay'} · on`;
}

/** A refusal as a sentence: the server's detail with a capital and a full stop, or a fallback. */
export function problemWords(detail: string, fallback: string): string {
	if (detail === '') {
		return fallback;
	}
	const text = detail.charAt(0).toUpperCase() + detail.slice(1);
	return /[.!?]$/.test(text) ? text : `${text}.`;
}
