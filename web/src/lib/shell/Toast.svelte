<!--
	The pill a toast is: above the highest thing at the foot of the screen, born at the floor at its
	own width, with a fox line draining while it stays. Its face changing under the same `id` reshapes
	it in place (Undo becoming what it did); a new `id` is born in front of the one giving way. It
	ends in Undo while there is something to take back, else in a way to dismiss it.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { reshapeOn } from '#lib/morph/reshapeOn.svelte.ts';
	import { SurfaceSlot } from '#lib/morph/surface.ts';
	import { floorElements, floors } from './floor.svelte.ts';
	import Icon from './Icon.svelte';

	interface Props {
		/** The toast showing; null for none. Its content as a whole is its face. */
		toast: { id: number; failed: boolean } | null;
		/** How long it stays, in milliseconds. */
		ms: number;
		testid: string;
		/** Never narrower than the player island's words. */
		wide?: boolean;
		/** On a phone its words take a second line in place of an ellipsis. */
		wraps?: boolean;
		/** Set while there is something to take back. */
		onundo?: (() => void) | undefined;
		ondismiss: () => void;
		children: Snippet;
	}

	let {
		toast,
		ms,
		testid,
		wide = false,
		wraps = false,
		onundo,
		ondismiss,
		children
	}: Props = $props();

	const surface = new SurfaceSlot({ floor: true, quick: true });
	const face = $derived(toast === null ? '' : JSON.stringify(toast));
	reshapeOn(
		surface,
		() => toast?.id,
		() => face
	);

	/** How far up it sits: above the highest thing at the foot of the screen. */
	let lift = $state(24);

	$effect(() => {
		void floors.moved;
		void floorElements.size;
		void toast?.id;
		let top = window.innerHeight;
		for (const element of floorElements) {
			const box = element.getBoundingClientRect();
			if (box.height > 0) {
				top = Math.min(top, box.top);
			}
		}
		lift = window.innerHeight - top + 20;
	});
</script>

{#if toast !== null}
	{#key toast.id}
		<div
			class="toast"
			{@attach surface.attach}
			class:failed={toast.failed}
			class:wide
			class:wraps
			role="status"
			data-testid={testid}
			style:bottom={`calc((${String(lift)}px + env(safe-area-inset-bottom)) / var(--step))`}
			style:--drain={`${String(ms)}ms`}
		>
			<span class="words">{@render children()}</span>
			{#if onundo !== undefined}
				<button type="button" class="undo" onclick={onundo}>Undo</button>
			{:else}
				<button type="button" class="close" aria-label="Dismiss" onclick={ondismiss}>
					<Icon name="close" size={14} />
				</button>
			{/if}
			{#key face}<span class="drain" aria-hidden="true"></span>{/key}
		</div>
	{/key}
{/if}

<style>
	.toast {
		position: fixed;
		z-index: 4;
		left: 50%;
		width: max-content;
		max-width: min(640px, calc(100vw - 32px));
		box-sizing: border-box;
		display: flex;
		align-items: center;
		gap: 14px;
		padding: 10px 10px 10px 20px;
		border-radius: var(--radius-pill);
		overflow: hidden;
		background: var(--card-raised);
		border: 1px solid var(--edge-raised);
		box-shadow: var(--shadow-float);
		transform: translateX(-50%);
		/* A step larger at 4K, with the page: its lift is divided back out. */
		zoom: var(--step);
	}

	.wide {
		min-width: min(460px, calc(100vw - 32px));
	}

	.words {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		font-size: 14px;
	}

	.failed .words {
		color: var(--danger);
	}

	button {
		flex: none;
		height: 36px;
		border: 0;
		border-radius: var(--radius-pill);
		font: 700 14px var(--font-sans);
		cursor: pointer;
	}

	.undo {
		padding: 0 16px;
		background: color-mix(in srgb, var(--fox) 16%, transparent);
		color: var(--fox-text);
	}

	.undo:hover {
		background: color-mix(in srgb, var(--fox) 24%, transparent);
	}

	.close {
		width: 36px;
		display: grid;
		place-items: center;
		background: var(--hover);
		color: var(--text-secondary);
	}

	.drain {
		position: absolute;
		left: 0;
		right: 0;
		bottom: 0;
		height: 2px;
		transform-origin: left;
		background: var(--fox);
		animation: drain var(--drain) linear forwards;
	}

	.failed .drain {
		background: var(--danger);
	}

	@keyframes drain {
		to {
			transform: scaleX(0);
		}
	}

	@media (max-width: 720px) {
		.wraps {
			width: calc(100vw - 32px);
		}

		.wraps .words {
			white-space: normal;
			font-size: 13px;
			font-weight: 600;
			line-height: 1.25;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.drain {
			animation: none;
		}
	}
</style>
