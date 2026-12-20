/**
 * Save artwork to folder, for administrators: what an artist's or an album's ⋯ would write into
 * its folder, the confirm's ticks, the save, and the toast with its Undo. Nothing is optimistic:
 * the files are on disk, so the page changes when the `artists` or `library` event says it did.
 */
import { library } from '#lib/library/library.svelte.ts';
import { UnauthorizedError } from '#lib/library/source.ts';
import { firstPicks, nonePicked, picksAfter, requestOf, withPick } from './picks.ts';
import {
	ArtSaveError,
	type ArtSaved,
	type ArtSavePlan,
	type ArtSaveSubject,
	type ArtSaveWhy
} from './types.ts';
import {
	lookedNotice,
	refusedNotice,
	refusedWords,
	savedWords,
	takingOutWords,
	undoneWords,
	undoRefusedWords,
	unlookedNotice,
	type SaveNotice
} from './words.ts';

/** How long a toast stays, its fox line draining: as long as Trash's. */
export const artSaveToastMs = 8000;

export type PlanLoad =
	{ kind: 'loading' } | { kind: 'ready'; value: ArtSavePlan } | { kind: 'failed' };

export interface ArtSaveToast {
	id: number;
	/** At a phone's width, and wider. */
	words: { phone: string; wide: string };
	failed: boolean;
	/** The save Undo takes back, and whose art it was; absent with nothing to take back. */
	undo?: { id: string; subject: ArtSaveSubject };
}

/**
 * One opening of a ⋯, which owns all it holds: whose art, what a save would write, the ticks, and
 * the save itself. Another menu opened over it, or after it, has its own, so an answer lands only
 * on the opening that asked.
 */
export class ArtSave {
	readonly subject: ArtSaveSubject;
	load = $state.raw<PlanLoad>({ kind: 'loading' });
	/** The files ticked, by name: one already there is ticked when it is replaced. */
	picked = $state.raw(nonePicked);
	/** What it waits for; nothing else in the confirm can be pressed until then. */
	busy = $state.raw<'saving' | 'looking' | null>(null);
	/** What came of the last save, in the confirm, when it wasn't written. */
	notice = $state.raw<SaveNotice | null>(null);
	/** Moves on with every notice, so the confirm's box reshapes to what it now holds. */
	shown = $state(0);
	#reading: Promise<void> | undefined;
	/** The confirm is on screen, to say what comes of the save: without it a toast does. */
	#confirming = false;
	/** A save's answer never came, so nothing after it can say that nothing was written. */
	#unsure = false;

	constructor(subject: ArtSaveSubject) {
		this.subject = subject;
	}

	get plan(): ArtSavePlan | undefined {
		return this.load.kind === 'ready' ? this.load.value : undefined;
	}

	get why(): ArtSaveWhy | undefined {
		return this.plan?.why;
	}

	/** Reads what a save would write now, as the ⋯ opens. */
	look(): void {
		this.load = { kind: 'loading' };
		this.#reading = this.#read();
	}

