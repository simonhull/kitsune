<script lang="ts">
	import '@fontsource-variable/geist/wght.css';
	import '@fontsource-variable/geist-mono/wght.css';
	import '#lib/styles/tokens.css';
	import '#lib/styles/base.css';
	import { onMount, setContext, untrack } from 'svelte';
	import { page, updated } from '$app/state';
	import { beforeNavigate, goto, onNavigate, preloadCode } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { paletteFor } from '#lib/cover/palette.ts';
	import { theme } from '#lib/theme/theme.svelte.ts';
	import { library } from '#lib/library/library.svelte.ts';
	import { loginPath } from '#lib/library/session.ts';
	import { morphsKey, startMorphs } from '#lib/morph/engine.ts';
	import Hud from '#lib/morph/Hud.svelte';
	import { hasInAppHistory, watchInput } from '#lib/morph/journey.ts';
	import { watchPresses } from '#lib/morph/surface.ts';
	import AlbumMenu from '#lib/pages/AlbumMenu.svelte';
	import { albumsView } from '#lib/pages/albumsView.svelte.ts';
	import { columnsView } from '#lib/pages/columnsView.svelte.ts';
	import { libraryView } from '#lib/pages/libraryView.svelte.ts';
	import { onScreen, selection } from '#lib/pages/selection.svelte.ts';
	import { sorts } from '#lib/pages/sortsView.svelte.ts';
	import MatchSheet from '#lib/matching/MatchSheet.svelte';
	import { matchSheet } from '#lib/matching/sheet.svelte.ts';
	import EditorHost, { editorCode } from '#lib/pages/EditorHost.svelte';
	import { tagEditor } from '#lib/pages/tagEditor.svelte.ts';
	import { createCarrier } from '#lib/player/carry.ts';
	import { playerKey } from '#lib/player/keys.ts';
	import { followMediaSession } from '#lib/player/mediaSession.svelte.ts';
	import { playbackSettings } from '#lib/player/playback.svelte.ts';
	import { player } from '#lib/player/player.svelte.ts';
	import { resume } from '#lib/player/resume.svelte.ts';
	import { reloadsInto } from '#lib/shell/freshness.ts';
	import { currentPageTitle, tabTitle } from '#lib/shell/title.svelte.ts';
	import { shuffles } from '#lib/shuffle/session.svelte.ts';
	import { shuffleSettings } from '#lib/shuffle/settings.svelte.ts';
	import Backdrop from '#lib/shell/Backdrop.svelte';
	import Bloom from '#lib/shell/Bloom.svelte';
	import Nav from '#lib/shell/Nav.svelte';
	import PlayerIsland from '#lib/shell/PlayerIsland.svelte';
	import TrashToast from '#lib/shell/TrashToast.svelte';
	import OrganizeToast from '#lib/shell/OrganizeToast.svelte';
	import { organizer } from '#lib/organize/organizer.svelte.ts';
	import { replayGain } from '#lib/replaygain/gain.svelte.ts';
	import GainToast from '#lib/shell/GainToast.svelte';
	import PlaylistToast from '#lib/shell/PlaylistToast.svelte';
	import ArtworkToast from '#lib/shell/ArtworkToast.svelte';
	import ArtSaveToast from '#lib/shell/ArtSaveToast.svelte';
	import CoverToast from '#lib/shell/CoverToast.svelte';
	import { coverWriter } from '#lib/albumcover/cover.svelte.ts';
	import { newestToastOnly } from '#lib/shell/oneToast.svelte.ts';
	import { artSaver } from '#lib/artsave/saver.svelte.ts';
	import { chooser } from '#lib/choose/chooser.svelte.ts';
	import { organizeEntry } from '#lib/organize/entry.svelte.ts';
	import { playlistActions } from '#lib/pages/playlistActions.svelte.ts';
	import { trashBin } from '#lib/pages/trashBin.svelte.ts';
	import ArtistMenu from '#lib/choose/ArtistMenu.svelte';
	import { albumOn, artistOn, navOf, routeIds } from '#lib/shell/routes.ts';
	import { heroStage, posterStage } from '#lib/art/stage.svelte.ts';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const routeId = $derived(page.route.id);
	const onNowPlaying = $derived(routeId === '/now-playing');
	const onAlbum = $derived(routeId === '/album/[id]');
	const nav = $derived(navOf(routeId));
	/** At a door, signing in or making the first account: nothing of the app shows there. */
	const atDoor = $derived(nav.look === 'door');
	/** The one `<title>`: the page's own, or the song while it sounds. It reads state, never layout. */
	const title = $derived(tabTitle(currentPageTitle(), player));

	// The stage keeps its last album so it has something to fade away. It's derived, not an
	// effect: the stage must exist the moment the route changes, for the morph to pick it up.
	let lastStageAlbum: string | null = null;
	const stageAlbum = $derived.by(() => {
		const next = albumOn(page) ?? (onNowPlaying ? library.playing?.album.id : undefined);
		lastStageAlbum = next ?? lastStageAlbum;
		return lastStageAlbum;
	});

	const stageEntry = $derived(stageAlbum === null ? undefined : library.entry(stageAlbum));
	const palette = $derived(stageAlbum === null ? null : paletteFor(stageEntry, theme.current));

	/** The artist's stage: theirs on their page, the playing artist's backdrop on Now playing. */
	const artistStage = $derived.by(() => {
		const onPage = artistOn(page);
		if (onPage !== undefined) {
			return heroStage(onPage);
		}
		const playingArtist = onNowPlaying ? library.playing?.album.artists.at(0)?.id : undefined;
		return playingArtist === undefined ? null : posterStage(playingArtist);
	});

	/** The tag editor is open over the page. */
	const editing = $derived(tagEditor.current !== null);

	/** Stars the server didn't take have already gone back: this says why they moved. */
	const markTrouble = $derived(
		library.marks.failure === null
			? ''
			: "Those stars couldn't be saved, so they're back as they were."
	);

	const morphs = startMorphs();
	setContext(morphsKey, morphs);
	onNavigate(morphs.navigate);
	// A newer build waits: the next navigation loads it whole, unless a song would be cut off or the
	// server doesn't hold where the player is yet.
	beforeNavigate((navigation) => {
		const to = navigation.to?.url;
		if (
			to !== undefined &&
			reloadsInto({
				updated: updated.current,
				sounding: player.sounding,
				unsaved: resume.unsaved,
				type: navigation.type
			})
		) {
			navigation.cancel();
			location.href = to.href;
		}
	});

	const carrier = createCarrier({
		hidden: () => document.hidden,
		onNowPlaying: () => onNowPlaying,
		blend: morphs.blend
	});
	player.carry = carrier.carry;

	function onVisibilityChange(): void {
		if (document.hidden) {
			carrier.flush();
			// Mobile browsers often never fire pagehide: hidden may be the last word this page gets.
			void resume.flush({ keepalive: true });
		} else {
			void resume.catchUp();
		}
	}

	/** The player's shortcuts, anywhere in the app once something is in the island. */
	function onKeyDown(event: KeyboardEvent): void {
		const playing = library.playing;
		const key = playing === null || atDoor ? null : playerKey(event);
		if (key === null || playing === null) {
			return;
		}
		event.preventDefault();
		switch (key.kind) {
			case 'toggle':
				player.toggle();
				break;
			case 'seek':
				player.seek(player.position + key.by);
				break;
			case 'previous':
				player.previous();
				break;
			case 'next':
				player.next();
				break;
			case 'shuffle':
				shuffles.toggle();
				break;
			case 'repeat':
				player.cycleRepeat();
				break;
			case 'rate':
				library.marks.rate(playing.track.id, key.stars);
				break;
			case 'now-playing':
				toggleNowPlaying(playing.album.id);
				break;
		}
	}

	/** N: into Now playing, or out again the way its Close goes. */
	function toggleNowPlaying(albumId: string): void {
		if (!onNowPlaying) {
			void goto(resolve('/now-playing'));
		} else if (hasInAppHistory()) {
			history.back();
		} else {
			void goto(resolve('/album/[id]', { id: albumId }));
		}
	}

	// Read as soon as someone is signed in, so the first song already plays at their level. Where
	// they left off is asked for beside the shell's own reads, and never holds them up.
	$effect(() => {
		if (library.user !== null) {
			void playbackSettings.load();
			untrack(() => void resume.restore());
		}
	});

	onMount(() => {
		library.onExpired = async () => {
			if (location.pathname !== resolve('/login')) {
				// eslint-disable-next-line svelte/no-navigation-without-resolve -- Built from resolve('/login') and the current path, with its `next`.
				await goto(loginPath(location), { replaceState: true });
			}
			albumsView.reset();
			libraryView.reset();
			columnsView.reset();
			sorts.reset();
			selection.clear();
			shuffles.reset();
			resume.reset();
			shuffleSettings.reset();
			playbackSettings.reset();
			tagEditor.reset();
			matchSheet.reset();
		};
		// Signing out saves where the player is first, so the next sign-in, anywhere, comes back to it.
		library.beforeSignOut = () => resume.flush();
		// Every page's code, and the tag editor's, arrive now: a tab left open across a deploy can't
		// fetch the old build's later.
		void Promise.all([...routeIds.map((route) => preloadCode(route)), editorCode()]).catch(
			() => undefined
		);
		const leaveSession = followMediaSession(player);
		const stopWatching = watchInput();
		const stopPresses = watchPresses();
		const stopFollowing = theme.follow();
		return () => {
			leaveSession();
			stopWatching();
			stopPresses();
			stopFollowing();
		};
	});

	newestToastOnly([
		trashBin,
		playlistActions,
		organizeEntry,
		replayGain,
		chooser,
		artSaver,
		coverWriter
	]);

	$effect(() => {
		// An organize run's progress, for the nav's note on every page, while an administrator is in.
		// A ReplayGain run's too, for the same slot, the album toast, and a run found after a reload.
		if (library.admin) {
			organizer.hear();
			replayGain.hear();
		} else {
			organizer.deafen();
			replayGain.deafen();
			coverWriter.deafen();
		}
	});
