/** What Save artwork to folder says: the menu's line, the confirm's rows, its toasts. Pure. */

import type {
	ArtInFolder,
	ArtSaved,
	ArtSavedFile,
	ArtSaveError,
	ArtSaveFile,
	ArtSaveKind,
	ArtSavePlan,
	ArtSaveSubject,
	ArtSaveWhy,
	ArtUndone,
	ArtUndoneFile
} from './types.ts';

const backup = '.kitsune-bak';

const kindNames: Record<ArtSaveKind, string> = {
	thumb: 'Thumb',
	background: 'Background',
	logo: 'Logo',
	banner: 'Banner',
	cover: 'Front',
	back: 'Back',
	disc: 'Disc'
};

/** The order the confirm lists kinds in. */
const kindOrder = Object.keys(kindNames);

const sourceNames = {
	fanart: 'from fanart.tv',
	wikimedia: 'from Commons',
	coverartarchive: 'from the Cover Art Archive',
	folder: 'from your files',
	upload: 'your upload'
} as const;

/** "1 file", "3 files". */
export function fileCount(n: number): string {
	return n === 1 ? '1 file' : `${String(n)} files`;
}

/** "a", "a and b", "a, b and c". */
function listed(words: readonly string[]): string {
	return words.length <= 1
		? (words[0] ?? '')
		: `${words.slice(0, -1).join(', ')} and ${words.at(-1) ?? ''}`;
}

/** "Disc 2", "Back". */
export function kindName({ kind, disc }: Pick<ArtInFolder, 'kind' | 'disc'>): string {
	return disc === undefined ? kindNames[kind] : `${kindNames[kind]} ${String(disc)}`;
}

/** Where a file's image comes from: "from fanart.tv", "pinned, from fanart.tv", "your upload". */
function fromWords({ source, pinnedFrom }: Pick<ArtSaveFile, 'source' | 'pinnedFrom'>): string {
	if (source !== 'pinned') {
		return sourceNames[source];
	}
	if (pinnedFrom === undefined) {
		return 'pinned';
	}
	return pinnedFrom === 'upload' ? sourceNames.upload : `pinned, ${sourceNames[pinnedFrom]}`;
}

/** The menu item's mono line: how many files, and what they are or where they go. */
export function menuNote({ files }: Pick<ArtSavePlan, 'files'>, album: boolean): string {
	const fresh = files.filter(({ state }) => state === 'new');
	if (fresh.length === 0) {
		return `${String(files.length)} ALREADY THERE · REPLACE OR KEEP`;
	}
	const count = fileCount(fresh.length).toUpperCase();
	if (!album) {
		return `${count} · INTO THEIR FOLDER`;
	}
	const discs = fresh.filter(({ kind }) => kind === 'disc').length;
	const only = fresh.length === 1 ? 'THE ' : '';
	const parts = [
		...(fresh.some(({ kind }) => kind === 'cover') ? [`${only}COVER`] : []),
		...(fresh.some(({ kind }) => kind === 'back') ? [`${only}BACK`] : []),
		...(discs === 0 ? [] : [discs === 1 ? `${only}DISC` : `${String(discs)} DISCS`])
	];
	return `${count} · ${parts.join(', ')}`;
}

export const lookingNote = 'LOOKING IN THE FOLDER…';
export const unreadNote = 'COULDN’T LOOK IN THE FOLDER · TRY AGAIN';

/** Why nothing can be saved, under the dimmed item. */
export function whyWords(why: ArtSaveWhy, { album, name }: ArtSaveSubject): string {
	switch (why) {
		case 'tagWritesOff':
			return 'Writing to the library is off in Server › Settings.';
		case 'noFolder':
			return album
				? `${name} has no folder of its own: its songs sit in more than one, or with another album’s.`
				: `${name} has no folder of its own: their albums sit with other artists’.`;
		case 'folderUnavailable':
			return `${album ? 'Its' : 'Their'} folder can’t be read now.`;
		case 'nothing':
			return `Everything here already comes from ${album ? 'its' : 'their'} folder.`;
	}
}

/** The folder, a step at a time, under a library folder that is never named. */
export function folderWords(path: string): string {
	return path === '.' ? 'The library folder itself' : path.split('/').join(' › ');
}

