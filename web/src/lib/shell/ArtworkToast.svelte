<!--
	The toast Choose artwork leaves: a pin, an unpin, an upload, Look again now, Not this artist, or
	why one failed.
-->
<script lang="ts">
	import { artworkToastMs, chooser } from '#lib/choose/chooser.svelte.ts';
	import Toast from './Toast.svelte';

	const toast = $derived(chooser.toast);
</script>

<Toast
	{toast}
	ms={artworkToastMs}
	testid="artwork-toast"
	wide
	ondismiss={() => {
		chooser.dismiss();
	}}
>
	{#each toast?.words ?? [] as part, i (i)}{#if part.bold === true}<b>
				{part.text}
			</b>{:else}{part.text}{/if}{/each}
</Toast>

<style>
	b {
		font-weight: 700;
	}
</style>
