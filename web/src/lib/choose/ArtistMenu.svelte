<!--
	The artist hero's ⋯, for administrators: its menu (Choose artwork…, Look again now, Not this
	artist…, Save artwork to folder…), the picker Choose artwork… reshapes it into, and the confirms of
	Not this artist and Save. One surface
	whose face changes in place (M4), never a second one or a sheet: on a phone the picker and the
	confirm are the menu itself at the phone's width, clear of the island.
-->
<script lang="ts">
	import { untrack } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import SaveConfirm from '#lib/artsave/SaveConfirm.svelte';
	import SaveItem from '#lib/artsave/SaveItem.svelte';
	import { artSaver } from '#lib/artsave/saver.svelte.ts';
	import Floating from '#lib/pages/Floating.svelte';
	import ArtworkPicker from './ArtworkPicker.svelte';
	import { chooser } from './chooser.svelte.ts';
	import NotThisArtist from './NotThisArtist.svelte';

	const open = $derived(chooser.current);
	const face = $derived(chooser.face);
	const phone = new MediaQuery('(max-width: 720px)', false);

	/** Each face's width at the size step 1. */
	const widths = { menu: 300, picker: 880, confirm: 520, save: 600 } as const;
	const width = $derived(widths[face]);

	$effect(() => {
		if (open === null) {
			untrack(() => {
				artSaver.forget();
			});
		}
	});

	/** Whose art Save would write. */
	const subject = $derived(
		open === null ? null : { album: false, id: open.artistId, name: open.name }
	);
	/** The face the box is drawn for: one that grows as what it says arrives reshapes to it. */
	const drawn = $derived(
		face === 'save'
			? `save-${String(artSaver.shown)}`
			: face === 'menu' && artSaver.why !== undefined
				? 'menu-why'
				: face
	);
	const labels = $derived({
		menu: `More for ${open?.name ?? ''}`,
		picker: 'Choose artwork',
		confirm: 'Not this artist',
		save: 'Save artwork to folder'
	});

	/** Where the confirm's foot goes when the picker opened it: the picker's own foot. */
	let pickerBottom = $state<number | null>(null);

	/** The page's size step: a 4K screen's surfaces are a step larger. */
	function step(): number {
		return (
			Number.parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--step')) || 1
		);
	}

	/**
	 * Each face keeps to the ⋯'s side: the menu under it (over it, on a phone), the picker below the
	 * nav, the confirm where the picker's foot was, the button that asked for it.
	 */
	const place = $derived.by(() => {
		if (open === null) {
			return { x: 0, y: 0, above: false };
		}
		const { anchor } = open;
		const k = step();
		const x = anchor.right - width * k;
		switch (face) {
			case 'menu':
				return phone.current
					? { x, y: anchor.top - 6, above: true }
					: { x, y: anchor.bottom + 8, above: false };
			case 'save':
				// At a phone's foot, in the thumb's reach: the box keeps itself clear of the island.
				return { x, y: phone.current ? innerHeight : 104 * k, above: false };
			case 'picker':
				return { x, y: phone.current ? 100 : 104 * k, above: false };
			case 'confirm':
				return pickerBottom === null
					? { x, y: anchor.bottom + 8, above: false }
					: { x, y: pickerBottom, above: true };
		}
	});
</script>

{#if open !== null}
	<Floating
		x={place.x}
		y={place.y}
		above={place.above}
		label={labels[face]}
		{width}
		face={drawn}
		full={face !== 'menu' && phone.current}
		look={face === 'confirm' ? 'danger' : face === 'save' ? 'files' : 'menu'}
		role={face === 'menu' ? 'menu' : 'dialog'}
		name="artist-menu"
		onclose={(refocus) => {
			if (chooser.busy !== null || artSaver.saving) {
				return;
			}
			// Esc on the confirm goes back to where it came from; a press elsewhere closes it all.
			if (refocus && face === 'confirm') {
				chooser.keep();
				return;
			}
			chooser.close(refocus);
		}}
	>
		{#if face === 'picker'}
			<ArtworkPicker
				{open}
				phone={phone.current}
				onconfirm={(bottom) => {
					pickerBottom = bottom;
					chooser.confirm();
				}}
			/>
		{:else if face === 'confirm'}
			<NotThisArtist {open} phone={phone.current} />
		{:else if face === 'save' && subject !== null && artSaver.plan !== undefined}
			<SaveConfirm
				{subject}
				plan={artSaver.plan}
				phone={phone.current}
				onclose={() => {
					chooser.close(true);
				}}
			/>
		{:else}
			<p class="note">ARTWORK · ADMINS</p>
			<button
				type="button"
				role="menuitem"
				class="item"
				data-menu-item
				onclick={() => {
					chooser.choose();
				}}
			>
				Choose artwork…
			</button>
			{#if artSaver.can && subject !== null}
				<SaveItem
					{subject}
					big
					onopen={() => {
						chooser.save();
					}}
				/>
			{/if}
			{#if open.mbid !== undefined}
				<button
					type="button"
					role="menuitem"
					class="item"
					data-menu-item
					onclick={() => void chooser.lookAgain()}
				>
					Look again now
				</button>
				<button
					type="button"
					role="menuitem"
					class="item danger"
					data-menu-item
					onclick={() => {
						pickerBottom = null;
						chooser.confirm();
					}}
				>
					Not this artist…
				</button>
			{/if}
		{/if}
	</Floating>
{/if}

<style>
	.note {
		padding: 6px 12px 4px;
		font-family: var(--font-mono);
		font-size: 10.5px;
		letter-spacing: 0.08em;
		color: var(--text-label);
	}

	.item {
		height: 44px;
		padding: 0 12px;
		display: flex;
		align-items: center;
		border: 0;
		border-radius: var(--radius-12);
		background: transparent;
		color: var(--text);
		font: 600 15px var(--font-sans);
		text-align: left;
	}

	.item:hover,
	.item:focus-visible {
		background: var(--hover);
	}

	.danger {
		color: var(--danger);
	}

	.danger:hover,
	.danger:focus-visible {
		background: var(--danger-wash);
	}
</style>