/** One row of the confirm. */
export interface SaveRow {
	key: string;
	/** The file's name; a kind's, when nothing says which file gives it. */
	title: string;
	kind: ArtSaveKind;
	disc: number | undefined;
	/** What it is and where it comes from. */
	what: string;
	/** In mono at the row's end: its size, or where it is already. */
	note: string;
	/** The file offered; absent for a kind the folder gives. */
	file: ArtSaveFile | undefined;
}

/**
 * The confirm's rows, in the kinds' order: what would be written among what the folder gives.
 * `coverInFiles` adds an album's own cover, which the plan leaves out because it is never offered.
 */
export function saveRows(plan: ArtSavePlan, coverInFiles: boolean): SaveRow[] {
	const offered = plan.files.map((file): SaveRow => {
		const png = file.name.endsWith('.png') ? ' · PNG' : '';
		return {
			key: file.name,
			title: file.name,
			kind: file.kind,
			disc: file.disc,
			what: `${kindName(file)} · ${fromWords(file)}`,
			note: `${String(file.width)} × ${String(file.height)}${png}`,
			file
		};
	});
	const given = plan.inFolder.map((each): SaveRow => ({
		key: `in:${each.kind}:${String(each.disc ?? 0)}`,
		title: each.name ?? kindName(each),
		kind: each.kind,
		disc: each.disc,
		what: `${kindName(each)} · it comes from this folder`,
		note: 'IN THE FOLDER',
		file: undefined
	}));
	const has = [...offered, ...given].some(({ kind }) => kind === 'cover');
	const cover: SaveRow[] =
		coverInFiles && !has
			? [
					{
						key: 'in:cover',
						title: 'Cover',
						kind: 'cover',
						disc: undefined,
						what: 'Front · your files have one',
						note: 'IN THE FILES',
						file: undefined
					}
				]
			: [];
	return [...cover, ...offered, ...given].sort(
		(a, b) => kindOrder.indexOf(a.kind) - kindOrder.indexOf(b.kind) || (a.disc ?? 0) - (b.disc ?? 0)
	);
}

/** What a file already there says under its Replace. */
export function replaceNote(
	{ state, inTheWay }: Pick<ArtSaveFile, 'state' | 'inTheWay'>,
	replacing: boolean
): string {
	const there = listed(inTheWay);
	const many = inTheWay.length > 1;
	if (state === 'blocked') {
		return `There now: ${there}. An older copy is kept beside ${many ? 'them' : 'it'} as ${backup} already, so ${many ? 'they' : 'it'} can’t be replaced.`;
	}
	if (replacing) {
		const kept = listed(inTheWay.map((name) => name + backup));
		return `The old ${many ? 'ones stay' : 'one stays'} beside it as ${kept}, so Undo puts ${many ? 'them' : 'it'} back.`;
	}
	return `There now: ${there}. ${many ? 'They stay' : 'It stays'} unless you replace ${many ? 'them' : 'it'}.`;
}

/** The confirm's kicker, question and body, for `n` files ticked. */
export function confirmWords(
	subject: ArtSaveSubject,
	plan: ArtSavePlan,
	n: number,
	{ phone, coverInFiles }: { phone: boolean; coverInFiles: boolean }
): { kicker: string; title: string; body: string } {
	const whose = subject.album ? 'its' : 'their';
	return {
		kicker: `SAVE TO FOLDER · ${subject.name.toUpperCase()}`,
		title: n === 0 ? `Save to ${whose} folder?` : `Save ${fileCount(n)} to ${whose} folder?`,
		body: subject.album ? albumBody(plan, coverInFiles) : artistBody(phone)
	};
}

function artistBody(phone: boolean): string {
	return `Named as Kodi and Jellyfin read them, so every player ${phone ? '' : 'on these folders '}shows the same art. Nothing is written over unless you say so.`;
}