	async #read(): Promise<void> {
		try {
			const plan = await library.artSave.plan(this.subject);
			this.load = { kind: 'ready', value: plan };
			this.picked = firstPicks(plan);
		} catch {
			this.load = { kind: 'failed' };
		}
	}

	/** Resolves once the plan is here, with whether there is one to confirm. Reads again after a failure. */
	async ready(): Promise<boolean> {
		if (this.load.kind === 'failed') {
			this.look();
		}
		await this.#reading;
		return this.plan !== undefined && this.why === undefined;
	}

	/** The confirm is on screen, until what this returns is called. */
	confirm(): () => void {
		this.#confirming = true;
		return () => {
			this.#confirming = false;
		};
	}

	pick(name: string, on: boolean): void {
		this.picked = withPick(this.picked, name, on);
	}

	/**
	 * Writes the ticked files; or, when the last save's answer never came, looks at the folder again
	 * first. Resolves with whether the confirm, still on screen, is done with.
	 */
	async go(): Promise<boolean> {
		const { plan } = this;
		if (plan === undefined || this.busy !== null) {
			return false;
		}
		if (this.notice?.then === 'look') {
			await this.#lookAgain(plan);
			return false;
		}
		this.busy = 'saving';
		try {
			const saved = await library.artSave.save(this.subject, requestOf(plan, this.picked));
			artSaver.saved(this.subject, saved);
			return this.#confirming;
		} catch (error) {
			// A session that ended wrote nothing, and the door says so.
			if (!(error instanceof UnauthorizedError)) {
				this.#refused(plan, refusalOf(error));
			}
			return false;
		} finally {
			this.busy = null;
		}
	}

	#refused(plan: ArtSavePlan, refusal: ArtSaveError): void {
		if (!this.#confirming) {
			artSaver.refused(this.subject, refusal, this.#unsure);
			return;
		}
		this.#unsure ||= refusal.unknown;
		if (refusal.plan !== undefined) {
			this.#replan(plan, refusal.plan);
		}
		this.#note(refusedNotice(refusal, this.subject, this.#unsure));
	}

	async #lookAgain(plan: ArtSavePlan): Promise<void> {
		this.busy = 'looking';
		try {
			const now = await library.artSave.plan(this.subject);
			this.#replan(plan, now);
			this.#note(lookedNotice(now, this.subject));
		} catch {
			this.#note(unlookedNotice);
		} finally {
			this.busy = null;
		}
	}

	#replan(before: ArtSavePlan, now: ArtSavePlan): void {
		this.picked = picksAfter(before, this.picked, now);
		this.load = { kind: 'ready', value: now };
	}

	#note(notice: SaveNotice): void {
		this.notice = notice;
		this.shown += 1;
	}
}

/** What every save shares: who may, and the one toast, with its Undo. */
class ArtSaver {
	toast = $state.raw<ArtSaveToast | null>(null);
	#toasts = 0;
	#timer: ReturnType<typeof setTimeout> | undefined;

	/** Whether the item shows: to an administrator, who is told why when nothing can be saved. */
	get can(): boolean {
		return library.admin;
	}

	/** What a save did, with Undo for what it wrote. */
	saved(subject: ArtSaveSubject, saved: ArtSaved): void {
		const wrote = saved.files.some(({ written }) => written);
		this.#say({
			words: { phone: savedWords(saved, subject, true), wide: savedWords(saved, subject, false) },
			failed: !wrote,
			...(wrote && saved.id !== undefined ? { undo: { id: saved.id, subject } } : {})
		});
	}

	/** A save refused with no confirm left to say so. */
	refused(subject: ArtSaveSubject, refusal: ArtSaveError, unsure: boolean): void {
		this.#say({ words: both(refusedWords(refusal, subject, unsure)), failed: true });
	}

	/** Undo from the toast, which becomes what it does and then what it did, in place. */
	async undo(): Promise<void> {
		const { toast } = this;
		const undo = toast?.undo;
		if (toast === null || undo === undefined) {
			return;
		}
		this.#say({ words: both(takingOutWords), failed: false }, toast.id);
		// It stays up until the answer: how long that takes is the disk's to say.
		clearTimeout(this.#timer);
		try {
			const undone = await library.artSave.undo(undo.id);
			this.#say(
				{
					words: {
						phone: undoneWords(undone, undo.subject, true),
						wide: undoneWords(undone, undo.subject, false)
					},
					failed: !undone.files.some((file) => file.undone)
				},
				toast.id
			);
		} catch (error) {
			const refusal = refusalOf(error);
			this.#say(
				{
					words: both(undoRefusedWords(refusal)),
					failed: true,
					// Nothing was taken out: Undo is still there to press again.
					...(refusal.retry || refusal.status === 0 ? { undo } : {})
				},
				toast.id
			);
		}
	}

	/** Shows a toast: a new one, or with `id` the one still up, in place. */
	#say(toast: Omit<ArtSaveToast, 'id'>, id?: number): void {
		clearTimeout(this.#timer);
		this.toast = {
			...toast,
			id: id !== undefined && this.toast?.id === id ? id : (this.#toasts += 1)
		};
		this.#timer = setTimeout(() => {
			this.toast = null;
		}, artSaveToastMs);
	}

	dismiss(): void {
		clearTimeout(this.#timer);
		this.toast = null;
	}
}

/** Anything that isn't the server's own refusal is an answer that never came. */
function refusalOf(error: unknown): ArtSaveError {
	return error instanceof ArtSaveError ? error : new ArtSaveError(0, '');
}

function both(words: string): ArtSaveToast['words'] {
	return { phone: words, wide: words };
}

export const artSaver = new ArtSaver();
