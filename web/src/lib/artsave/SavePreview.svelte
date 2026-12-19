<!--
	A saved file's preview, at the shape it will be: square files square, a backdrop 16:9, a banner
	3:1, and art with alpha on the checker, so its transparency shows as what it is.
-->
<script lang="ts">
	import Picture from '#lib/art/Picture.svelte';
	import type { PictureKind } from '#lib/art/art.ts';
	import Cover from '#lib/cover/Cover.svelte';
	import type { Picture as Image } from '#lib/library/source.ts';
	import { library } from '#lib/library/library.svelte.ts';
	import type { ArtSaveKind } from './types.ts';

	interface Props {
		kind: ArtSaveKind;
		/** Absent for an album's own cover, which its page draws. */
		image: Image | undefined;
		/** The album whose own cover stands in with no image. */
		albumId: string | undefined;
	}

	let { kind, image, albumId }: Props = $props();

	/** The ladder it is drawn from: a banner's is a backdrop's, the Archive's front a cover's. */
	const pictureKind: PictureKind = $derived(
		kind === 'banner' ? 'background' : kind === 'cover' ? 'back' : kind
	);
	const checked = $derived(kind === 'logo' || kind === 'disc');
</script>

<span class="preview" aria-hidden="true">
	<span class={['frame', kind]} class:checked>
		{#if image !== undefined}
			<Picture
				{image}
				kind={pictureKind}
				box={96}
				fit={checked ? 'contain' : 'cover'}
				ground={!checked}
			/>
		{:else if kind === 'cover' && albumId !== undefined}
			<Cover {albumId} entry={library.entry(albumId)} place="small" />
		{/if}
	</span>
</span>

<style>
	.preview {
		flex: none;
		width: var(--preview-width);
		height: var(--preview-height);
		display: flex;
		align-items: center;
	}

	.frame {
		position: relative;
		height: 100%;
		aspect-ratio: 1;
		overflow: hidden;
		border-radius: 8px;
		background: var(--card-raised);
		box-shadow: inset 0 0 0 1px var(--edge-card);
	}

	.background,
	.logo {
		width: 100%;
		aspect-ratio: auto;
	}

	.banner {
		width: 100%;
		height: auto;
		aspect-ratio: 3;
		border-radius: 6px;
	}

	.checked {
		background: repeating-conic-gradient(var(--card-raised) 0 25%, var(--hover) 0 50%) 0 0 / 16px
			16px;
	}

	.checked :global(.picture) {
		inset: 6%;
		border-radius: 0;
	}
</style>
