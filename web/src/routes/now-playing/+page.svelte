<script lang="ts">
	import { untrack } from 'svelte';
	import { resolve } from '$app/paths';
	import { discArtFor } from '#lib/art/art.ts';
	import ArtistThumb from '#lib/art/ArtistThumb.svelte';
	import Picture from '#lib/art/Picture.svelte';
	import Cover from '#lib/cover/Cover.svelte';
	import { emWidth } from '#lib/library/fit.ts';
	import { balancedLines, credit, gain, gainMeasured } from '#lib/library/format.ts';
	import { library } from '#lib/library/library.svelte.ts';
	import { goUpToAlbum, hasInAppHistory } from '#lib/morph/journey.ts';
	import { morph } from '#lib/morph/registry.ts';
	import Icon from '#lib/shell/Icon.svelte';
	import StarsInput from '#lib/shell/StarsInput.svelte';
	import { appliedGain } from '#lib/player/gain.ts';
	import { player } from '#lib/player/player.svelte.ts';
	import { leftNote } from '#lib/player/remember.ts';
	import { resume } from '#lib/player/resume.svelte.ts';
	import { reserveIslandSlot } from '#lib/shell/slot.svelte.ts';
	import { shuffles, type UpNextItem } from '#lib/shuffle/session.svelte.ts';
	import UpNext from '#lib/shuffle/UpNext.svelte';
	import Why from '#lib/shuffle/Why.svelte';
	import { whyShown } from '#lib/shuffle/why.ts';
	import { upNextLine } from '#lib/shuffle/words.ts';
	import { pageTitle } from '#lib/shell/title.svelte.ts';

	const playing = $derived(library.playing);
	/** The shuffle playing, if one is: then Up next is its list, and says what it shuffles. */
	const shuffle = $derived(shuffles.current?.active === true ? shuffles.current : null);
	const lines = $derived(playing === null ? ['', ''] : balancedLines(playing.track.title));
	const longest = $derived(Math.max(...lines.map((line) => emWidth(line, 900, -0.075)), 1));
	/** Who the album is by, as a page: none for a compilation or Various Artists. */
	const artistId = $derived(playing?.album.artists.at(0)?.id);
	// Their backdrop and thumb, read in the background: nothing on the way to sound waits for them.
	$effect(() => {
		const id = artistId;
		if (id !== undefined) {
			untrack(() => {
				if (library.artist(id).kind !== 'ready') {
					void library.loadArtist(id);
				}
			});
		}
	});
	/** The disc playing, out of its sleeve behind the poster, when the album has disc art. */
	const disc = $derived(
		playing === null ? undefined : discArtFor(playing.album, playing.track.discNo)
	);
	/** Comes out once, as it arrives: a picture of the page never replays it. */
	let sleeve = $state(true);
	const others = $derived(
		playing === null ? undefined : credit(playing.track, playing.album.artist)
	);
	const rg = $derived(
		playing === null ? null : appliedGain(playing.track, player.queue?.ordered ?? true)
	);
	const note = $derived(
		player.failure
			? "Dead air. That wouldn't play, so we stopped."
			: player.finished
				? "That's the record. Flip it?"
				: resume.left === null
					? null
					: leftNote(resume.left, Date.now())
	);

	/** What the player's own shuffle is of: an album, songs from several, or nothing. */
	const shuffledFrom = $derived.by(() => {
		const queue = player.queue;
		if (queue?.shuffled === undefined) {
			return false;
		}
		return queue.albums === undefined ? queue.album.title : true;
	});
	/** The line under the controls: what's next, and how it goes on. */
	const nextLine = $derived(upNextLine(shuffledFrom, player.repeating));

	function goUp(event: MouseEvent & { currentTarget: HTMLAnchorElement }): void {
		goUpToAlbum(event, event.currentTarget.pathname);
	}

	function close(event: MouseEvent): void {
		if (hasInAppHistory()) {
			event.preventDefault();
			history.back();
		}
	}

	pageTitle(() => `${playing?.track.title ?? 'Now playing'} · Kitsune`);
