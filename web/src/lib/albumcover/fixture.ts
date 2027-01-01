/**
 * Choose cover on the fixtures. A write takes each song in turn on a clock of its own (`?coverMs=`,
 * a song's time), telling its progress as the server's `cover` events would, and at its end the
 * picker shows the image as the album's cover (the fixtures' album pages draw their own), and a
 * `library` event says the album changed. `?cover=partial` leaves the album's last
 * song, changed since the scan, and its undo leaves the first, retagged since. With `?tagWrites=off`
 * the album says so and a write is refused, as the server's is.
 */
import { drawPictures } from '#lib/art/art.ts';
import type { Album, Picture } from '#lib/library/source.ts';
import { fitPixels, fitted } from './size.ts';
import {
	CoverError,
	type AlbumCover,
	type CoverEvent,
	type CoverFrom,
	type CoverLeft,
	type CoverSource,
	type CoverWrite
} from './types.ts';

export type CoverFixture = 'partial';

/** The `?cover=` a fixtures page opens on. */
export function coverFixture(value: string | null): CoverFixture | undefined {
	return value === 'partial' ? value : undefined;
}

export interface CoverFixtureOptions {
	mode: CoverFixture | undefined;
	/** How long each song takes, in milliseconds. */
	songMs: number;
	/** Whether writes are on: an administrator, with tag writes on. */
	writes: () => boolean;
	album: (id: string) => Album | undefined;
	/** The Cover Art Archive's front an album shows while its songs have none, as its page says. */
	archive: (id: string) => Picture | undefined;
	respond: <T>(answer: () => T) => Promise<T>;
}

/** What the fixtures keep of a write. */
interface Kept {
	write: CoverWrite;
	left: CoverLeft[];
	/** What the album showed before it, which its undo puts back. */
	before: Shown | undefined;
	/** The songs it wrote, which its undo takes. */
	wrote: number;
}

/** The cover an album shows, and where it comes from. */
interface Shown {
	cover: Picture;
	source: CoverFrom;
}

/** A stand-in hash, 64 hex digits, new for each upload. */
function hashOf(seed: number): string {
	return (0xc0 + (seed % 0x30)).toString(16).repeat(32);
}

/** What the browser reads of an image's size. */
async function sizeOf(image: Blob): Promise<{ width: number; height: number }> {
	try {
		const bitmap = await createImageBitmap(image);
		const size = { width: bitmap.width, height: bitmap.height };
		bitmap.close();
		return size;
	} catch {
		throw new CoverError(422, 'that isn’t a JPEG, PNG or WebP image that can be read');
	}
}

