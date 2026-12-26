import { untrack } from 'svelte';
import type { Album, Track } from '#lib/library/source.ts';

/** What the tab reads of the player: a plain shape, so the rule can be tested without one. */
export interface Sounding {
	/** Playing, or loading the next song on the way to playing it. */
	readonly sounding: boolean;
	readonly current: Pick<Track, 'title' | 'artists'> | null;
	readonly album: Pick<Album, 'artist'> | null;
}

/** The title before any page has given one, as `app.html` has it. */
export const appTitle = 'Kitsune';

/**
 * The tab's title: the song and its artist while it sounds (the browser marks an audible tab
 * itself), else the page's own. The artist is the song's own, else its album's, as the system's
 * media controls name it.
 */
export function tabTitle(page: string, { sounding, current, album }: Sounding): string {
	if (!sounding || current === null) {
		return page;
	}
	const artist = current.artists.join(', ') || (album?.artist ?? '');
	return artist === '' ? current.title : `${current.title} · ${artist}`;
}

/** The pages that have given a title, the newest last: the newest is the page on screen. */
let given = $state.raw<readonly (() => string)[]>([]);

/** The title of the page on screen, read reactively. */
export function currentPageTitle(): string {
	return given.at(-1)?.() ?? appTitle;
}

/**
 * Gives the page's title to the shell, which owns the one `<title>`. Call it in a page's script;
 * it is taken back when the page goes. The newest page wins, whichever order a navigation mounts
 * one and tears down the other in.
 */
export function pageTitle(title: () => string): void {
	const own = (): string => title();
	$effect(() => {
		// Untracked: the list changing is no reason to give the title again.
		untrack(() => {
			given = [...given, own];
		});
		return () => {
			given = given.filter((other) => other !== own);
		};
	});
}
