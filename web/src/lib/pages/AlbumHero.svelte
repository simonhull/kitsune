<script lang="ts">
	import { untrack } from 'svelte';
	import { discArtFor } from '#lib/art/art.ts';
	import ArtistThumb from '#lib/art/ArtistThumb.svelte';
	import Picture from '#lib/art/Picture.svelte';
	import Cover from '#lib/cover/Cover.svelte';
	import { emWidth } from '#lib/library/fit.ts';
	import { resolve } from '$app/paths';
	import { albumStars } from '#lib/library/albumStars.ts';
	import { albumFacts } from '#lib/library/format.ts';
	import { library } from '#lib/library/library.svelte.ts';
	import type { Album, AlbumEntry } from '#lib/library/source.ts';
	import { morph } from '#lib/morph/registry.ts';
	import { player } from '#lib/player/player.svelte.ts';
	import { shuffles } from '#lib/shuffle/session.svelte.ts';
	import { albumSource } from '#lib/shuffle/sources.ts';
	import Icon from '#lib/shell/Icon.svelte';
	import StarsShown from '#lib/shell/StarsShown.svelte';
	import { albumMenu } from './albumMenu.svelte.ts';

	interface Props {
		albumId: string;
		/** The list entry: present on the first frame when we came from a list. */
		entry: AlbumEntry | undefined;
		/** The full album, once it has streamed in. */
		album: Album | undefined;
		/** Opens the tag editor. Left out for anyone who can't edit. */
		edit: (() => void) | undefined;
	}

	let { albumId, entry, album, edit }: Props = $props();

	/** Until the album streams in, and on a compilation, the name is plain text. */
	const owners = $derived(album?.artists ?? []);
	const meta = $derived(album === undefined ? '' : albumFacts(album, album));
	const playable = $derived(album !== undefined && album.tracks.length > 0);
	const sounding = $derived(
		player.queue?.album.id === albumId && player.queue.albums === undefined && player.sounding
	);
	const stars = $derived(album === undefined ? null : albumStars(album.tracks, library.marks));
	/** The first disc's art, out of its sleeve behind the cover, toward the words. */
	const disc = $derived(album === undefined ? undefined : discArtFor(album, undefined));
	/** Comes out once, when the cover has landed: a picture of the page never replays it. */
	let sleeve = $state(true);

	/** The one owner's thumb beside their name, from their page, read when the browser is idle. */
	const owner = $derived(owners.length === 1 ? owners[0] : undefined);
	$effect(() => {
		if (owner !== undefined) {
			untrack(() => {
				library.wantThumbs([owner.id]);
			});
		}
	});

	function play(): void {
		if (album !== undefined) {
			player.playOrToggle(album);
		}
	}

	/** What Shuffle shuffles: this album, each song once, by the person's rules. */
	const shuffleSource = $derived(album === undefined ? undefined : albumSource(album));
	// The first song is picked as the album arrives, so a press plays at once.
	$effect(() => {
		if (shuffleSource !== undefined) {
			void shuffles.prime(shuffleSource);
		}
	});

	function shuffle(): void {
		if (shuffleSource !== undefined) {
			shuffles.start(shuffleSource);
			void shuffles.prime(shuffleSource);
		}
	}
</script>

