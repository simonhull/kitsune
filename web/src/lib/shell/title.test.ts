import { describe, expect, it } from 'vitest';
import { tabTitle, type Sounding } from './title.svelte';

const song = (title: string, artists: string[], albumArtist = 'Album Artist'): Sounding => ({
	sounding: true,
	current: { title, artists },
	album: { artist: albumArtist }
});

describe('tabTitle', () => {
	it('names the song and its artist while it plays', () => {
		expect(tabTitle('Glasshouse · Kitsune', song('Tidewater', ['Low Tide Choir']))).toBe(
			'Tidewater · Low Tide Choir'
		);
	});

	it('names every artist of the song, as the system’s media controls do', () => {
		expect(tabTitle('Kitsune', song('Duet', ['One', 'Two']))).toBe('Duet · One, Two');
	});

	it('falls back to the album’s artist when the song names none', () => {
		expect(tabTitle('Kitsune', song('Tidewater', [], 'Low Tide Choir'))).toBe(
			'Tidewater · Low Tide Choir'
		);
	});

	it('is the song’s title alone when no artist is known', () => {
		expect(tabTitle('Kitsune', song('Untitled', [], ''))).toBe('Untitled');
	});

	it('is the page’s own title while paused', () => {
		expect(tabTitle('Search · Kitsune', { ...song('Tidewater', ['X']), sounding: false })).toBe(
			'Search · Kitsune'
		);
	});

	it('is the page’s own title with nothing in the player', () => {
		expect(tabTitle('Kitsune', { sounding: false, current: null, album: null })).toBe('Kitsune');
		expect(tabTitle('Kitsune', { sounding: true, current: null, album: null })).toBe('Kitsune');
	});

	it('leaves a long title as it is, for the browser to cut', () => {
		const long = 'A'.repeat(300);
		expect(tabTitle('Kitsune', song(long, ['B']))).toBe(`${long} · B`);
	});
});
