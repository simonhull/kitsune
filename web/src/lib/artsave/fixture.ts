/**
 * Save artwork to folder on the fixtures. `?save=` draws the boards' art (Low Tide Choir's banner in
 * its folder; Night Ferry's cover and back from the Cover Art Archive, its two discs from fanart.tv)
 * and sets what a save meets: `board` (nothing in the way), `there` (an old background, or back,
 * already there), `blocked` (its `.kitsune-bak` too), `busy` (the first save finds a scan),
 * `changed` (an old one appears before the first save), `partial` (a logo or a second disc can't be
 * written), `stays` (undoing, the background or the back changed since), `undoBusy` (the first undo
 * finds a scan), `lost` (the first save writes its files, and its answer never comes), `noFolder`, `unavailable` and `nothing`. With `?tagWrites=off` the plan says so.
 * `?saveMs=` holds a save and an undo that long, and
 * `?saveHeld=plan` or `?saveHeld=save` holds that answer until a test dispatches
 * `kitsune:save-answers`.
 */
import type { ArtFixture } from '#lib/library/artFixture.ts';
import type { ExtraImage } from '#lib/library/source.ts';
import { firstPicks } from './picks.ts';
import {
	ArtSaveError,
	type ArtSaved,
	type ArtSaveFile,
	type ArtSaveKind,
	type ArtSavePlan,
	type ArtSaveSource,
	type ArtSaveSubject,
	type ArtSaveWhy,
	type ArtUndone
} from './types.ts';

const states = [
	'board',
	'there',
	'blocked',
	'busy',
	'changed',
	'partial',
	'stays',
	'undoBusy',
	'lost',
	'noFolder',
	'unavailable',
	'nothing'
] as const;

export type ArtSaveFixture = (typeof states)[number];

/** The `?save=` a fixtures page opens on. */
export function artSaveFixture(value: string | null): ArtSaveFixture | undefined {
	return states.find((state) => state === value);
}

const stopped: Partial<Record<ArtSaveFixture, ArtSaveWhy>> = {
	noFolder: 'noFolder',
	unavailable: 'folderUnavailable',
	nothing: 'nothing'
};

const names: Record<ArtSaveKind, string> = {
	thumb: 'folder.jpg',
	background: 'fanart.jpg',
	logo: 'clearlogo.png',
	banner: 'banner.jpg',
	cover: 'cover.jpg',
	back: 'back.jpg',
	disc: 'discart.png'
};

const nameOf = (kind: ArtSaveKind, disc: number): string =>
	kind === 'disc' && disc > 0 ? `cd${String(disc)}.png` : names[kind];

/** What an artist or an album shows of one kind. */
export interface ShownArt {
	kind: ArtSaveKind;
	disc: number;
	image: ExtraImage;
}

/** An answer a test lets go itself. */
export type ArtSaveHeld = 'plan' | 'save';

/** The `?saveHeld=` a fixtures page opens on. */
export function artSaveHeld(value: string | null): ArtSaveHeld | undefined {
	return value === 'plan' || value === 'save' ? value : undefined;
}

export interface ArtSaveFixtureOptions {
	art: ArtFixture;
	mode: ArtSaveFixture | undefined;
	/** How long a save and an undo take. */
	saveMs: number;
	/** The answer held until a test lets it go. */
	held: ArtSaveHeld | undefined;
	/** Whether tag writes are on. */
	writes: () => boolean;
	/** An album's title and its artist's name, for its folder; undefined for no such album. */
	album: (id: string) => { title: string; artist: string } | undefined;
	/** An artist's name; undefined for no such artist. */
	artist: (id: string) => string | undefined;
	/** An answer as the fixtures give one: latency, and an administrator's only. */
	respond: <T>(answer: () => T) => Promise<T>;
}

const busy = (): ArtSaveError =>
	new ArtSaveError(409, 'a scan, an edit or a run holds the library', { retry: true });

