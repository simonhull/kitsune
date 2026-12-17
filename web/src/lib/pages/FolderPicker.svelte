<!--
	The folder picker: a browser of what the server can see. It buds from the control that opened it
	(Add folder…, Save in the library's Change folder), centred where it lands, over a backdrop that
	dims where it stands; it is no native modal, which can only appear from nowhere.
-->
<script lang="ts">
	import { tick } from 'svelte';
	import { SurfaceSlot } from '#lib/morph/surface.ts';
	import { library } from '#lib/library/library.svelte.ts';
	import type { FolderKind, FolderListing } from '#lib/library/source.ts';
	import { checkLine, crumbsOf, kindNote } from './serverForm.ts';

	/** The folder picker: a browser of what the server can see, directories only. */
	interface Props {
		open: boolean;
		onadd: (path: string) => void;
		onclose: () => void;
		/**
		 * Limits it to the library's folders: it opens on the first, only folders in them can be
		 * chosen, and only those, or the way to them, can be opened. Choosing says `choose`.
		 */
		within?: readonly string[] | undefined;
		/** Its heading, and the choose button's word, in place of Add a folder and Add. */
		title?: string;
		choose?: string;
	}

	let { open, onadd, onclose, within, title = 'Add a folder', choose = 'Add' }: Props = $props();

	let dialog = $state<HTMLElement | undefined>();
	const surface = new SurfaceSlot();
	const dim = new SurfaceSlot({ still: true });
	/** What had the focus before it opened, which gets it back. */
	let opener: HTMLElement | null = null;
	let listing = $state.raw<FolderListing | null>(null);
	let reading = $state(false);
	let trouble = $state('');
	/** The last path asked for: an answer for an older one is dropped. */
	let asked = '';

	const addable = $derived(
		listing !== null &&
			(within === undefined
				? listing.kind === 'folder' && listing.path !== '/'
				: listing.kind === 'library' || listing.kind === 'inside')
	);

	async function go(path: string): Promise<void> {
		asked = path;
		reading = true;
		trouble = '';
		try {
			const next = await library.folders(path);
			if (asked === path) {
				listing = next;
			}
		} catch {
			if (asked === path) {
				trouble = 'That folder can’t be read by the server.';
			}
		} finally {
			if (asked === path) {
				reading = false;
			}
		}
	}

	let shown = false;
	$effect(() => {
		if (open && !shown) {
			shown = true;
			opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
			void go(within?.[0] ?? '/');
			void tick().then(() => {
				dialog?.focus();
			});
		} else if (!open && shown) {
			shown = false;
			opener?.focus();
		}
	});

	/** A modal's keys: Esc closes it, and Tab goes round inside it. */
	function keys(event: KeyboardEvent): void {
		if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			onclose();
			return;
		}
		if (event.key !== 'Tab' || dialog === undefined) {
			return;
		}
		const all = [...dialog.querySelectorAll<HTMLElement>('button:not(:disabled), input')];
		const first = all.at(0);
		const last = all.at(-1);
		if (event.shiftKey && (document.activeElement === first || document.activeElement === dialog)) {
			event.preventDefault();
			last?.focus();
		} else if (!event.shiftKey && document.activeElement === last) {
			event.preventDefault();
			first?.focus();
		}
	}

	function enterable(kind: FolderKind): boolean {
		if (within !== undefined) {
			return kind === 'library' || kind === 'inside' || kind === 'holds';
		}
		return kind !== 'data' && kind !== 'config';
	}
</script>

