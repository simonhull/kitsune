<!--
	The toast an album's ReplayGain run leaves once its files are written (board D): how many, of
	which album, and Undo for exactly that run. An undo's own end, and a refusal, say so here too.
-->
<script lang="ts">
	import { replayGain, toastMs } from '#lib/replaygain/gain.svelte.ts';
	import Toast from './Toast.svelte';

	const toast = $derived(replayGain.toast);
</script>

<Toast
	{toast}
	ms={toastMs}
	testid="gain-toast"
	onundo={toast?.undo === undefined
		? undefined
		: () => {
				replayGain.undoToast();
			}}
	ondismiss={() => {
		replayGain.dismiss();
	}}
>
	{toast?.words}{#if toast !== null && toast.album !== ''}&nbsp;<i>{toast.album}</i>{/if}
</Toast>