</script>

<svelte:window
	onkeydown={onKeyDown}
	ononline={() => {
		library.flushPlays();
	}}
	onpagehide={() => {
		player.leave();
		void resume.flush({ keepalive: true });
	}}
/>
<svelte:document onvisibilitychange={onVisibilityChange} />

<svelte:head>
	<title>{title}</title>
</svelte:head>

<div
	class="shell"
	class:editing
	style:--accent={palette?.accent}
	style:--on-accent={palette?.onAccent}
	style:--wash={palette?.wash}
	style:--stage={palette?.stage}
>
	<!-- Under everything: the page you go to is always drawn in front of the page you leave. -->
	<div class="ghost-layer" aria-hidden="true"></div>
	<Backdrop
		albumId={stageAlbum}
		{palette}
		known={stageEntry !== undefined}
		mode={onNowPlaying ? 'poster' : onAlbum ? 'album' : artistStage !== null ? 'artist' : 'clear'}
		artist={artistStage}
	/>
	<Nav
		look={nav.look}
		current={nav.current}
		healthIssues={library.admin ? library.facts?.issues : undefined}
		you={routeId === '/you'}
		attention={library.lastfm?.state === 'reconnect'}
		organizing={organizer.run?.state === 'running' && routeId !== '/server/organize'
			? organizer.run
			: null}
		writingGain={replayGain.going}
	/>
	<main>
		{#if library.down && library.facts === null && !atDoor}
			<p class="down" role="status">The server isn't answering. Trying again…</p>
		{:else}
			{@render children()}
		{/if}
	</main>
	<!-- Over the page, under the nav's glass: what a room is born from in the nav comes out here. -->
	<div class="born-layer" aria-hidden="true"></div>
	<p class="visually-hidden" role="status">{markTrouble}</p>
	{#if !atDoor}<EditorHost />{/if}
	{#if palette !== null}<Bloom {palette} />{/if}
	{#if library.playing !== null && !atDoor}
		<PlayerIsland
			playing={library.playing}
			expanded={onNowPlaying}
			away={onScreen.current?.any === true && !editing}
			arrival={resume.arrival}
			left={resume.left}
			onArrived={() => {
				resume.arrival = null;
			}}
		/>
	{/if}
	<div class="morph-layer" aria-hidden="true"></div>
	<AlbumMenu />
	{#if !atDoor}<TrashToast /><PlaylistToast /><OrganizeToast /><GainToast /><ArtworkToast
		/><ArtSaveToast /><CoverToast />{/if}
	{#if library.admin && !atDoor}<MatchSheet /><ArtistMenu />{/if}
	{#if import.meta.env.DEV}<Hud />{/if}
</div>

<style>
	.shell {
		/* An album's stage takes the step with its cover and words. */
		--hero-height: calc(680px * var(--step));
		/* An artist's: most of the first screen, the 140 px name standing at its foot. */
		--artist-stage: clamp(calc(560px * var(--step)), 70svh, calc(1100px * var(--step)));
		--accent: var(--fox);
		--on-accent: var(--fox-ink);
		--wash: var(--text-secondary);
		--stage: var(--ground);

		position: relative;
		min-height: 100dvh;
	}

	main {
		position: relative;
		z-index: 1;
	}

	.down {
		min-height: 100dvh;
		padding: 16px;
		display: flex;
		align-items: center;
		justify-content: center;
		text-align: center;
		color: var(--text-secondary);
	}

	/*
	 * At the bottom, under the stages and the page: what's left of the page you leave, which gives
	 * way where it stands while the page you go to comes up in front of it (The In-Front Rule).
	 */
	.ghost-layer {
		position: fixed;
		inset: 0;
		z-index: 0;
		overflow: clip;
		pointer-events: none;
	}

	/*
	 * Between the page and the nav: the nav's search field reshaping into Search's, which comes out
	 * from under the bar's glass rather than over it.
	 */
	.born-layer {
		position: fixed;
		inset: 0;
		z-index: 2;
		overflow: clip;
		pointer-events: none;
	}

	/* Over everything: what's in the air. */
	.morph-layer {
		position: fixed;
		inset: 0;
		z-index: 5;
		overflow: clip;
		pointer-events: none;
	}

	@media (max-width: 820px) {
		.shell {
			--hero-height: 640px;
		}
	}

	/* On a phone the square thumb is the stage. */
	@media (max-width: 430px) {
		.shell {
			--artist-stage: 100vw;
		}
	}

	@media (max-width: 640px) {
		/* On a phone the editor has the screen: its board has no room for either. */
		.shell.editing :global(.nav),
		.shell.editing :global(.island) {
			opacity: 0;
			pointer-events: none;
		}
	}
</style>
