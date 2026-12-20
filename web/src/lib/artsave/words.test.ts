import { describe, expect, it } from 'vitest';
import { ArtSaveError, type ArtSavedFile, type ArtSaveFile, type ArtSavePlan } from './types';
import {
	confirmWords,
	folderWords,
	menuNote,
	lookedNotice,
	refusedNotice,
	refusedWords,
	replaceNote,
	savedWords,
	saveRows,
	undoneWords,
	undoRefusedWords,
	whyWords
} from './words';

const image = {
	hash: 'a'.repeat(64),
	accent: 'a',
	ground: 'g',
	width: 1,
	height: 1,
	alpha: false
};

function file(
	kind: ArtSaveFile['kind'],
	name: string,
	more: Partial<ArtSaveFile> = {}
): ArtSaveFile {
	return {
		kind,
		name,
		image,
		source: 'fanart',
		bytes: 'original',
		width: 1000,
		height: 1000,
		state: 'new',
		inTheWay: [],
		...more
	};
}

const plan = (files: ArtSaveFile[], inFolder: ArtSavePlan['inFolder'] = []): ArtSavePlan => ({
	folder: { root: 0, path: 'Low Tide Choir' },
	files,
	inFolder,
	tag: 't'
});

const choir = { album: false, id: 'a', name: 'Low Tide Choir' };
const ferry = { album: true, id: 'b', name: 'Night Ferry' };
const old = { state: 'exists', inTheWay: ['fanart.jpg'] } as const;

const artist = [
	file('thumb', 'folder.jpg'),
	file('background', 'fanart.jpg'),
	file('logo', 'clearlogo.png', { width: 800, height: 310 })
];
const album = [
	file('cover', 'cover.jpg', { source: 'coverartarchive' }),
	file('back', 'back.jpg', { source: 'coverartarchive' }),
	file('disc', 'cd1.png', { disc: 1 }),
	file('disc', 'cd2.png', { disc: 2 })
];

describe('the menu’s item', () => {
	it('counts what would be written, and what an album’s are', () => {
		expect(menuNote(plan(artist), false)).toBe('3 FILES · INTO THEIR FOLDER');
		expect(menuNote(plan(album), true)).toBe('4 FILES · COVER, BACK, 2 DISCS');
		expect(menuNote(plan([file('disc', 'discart.png')]), true)).toBe('1 FILE · THE DISC');
	});

	it('leaves what is already there out of the count, until that is all there is', () => {
		const there = file('background', 'fanart.jpg', { ...old, inTheWay: ['fanart.jpg'] });
		expect(menuNote(plan([file('thumb', 'folder.jpg'), there]), false)).toBe(
			'1 FILE · INTO THEIR FOLDER'
		);
		expect(menuNote(plan([there]), false)).toBe('1 ALREADY THERE · REPLACE OR KEEP');
	});

	it('says why nothing can be saved', () => {
		expect(whyWords('tagWritesOff', choir)).toBe(
			'Writing to the library is off in Server › Settings.'
		);
		expect(whyWords('noFolder', choir)).toBe(
			'Low Tide Choir has no folder of its own: their albums sit with other artists’.'
		);
		expect(whyWords('noFolder', ferry)).toContain('Night Ferry has no folder of its own');
		expect(whyWords('nothing', choir)).toBe('Everything here already comes from their folder.');
		expect(whyWords('folderUnavailable', ferry)).toBe('Its folder can’t be read now.');
	});
});