<section aria-label="Album" class="hero stepped">
	{#if disc !== undefined}
		<span
			class="disc"
			class:sleeve
			aria-hidden="true"
			onanimationend={() => {
				sleeve = false;
			}}
		>
			<Picture image={disc.image} kind="disc" box={330} fit="contain" />
		</span>
	{/if}
	<div
		class="art"
		data-morph-part="art"
		use:morph={{ id: `cover:${albumId}`, slot: 'hero', kind: 'cover' }}
	>
		<Cover {albumId} {entry} place="stage" />
	</div>
	{#if album?.extras?.coverSource === 'coverartarchive'}
		<!-- What the Cover Art Archive asks: say where the cover came from, under it. -->
		<a
			class="cover-credit"
			href="https://coverartarchive.org/"
			target="_blank"
			rel="noreferrer noopener"
			data-morph-part="art"
			data-morph-key="cover-credit"
		>
			COVER FROM THE COVER ART ARCHIVE ›
		</a>
	{/if}
	<div class="words" data-morph-part="words">
		<span class="meta" class:ready={album !== undefined}>{meta}&nbsp;</span>
		<!-- The fit divides by the words' width, known before layout: the first frame is final. -->
		<h1
			title={entry?.title}
			style:--width={emWidth(entry?.title ?? '', 900, -0.07)}
			use:morph={{ id: `title:${albumId}`, slot: 'hero', kind: 'title' }}
		>
			{entry?.title ?? ''}
		</h1>
		<div class="actions">
			<button
				type="button"
				class="play"
				aria-label={`${sounding ? 'Pause' : 'Play'} ${entry?.title ?? 'album'}`}
				disabled={!playable}
				onclick={play}
				use:morph={{ id: `play:${albumId}`, slot: 'hero', kind: 'control' }}
			>
				<Icon name={sounding ? 'pause' : 'play'} size={28} />
			</button>
			<span class="artist">
				{#if owner !== undefined}
					<ArtistThumb
						artistId={owner.id}
						name={owner.name}
						thumb={library.artistThumb(owner.id)}
						size={28}
						slot="hero"
					/>
				{/if}
				<!-- The album's artist line is its artist's name too, which their page's headline answers. -->
				<span
					class="name"
					use:morph={{
						id: `artist:${albumId}`,
						slot: 'hero',
						kind: 'title',
						also: owners.length === 1 ? [`name:${owners[0].id}`] : []
					}}
				>
					{#if owners.length === 1}
						<!-- The album's own spelling of the name, which a shared artist row can differ from. -->
						<a href={resolve('/artists/[id]', { id: owners[0].id })}>{entry?.artist}</a>
					{:else if owners.length > 1}
						{#each owners as owner, index (owner.id)}
							{index === 0 ? '' : ', '}<a href={resolve('/artists/[id]', { id: owner.id })}>
								{owner.name}
							</a>
						{/each}
					{:else}
						{entry?.artist ?? ''}
					{/if}
				</span>
			</span>
			<button type="button" class="ghost" disabled={!playable} onclick={shuffle}>Shuffle</button>
			{#if edit !== undefined}
				<button type="button" class="ghost" disabled={!playable} onclick={edit}>Edit tags</button>
			{/if}
			{#if entry !== undefined}
				{@const held = entry}
				<button
					type="button"
					class="ghost round"
					aria-label={`More for ${held.title}`}
					aria-haspopup="menu"
					onclick={(event) => {
						const { left, bottom } = event.currentTarget.getBoundingClientRect();
						albumMenu.open(held, left, bottom + 6);
					}}
				>
					<svg width="18" height="18" viewBox="0 0 24 24" aria-hidden="true">
						<circle cx="5" cy="12" r="1.8"></circle><circle cx="12" cy="12" r="1.8"></circle><circle
							cx="19"
							cy="12"
							r="1.8"
						></circle>
					</svg>
				</button>
			{/if}
			{#if stars !== null}
				<!-- Worked out from the songs, never set: so it reads, and doesn't press. -->
				<span class="rating">
					<span class="glyphs"><StarsShown {stars} empty="dim" /></span>
					<span class="from" aria-hidden="true">
						{stars.mean} · FROM {stars.rated} OF {stars.of}
						{stars.of === 1 ? 'SONG' : 'SONGS'}
					</span>
				</span>
			{/if}
		</div>
	</div>
</section>

<style>
	/* The stage spans the window: its words and cover keep to the frame's gutter, or 64 at least. */
	.hero {
		--hero-pad: max(64px, var(--gutter));
		--hero-cover: calc(380px * var(--step));
		--hero-type: var(--type-hero);

		container-type: inline-size;
		position: relative;
		height: var(--hero-height);
		transition: height var(--morph-slow) var(--curve-settle);
	}

	.art {
		position: absolute;
		right: var(--hero-pad);
		top: calc(120px * var(--step));
		width: var(--hero-cover);
		height: var(--hero-cover);
		border-radius: var(--radius-24);
		overflow: hidden;
		box-shadow: var(--shadow-hero);
		transition:
			width var(--morph-slow) var(--curve-settle),
			height var(--morph-slow) var(--curve-settle),
			top var(--morph-slow) var(--curve-settle);
	}

	/* The disc, half out of its sleeve: behind the cover, toward the words, still. */
	.disc {
		position: absolute;
		right: var(--hero-pad);
		top: calc(120px * var(--step));
		width: var(--hero-cover);
		height: var(--hero-cover);
		pointer-events: none;
		scale: 0.86;
		translate: calc(var(--hero-cover) * -0.34) 0;
	}

	.disc.sleeve {
		animation: sleeve var(--morph) var(--curve-settle) 560ms both;
	}

	@keyframes sleeve {
		from {
			opacity: 0;
			translate: 0 0;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.disc.sleeve {
			animation: none;
		}
	}

	.cover-credit {
		position: absolute;
		right: var(--hero-pad);
		top: calc(120px * var(--step) + var(--hero-cover) + 14px);
		min-height: var(--target);
		display: flex;
		align-items: center;
		font-family: var(--font-mono);
		font-size: calc(11px * var(--step));
		letter-spacing: 0.08em;
		color: var(--wash);
	}

	.cover-credit:hover {
		color: var(--accent);
	}

	.words {
		position: absolute;
		left: var(--hero-pad);
		right: var(--hero-pad);
		bottom: calc(120px * var(--step));
		display: flex;
		flex-direction: column;
		gap: calc(18px * var(--step));
		transition: bottom var(--morph-slow) var(--curve-settle);
	}

	.meta {
		font-family: var(--font-mono);
		font-size: calc(13px * var(--step));
		color: var(--wash);
		opacity: 0;
		transition: opacity var(--morph-fast);
	}

	.meta.ready {
		opacity: 1;
	}

	/*
	 * One line, fit by length, while it can stay headline-sized; past that two lines at a floor.
	 * The padding keeps descenders out of the clip: this line height is tighter than the glyphs.
	 */
	h1 {
		--room: calc(100cqw - 2 * var(--hero-pad) - var(--hero-cover) - 32px);
		--fit: calc(var(--room) / max(var(--width), 1));

		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow: hidden;
		width: fit-content;
		max-width: var(--room);
		padding-bottom: 0.09em;
		margin-bottom: -0.09em;
		font-size: max(min(var(--hero-type), var(--fit)), clamp(32px, var(--fit) * 2, 44px));
		font-weight: 900;
		letter-spacing: var(--tracking-hero);
		line-height: 0.92;
		text-wrap: balance;
		transition: font-size var(--morph-slow) var(--curve-settle);
	}

	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 14px;
	}

	.play {
		width: calc(72px * var(--step));
		height: calc(72px * var(--step));
		border: 0;
		border-radius: 50%;
		background: var(--accent);
		color: var(--on-accent);
		display: flex;
		align-items: center;
		justify-content: center;
		box-shadow: 0 16px 40px color-mix(in srgb, var(--accent) 30%, transparent);
	}

	/* As wide as the words, whatever room the row gives the artist: a flight measures this. */
	.name {
		display: inline-block;
		max-width: 100%;
	}

	/* The name on the stage, and 44px to press however small it gets. */
	.name a {
		position: relative;
	}

	.name a::after {
		content: '';
		position: absolute;
		inset: -11px 0;
	}

	.name a:hover {
		color: var(--accent);
	}

	/* Only until the tracks stream in, which is usually before anyone could press it. */
	.play:disabled {
		cursor: default;
	}

	.artist {
		min-width: 0;
		display: flex;
		align-items: center;
		gap: calc(12px * var(--step));
		font-size: calc(22px * var(--step));
		font-weight: 700;
		letter-spacing: var(--tracking-title);
		margin-right: 12px;
		overflow-wrap: anywhere;
	}

	.ghost {
		height: var(--target);
		padding: 0 calc(18px * var(--step));
		border-radius: var(--radius-pill);
		border: 1px solid var(--edge-strong);
		background: color-mix(in srgb, var(--ground) 30%, transparent);
		color: var(--text);
		font-size: calc(14px * var(--step));
		font-weight: 600;
		display: flex;
		align-items: center;
		justify-content: center;
	}

	.ghost.round {
		width: var(--target);
		padding: 0;
	}

	.round svg {
		width: calc(18px * var(--step));
		height: calc(18px * var(--step));
		fill: currentColor;
	}

	.ghost:disabled {
		color: var(--text-label);
		cursor: default;
	}

	.rating {
		margin-left: 14px;
		display: flex;
		align-items: baseline;
		gap: 8px;
	}

	.glyphs {
		font-size: calc(18px * var(--step));
		color: var(--accent);
	}

	.from {
		font-family: var(--font-mono);
		font-size: var(--type-mono);
		color: var(--text-secondary);
		white-space: nowrap;
	}

	@media (max-width: 820px) {
		.hero {
			--hero-pad: 16px;

			height: auto;
			padding: 96px var(--hero-pad) 96px;
			display: flex;
			flex-direction: column;
			gap: 24px;
		}

		.art {
			position: relative;
			inset: auto;
			align-self: center;
			width: min(280px, 72cqw);
			height: auto;
			aspect-ratio: 1;
		}

		/* The cover centred, the disc out to its right. */
		.disc {
			--hero-cover: min(280px, 72cqw);

			right: auto;
			left: calc(50% - var(--hero-cover) / 2);
			top: 96px;
			translate: calc(var(--hero-cover) * 0.4) 0;
		}

		.cover-credit {
			position: static;
			align-self: center;
			margin-top: -12px;
		}

		.words {
			position: static;
			gap: 14px;
		}

		h1 {
			--room: calc(100cqw - 2 * var(--hero-pad));

			font-size: max(min(96px, var(--fit)), clamp(22px, var(--fit) * 2, 30px));
		}

		.play {
			width: 56px;
			height: 56px;
		}

		.artist {
			font-size: 18px;
			flex-basis: calc(100% - 70px);
			margin-right: 0;
		}
	}
</style>