/** The save routes over the fixtures. */
export function createArtSaveFixture(o: ArtSaveFixtureOptions): ArtSaveSource {
	/** An old file sits where the background, or the back, would go. */
	let oldThere = o.mode === 'there' || o.mode === 'blocked' || o.mode === 'stays';
	let refuseSave = o.mode === 'busy' || o.mode === 'changed';
	let loseAnswer = o.mode === 'lost';
	let refuseUndo = o.mode === 'undoBusy';
	const saves = new Map<string, { subject: ArtSaveSubject; saved: ArtSaved }>();
	const listeners = new Set<(albums: string[]) => void>();

	function pathOf({ album, id }: ArtSaveSubject): string {
		if (!album) {
			const name = o.artist(id);
			if (name === undefined) {
				throw new ArtSaveError(404, 'no such artist');
			}
			return name;
		}
		const held = o.album(id);
		if (held === undefined) {
			throw new ArtSaveError(404, 'no such album');
		}
		return `${held.artist}/${held.title}`;
	}

	function planOf(subject: ArtSaveSubject): ArtSavePlan {
		const folder = { root: 0, path: pathOf(subject) };
		const why = o.mode === undefined ? undefined : stopped[o.mode];
		if (why === 'noFolder' || why === 'folderUnavailable') {
			return {
				...(why === 'noFolder' ? {} : { folder }),
				why,
				files: [],
				inFolder: [],
				tag: why
			};
		}
		const files: ArtSaveFile[] = [];
		const inFolder: ArtSavePlan['inFolder'] = [];
		for (const { kind, disc, image } of o.art.shown(subject)) {
			const name = nameOf(kind, disc);
			const of = { kind, name, ...(disc === 0 ? {} : { disc }) };
			if (why === 'nothing' || image.source === 'folder' || o.art.savedAs(subject.id, name)) {
				inFolder.push(of);
				continue;
			}
			const { source, pinnedFrom, credit, ...picture } = image;
			const old = oldThere && (kind === 'background' || kind === 'back');
			files.push({
				...of,
				image: picture,
				source: source === 'audiodb' ? 'fanart' : source,
				...(pinnedFrom === undefined ? {} : { pinnedFrom }),
				...(credit === undefined ? {} : { credit }),
				bytes: pinnedFrom === 'upload' ? 'rendition' : 'original',
				width: image.width,
				height: image.height,
				state: old ? (o.mode === 'blocked' ? 'blocked' : 'exists') : 'new',
				inTheWay: old ? [name] : []
			});
		}
		const stop = !o.writes() ? 'tagWritesOff' : files.length === 0 ? 'nothing' : undefined;
		return {
			folder,
			...(stop === undefined ? {} : { why: stop }),
			files,
			inFolder,
			tag: files.map(({ name, state, image }) => `${name}:${state}:${image.hash}`).join('|')
		};
	}

	function tell({ album, id }: ArtSaveSubject): void {
		if (album) {
			for (const heard of listeners) {
				heard([id]);
			}
		} else {
			o.art.tell(id);
		}
	}

	/** Whether a file is the one `partial` can't write. */
	const fails = ({ kind, disc }: { kind: ArtSaveKind; disc?: number }): boolean =>
		o.mode === 'partial' && (kind === 'logo' || disc === 2);

	async function heldFor(what: ArtSaveHeld): Promise<void> {
		if (o.held === what) {
			await new Promise((resolve) => {
				addEventListener('kitsune:save-answers', resolve, { once: true });
			});
		}
	}

	async function slowly<T>(answer: () => T): Promise<T> {
		if (o.saveMs > 0) {
			await new Promise((resolve) => setTimeout(resolve, o.saveMs));
		}
		return o.respond(answer);
	}

	return {
		plan: (subject) => heldFor('plan').then(() => o.respond(() => planOf(subject))),

		save: async (subject, request) => {
			await heldFor('save');
			return slowly((): ArtSaved => {
				if (refuseSave) {
					refuseSave = false;
					if (o.mode === 'busy') {
						throw busy();
					}
					oldThere = true;
				}
				const plan = planOf(subject);
				if (plan.why !== undefined) {
					throw new ArtSaveError(409, 'its folder has everything it shows already');
				}
				if (plan.tag !== request.tag) {
					throw new ArtSaveError(409, 'the folder or the art changed since the confirm', { plan });
				}
				const fresh = firstPicks(plan);
				const files = plan.files.filter(({ name }) => request.files.includes(name));
				for (const { name } of files) {
					if (fresh.has(name) === request.replace.includes(name)) {
						throw new ArtSaveError(422, `${name} is in the way of a file already there`);
					}
				}
				const saved: ArtSaved = {
					id: `save-${String(saves.size + 1)}`,
					folder: plan.folder ?? { root: 0, path: '.' },
					files: files.map(({ kind, disc, name, bytes, inTheWay }) => {
						const of = { kind, name, ...(disc === undefined ? {} : { disc }) };
						return fails(of)
							? { ...of, written: false, reason: 'failed' }
							: {
									...of,
									written: true,
									bytes,
									...(inTheWay.length === 0
										? {}
										: { keptAs: inTheWay.map((old) => `${old}.kitsune-bak`) })
								};
					})
				};
				for (const { name, written } of saved.files) {
					if (written) {
						o.art.save(subject.id, name);
					}
				}
				oldThere &&= request.replace.length === 0;
				saves.set(saved.id ?? '', { subject, saved });
				tell(subject);
				if (loseAnswer) {
					loseAnswer = false;
					throw new ArtSaveError(0, '');
				}
				return saved;
			});
		},

		undo: (id) =>
			slowly((): ArtUndone => {
				if (refuseUndo) {
					refuseUndo = false;
					throw busy();
				}
				const save = saves.get(id);
				if (save === undefined) {
					throw new ArtSaveError(404, 'no such save');
				}
				saves.delete(id);
				const files = save.saved.files.map(
					({ kind, disc, name, written, keptAs }): ArtUndone['files'][number] => {
						const of = { kind, name, ...(disc === undefined ? {} : { disc }) };
						if (!written) {
							return { ...of, undone: false, reason: 'notWritten' };
						}
						if (o.mode === 'stays' && (kind === 'background' || kind === 'back')) {
							return { ...of, undone: false, reason: 'changed' };
						}
						o.art.unsave(save.subject.id, name);
						if (keptAs === undefined) {
							return { ...of, undone: true };
						}
						oldThere = true;
						return {
							...of,
							undone: true,
							restored: keptAs.map((kept) => kept.replace(/\.kitsune-bak$/u, ''))
						};
					}
				);
				tell(save.subject);
				return { files };
			}),

		changed: (heard) => {
			listeners.add(heard);
			return () => listeners.delete(heard);
		}
	};
}
