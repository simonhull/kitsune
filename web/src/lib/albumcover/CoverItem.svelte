<!--
	"Choose cover…" in an album's ⋯. It looks at the album's songs as the menu opens, and says how
	many a cover goes into. When none can be written, it stays, dimmed, with why under it: the
	administrator learns what to change.
-->
<script lang="ts">
	import { onMount } from 'svelte';
	import type { CoverChoice } from './cover.svelte.ts';
	import { lookingNote, menuNote, unreadNote, whyWords } from './words.ts';

	interface Props {
		/** What this opening of the menu holds. */
		choice: CoverChoice;
		/** What the album shows is here and a cover can be written, and the item is still the last thing pressed. */
		onopen: () => void;
	}

	let { choice, onopen }: Props = $props();

	/** The menu still shows it: a press that waited gives way to what came after. */
	let here = true;
	onMount(() => {
		choice.look();
		return () => {
			here = false;
		};
	});

	const why = $derived(choice.cover?.why);
	const note = $derived.by(() => {
		const { load } = choice;
		switch (load.kind) {
			case 'loading':
				return lookingNote;
			case 'failed':
				return unreadNote;
			case 'ready':
				return menuNote(load.value);
		}
	});

	async function press(): Promise<void> {
		if (why === undefined && (await choice.ready()) && here) {
			onopen();
		}
	}
</script>

<button
	type="button"
	role="menuitem"
	class="item"
	data-menu-item
	data-testid="choose-cover"
	aria-disabled={why !== undefined}
	onclick={() => void press()}
>
	<span class="name">Choose cover…</span>
	{#if why === undefined}
		<span class="note">{note}</span>
	{:else}
		<span class="why">{whyWords(why)}</span>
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