function albumBody(plan: ArtSavePlan, coverInFiles: boolean): string {
	const discs = plan.files.filter(({ kind, disc }) => kind === 'disc' && disc !== undefined);
	const named = discs.length > 1 ? `, discs as ${listed(discs.map(({ name }) => name))}` : '';
	const given = [
		...(coverInFiles ? ['front'] : []),
		...(plan.inFolder.some(({ kind }) => kind === 'back') ? ['back'] : [])
	];
	const cover = plan.files.some(({ kind }) => kind === 'cover');
	const then = cover
		? ' With cover.jpg there, the cover comes from your files.'
		: given.length === 0
			? ''
			: ` ${given.length === 1 ? `The ${listed(given)} is` : 'The front and the back are'} in your files already.`;
	return `Named as Kodi and Jellyfin read them${named}.${then}`;
}

const busyWords = 'A scan, an edit or a run holds the library';

function sentence(detail: string): string {
	const trimmed = detail.replace(/\.$/u, '');
	return trimmed.charAt(0).toUpperCase() + trimmed.slice(1);
}

/** What the confirm says after a save that wasn't written, or whose answer never came. */
export interface SaveNotice {
	words: string;
	/** The mono line at the foot; "" when nothing can say what was written. */
	foot: string;
	/** What the button does next: save, the same save again, or look at the folder first. */
	then: 'save' | 'again' | 'look';
}

/**
 * A refusal, as the confirm says it. `unsure` is whether this save or one before it got no answer:
 * then nothing says that nothing was written.
 */
export function refusedNotice(
	refusal: ArtSaveError,
	subject: ArtSaveSubject,
	unsure: boolean
): SaveNotice {
	if (refusal.unknown) {
		return {
			words:
				refusal.status === 0
					? 'Kitsune couldn’t reach the server, so it can’t say what was written. Look again before saving more.'
					: 'The save failed partway, so some of its files may be written. Look again before saving more.',
			foot: '',
			then: 'look'
		};
	}
	const foot = unsure ? '' : 'NOTHING WAS WRITTEN';
	const none = unsure ? 'this save wrote nothing' : 'nothing was written';
	const { detail, plan } = refusal;
	if (plan !== undefined) {
		return {
			words: `The folder or the art changed, so ${none}. ${nowWords(plan, subject)}`,
			foot,
			then: 'save'
		};
	}
	if (refusal.retry) {
		return { words: `${busyWords}, so ${none}. Try again in a moment.`, foot, then: 'again' };
	}
	return {
		words: `${detail === '' ? 'The server refused' : sentence(detail)}, so ${none}.`,
		foot,
		then: 'again'
	};
}

/** The plan a confirm now shows in the old one's place. */
function nowWords({ why }: ArtSavePlan, subject: ArtSaveSubject): string {
	return why === undefined ? 'This is what a save would write now.' : whyWords(why, subject);
}

/** After an answer that never came, the folder looked at again. */
export function lookedNotice(plan: ArtSavePlan, subject: ArtSaveSubject): SaveNotice {
	return {
		words: `The earlier save may have written its files. ${nowWords(plan, subject)}`,
		foot: '',
		then: 'save'
	};
}

/** The folder couldn't be looked at again: there is still no saying what was written. */
export const unlookedNotice: SaveNotice = {
	words: 'The earlier save may have written its files, and the folder couldn’t be looked at.',
	foot: '',
	then: 'look'
};

/** The same refusal as a toast, for a save whose confirm has gone. */
export function refusedWords(
	{ detail, plan, retry, unknown }: ArtSaveError,
	{ name }: Pick<ArtSaveSubject, 'name'>,
	unsure: boolean
): string {
	if (unknown) {
		return `Kitsune can’t say whether ${name}’s artwork was saved`;
	}
	const none = `${unsure ? 'The last save wrote nothing' : 'Nothing was saved'} to ${name}’s folder`;
	const because =
		plan !== undefined
			? 'it changed since'
			: retry
				? busyWords.charAt(0).toLowerCase() + busyWords.slice(1)
				: detail.replace(/\.$/u, '');
	return because === '' ? none : `${none} · ${because}`;
}

const leftWords: Record<NonNullable<ArtSavedFile['reason']>, string> = {
	unavailable: '’s image couldn’t be had',
	backupTaken: ' has an older copy kept already',
	taken: ' is there already',
	failed: ' couldn’t be written',
	sourceFailed: ' is Kitsune’s own copy'
};

