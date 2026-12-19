<!--
	Save artwork to folder's confirm: the ⋯'s own box reshaped in place, for an artist and an album
	alike. Each file by the name Kodi and Jellyfin read, ticked; one already there unticked, with
	Replace; a kind the folder gives listed quietly. A refusal says so here, and a plan that changed
	takes the old one's place.
-->
<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { library } from '#lib/library/library.svelte.ts';
	import type { Picture } from '#lib/library/source.ts';
	import Tick from '#lib/matching/Tick.svelte';
	import { requestOf } from './picks.ts';
	import type { ArtSave } from './saver.svelte.ts';
	import SavePreview from './SavePreview.svelte';
	import type { ArtSavePlan } from './types.ts';
	import {
		confirmWords,
		fileCount,
		folderWords,
		kindName,
		replaceNote,
		saveRows,
		type SaveRow
	} from './words.ts';

	interface Props {
		save: ArtSave;
		plan: ArtSavePlan;
		phone: boolean;
		/** Done with; `refocus` unless the focus has gone to something else since. */
		onclose: (refocus: boolean) => void;
	}

	let { save, plan, phone, onclose }: Props = $props();

	const subject = $derived(save.subject);
	const album = $derived(subject.album ? library.album(subject.id) : undefined);
	const artist = $derived.by(() => {
		const load = subject.album ? undefined : library.artist(subject.id);
		return load?.kind === 'ready' ? load.value : undefined;
	});
	const coverInFiles = $derived(album?.extras?.coverSource === 'files');
	const rows = $derived(saveRows(plan, coverInFiles));
	const picked = $derived(save.picked);
	const count = $derived(requestOf(plan, picked).files.length);
	const words = $derived(confirmWords(subject, plan, count, { phone, coverInFiles }));
	const notice = $derived(save.notice);
	const busy = $derived(save.busy);
	const looks = $derived(notice?.then === 'look');
	const button = $derived.by(() => {
		if (busy !== null) {
			return busy === 'saving' ? 'Saving…' : 'Looking…';
		}
		switch (notice?.then) {
			case 'look':
				return 'Look again';
			case 'again':
				return 'Try again';
			default:
				return `Save ${fileCount(count)}`;
		}
	});

	/** What the page shows of a kind the folder gives: the plan names the file, not its picture. */
	function shown({ kind, disc }: SaveRow): Picture | undefined {
		switch (kind) {
			case 'thumb':
			case 'background':
			case 'logo':
			case 'banner':
				return artist?.images[kind];
			case 'back':
				return album?.extras?.back;
			case 'disc':
				return album?.extras?.discs.find((art) => art.disc === (disc ?? 0))?.image;
			case 'cover':
				return undefined;
		}
	}

	let panel: HTMLElement | undefined = $state();

	function focusSave(): void {
		const main = panel?.querySelector<HTMLButtonElement>('button.save');
		(main?.disabled === true
			? panel?.querySelector<HTMLButtonElement>('button.keep')
			: main
		)?.focus({ preventScroll: true });
	}

	onMount(() => {
		focusSave();
		return save.confirm();
	});

	/** Whether the focus is this confirm's to move: another menu may have opened over it. */
	function holdsFocus(): boolean {
		const held = document.activeElement;
		return held === null || held === document.body || panel?.contains(held) === true;
	}

	async function go(): Promise<void> {
		if (await save.go()) {
			onclose(holdsFocus());
			return;
		}
		// Disabled while it saved, the button let the focus go.
		await tick();
		if (holdsFocus()) {
			focusSave();
		}
	}
</script>

<div
	bind:this={panel}
	class="confirm"
	class:phone
	role="group"
	aria-label="Save artwork to folder"
	data-testid="save-confirm"
