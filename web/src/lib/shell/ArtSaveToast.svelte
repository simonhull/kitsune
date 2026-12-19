<!--
	The toast Save artwork to folder leaves: what was written, what it replaced and what it couldn't
	write, with Undo for exactly that save; then what Undo took back out.
-->
<script lang="ts">
	import { MediaQuery } from 'svelte/reactivity';
	import { artSaver, artSaveToastMs } from '#lib/artsave/saver.svelte.ts';
	import Toast from './Toast.svelte';

	const toast = $derived(artSaver.toast);
	const phone = new MediaQuery('(max-width: 720px)', false);
</script>

<Toast
	{toast}
	ms={artSaveToastMs}
	testid="art-save-toast"
	wraps
	onundo={toast?.undo === undefined ? undefined : () => void artSaver.undo()}
	ondismiss={() => {
		artSaver.dismiss();
	}}
>
	<b>{phone.current ? toast?.words.phone : toast?.words.wide}</b>
</Toast>

<style>
	b {
		font-weight: 600;
	}
</style>
