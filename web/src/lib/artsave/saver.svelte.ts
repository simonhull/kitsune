/**
 * Save artwork to folder, for administrators: what an artist's or an album's ⋯ would write into
 * its folder, the confirm's ticks, the save, and the toast with its Undo. Nothing is optimistic:
 * the files are on disk, so the page changes when the `artists` or `library` event says it did.
 */
import { library } from '#lib/library/library.svelte.ts';
import { picksAfter, firstPicks, requestOf } from './picks.ts';
import { ArtSaveError, type ArtSavePlan, type ArtSaveSubject, type ArtSaveWhy } from './types.ts';
import {
	refusedNotice,
	savedWords,
	takingOutWords,
	undoneWords,
	undoRefusedWords,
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

class ArtSaver {
	subject = $state.raw<ArtSaveSubject | null>(null);
	load = $state.raw<PlanLoad>({ kind: 'loading' });
	/** The files ticked, by name: one already there is ticked when it is replaced. */
	picked = $state.raw<ReadonlySet<string>>(new Set());
	saving = $state(false);
	/** What the server's last refusal says, in the confirm. */
	notice = $state.raw<SaveNotice | null>(null);
	toast = $state.raw<ArtSaveToast | null>(null);
	/** Moves on with every plan and notice, so the confirm's box reshapes to what it now holds. */
	shown = $state(0);
	#reading: Promise<void> = Promise.resolve();
	/** Moves on with every look, so a plan for one subject never lands on another. */
	#generation = 0;
	#toasts = 0;
	#timer: ReturnType<typeof setTimeout> | undefined;

	/** Whether the item shows: to an administrator, who is told why when nothing can be saved. */
	get can(): boolean {
		return library.admin;
	}

	get plan(): ArtSavePlan | undefined {
		return this.load.kind === 'ready' ? this.load.value : undefined;
	}

	get why(): ArtSaveWhy | undefined {
		return this.plan?.why;
	}

	/** Reads what a save would write now, as the ⋯ opens. */
	look(subject: ArtSaveSubject): void {
		this.subject = subject;
		this.load = { kind: 'loading' };
		this.picked = new Set();
		this.notice = null;
		this.#reading = this.#read(subject, (this.#generation += 1));
	}

	/** The ⋯ closed: what it read goes, so the next one starts by looking. */
	forget(): void {
		this.#generation += 1;
		this.subject = null;
		this.load = { kind: 'loading' };
		this.notice = null;
	}

	async #read(subject: ArtSaveSubject, generation: number): Promise<void> {
		let load: PlanLoad;
		try {
			load = { kind: 'ready', value: await library.artSave.plan(subject) };
		} catch {
			load = { kind: 'failed' };
		}
		if (generation === this.#generation) {
			this.load = load;
			this.picked = load.kind === 'ready' ? firstPicks(load.value) : new Set();
		}
	}

	/** Resolves once the plan is here, with whether there is one to confirm. Reads again after a failure. */
	async ready(): Promise<boolean> {
		const { subject } = this;
		if (subject !== null && this.load.kind === 'failed') {
			this.look(subject);
		}
		const generation = this.#generation;
		await this.#reading;
		return generation === this.#generation && this.plan !== undefined && this.why === undefined;
	}

	pick(name: string, on: boolean): void {
		const others = [...this.picked].filter((each) => each !== name);
		this.picked = new Set(on ? [...others, name] : others);
	}

	/** Writes the ticked files. Resolves with whether the confirm is done with. */
	async save(): Promise<boolean> {
		const { subject, plan } = this;
		if (subject === null || plan === undefined || this.saving) {
			return false;
		}
		const generation = this.#generation;
		this.saving = true;
		try {
			const saved = await library.artSave.save(subject, requestOf(plan, this.picked));
			const wrote = saved.files.some(({ written }) => written);
			this.#say({
				words: {
					phone: savedWords(saved, subject, true),
					wide: savedWords(saved, subject, false)
				},
				failed: !wrote,
				...(wrote && saved.id !== undefined ? { undo: { id: saved.id, subject } } : {})
			});
			return true;
		} catch (error) {
			const refusal = error instanceof ArtSaveError ? error : new ArtSaveError(0, '');
			if (generation === this.#generation) {
				if (refusal.plan !== undefined) {
					this.picked = picksAfter(plan, this.picked, refusal.plan);
					this.load = { kind: 'ready', value: refusal.plan };
				}
				this.notice = refusedNotice(refusal);
				this.shown += 1;
			}
			return false;
		} finally {
			this.saving = false;
		}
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
			const refusal = error instanceof ArtSaveError ? error : new ArtSaveError(0, '');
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

function both(words: string): ArtSaveToast['words'] {
	return { phone: words, wide: words };
}

export const artSaver = new ArtSaver();