/** What a save did, as its toast says it. */
export function savedWords(
	saved: ArtSaved,
	{ name }: Pick<ArtSaveSubject, 'name'>,
	phone: boolean
): string {
	const written = saved.files.filter((file) => file.written);
	const left = saved.files.filter((file) => !file.written);
	const leftPart =
		left.length === 1 && left[0] !== undefined
			? `${left[0].name}${leftWords[left[0].reason ?? 'failed']}`
			: `${String(left.length)} couldn’t be written`;
	if (written.length === 0) {
		return `Nothing was saved · ${leftPart}`;
	}
	const replaced = written.flatMap(({ keptAs = [] }) =>
		keptAs.map((kept) => (kept.endsWith(backup) ? kept.slice(0, -backup.length) : kept))
	);
	const copies = written.filter(({ reason }) => reason === 'sourceFailed');
	const extra = [
		...(replaced.length === 0 ? [] : [`replaced ${listed(replaced)}`]),
		...(left.length === 0 ? [] : [leftPart]),
		...(copies.length === 0
			? []
			: [
					copies.length === 1 && copies[0] !== undefined
						? `${copies[0].name}${leftWords.sourceFailed}`
						: `${String(copies.length)} are Kitsune’s own copies`
				])
	];
	const count =
		left.length === 0
			? fileCount(written.length)
			: `${String(written.length)} of ${fileCount(saved.files.length)}`;
	const where = (phone && extra.length > 0) || left.length > 0 ? '' : ` to ${name}’s folder`;
	return [`Saved ${count}${where}`, ...extra].join(' · ');
}

const stayedWords: Record<NonNullable<ArtUndoneFile['reason']>, string> = {
	changed: ' changed since, so it stays',
	gone: ' isn’t where it was saved',
	taken: ' couldn’t come back',
	notWritten: ' was never written'
};

/** What an undo did, as its toast says it. A file the save never wrote is nothing to take back. */
export function undoneWords(
	{ files }: ArtUndone,
	{ name }: Pick<ArtSaveSubject, 'name'>,
	phone: boolean
): string {
	const wrote = files.filter(({ reason }) => reason !== 'notWritten');
	const out = wrote.filter(({ undone }) => undone);
	const stayed = wrote.filter(({ undone }) => !undone);
	const restored = out.flatMap((file) => file.restored ?? []);
	const aside = out.filter(({ reason }) => reason === 'taken');
	const extra = [
		...(restored.length === 0
			? []
			: [
					restored.length === 1
						? `the old ${listed(restored)} is back`
						: `the old ${listed(restored)} are back`
				]),
		...(aside.length === 0
			? []
			: [`the old ${listed(aside.map((file) => file.name))}${stayedWords.taken}`]),
		...(stayed.length === 0
			? []
			: [
					stayed.length === 1 && stayed[0] !== undefined
						? `${stayed[0].name}${stayedWords[stayed[0].reason ?? 'changed']}`
						: `${String(stayed.length)} stay as they are`
				])
	];
	if (out.length === 0) {
		return ['Nothing was taken out', ...extra].join(' · ');
	}
	if (stayed.length > 0) {
		return [`Took ${String(out.length)} of ${fileCount(wrote.length)} back out`, ...extra].join(
			' · '
		);
	}
	const them = out.length === 1 ? 'the file' : `the ${fileCount(out.length)}`;
	if (extra.length > 0) {
		return [`Took ${phone ? (out.length === 1 ? 'it' : 'them') : them} back out`, ...extra].join(
			' · '
		);
	}
	return `Took ${them} back out${phone ? '' : ` of ${name}’s folder`}`;
}

export const takingOutWords = 'Taking them back out…';

/** Why an undo didn't happen. */
export function undoRefusedWords({ status, detail, retry }: ArtSaveError): string {
	if (retry) {
		return detail.includes('looks down')
			? 'The library folder can’t be read, so nothing was taken out'
			: `${busyWords}, so nothing was taken out`;
	}
	if (status === 0) {
		return 'Kitsune couldn’t reach the server';
	}
	return detail === '' ? 'They weren’t taken back out' : sentence(detail);
}