>
	<span class="kicker">{words.kicker}</span>
	<p class="question">{words.title}</p>
	{#if plan.folder !== undefined}
		<p class="folder"><span class="in">IN</span>{folderWords(plan.folder.path)}</p>
	{/if}
	<p class="body">{words.body}</p>
	<ul>
		{#each rows as row (row.key)}
			{@const { file } = row}
			{@const there = file !== undefined && file.state !== 'new'}
			{@const on = picked.has(row.title) && file !== undefined}
			<li class:given={file === undefined} data-file={row.title}>
				<span class="box">
					{#if file !== undefined}
						<Tick
							menuItem
							state={on ? 'all' : 'none'}
							label={there ? `Replace ${file.name}` : `Save ${file.name}`}
							size={22}
							disabled={busy !== null || file.state === 'blocked'}
							toggle={(next) => {
								save.pick(file.name, next);
							}}
						/>
					{/if}
				</span>
				<SavePreview
					kind={row.kind}
					image={file?.image ?? shown(row)}
					albumId={subject.album ? subject.id : undefined}
				/>
				<span class="words">
					<span class="file">{row.title}</span>
					<span class="what" class:fox={phone && there}>
						{phone && there ? `${kindName(row)} · already there` : row.what}
					</span>
				</span>
				{#if !phone}
					{#if there}<span class="there">ALREADY THERE</span>{:else}<span class="note">
							{row.note}
						</span>{/if}
				{/if}
				{#if file !== undefined && there}
					<div class="replace">
						{#if file.state === 'exists'}
							<label>
								<Tick
									menuItem
									state={on ? 'all' : 'none'}
									label="Replace it"
									size={20}
									disabled={busy !== null}
									toggle={(next) => {
										save.pick(file.name, next);
									}}
								/><span aria-hidden="true">Replace it</span>
							</label>
						{/if}
						<p class:on>{replaceNote(file, on)}</p>
					</div>
				{/if}
			</li>
		{/each}
	</ul>
	{#if notice !== null}
		<p class="notice" role="alert">{notice.words}</p>
	{/if}
	<div class="foot">
		{#if !phone}
			<span class="undo">{notice === null ? 'EVERY SAVE CAN BE UNDONE' : notice.foot}</span>
		{/if}
		<button
			type="button"
			class="keep"
			data-menu-item
			disabled={busy !== null}
			onclick={() => {
				onclose(true);
			}}
		>
			Keep them here
		</button>
		<button
			type="button"
			class="save"
			data-menu-item
			disabled={busy !== null || (!looks && (count === 0 || plan.why !== undefined))}
			onclick={() => void go()}
		>
			{button}
		</button>
	</div>
</div>

<style>
	.confirm {
		--preview-width: 96px;
		--preview-height: 54px;

		display: flex;
		flex-direction: column;
	}

	.phone {
		--preview-width: 64px;
		--preview-height: 36px;
	}

	.kicker,
	.folder,
	.file,
	.note,
	.there,
	.undo {
		font-family: var(--font-mono);
		letter-spacing: 0.08em;
	}

	.kicker {
		font-size: 11px;
		letter-spacing: 0.1em;
		color: var(--fox-text);
	}

	.question {
		margin: 10px 0 0;
		font-size: 25px;
		font-weight: 800;
		letter-spacing: -0.03em;
		line-height: 1.15;
	}

	.folder {
		display: flex;
		align-items: baseline;
		gap: 14px;
		margin: 11px 0 0;
		font-size: 12.5px;
		letter-spacing: 0.02em;
		overflow-wrap: anywhere;
	}

	.in {
		font-size: 10.5px;
		letter-spacing: 0.08em;
		color: var(--text-label);
	}

	.body {
		margin: 12px 0 16px;
		font-size: 14px;
		line-height: 1.5;
		color: var(--text-secondary);
		text-wrap: pretty;
	}

	ul {
		margin: 0;
		padding: 0;
		list-style: none;
		border-bottom: 1px solid var(--edge-card);
	}

	li {
		display: grid;
		grid-template-columns: 22px var(--preview-width) minmax(0, 1fr) auto;
		/* The file's own line keeps its height whatever Replace says under it. */
		grid-template-rows: 71px;
		column-gap: 16px;
		align-items: center;
		border-top: 1px solid var(--edge-card);
		box-sizing: border-box;
	}

	.box {
		display: grid;
		/* Its own finger's reach, inside the row. */
		isolation: isolate;
	}

	.words {
		display: flex;
		flex-direction: column;
		gap: 4px;
		min-width: 0;
	}

	.file {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		font-size: 14px;
		font-weight: 600;
		letter-spacing: 0.02em;
	}

	.what {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		font-size: 13px;
		color: var(--text-meta);
	}

	.what.fox {
		color: var(--fox-text);
	}

	.note {
		font-size: 10.5px;
		color: var(--text-label);
	}

	/* Off register, as a stamp is. */
	.there {
		padding: 5px 9px;
		border: 1.5px dashed var(--fox-line);
		border-radius: 6px;
		font-size: 10.5px;
		font-weight: 700;
		color: var(--fox-text);
		transform: rotate(-1deg);
	}

	/* What the folder gives: there to be seen, not offered. */
	.given :global(.preview) {
		opacity: 0.45;
	}

	.given .file {
		color: var(--text-label);
	}

	/* Two lines' room whichever it says, so ticking Replace moves nothing under it. */
	.replace {
		grid-column: 3 / -1;
		min-height: 78px;
		padding-bottom: 10px;
		box-sizing: border-box;
	}

	.replace label {
		display: inline-flex;
		align-items: center;
		gap: 10px;
		font-size: 14px;
		font-weight: 600;
		cursor: pointer;
	}

	.replace p {
		margin: 6px 0 0;
		font-size: 13px;
		line-height: 1.5;
		color: var(--text-meta);
		overflow-wrap: anywhere;
	}

	.replace p.on {
		color: var(--text-secondary);
	}

	.notice {
		margin: 18px 0 0;
		padding: 13px 16px;
		border: 1.5px dashed var(--fox-line);
		border-radius: 14px;
		background: color-mix(in srgb, var(--fox) 8%, transparent);
		font-size: 14px;
		line-height: 1.45;
	}

	.foot {
		display: flex;
		align-items: center;
		justify-content: flex-end;
		gap: 12px;
		margin-top: 18px;
	}

	.undo {
		margin-right: auto;
		font-size: 10.5px;
		color: var(--text-label);
	}

	button {
		width: 150px;
		height: 44px;
		border-radius: var(--radius-pill);
		font: 700 14px var(--font-sans);
		cursor: pointer;
	}

	button:disabled {
		opacity: 0.5;
		cursor: default;
	}

	.keep {
		border: 1px solid var(--edge-strong);
		background: none;
		color: var(--text);
		font-weight: 600;
	}

	.keep:hover:not(:disabled) {
		background: var(--hover);
	}

	.save {
		border: 0;
		background: var(--fox);
		color: var(--fox-ink);
	}

	.phone .question {
		font-size: 21px;
	}

	.phone .body {
		font-size: 13px;
	}

	.phone li {
		grid-template-columns: 22px var(--preview-width) minmax(0, 1fr);
		grid-template-rows: 61px;
		column-gap: 12px;
	}

	.phone .file {
		font-size: 13px;
	}

	.phone .what {
		font-size: 12px;
	}

	.phone .replace {
		min-height: 96px;
	}

	.phone .replace p {
		font-size: 12.5px;
	}

	.phone .foot {
		gap: 10px;
	}

	.phone button {
		flex: 1;
		width: auto;
	}
</style>