</script>

{#snippet reason(item: UpNextItem)}<Why {item} />{/snippet}

{#if playing === null}
	<!-- Nothing played and nothing remembered, or the moment before a remembered record lands. -->
	<div class="stage quiet">
		<p>Nothing is cued yet.</p>
		<a href={resolve('/')} data-sveltekit-reset="false">Back to Home</a>
	</div>
{:else}
	<div class="stage stepped">
		<div class="column" class:shuffling={shuffle !== null}>
			<div class="top" data-morph-part="chrome">
				<a
					class="close"
					href={resolve('/album/[id]', { id: playing.album.id })}
					aria-label="Close now playing"
					onclick={close}
				>
					<Icon name="chevron-down" size={20} />
				</a>
				<span class="where">
					{#if shuffle !== null}
						NOW PLAYING · SHUFFLING {shuffle.source.label} ·
					{:else}
						NOW PLAYING ·
					{/if}
					<a
						class="album-link"
						href={resolve('/album/[id]', { id: playing.album.id })}
						aria-label={`Go to the album ${playing.album.title}`}
						data-sveltekit-replacestate
						onclick={goUp}
					>
						{playing.album.title.toUpperCase()}
					</a>
					{#if shuffle === null}· {playing.index + 1} / {playing.trackCount}{/if}
				</span>
				<span class="chips">
					<span class="chip">{playing.format}</span>
					{#if rg !== null}
						<span class="chip">
							RG {gain(rg)} dB{gainMeasured(playing.track) ? ' · measured' : ''}
						</span>
					{/if}
				</span>
			</div>

			<div class="center">
				<div class="stack" class:sleeved={disc !== undefined}>
					<div class="poster" aria-hidden="true" style:--width={longest}>
						{#each lines as line, index (index)}
							<span data-morph-part={`line-${String(index + 1)}`}>{line}</span>
						{/each}
					</div>
					{#if disc !== undefined}
						{#key disc.image.hash}
							<span
								class="disc"
								class:sleeve
								aria-hidden="true"
								onanimationend={() => {
									sleeve = false;
								}}
							>
								<Picture image={disc.image} kind="disc" box={340} fit="contain" />
							</span>
						{/key}
					{/if}
					<a
						class="art"
						href={resolve('/album/[id]', { id: playing.album.id })}
						aria-label={`Go to the album ${playing.album.title}`}
						data-sveltekit-replacestate
						onclick={goUp}
						data-morph-key="poster"
						use:morph={{ id: `cover:${playing.album.id}`, slot: 'poster', kind: 'cover' }}
					>
						<Cover albumId={playing.album.id} entry={playing.album} place="stage" />
					</a>
				</div>
				<div class="names">
					<h1 data-morph-key="song" use:morph={{ id: 'song', slot: 'poster', kind: 'title' }}>
						{playing.track.title}
					</h1>
					<span class="artist" data-morph-part="details">
						{#if artistId !== undefined}
							<!-- The artist's name: it takes the stage on the way to the artist's page. -->
							<a class="artist-link" href={resolve('/artists/[id]', { id: artistId })}>
								<ArtistThumb
									{artistId}
									name={playing.album.artist}
									thumb={library.artistThumb(artistId)}
									size={22}
									slot="poster"
								/><strong use:morph={{ id: `name:${artistId}`, slot: 'poster', kind: 'title' }}>
									{playing.album.artist}
								</strong>
							</a>
						{:else}
							<strong>{playing.album.artist}</strong>
						{/if}
						{#if others !== undefined}{others}{/if}
					</span>
					<span class="rate" data-morph-part="details">
						<StarsInput
							size="stage"
							value={library.marks.stars(playing.track.id)}
							label={`Rating of ${playing.track.title}`}
							onchange={(stars) => {
								library.marks.rate(playing.track.id, stars);
							}}
						/>
					</span>
					{#if note !== null}<p class="note" role="status">{note}</p>{/if}
				</div>
				<div class="controls-slot" use:reserveIslandSlot></div>
				{#if shuffle !== null && player.repeating === 'one'}
					<p class="next-label repeating" role="status">{nextLine}</p>
				{/if}
			</div>

			{#if shuffle !== null}
				<div class="up-next-slot" data-morph-part="panel">
					<UpNext
						{shuffle}
						playing={{
							id: playing.track.id,
							title: playing.track.title,
							artist: playing.track.artists.at(0) ?? playing.album.artist,
							durationMs: playing.track.durationMs,
							album: playing.album,
							artistId
						}}
						items={shuffle.upNext}
						mode={shuffle.source.mode}
						songs={shuffle.songs}
						why={whyShown ? reason : undefined}
					/>
				</div>
			{:else if playing.upNext.length > 0 || player.repeating !== 'off'}
				<section
					aria-label="Up next"
					class="next"
					data-morph-part="panel"
					data-shuffled={shuffledFrom === false ? undefined : true}
				>
					<span class="next-label">{nextLine}</span>
					<!-- Repeating this song, it is what's next: Next still goes on to the others. -->
					{#if player.repeating !== 'one'}
						{#each playing.upNext as upcoming, index (`${String(index)}:${upcoming.id}`)}
							{@const from = playing.upNextAlbums.at(index) ?? playing.album}
							<span class="pill" style:opacity={1 - index * 0.2}>
								<span class="dot"><Cover albumId={from.id} entry={from} place="small" /></span>
								<span class="pill-name" class:lead={index === 0}>{upcoming.title}</span>
							</span>
						{/each}
						{#if playing.moreCount > 0}<span class="more">+{playing.moreCount} more</span>{/if}
					{/if}
				</section>
			{/if}
		</div>
	</div>
{/if}

<style>
	.stage {
		container-type: inline-size;
		position: relative;
		min-height: 100dvh;
		overflow: hidden;
	}

	.quiet {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 8px;
		padding: 16px;
		text-align: center;
		color: var(--text-secondary);
	}

	.quiet a {
		min-height: var(--target);
		display: flex;
		align-items: center;
		color: var(--fox-text);
	}

	/* The cover and the title behind it share a center, so they can't drift apart with height. */
	.stack {
		--art: min(calc(400px * var(--step)), 46dvh, 100%);
		--middle: 50%;

		position: relative;
		display: flex;
		justify-content: center;
		width: 100%;
	}

	/*
	 * The disc, out of its sleeve: behind the poster, 150 px off the cover's centre toward the open
	 * side, still. It comes out once the poster has all but landed, sideways, an object's own gesture.
	 */
	.disc {
		position: absolute;
		left: var(--middle);
		top: 50%;
		width: calc(var(--art) * 0.85);
		aspect-ratio: 1;
		translate: calc(-50% + var(--art) * 0.375) -50%;
		pointer-events: none;
	}

	.disc.sleeve {
		animation: sleeve var(--morph) var(--curve-settle) 560ms both;
	}

	@keyframes sleeve {
		from {
			opacity: 0;
			translate: -50% -50%;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.disc.sleeve {
			animation: none;
		}
	}

	.poster {
		position: absolute;
		left: 50%;
		top: 50%;
		transform: translate(-50%, -50%);
		display: flex;
		flex-direction: column;
		align-items: center;
		font-size: min(calc(230px * var(--step)), 25.6dvh, calc((100cqw - 32px) / var(--width)));
		font-weight: 900;
		letter-spacing: -0.075em;
		line-height: 0.8;
		color: var(--accent);
		white-space: nowrap;
	}

	.column {
		position: relative;
		min-height: 100dvh;
		padding: 24px var(--gutter);
		display: flex;
		flex-direction: column;
	}

	.top {
		position: relative;
		z-index: 1;
		display: flex;
		align-items: center;
		gap: 12px;
	}

	.close {
		flex: none;
		width: var(--target);
		height: var(--target);
		border-radius: 50%;
		background: color-mix(in srgb, var(--ground) 30%, transparent);
		border: 1px solid var(--edge-raised);
		backdrop-filter: blur(20px);
		display: flex;
		align-items: center;
		justify-content: center;
	}

	.where,
	.chips,
	.next-label {
		font-family: var(--font-mono);
		font-size: var(--type-mono);
		color: var(--wash);
	}

	.where {
		display: flex;
		align-items: center;
		gap: 0.6em;
		min-width: 0;
		letter-spacing: 0.06em;
		white-space: nowrap;
	}

	/* The words stay small; the target doesn't. */
	.album-link {
		min-width: var(--target);
		min-height: var(--target);
		padding: 0 6px;
		margin: 0 -6px;
		display: block;
		overflow: hidden;
		line-height: var(--target);
		text-align: center;
		text-overflow: ellipsis;
		text-underline-offset: 3px;
	}

	.album-link:hover {
		text-decoration: underline;
	}

	.album-link:focus-visible {
		outline-offset: -4px;
	}

	.chips {
		flex: none;
		margin-left: auto;
		display: flex;
		gap: 8px;
	}

	.chip {
		padding: 6px 12px;
		border-radius: var(--radius-pill);
		background: color-mix(in srgb, var(--ground) 30%, transparent);
		border: 1px solid var(--edge-raised);
	}

	.center {
		flex: 1 1 auto;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: calc(28px * var(--step));
		padding: 24px 0 8px;
	}

	/* A link with no hover of its own: the art isn't a button, and nothing should fight it. */
	.art {
		position: relative;
		display: block;
		width: var(--art);
		aspect-ratio: 1;
		border-radius: var(--radius-28);
		overflow: hidden;
		box-shadow:
			var(--shadow-poster),
			0 0 0 1px var(--cover-edge);
	}

	/* Positioned, so the cover's long shadow falls behind the words and not across them. */
	.names {
		position: relative;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 4px;
		text-align: center;
	}

	h1 {
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow: hidden;
		max-width: min(calc(640px * var(--step)), 100cqw - 32px);
		font-size: calc(28px * var(--step));
		font-weight: 800;
		letter-spacing: -0.03em;
		line-height: 1.15;
		text-wrap: balance;
	}

	.artist {
		font-size: calc(16px * var(--step));
		color: var(--wash);
		max-width: min(calc(640px * var(--step)), 100cqw - 32px);
	}

	.artist-link {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		color: inherit;
		text-decoration: none;
		text-underline-offset: 3px;
		vertical-align: bottom;
	}

	.artist-link:hover {
		text-decoration: underline;
	}

	.artist strong {
		font-weight: 600;
		color: var(--text);
	}

	/* A box of its own, so the name can be measured as it leaves for the artist's headline. */
	.artist-link strong {
		display: inline-block;
	}

	/* The song's own stars, on the art: they wear the accent, and keep 44 to press. */
	.rate {
		--stars-on: var(--accent);
		--stars-off: var(--star-empty);
		--stars-preview: color-mix(in srgb, var(--accent) 70%, transparent);

		position: relative;
		display: flex;
		margin: -8px 0 -12px;
	}

	/* In the gap under the names: a line this quiet must not push the cover anywhere. */
	.note {
		position: absolute;
		top: 100%;
		left: 50%;
		translate: -50%;
		margin-top: 4px;
		font-family: var(--font-mono);
		font-size: var(--type-mono);
		color: var(--wash);
		white-space: nowrap;
	}

	.controls-slot {
		width: min(calc(640px * var(--step)), 100%);
		height: calc(90px * var(--step));
	}

	.next {
		display: flex;
		align-items: flex-end;
		justify-content: center;
		gap: 14px;
	}

	.next-label {
		white-space: nowrap;
		margin-right: 6px;
		align-self: center;
		letter-spacing: 0.08em;
	}

	/* A shuffle's Up next has its own list: the line under the controls says only that it repeats. */
	.repeating {
		margin: 0;
	}

	.pill {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 6px 14px 6px 6px;
		border-radius: var(--radius-pill);
		background: color-mix(in srgb, var(--ground) 35%, transparent);
		border: 1px solid var(--edge-raised);
	}

	.dot {
		position: relative;
		flex: none;
		width: calc(36px * var(--step));
		height: calc(36px * var(--step));
		border-radius: 50%;
		overflow: hidden;
	}

	.pill {
		min-width: 0;
	}

	.pill-name {
		overflow: hidden;
		font-size: calc(14px * var(--step));
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.lead {
		font-weight: 600;
	}

	.more {
		height: calc(48px * var(--step));
		padding: 0 16px;
		display: flex;
		align-items: center;
		font-size: calc(14px * var(--step));
		color: var(--wash);
	}

	/* A shuffle's Up next: beside the song on a wide screen, as the Why board has it, below it on a narrow one. */
	.up-next-slot {
		position: relative;
		z-index: 1;
		width: min(696px, 100%);
		margin: 24px auto 0;
	}

	@media (min-width: 1100px) {
		.column.shuffling {
			display: grid;
			grid-template-columns: minmax(0, 1fr) minmax(0, 696px);
			grid-template-rows: auto minmax(0, 1fr);
			column-gap: clamp(32px, 5vw, 120px);
		}

		.shuffling .top {
			grid-column: 1 / -1;
		}

		/* The poster title fits its own column, not the page, so it stays clear of the list. */
		.shuffling .center {
			container-type: inline-size;
			min-width: 0;
		}

		.shuffling .up-next-slot {
			grid-column: 2;
			grid-row: 2;
			align-self: start;
			width: 100%;
			max-height: calc(100dvh - 120px);
			margin: 0;
			padding-top: 48px;
			overflow-y: auto;
			scrollbar-width: thin;
		}
	}

	/*
	 * From 2560 the stage keeps the share of the screen it has at 1920: the cover and the poster
	 * scale with the height, not stopping at a size a desktop picked.
	 */
	@media (min-width: 2560px) {
		.column.shuffling {
			grid-template-columns: minmax(0, 1fr) minmax(0, 1000px);
		}

		.stack {
			--art: min(37dvh, 100%);
		}

		.art {
			width: var(--art);
		}

		.poster {
			font-size: min(21.3dvh, calc((100cqw - 32px) / var(--width)));
		}
	}

	@media (max-width: 720px) {
		.column {
			padding: 16px;
		}

		/* Shuffling, the stage gives room, so the list starts on the first screen. */
		.shuffling .stack {
			--art: min(200px, 24dvh, 100%);
		}

		.up-next-slot {
			margin: 8px -8px 0;
			width: auto;
		}

		/* Too narrow to frame the cover, so the title stands on it, tucked in by a fixed amount. */
		.stack {
			flex-direction: column;
			align-items: center;
		}

		.poster {
			position: static;
			transform: none;
			margin-bottom: -16px;
			font-size: min(11dvh, calc((100cqw - 32px) / var(--width)));
		}

		.chips {
			display: none;
		}

		.stack {
			--art: min(280px, 33dvh, 100%);
		}

		.art {
			width: var(--art);
		}

		/* With disc art, the poster is set left and the disc comes out past the right edge. */
		.stack.sleeved {
			--art: min(292px, 36dvh, 100%);
			--middle: calc(var(--art) / 2);

			align-items: flex-start;
		}

		/* Out past the right edge: there is no room beside the poster for the whole of it. */
		.sleeved .disc {
			translate: calc(-50% + 150px) -50%;
		}

		.center {
			gap: 18px;
		}

		.controls-slot {
			height: 126px;
		}

		.next {
			flex-wrap: nowrap;
			justify-content: flex-start;
			overflow-x: auto;
			scrollbar-width: none;
			margin: 0 -16px;
			padding: 0 16px;
		}

		.pill {
			flex: none;
		}

		.more {
			flex: none;
		}
	}

	@media (max-width: 720px) and (max-height: 700px) {
		.stack {
			--art: min(280px, 28dvh, 100%);
		}

		.art {
			width: var(--art);
		}

		.center {
			gap: 12px;
			padding: 8px 0 4px;
		}
	}
</style>
