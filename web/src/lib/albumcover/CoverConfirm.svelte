<!--
	Choose cover's confirm: the picker reshaped in place into the image chosen, large, with its size,
	what writing it does, and how big it goes into each song. On a phone it is the menu at the phone's
	whole width, never a sheet. Esc goes back to the picker.
-->
<script lang="ts">
	import { onMount } from 'svelte';
	import type { Chosen, CoverChoice } from './cover.svelte.ts';
	import { fitPixels } from './size.ts';
	import { confirmBody, sizeChoices, uploadLine, writeButton } from './words.ts';

	interface Props {
		choice: CoverChoice;
		chosen: Chosen;
		phone: boolean;
		onwrite: () => void;
		oncancel: (refocus: boolean) => void;
	}

	let { choice, chosen, phone, onwrite, oncancel }: Props = $props();

	const songs = $derived(choice.cover?.songs ?? 0);
	const choices = $derived(sizeChoices(chosen.upload, choice.cover?.fit ?? fitPixels));

	let panel: HTMLElement | undefined = $state();

	onMount(() => {
		panel?.querySelector<HTMLButtonElement>('button.fox')?.focus();
	});
</script>

<div
	bind:this={panel}
	class="confirm"
	class:phone
	role="group"
	aria-label="Write this cover"
	data-testid="cover-confirm"
>
	<span class="kicker">CHOOSE COVER · {choice.album.title.toUpperCase()}</span>
	<div class="shown">
		<img class="image" src={chosen.url} alt="The cover chosen" />
		<span class="size">{uploadLine(chosen.upload)}</span>
	</div>
	<p class="body">{confirmBody(songs)}</p>
	<div class="sizes" role="radiogroup" aria-label="How it goes into the songs">
		{#each choices as each (each.size)}
			<label class="size-choice" class:on={choice.size === each.size} class:off={each.off}>
				<input
					type="radio"
					name="cover-size"
					value={each.size}
					data-menu-item
					disabled={each.off || choice.busy}
					checked={choice.size === each.size}
					onchange={() => {
						choice.size = each.size;
					}}
				/>
				<span class="label">{each.label}</span>
				<span class="note">{each.note}</span>
			</label>
		{/each}
	</div>
	<div class="buttons">
		<button
			type="button"
			class="outline"
			data-menu-item
			disabled={choice.busy}
			onclick={() => {
				oncancel(true);
			}}
		>
			Cancel
		</button>
		<button type="button" class="fox" data-menu-item disabled={choice.busy} onclick={onwrite}>
			{choice.busy ? 'Starting…' : writeButton(songs)}
		</button>
	</div>
	<span class="foot">ESC GOES BACK TO THE PICKER · UNDO FROM THE TOAST</span>
</div>

<style>
	.confirm {
		display: flex;
		flex-direction: column;
		gap: 14px;
	}

	.kicker,
	.size,
	.note,
	.foot {
		font-family: var(--font-mono);
		letter-spacing: 0.06em;
	}

	.kicker {
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		font-size: 11px;
		letter-spacing: 0.1em;
		color: var(--fox-text);
	}

	.shown {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 8px;
		padding: 14px;
		border-radius: var(--radius-12);
		background: var(--card-raised);
	}

	.image {
		width: 100%;
		max-width: 300px;
		aspect-ratio: 1;
		object-fit: contain;
		border-radius: 8px;
	}

	.size {
		font-size: 11px;
		color: var(--text-meta);
	}

	.body {
		margin: 0;
		font-size: 14px;
		line-height: 1.5;
		color: var(--text-secondary);
	}

	.sizes {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 10px;
	}

	.size-choice {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		column-gap: 10px;
		row-gap: 4px;
		align-items: center;
		padding: 12px;
		border-radius: var(--radius-12);
		box-shadow: inset 0 0 0 1px var(--edge-strong);
		cursor: pointer;
	}

	.size-choice.on {
		box-shadow: inset 0 0 0 1.5px var(--fox-line);
		background: color-mix(in srgb, var(--fox) 8%, transparent);
	}

	.size-choice.off {
		cursor: default;
	}

	.size-choice input {
		margin: 0;
		accent-color: var(--fox);
	}

	.label {
		font-size: 14px;
		font-weight: 700;
	}

	.off .label {
		color: var(--text-label);
	}

	.note {
		grid-column: 2;
		font-size: 10px;
		line-height: 1.4;
		color: var(--text-meta);
	}

	.buttons {
		display: flex;
		gap: 10px;
	}

	button {
		cursor: pointer;
	}

	button:disabled {
		opacity: 0.5;
		cursor: progress;
	}

	.outline,
	.fox {
		height: 44px;
		border-radius: var(--radius-pill);
		font: 700 14px var(--font-sans);
	}

	.outline {
		padding: 0 18px;
		border: 1px solid var(--edge-strong);
		background: none;
		color: var(--text);
		font-weight: 600;
	}

	.outline:hover:not(:disabled) {
		background: var(--hover);
	}

	.fox {
		padding: 0 22px;
		border: 0;
		background: var(--fox);
		color: var(--fox-ink);
	}

	.foot {
		font-size: 10px;
		color: var(--text-meta);
	}

	.phone .image {
		max-width: 220px;
	}

	.phone .sizes {
		grid-template-columns: minmax(0, 1fr);
	}

	.phone .buttons {
		flex-direction: column-reverse;
		gap: 8px;
	}

	.phone .fox {
		height: 50px;
		font-size: 16px;
	}

	.phone .outline {
		height: 48px;
	}

	.phone .foot {
		text-align: center;
	}
</style>
