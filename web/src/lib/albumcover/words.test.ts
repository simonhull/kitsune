import { describe, expect, it } from 'vitest';
import {
	bytesWords,
	confirmBody,
	currentCaption,
	menuNote,
	problemWords,
	sizeChoices,
	undidToast,
	uploadLine,
	whyWords,
	writeButton,
	writingToast,
	wroteToast
} from './words.ts';

const picture = {
	hash: 'h',
	accent: '#000',
	ground: '#000',
	width: 1200,
	height: 1200,
	alpha: false
};
const png = { width: 1600, height: 1000, bytes: 2_400_000, type: 'image/png', fitBytes: 270_000 };

describe('the menu', () => {
	it('says how many songs the cover goes into', () => {
		expect(menuNote({ songs: 12 })).toBe('INTO ITS 12 SONGS · UNDO PUTS THE OLD ONES BACK');
		expect(menuNote({ songs: 1 })).toBe('INTO ITS 1 SONG · UNDO PUTS THE OLD ONES BACK');
	});

	it('says why nothing can be written', () => {
		expect(whyWords('tagWritesOff')).toBe('Writing to the library is off in Server › Settings.');
		expect(whyWords('noSongs')).toBe('It has no songs left to write a cover into.');
	});
});

describe('the picker', () => {
	it('says where the cover comes from and its size', () => {
		expect(currentCaption({ cover: picture, source: 'songs' })).toBe(
			'IN THE SONGS · 1,200 × 1,200'
		);
		expect(currentCaption({ cover: picture, source: 'folder' })).toBe(
			'FROM THE FOLDER · 1,200 × 1,200'
		);
		expect(currentCaption({ cover: picture, source: 'coverartarchive' })).toBe(
			'FROM THE COVER ART ARCHIVE · 1,200 × 1,200'
		);
		expect(currentCaption({})).toBe('NONE IN THE SONGS OR THE FOLDER');
	});
});

describe('the confirm', () => {
	it('says what it writes and that Undo puts the old pictures back', () => {
		expect(confirmBody(12)).toBe(
			'Writes this cover into 12 songs. Undo puts their old pictures back.'
		);
		expect(writeButton(1)).toBe('Write into 1 song');
		expect(uploadLine(png)).toBe('1,600 × 1,000 PX · PNG · 2.4 MB');
		expect(uploadLine({ ...png, type: 'image/jpeg', bytes: 310_400 })).toBe(
			'1,600 × 1,000 PX · JPG · 310 KB'
		);
	});

	it('offers Fit and As uploaded with what each adds to a song', () => {
		const [fit, kept] = sizeChoices(png, 1200);
		expect(fit).toEqual({
			size: 'fit',
			label: 'Fit to 1,200 px',
			note: '1,200 × 750 · JPG · ABOUT 270 KB A SONG',
			off: false
		});
		expect(kept).toEqual({
			size: 'original',
			label: 'As uploaded',
			note: '1,600 × 1,000 · PNG · 2.4 MB A SONG',
			off: false
		});
	});

	it('calls Fit of a small image what it is, and keeps a WebP from As uploaded', () => {
		const webp = { width: 600, height: 600, bytes: 40_000, type: 'image/webp', fitBytes: 52_000 };
		const [fit, kept] = sizeChoices(webp, 1200);
		expect(fit?.label).toBe('As a JPEG');
		expect(kept?.off).toBe(true);
		expect(kept?.note).toBe('MOST PLAYERS CAN’T SHOW A WEBP: IT IS WRITTEN AS A JPG');
	});

	it('words bytes as a person reads them', () => {
		expect(bytesWords(999)).toBe('1 KB');
		expect(bytesWords(1_000_000)).toBe('1.0 MB');
		expect(bytesWords(12)).toBe('1 KB');
	});
});

describe('the toast', () => {
	it('counts the songs as the write goes', () => {
		expect(writingToast({ kind: 'write', done: 3, total: 12 })).toBe(
			'Writing the cover into 3 of 12 songs of'
		);
		expect(writingToast({ kind: 'undo', done: 0, total: 1 })).toBe(
			'Putting the old pictures back · 0 of 1 song of'
		);
	});

	it('says what a write did, and how many songs couldn’t be written', () => {
		expect(wroteToast({ written: 12, left: 0, failed: 0 })).toBe(
			'Wrote the cover into 12 songs of'
		);
		expect(wroteToast({ written: 10, left: 1, failed: 1 })).toBe(
			'Wrote the cover into 10 songs · 2 songs couldn’t be written · on'
		);
		expect(wroteToast({ written: 0, left: 1, failed: 0 })).toBe(
			'1 song couldn’t be written: nothing changed on'
		);
		expect(wroteToast({ written: 0, left: 0, failed: 0 })).toBe('No cover was written into');
	});

	it('says what an undo put back, and what stays', () => {
		expect(undidToast({ written: 12, left: 0, failed: 0 })).toBe(
			'Put the old pictures back in 12 songs of'
		);
		expect(undidToast({ written: 11, left: 1, failed: 0 })).toBe(
			'Put the old pictures back in 11 songs · 1 song changed since, and stays · on'
		);
		expect(undidToast({ written: 0, left: 2, failed: 0 })).toBe(
			'Every song changed since: nothing was put back on'
		);
	});

	it('gives the server’s refusal as a sentence', () => {
		expect(problemWords('tag writes are off', 'x')).toBe('Tag writes are off.');
		expect(problemWords('', 'Try again.')).toBe('Try again.');
	});
});
