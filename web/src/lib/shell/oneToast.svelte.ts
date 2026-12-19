import { untrack } from 'svelte';

/** Something that shows a toast, and can take it away. */
interface Toasts {
	readonly toast: { readonly id: number } | null;
	dismiss(): void;
}

/**
 * One toast at a time: whichever came last stays, and every other goes. One changing in place, under
 * the same `id`, is the same toast. Call while a component is set up.
 */
export function newestToastOnly(owners: readonly Toasts[]): void {
	for (const owner of owners) {
		const id = $derived(owner.toast?.id);
		$effect(() => {
			if (id !== undefined) {
				untrack(() => {
					for (const other of owners) {
						if (other !== owner) {
							other.dismiss();
						}
					}
				});
			}
		});
	}
}
