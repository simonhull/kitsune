<!--
	"Save artwork to folder…" in an artist's or an album's ⋯. It looks in the folder as the menu
	opens, and says how many files a save would write. When none can be, it stays, dimmed, with why
	under it: the administrator learns what to change.
-->
<script lang="ts">
	import { onMount } from 'svelte';
	import type { ArtSave } from './saver.svelte.ts';
	import { lookingNote, menuNote, unreadNote, whyWords } from './words.ts';

	interface Props {
		/** What this opening of the menu holds. */
		save: ArtSave;
		/** The artist's menu: its items are a step larger than the album's. */
		big?: boolean;
		/** The plan is here and can be confirmed, and the item is still the last thing pressed. */
		onopen: () => void;
	}

	let { save, big = false, onopen }: Props = $props();

	/** The menu still shows it: a press that waited for the plan gives way to what came after. */
	let here = true;
	onMount(() => {
		save.look();
		return () => {
			here = false;
		};
	});

	const why = $derived(save.why);
	const note = $derived.by(() => {
		const { load, subject } = save;
		switch (load.kind) {
			case 'loading':
				return lookingNote;
			case 'failed':
				return unreadNote;
			case 'ready':
				return menuNote(load.value, subject.album);
		}
	});

	async function press(): Promise<void> {
		if (why === undefined && (await save.ready()) && here) {
			onopen();
		}
	}
</script>

<button
	type="button"
	role="menuitem"
	class="item"
	class:big
	data-menu-item
	data-testid="save-artwork"
	aria-disabled={why !== undefined}
	onclick={() => void press()}
>
	<span class="name">Save artwork to folder…</span>
	{#if why === undefined}
		<span class="note">{note}</span>
	{:else}
		<span class="why">{whyWords(why, save.subject)}</span>
	{/if}
</button>

<style>
	.item {
		padding: 9px 12px;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 2px;
		border: 0;
		border-radius: var(--radius-12);
		background: transparent;
		color: var(--text);
		font: 600 14px var(--font-sans);
		text-align: left;
	}

	.big {
		gap: 4px;
		padding: 12px;
		font-size: 15px;
	}

	.item:hover,
	.item:focus-visible {
		background: var(--hover);
	}

	.item[aria-disabled='true'] {
		cursor: default;
	}

	[aria-disabled='true'] .name {
		color: var(--text-label);
	}

	.note {
		font: 400 10.5px var(--font-mono);
		letter-spacing: 0.04em;
		color: var(--fox-text);
	}

	.why {
		font-size: 12.5px;
		font-weight: 400;
		line-height: 1.45;
		color: var(--text-meta);
	}
</style>
