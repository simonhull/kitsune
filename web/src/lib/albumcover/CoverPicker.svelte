<!--
	Choose cover: the album ⋯ reshaped in place. What the album shows now, with where it comes from,
	and a tile to upload an image of your own, which a file dropped anywhere on the picker reaches
	too. Its grid is where candidates from elsewhere (the Cover Art Archive) will join, beside these.
-->
<script lang="ts">
	import Picture from '#lib/art/Picture.svelte';
	import { pictureUrl } from '#lib/art/art.ts';
	import Cover from '#lib/cover/Cover.svelte';
	import { artworkUrl } from '#lib/library/api.ts';
	import Icon from '#lib/shell/Icon.svelte';
	import type { CoverChoice } from './cover.svelte.ts';
	import { uploadTypes } from './size.ts';
	import { currentCaption, currentNote, dropWords, uploadCaption, uploadWords } from './words.ts';

	interface Props {
		choice: CoverChoice;
		phone: boolean;
		/** An image was chosen and can be written: on to the confirm. */
		onchosen: () => void;
		onclose: (refocus: boolean) => void;
	}

	let { choice, phone, onchosen, onclose }: Props = $props();

	const cover = $derived(choice.cover);
	const shown = $derived(cover?.cover);
	/** A picture the page drew itself (the fixtures' upload) has no rendition to ask the server for. */
	const drawnHere = $derived(
		shown !== undefined && pictureUrl(shown.hash, 512) !== artworkUrl(shown.hash, 512)
	);
	const line = $derived(
		`${choice.album.title.toUpperCase()} · ${String(cover?.songs ?? 0)} ${cover?.songs === 1 ? 'SONG' : 'SONGS'}`
	);

	let file: HTMLInputElement | undefined = $state();
	/** A file is held over the picker. */
	let over = $state(false);
	let reading = $state(false);

	async function take(chosen: File | undefined): Promise<void> {
		if (chosen === undefined || reading) {
			return;
		}
		reading = true;
		try {
			if (await choice.choose(chosen)) {
				onchosen();
			}
		} finally {
			reading = false;
		}
	}

	function holdsFile(event: DragEvent): boolean {
		return event.dataTransfer?.types.includes('Files') === true;
	}
</script>

<div
	class="picker"
	class:phone
	class:over
	data-testid="cover-picker"
	role="group"
	aria-label="Choose cover"
	ondragenter={(event) => {
		if (holdsFile(event)) {
			event.preventDefault();
			over = true;
		}
	}}
	ondragover={(event) => {
		if (holdsFile(event)) {
			event.preventDefault();
			over = true;
		}
	}}
	ondragleave={(event) => {
		// Only when it leaves the picker, not one of its tiles.
		if (!(
			event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget)
		)) {
			over = false;
		}
	}}
	ondrop={(event) => {
		event.preventDefault();
		over = false;
		void take(event.dataTransfer?.files[0]);
	}}
