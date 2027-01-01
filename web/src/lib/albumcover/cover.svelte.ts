/**
 * Choose cover, for administrators: what an album shows, the image chosen for it, the write into
 * its songs and the toast with its Undo. Nothing is optimistic: the pictures are in the files, so the
 * page changes when the `library` event says it did, and the toast follows the write's `cover`
 * events (or, with none arriving, asks).
 */
import { library } from '#lib/library/library.svelte.ts';
import { UnauthorizedError } from '#lib/library/source.ts';
import {
	estimatedFitBytes,
	fitPixels,
	fitted,
	refusal,
	startingSize,
	type CoverUpload
} from './size.ts';
import {
	CoverError,
	type AlbumCover,
	type CoverEvent,
	type CoverSize,
	type CoverWrite
} from './types.ts';
import { problemWords, refusedFileWords, undidToast, writingToast, wroteToast } from './words.ts';

/** How long a finished toast stays, its fox line draining: as long as ReplayGain's. */
export const coverToastMs = 8000;
/** How long an image let go stays drawable: longer than any face takes to give way. */
const letGoMs = 5000;
/** How often a write with no events is asked after. */
const pollMs = 1500;

export type CoverLoad =
	{ kind: 'loading' } | { kind: 'ready'; value: AlbumCover } | { kind: 'failed' };

/** The image chosen, what the browser read of it, and where it is drawn from. */
export interface Chosen {
	file: File;
	upload: CoverUpload;
	url: string;
}

export interface CoverToast {
	id: number;
	words: string;
	/** The album's title, after the words. */
	album: string;
	failed: boolean;
	/** The write Undo takes back; absent with nothing to take back. */
	undo?: string;
}

/**
 * One opening of an album's ⋯, which owns what it holds: what the album shows, the image chosen
 * and how it is written. Another opening has its own, so an answer lands only where it was asked.
 */
export class CoverChoice {
	readonly album: { id: string; title: string };
	load = $state.raw<CoverLoad>({ kind: 'loading' });
	chosen = $state.raw<Chosen | null>(null);
	size = $state<CoverSize>('fit');
	/** Why the file last chosen can't be written, in the picker. */
	problem = $state('');
	/** The write asked for, until the server answers. */
	busy = $state(false);
	#reading: Promise<void> | undefined;

	constructor(album: { id: string; title: string }) {
		this.album = album;
	}

	get cover(): AlbumCover | undefined {
		return this.load.kind === 'ready' ? this.load.value : undefined;
	}

	/** Reads what the album shows now, as the ⋯ opens. */
	look(): void {
		this.load = { kind: 'loading' };
		this.#reading = this.#read();
	}

	async #read(): Promise<void> {
		try {
			this.load = { kind: 'ready', value: await library.cover.cover(this.album.id) };
		} catch {
			this.load = { kind: 'failed' };
		}
	}

	/** Resolves once what the album shows is here, with whether a cover can be written. */
	async ready(): Promise<boolean> {
		if (this.load.kind === 'failed') {
			this.look();
		}
		await this.#reading;
		return this.cover !== undefined && this.cover.why === undefined;
	}

	/** Takes a file dropped or picked: resolves with whether it can go on to the confirm. */
	async choose(file: File): Promise<boolean> {
		this.problem = '';
		const refused = refusal({ type: file.type, bytes: file.size });
		if (refused !== null) {
			this.problem = refusedFileWords(refused);
			return false;
		}
		const size = await naturalSize(file);
		if (size === null) {
			this.problem = refusedFileWords('unreadable');
			return false;
		}
		const longest = this.cover?.fit ?? fitPixels;
		const fitBytes = (await fittedBytes(file, size, longest)) ?? estimatedFitBytes(size, longest);
		this.forget();
		const upload = { ...size, bytes: file.size, type: file.type, fitBytes };
		this.chosen = { file, upload, url: URL.createObjectURL(file) };
		this.size = startingSize(upload, longest);
		return true;
	}

	/** Lets the image go: back to the picker, or the menu closed. */
	forget(): void {
		if (this.chosen !== null) {
			// The face it was on gives way as a picture of itself, which may still draw it.
			const { url } = this.chosen;
			setTimeout(() => {
				URL.revokeObjectURL(url);
			}, letGoMs);
		}
		this.chosen = null;
	}

	/** Writes the image chosen; resolves with whether the write started. */
	async write(): Promise<boolean> {
		const { chosen } = this;
		if (chosen === null || this.busy) {
			return false;
		}
		this.busy = true;
		try {
			return await coverWriter.write(this.album, chosen.file, this.size);
		} finally {
			this.busy = false;
		}
	}
}

/** The browser's read of an image's size, or null for one it can't decode. */
/**
 * What Fit's JPEG of `file` weighs, encoded here as the server writes it (its long side at most
 * `longest`, quality 90), or null where the browser can't. Tens of milliseconds once an image is
 * chosen, never on the play path.
 */
async function fittedBytes(
	file: Blob,
	size: { width: number; height: number },
	longest: number
): Promise<number | null> {
	try {
		const target = fitted(size, longest);
		const bitmap = await createImageBitmap(file, {
			resizeWidth: target.width,
			resizeHeight: target.height,
			resizeQuality: 'high'
		});
		const canvas = new OffscreenCanvas(target.width, target.height);
		const context = canvas.getContext('2d');
		if (context !== null) {
			context.drawImage(bitmap, 0, 0);
		}
		bitmap.close();
		return context === null
			? null
			: (await canvas.convertToBlob({ type: 'image/jpeg', quality: 0.9 })).size;
	} catch {
		return null;
	}
}

