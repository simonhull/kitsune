<!--
	The toast Choose cover leaves: the write going, song by song, then how many songs took the cover,
	with Undo for exactly that write; then what Undo put back.
-->
<script lang="ts">
	import { coverToastMs, coverWriter } from '#lib/albumcover/cover.svelte.ts';
	import Toast from './Toast.svelte';

	const toast = $derived(coverWriter.toast);
</script>

<Toast
	{toast}
	ms={coverToastMs}
	testid="cover-toast"
	wraps
	onundo={toast?.undo === undefined ? undefined : () => void coverWriter.undo()}
	ondismiss={() => {
		coverWriter.dismiss();
	}}
>
	{toast?.words}{#if toast !== null && toast.album !== ''}&nbsp;<i>{toast.album}</i>{/if}
</Toast>