{#if open}
	<!-- A press outside is the pointer's way out; Esc the keyboard's. -->
	<div class="backdrop" aria-hidden="true" {@attach dim.attach} onclick={onclose}></div>
	<div
		bind:this={dialog}
		class="dialog"
		role="dialog"
		aria-modal="true"
		aria-labelledby="picker-title"
		tabindex="-1"
		{@attach surface.attach}
		onkeydown={keys}
	>
		<div class="picker">
			<div>
				<p class="mono eyebrow">WHAT THE SERVER CAN SEE</p>
				<h2 id="picker-title">{title}</h2>
			</div>

			<nav aria-label="Path" class="crumbs">
				{#each crumbsOf(listing?.path ?? '/') as crumb, index (crumb.path)}
					{#if index > 0}<span class="sep" aria-hidden="true">›</span>{/if}
					<button
						type="button"
						class="crumb mono"
						class:here={crumb.path === listing?.path}
						aria-current={crumb.path === listing?.path ? 'location' : undefined}
						onclick={() => void go(crumb.path)}
					>
						{crumb.name}
					</button>
				{/each}
			</nav>

			<div class="list" aria-busy={reading}>
				{#if listing !== null}
					{#each listing.folders as folder (folder.name)}
						{@const note = kindNote(folder.kind)}
						<button
							type="button"
							class="row"
							class:off={folder.kind !== 'folder'}
							disabled={!enterable(folder.kind)}
							onclick={() => void go(folder.path)}
						>
							<svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true">
								<path
									d="M3 6.5A1.5 1.5 0 0 1 4.5 5h4.6l2 2.2h8.4A1.5 1.5 0 0 1 21 8.7v9.8a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5z"
								></path>
							</svg>
							<span class="name mono">{folder.name}</span>
							{#if note !== ''}<span class="note">{note}</span>{/if}
							{#if enterable(folder.kind)}<span class="go" aria-hidden="true">›</span>{/if}
						</button>
					{:else}
						<p class="quiet">No folders in here.</p>
					{/each}
				{:else if !reading}
					<p class="quiet">{trouble}</p>
				{/if}
			</div>

			{#if listing !== null}
				<div class="check" role="status">
					{#if addable}
						<svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true">
							<path class="tick" d="M5 12.5l4.5 4.5L19 7.5"></path>
						</svg>
					{/if}
					<span>
						{trouble !== ''
							? trouble
							: within === undefined
								? checkLine(listing)
								: addable
									? `It goes in ${listing.path}.`
									: 'Open one of the library’s folders.'}
					</span>
				</div>
			{/if}

			<p class="aside">
				Under Docker these are the container’s paths: only what compose.yaml mounts shows up.
				Folders only, no file names.
			</p>

			<div class="buttons">
				<button type="button" class="cancel" onclick={onclose}>Cancel</button>
				<button
					type="button"
					class="add"
					disabled={!addable || reading}
					onclick={() => {
						if (listing !== null) onadd(listing.path);
					}}
				>
					{addable && listing !== null && listing.path.length <= 28
						? `${choose} ${listing.path}`
						: addable
							? `${choose} this folder`
							: choose}
				</button>
			</div>
		</div>
	</div>
{/if}

<style>
	.dialog {
		position: fixed;
		z-index: 41;
		inset: 0;
		box-sizing: border-box;
		width: min(600px, calc(100vw - 32px));
		height: fit-content;
		max-height: calc(100dvh - 48px);
		margin: auto;
		padding: 0;
		border: 1px solid var(--edge-raised);
		border-radius: var(--radius-32);
		background: var(--card);
		color: var(--text);
		box-shadow: var(--shadow-float);
		overflow: auto;
	}

	.dialog:focus {
		outline: none;
	}

	.backdrop {
		position: fixed;
		z-index: 40;
		inset: 0;
		background: color-mix(in srgb, var(--ground) 72%, transparent);
		backdrop-filter: blur(6px);
	}

	.picker {
		padding: 36px;
		display: flex;
		flex-direction: column;
		gap: 20px;
	}

	.mono {
		font-family: var(--font-mono);
	}

	.eyebrow {
		font-size: var(--type-mono);
		letter-spacing: 0.08em;
		color: var(--text-meta);
	}

	h2 {
		margin-top: 10px;
		font-size: var(--type-section);
		font-weight: 800;
		letter-spacing: var(--tracking-section);
	}

	.crumbs {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px;
	}

	.sep {
		color: var(--text-label);
	}

	.crumb {
		min-height: 32px;
		padding: 6px 10px;
		border: 0;
		border-radius: var(--radius-pill);
		background: var(--fill);
		color: var(--text);
		font-size: 14px;
		cursor: pointer;
	}

	.crumb.here {
		background: color-mix(in srgb, var(--fox) 16%, transparent);
	}

	.list {
		display: flex;
		flex-direction: column;
		gap: 4px;
		max-height: 360px;
		min-height: 120px;
		overflow-y: auto;
		transition: opacity var(--morph-fast) var(--curve-morph);
	}

	.list[aria-busy='true'] {
		opacity: 0.55;
	}

	.row {
		flex: none;
		display: flex;
		align-items: center;
		gap: 14px;
		height: 56px;
		padding: 0 18px;
		border: 0;
		border-radius: var(--radius-16);
		background: transparent;
		color: var(--text);
		font: inherit;
		font-size: 14px;
		text-align: left;
		cursor: pointer;
	}

	.row:hover:not(:disabled) {
		background: var(--hover);
	}

	.row:focus-visible {
		outline: 2px solid var(--fox-line);
		outline-offset: -2px;
	}

	.row path {
		fill: none;
		stroke: currentcolor;
		stroke-width: 1.8;
	}

	.row.off {
		color: var(--text-label);
	}

	.row:disabled {
		cursor: default;
	}

	.name {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}

	.note {
		font-size: 12px;
		color: var(--text-meta);
	}

	.go {
		color: var(--text-label);
	}

	.quiet {
		padding: 16px 18px;
		font-size: 14px;
		color: var(--text-meta);
	}

	.check {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 16px 18px;
		border-radius: var(--radius-20);
		background: var(--input);
		font-size: 14px;
		line-height: 1.5;
		color: var(--text-secondary);
	}

	.check svg {
		flex: none;
	}

	.tick {
		fill: none;
		stroke: var(--fox-text);
		stroke-width: 2.2;
		stroke-linecap: round;
		stroke-linejoin: round;
	}

	.aside {
		font-size: 13px;
		line-height: 1.5;
		color: var(--text-meta);
	}

	.buttons {
		display: flex;
		justify-content: flex-end;
		gap: 10px;
	}

	.buttons button {
		height: 52px;
		border: 0;
		border-radius: var(--radius-pill);
		font: inherit;
		font-size: 15px;
		cursor: pointer;
	}

	.cancel {
		padding: 0 22px;
		background: transparent;
		color: var(--text-secondary);
		font-weight: 600;
	}

	.add {
		max-width: 100%;
		padding: 0 26px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		background: var(--fox);
		color: var(--fox-ink);
		font-weight: 700;
	}

	.add:disabled {
		opacity: 0.45;
		cursor: default;
	}

	@media (max-width: 720px) {
		.picker {
			padding: 24px 20px;
		}

		h2 {
			font-size: 28px;
		}
	}
</style>