>
	<div class="head">
		<div class="titles">
			<h2>Choose cover</h2>
			<p class="id">{line}</p>
		</div>
		<button
			type="button"
			class="close"
			aria-label="Close the picker"
			data-menu-item
			onclick={() => {
				onclose(true);
			}}
		>
			<Icon name="close" size={18} />
		</button>
	</div>

	<div class="grid">
		<div class="tile" data-testid="cover-current">
			<span class="frame">
				{#if shown !== undefined && drawnHere}
					<Picture image={shown} kind="back" box={phone ? 170 : 250} />
				{:else}
					<!-- With none of its own, the cover Kitsune draws for it. -->
					<Cover
						albumId={choice.album.id}
						entry={shown === undefined ? {} : { artwork: shown }}
						place="card"
					/>
				{/if}
				<span class="stamp" aria-hidden="true">NOW</span>
			</span>
			<span class="caption">{cover === undefined ? '' : currentCaption(cover)}</span>
			<span class="caption second">{cover === undefined ? '' : currentNote(cover)}</span>
		</div>

		<div class="tile upload">
			<button
				type="button"
				class="drop"
				class:over
				data-menu-item
				disabled={reading}
				onclick={() => file?.click()}
			>
				<Icon name="upload" size={22} />
				<span>{over ? dropWords : reading ? 'Reading…' : uploadWords}</span>
			</button>
			<span class="caption">{uploadCaption}</span>
			<input
				bind:this={file}
				type="file"
				accept={uploadTypes.join(',')}
				aria-label="Upload an image"
				hidden
				onchange={(event) => {
					const chosen = event.currentTarget.files?.[0];
					event.currentTarget.value = '';
					void take(chosen);
				}}
			/>
		</div>
	</div>

	{#if choice.problem !== ''}
		<p class="problem" role="alert">{choice.problem}</p>
	{/if}
</div>

<style>
	.picker {
		display: flex;
		flex-direction: column;
		gap: 18px;
		padding: 12px 12px 14px;
		border-radius: var(--radius-16);
	}

	.head {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 16px;
	}

	.titles {
		min-width: 0;
	}

	h2 {
		font-size: 26px;
		font-weight: 800;
		letter-spacing: -0.03em;
		line-height: 1.1;
	}

	.id {
		margin-top: 8px;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		font: 500 11px var(--font-mono);
		letter-spacing: 0.08em;
		color: var(--text-meta);
	}

	.close {
		flex: none;
		width: 44px;
		height: 44px;
		display: grid;
		place-items: center;
		border: 0;
		border-radius: 50%;
		background: transparent;
		box-shadow: inset 0 0 0 1px var(--edge-strong);
		color: var(--text);
	}

	.close:hover {
		background: var(--hover);
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 16px;
	}

	.tile {
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}

	.frame {
		position: relative;
		aspect-ratio: 1;
		display: grid;
		place-items: center;
		overflow: hidden;
		border-radius: var(--radius-16);
		background: var(--card-raised);
		box-shadow: inset 0 0 0 1px var(--edge-card);
	}

	.frame > :global(*) {
		grid-area: 1 / 1;
	}

	.frame :global(.cover) {
		width: 100%;
		height: 100%;
	}

	.stamp {
		position: absolute;
		top: 10px;
		left: 10px;
		padding: 3px 7px;
		border-radius: 4px;
		background: var(--card-raised);
		font: 700 10px var(--font-mono);
		letter-spacing: 0.1em;
		color: var(--text-secondary);
		transform: rotate(-3deg);
	}

	.caption {
		margin-top: 5px;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		font: 500 10.5px var(--font-mono);
		letter-spacing: 0.06em;
		color: var(--text-label);
	}

	.caption.second {
		margin-top: 0;
		color: var(--text-meta);
	}

	.drop {
		width: 100%;
		aspect-ratio: 1;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 10px;
		border: 0;
		border-radius: var(--radius-16);
		background: transparent;
		box-shadow: inset 0 0 0 1.5px var(--edge-strong);
		color: var(--text-secondary);
		font: 600 13px var(--font-sans);
		cursor: pointer;
		transition:
			background-color var(--morph-fast) ease,
			box-shadow var(--morph-fast) ease;
	}

	.drop:hover:not(:disabled) {
		background: var(--hover);
		color: var(--text);
	}

	.drop.over {
		background: color-mix(in srgb, var(--fox) 12%, transparent);
		box-shadow: inset 0 0 0 1.5px var(--fox-line);
		color: var(--fox-text);
	}

	.drop:disabled {
		cursor: progress;
	}

	.problem {
		font-size: 13px;
		line-height: 1.45;
		color: var(--danger);
	}

	.phone {
		gap: 14px;
		padding: 8px 6px 6px;
	}

	.phone h2 {
		font-size: 22px;
	}

	.phone .grid {
		gap: 12px;
	}

	.phone .caption {
		white-space: normal;
	}
</style>