describe('the confirm', () => {
	it('asks by how many are ticked', () => {
		const words = (n: number): string =>
			confirmWords(choir, plan(artist), n, { phone: false, coverInFiles: false }).title;
		expect(words(3)).toBe('Save 3 files to their folder?');
		expect(words(1)).toBe('Save 1 file to their folder?');
		expect(words(0)).toBe('Save to their folder?');
	});

	it('says what an album’s files mean for its cover, its discs and what is there already', () => {
		const body = (p: ArtSavePlan, coverInFiles: boolean): string =>
			confirmWords(ferry, p, 1, { phone: false, coverInFiles }).body;
		expect(body(plan(album), false)).toBe(
			'Named as Kodi and Jellyfin read them, discs as cd1.png and cd2.png. With cover.jpg there, the cover comes from your files.'
		);
		const one = plan([file('disc', 'discart.png')], [{ kind: 'back', name: 'back.jpg' }]);
		expect(body(one, true)).toBe(
			'Named as Kodi and Jellyfin read them. The front and the back are in your files already.'
		);
		expect(body(plan([file('disc', 'discart.png')]), true)).toContain('The front is in your files');
	});

	it('names the folder under the library’s, never the library’s own', () => {
		expect(folderWords('The Halden Set/Night Ferry')).toBe('The Halden Set › Night Ferry');
		expect(folderWords('.')).toBe('The library folder itself');
	});

	it('lists the kinds in one order, what the folder gives among them', () => {
		const rows = saveRows(plan(artist, [{ kind: 'banner', name: 'banner.jpg' }]), false);
		expect(rows.map(({ title, what, note }) => [title, what, note])).toEqual([
			['folder.jpg', 'Thumb · from fanart.tv', '1000 × 1000'],
			['fanart.jpg', 'Background · from fanart.tv', '1000 × 1000'],
			['clearlogo.png', 'Logo · from fanart.tv', '800 × 310 · PNG'],
			['banner.jpg', 'Banner · it comes from this folder', 'IN THE FOLDER']
		]);
		expect(saveRows(plan(album.slice(2)), true).map(({ what }) => what)).toEqual([
			'Front · your files have one',
			'Disc 1 · from fanart.tv',
			'Disc 2 · from fanart.tv'
		]);
	});

	it('names a kind the folder gives when nothing says by which file', () => {
		expect(saveRows(plan([], [{ kind: 'disc', disc: 2 }]), false)[0]?.title).toBe('Disc 2');
	});

	it('names a pinned image by where it came from', () => {
		const what = (pinnedFrom: 'fanart' | 'upload'): string | undefined =>
			saveRows(plan([file('thumb', 'folder.jpg', { source: 'pinned', pinnedFrom })]), false)[0]
				?.what;
		expect(what('fanart')).toBe('Thumb · pinned, from fanart.tv');
		expect(what('upload')).toBe('Thumb · your upload');
	});

	it('says what Replace keeps, and why one can’t be', () => {
		expect(replaceNote(old as never, false)).toBe(
			'There now: fanart.jpg. It stays unless you replace it.'
		);
		expect(replaceNote(old as never, true)).toBe(
			'The old one stays beside it as fanart.jpg.kitsune-bak, so Undo puts it back.'
		);
		const two = { state: 'exists' as const, inTheWay: ['backdrop.jpg', 'fanart.jpg'] };
		expect(replaceNote(two, true)).toBe(
			'The old ones stay beside it as backdrop.jpg.kitsune-bak and fanart.jpg.kitsune-bak, so Undo puts them back.'
		);
		expect(replaceNote({ ...two, state: 'blocked' }, false)).toContain('can’t be replaced');
	});
});

describe('a refusal', () => {
	it('is Try again only where the same save may pass', () => {
		const busy = refusedNotice(new ArtSaveError(409, 'a scan…', { retry: true }), choir, false);
		expect(busy).toEqual({
			words:
				'A scan, an edit or a run holds the library, so nothing was written. Try again in a moment.',
			foot: 'NOTHING WAS WRITTEN',
			then: 'again'
		});
		const changed = new ArtSaveError(409, 'x', { plan: plan(artist) });
		expect(refusedNotice(changed, choir, false).then).toBe('save');
	});

	it('never claims nothing was written when no answer came', () => {
		for (const status of [0, 500, 503]) {
			const lost = refusedNotice(new ArtSaveError(status, 'x'), choir, true);
			expect(lost).toMatchObject({ foot: '', then: 'look' });
			expect(lost.words).not.toMatch(/nothing/iu);
		}
	});

	it('says only what this save did, once an earlier one’s answer was lost', () => {
		for (const refusal of [
			new ArtSaveError(409, 'x', { retry: true }),
			new ArtSaveError(409, 'x', { plan: plan(artist) }),
			new ArtSaveError(409, 'x')
		]) {
			const { words, foot } = refusedNotice(refusal, choir, true);
			expect(words).toContain('so this save wrote nothing');
			expect(words).not.toContain('nothing was written');
			expect(foot).toBe('');
		}
	});

	it('says the earlier save may have written them, over the folder looked at again', () => {
		expect(lookedNotice(plan(artist), choir).words).toBe(
			'The earlier save may have written its files. This is what a save would write now.'
		);
		expect(lookedNotice({ ...plan([]), why: 'nothing' }, choir).words).toBe(
			'The earlier save may have written its files. Everything here already comes from their folder.'
		);
	});

	it('says itself in a toast once the confirm has gone', () => {
		const words = (refusal: ArtSaveError, unsure = false): string =>
			refusedWords(refusal, choir, unsure);
		expect(words(new ArtSaveError(409, 'x', { retry: true }))).toBe(
			'Nothing was saved to Low Tide Choir’s folder · a scan, an edit or a run holds the library'
		);
		expect(words(new ArtSaveError(409, 'x', { plan: plan(artist) }))).toBe(
			'Nothing was saved to Low Tide Choir’s folder · it changed since'
		);
		expect(words(new ArtSaveError(0, ''))).toBe(
			'Kitsune can’t say whether Low Tide Choir’s artwork was saved'
		);
		expect(words(new ArtSaveError(409, ''), true)).toBe(
			'The last save wrote nothing to Low Tide Choir’s folder'
		);
	});

	it('gives the server’s words for any other', () => {
		expect(
			refusedNotice(new ArtSaveError(409, 'its folder can’t be read now'), choir, false).words
		).toBe('Its folder can’t be read now, so nothing was written.');
	});
});

