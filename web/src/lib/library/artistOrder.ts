import { filingKey, withoutThe } from './artistNames.ts';
import type { ListedArtist } from './source.ts';
import { byKnown, byNumber, byText, type ArtistOrder, type Sort } from './sorts.ts';

/**
 * Puts the Artists page in an order. The server sends the artists by sort name, ties by ID; with
 * sort tags off (`bySortTags` false) they are put by their names as shown, past a leading "The",
 * instead. Where each then stands is its name's rank, and every other order breaks its ties by
 * that. Z to A turns the names round, and keeps artists who share a name in their order.
 */
export function orderArtists(
	artists: readonly ListedArtist[],
	{ by, dir }: Sort<ArtistOrder>,
	bySortTags = true
): ListedArtist[] {
	const named = bySortTags ? artists : byShownName(artists);
	if (by === 'name') {
		return dir === 'asc' ? [...named] : turnNames(named, bySortTags);
	}
	const value = (artist: ListedArtist): number | undefined => {
		switch (by) {
			case 'albums':
				return artist.albumCount;
			case 'plays':
				return artist.plays;
			case 'added': {
				const at = Date.parse(artist.addedAt);
				return Number.isNaN(at) ? undefined : at;
			}
		}
	};
	return named
		.map((artist, rank) => ({ artist, rank, value: value(artist) }))
		.sort((a, b) =>
			by === 'added'
				? byKnown(a.value, b.value, dir) || a.rank - b.rank
				: byNumber(a.value ?? 0, b.value ?? 0, dir) || a.rank - b.rank
		)
		.map(({ artist }) => artist);
}

function byShownName(artists: readonly ListedArtist[]): ListedArtist[] {
	return artists
		.map((artist) => ({ artist, key: filingKey(withoutThe(artist.name)) }))
		.sort((a, b) => byText(a.key, b.key) || byText(a.artist.id, b.artist.id))
		.map(({ artist }) => artist);
}

function turnNames(artists: readonly ListedArtist[], bySortTags: boolean): ListedArtist[] {
	const runs: ListedArtist[][] = [];
	let last: string | undefined;
	for (const artist of artists) {
		const key = bySortTags ? artist.name.toLowerCase() : filingKey(withoutThe(artist.name));
		if (key === last) {
			runs.at(-1)?.push(artist);
		} else {
			runs.push([artist]);
			last = key;
		}
	}
	return runs.reverse().flat();
}

const month = new Intl.DateTimeFormat('en-US', {
	month: 'short',
	year: 'numeric',
	timeZone: 'UTC'
});

/** What stands beside an artist's name: what the list is sorted by, or its albums. */
export function artistFigure(artist: ListedArtist, { by }: Sort<ArtistOrder>): string {
	switch (by) {
		case 'plays':
			return `${artist.plays.toLocaleString('en-US')} ${artist.plays === 1 ? 'play' : 'plays'}`;
		case 'added': {
			const at = Date.parse(artist.addedAt);
			return Number.isNaN(at) ? '' : month.format(at);
		}
		case 'name':
		case 'albums':
			return artist.albumCount.toLocaleString('en-US');
	}
}