async function naturalSize(file: Blob): Promise<{ width: number; height: number } | null> {
	try {
		const bitmap = await createImageBitmap(file);
		const size = { width: bitmap.width, height: bitmap.height };
		bitmap.close();
		return size;
	} catch {
		return null;
	}
}

/** What every write shares: who may, the writes followed, and the one toast with its Undo. */
class CoverWriter {
	toast = $state.raw<CoverToast | null>(null);
	#toasts = 0;
	#timer: ReturnType<typeof setTimeout> | undefined;
	#poll: ReturnType<typeof setInterval> | undefined;
	#stopHearing: (() => void) | undefined;
	/** The writes followed for the toast, by ID: which kind, and the album's title. */
	readonly #following = new Map<string, { kind: CoverWrite['kind']; album: string }>();

	/** Whether the item shows: to an administrator, who is told why when nothing can be written. */
	get can(): boolean {
		return library.admin;
	}

	/** Starts a write, and follows it in the toast; resolves with whether it started. */
	async write(
		album: { id: string; title: string },
		image: Blob,
		size: CoverSize
	): Promise<boolean> {
		try {
			this.#follow(await library.cover.write(album.id, image, size), album.title);
			return true;
		} catch (error) {
			if (!(error instanceof UnauthorizedError)) {
				this.#say({
					words: problemWords(detailOf(error), 'The cover wasn’t written. Try again.'),
					album: '',
					failed: true
				});
			}
			return false;
		}
	}

	/** Undo from the toast: it becomes what the undo does, in place, and then what it did. */
	async undo(): Promise<void> {
		const { toast } = this;
		const id = toast?.undo;
		if (toast === null || id === undefined) {
			return;
		}
		try {
			const undo = await library.cover.undo(id);
			this.#follow(undo, toast.album, toast.id);
		} catch (error) {
			if (!(error instanceof UnauthorizedError)) {
				this.#say(
					{
						words: problemWords(detailOf(error), 'The old pictures weren’t put back. Try again.'),
						album: '',
						failed: true,
						// Nothing was taken out: Undo is still there to press again.
						...(error instanceof CoverError && error.retry ? { undo: id } : {})
					},
					toast.id
				);
			}
		}
	}

	dismiss(): void {
		clearTimeout(this.#timer);
		this.toast = null;
	}

	/** Stops following, and forgets, at sign-out. */
	deafen(): void {
		this.#stopHearing?.();
		this.#stopHearing = undefined;
		clearInterval(this.#poll);
		this.#poll = undefined;
		this.#following.clear();
		this.dismiss();
	}

	#follow(write: CoverWrite, album: string, toast?: number): void {
		this.#hear();
		this.#following.set(write.id, { kind: write.kind, album });
		this.#say({ words: writingToast(write), album, failed: false }, toast, true);
		this.#watch();
	}

	#hear(): void {
		this.#stopHearing ??= library.hearCover((event) => {
			this.#heard(event);
		});
	}

	#heard(event: CoverEvent): void {
		const followed = this.#following.get(event.write);
		if (followed === undefined) {
			return;
		}
		const { kind, album } = followed;
		if (event.state === 'running') {
			const words = writingToast({ kind, done: event.done, total: event.total });
			this.#say({ words, album, failed: false }, this.toast?.id, true);
			return;
		}
		this.#following.delete(event.write);
		void this.#ended(event.write, album);
	}

	/** Reads what a write did once it ended, and says so. */
	async #ended(id: string, album: string): Promise<void> {
		let write: CoverWrite;
		try {
			write = (await library.cover.detail(id)).write;
		} catch {
			return; // The page shows what it did, on the `library` event.
		}
		const failed = write.written === 0;
		this.#say(
			{
				words: write.kind === 'undo' ? undidToast(write) : wroteToast(write),
				album,
				failed,
				...(write.kind === 'write' && write.undoable ? { undo: write.id } : {})
			},
			this.toast?.id
		);
	}

	/** Shows a toast: a new one, or with `id` the one still up, in place; a write's stays up. */
	#say(toast: Omit<CoverToast, 'id'>, id?: number, going = false): void {
		clearTimeout(this.#timer);
		this.toast = {
			...toast,
			id: id !== undefined && this.toast?.id === id ? id : (this.#toasts += 1)
		};
		if (!going) {
			this.#timer = setTimeout(() => {
				this.toast = null;
			}, coverToastMs);
		}
	}

	/** While a write goes and no events arrive, asks how it's going. */
	#watch(): void {
		if (library.cover.listen !== undefined || this.#poll !== undefined) {
			return; // The fixtures tell as they go.
		}
		this.#poll = setInterval(() => {
			if (this.#following.size === 0) {
				clearInterval(this.#poll);
				this.#poll = undefined;
				return;
			}
			if (library.live) {
				return;
			}
			for (const id of this.#following.keys()) {
				void library.cover
					.detail(id)
					.then(({ write }) => {
						this.#heard({
							write: write.id,
							album: write.album,
							state: write.state,
							done: write.done,
							total: write.total
						});
					})
					.catch(() => undefined);
			}
		}, pollMs);
	}
}

/** The server's words for a refusal, when it gave any. */
function detailOf(error: unknown): string {
	return error instanceof CoverError ? error.detail : '';
}

export const coverWriter = new CoverWriter();