const wrote = (name: string, more: Partial<ArtSavedFile> = {}): ArtSavedFile => ({
	kind: 'thumb',
	name,
	written: true,
	...more
});
const saved = (...files: ArtSavedFile[]) => ({ id: 's', folder: { root: 0, path: 'x' }, files });

describe('the toasts', () => {
	it('say what was written, and what it replaced', () => {
		const three = saved(
			wrote('folder.jpg'),
			wrote('fanart.jpg', { keptAs: ['fanart.jpg.kitsune-bak'] }),
			wrote('clearlogo.png')
		);
		expect(savedWords(three, choir, false)).toBe(
			'Saved 3 files to Low Tide Choir’s folder · replaced fanart.jpg'
		);
		expect(savedWords(three, choir, true)).toBe('Saved 3 files · replaced fanart.jpg');
		expect(savedWords(saved(wrote('discart.png')), ferry, true)).toBe(
			'Saved 1 file to Night Ferry’s folder'
		);
	});

	it('say what a partial save left, and why', () => {
		const left = wrote('clearlogo.png', { written: false, reason: 'failed' });
		expect(savedWords(saved(wrote('folder.jpg'), wrote('fanart.jpg'), left), choir, false)).toBe(
			'Saved 2 of 3 files · clearlogo.png couldn’t be written'
		);
		expect(savedWords(saved(left), choir, false)).toBe(
			'Nothing was saved · clearlogo.png couldn’t be written'
		);
		expect(savedWords(saved(wrote('fanart.jpg', { reason: 'sourceFailed' })), choir, false)).toBe(
			'Saved 1 file to Low Tide Choir’s folder · fanart.jpg is Kitsune’s own copy'
		);
	});

	it('say what an undo took out, and what is back', () => {
		const out = (name: string, restored?: string[]) => ({
			kind: 'thumb' as const,
			name,
			undone: true,
			...(restored === undefined ? {} : { restored })
		});
		const plain = { files: [out('a'), out('b'), out('c')] };
		expect(undoneWords(plain, choir, false)).toBe(
			'Took the 3 files back out of Low Tide Choir’s folder'
		);
		expect(undoneWords(plain, choir, true)).toBe('Took the 3 files back out');
		const back = { files: [out('a'), out('fanart.jpg', ['fanart.jpg']), out('c')] };
		expect(undoneWords(back, choir, false)).toBe(
			'Took the 3 files back out · the old fanart.jpg is back'
		);
		expect(undoneWords(back, choir, true)).toBe('Took them back out · the old fanart.jpg is back');
	});

	it('say what an undo left, and count nothing the save never wrote', () => {
		const files = [
			{ kind: 'thumb' as const, name: 'folder.jpg', undone: true },
			{
				kind: 'background' as const,
				name: 'fanart.jpg',
				undone: false,
				reason: 'changed' as const
			},
			{
				kind: 'logo' as const,
				name: 'clearlogo.png',
				undone: false,
				reason: 'notWritten' as const
			}
		];
		expect(undoneWords({ files }, choir, false)).toBe(
			'Took 1 of 2 files back out · fanart.jpg changed since, so it stays'
		);
		expect(undoneWords({ files: files.slice(1) }, choir, false)).toBe(
			'Nothing was taken out · fanart.jpg changed since, so it stays'
		);
		const aside = { ...files[0], kind: 'thumb' as const, name: 'folder.jpg', undone: true };
		expect(undoneWords({ files: [{ ...aside, reason: 'taken' }] }, choir, false)).toBe(
			'Took the file back out · the old folder.jpg couldn’t come back'
		);
	});

	it('say why an undo didn’t happen', () => {
		expect(undoRefusedWords(new ArtSaveError(409, 'busy', { retry: true }))).toContain('A scan');
		expect(undoRefusedWords(new ArtSaveError(409, 'that save is undone already'))).toBe(
			'That save is undone already'
		);
	});
});