/** Choose cover's routes over the fixtures. */
export function createCoverFixture(o: CoverFixtureOptions): CoverSource {
	const writes = new Map<string, Kept>();
	const heard = new Set<(event: CoverEvent) => void>();
	const changed = new Set<(albums: string[]) => void>();
	/** What a write left each album showing: its own cover until one. */
	const shown = new Map<string, Shown | undefined>();
	let made = 0;

	function coverOf(album: Album): Shown | undefined {
		if (shown.has(album.id)) {
			return shown.get(album.id);
		}
		if (album.artwork !== undefined) {
			return { cover: { ...album.artwork, alpha: false }, source: 'songs' };
		}
		const archive = o.archive(album.id);
		return archive === undefined ? undefined : { cover: archive, source: 'coverartarchive' };
	}

	function albumOf(id: string): Album {
		const album = o.album(id);
		if (album === undefined) {
			throw new CoverError(404, 'no such album');
		}
		return album;
	}

	function refuseUnlessWrites(): void {
		if (!o.writes()) {
			throw new CoverError(409, 'tag writes are off: library.tag_writes');
		}
	}

	function tell(write: CoverWrite): void {
		const event = {
			write: write.id,
			album: write.album,
			state: write.state,
			done: write.done,
			total: write.total
		};
		for (const each of heard) {
			each(event);
		}
	}

	/** Runs a write song by song, then settles it; `left` is the index of a song it leaves. */
	function run(kept: Kept, left: number | undefined, end: () => void): void {
		const { write } = kept;
		const step = (): void => {
			if (write.done === write.total) {
				write.state = 'done';
				write.finishedAt = new Date().toISOString();
				end();
				tell(write);
				for (const each of changed) {
					each([write.album]);
				}
				return;
			}
			if (write.done === left) {
				write.left += 1;
				kept.left.push({
					title: albumOf(write.album).tracks.at(left)?.title ?? '',
					reason: write.kind === 'undo' ? 'retagged' : 'changed'
				});
			} else {
				write.written += 1;
			}
			write.done += 1;
			tell(write);
			setTimeout(step, o.songMs);
		};
		setTimeout(step, o.songMs);
	}

	function fresh(kind: CoverWrite['kind'], album: string, total: number): CoverWrite {
		made += 1;
		return {
			id: `cover-${kind}-${String(made)}`,
			kind,
			state: 'running',
			album,
			startedAt: new Date().toISOString(),
			by: 'simon',
			total,
			done: 0,
			written: 0,
			left: 0,
			failed: 0,
			undoable: false
		};
	}

	return {
		cover: (id) =>
			o.respond((): AlbumCover => {
				const album = albumOf(id);
				const songs = album.tracks.length;
				const why = !o.writes() ? 'tagWritesOff' : songs === 0 ? 'noSongs' : undefined;
				const cover = coverOf(album);
				return {
					album: id,
					...cover,
					songs,
					...(why === undefined ? {} : { why }),
					fit: fitPixels
				};
			}),

		async write(id, image, size) {
			const album = await o.respond(() => {
				refuseUnlessWrites();
				return albumOf(id);
			});
			if (size === 'original' && image.type === 'image/webp') {
				throw new CoverError(
					422,
					'a WebP is written fitted, as a JPEG: most players can’t show one'
				);
			}
			const natural = await sizeOf(image);
			const fittedSize = size === 'fit' ? fitted(natural) : natural;
			const write = fresh('write', id, album.tracks.length);
			const hash = hashOf(made);
			// The picker draws what was written from the upload itself: the fixtures keep no files.
			drawPictures([[hash, URL.createObjectURL(image)]]);
			write.image = {
				hash,
				mime: size === 'fit' ? 'image/jpeg' : image.type,
				...fittedSize,
				bytes: size === 'fit' ? Math.round(fittedSize.width * fittedSize.height * 0.3) : image.size
			};
			const kept: Kept = { write, left: [], before: coverOf(album), wrote: 0 };
			writes.set(write.id, kept);
			const picture: Picture = {
				hash,
				accent: kept.before?.cover.accent ?? '#f28c28',
				ground: kept.before?.cover.ground ?? '#0a0908',
				...fittedSize,
				alpha: false
			};
			run(kept, o.mode === 'partial' ? album.tracks.length - 1 : undefined, () => {
				kept.wrote = write.written;
				write.undoable = write.written > 0;
				if (write.written > 0) {
					shown.set(id, { cover: picture, source: 'songs' });
				}
			});
			return { ...write };
		},

		detail: (id) =>
			o.respond(() => {
				const kept = writes.get(id);
				if (kept === undefined) {
					throw new CoverError(404, 'no such cover write');
				}
				return { write: { ...kept.write }, left: [...kept.left] };
			}),

		undo: (id) =>
			o.respond(() => {
				refuseUnlessWrites();
				const kept = writes.get(id);
				if (kept === undefined) {
					throw new CoverError(404, 'no such cover write');
				}
				if (!kept.write.undoable || kept.write.state !== 'done') {
					throw new CoverError(409, 'nothing of that write is left to undo');
				}
				const undo = fresh('undo', kept.write.album, kept.wrote);
				undo.undoOf = id;
				kept.write.undoable = false;
				const mine: Kept = { write: undo, left: [], before: undefined, wrote: 0 };
				writes.set(undo.id, mine);
				run(mine, o.mode === 'partial' ? 0 : undefined, () => {
					kept.write.state = 'undone';
					kept.write.undoneBy = undo.id;
					shown.set(kept.write.album, kept.before);
				});
				return { ...undo };
			}),

		listen(each) {
			heard.add(each);
			return () => {
				heard.delete(each);
			};
		},

		changed(each) {
			changed.add(each);
			return () => {
				changed.delete(each);
			};
		}
	};
}
