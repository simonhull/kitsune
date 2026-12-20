import { describe, expect, it } from 'vitest';
import { firstPicks, picksAfter, requestOf } from './picks';
import type { ArtSaveFile, ArtSavePlan } from './types';

function plan(files: Record<string, ArtSaveFile['state']>): ArtSavePlan {
	return {
		files: Object.entries(files).map(([name, state]) => ({ name, state }) as ArtSaveFile),
		inFolder: [],
		tag: 'the-tag'
	};
}

describe('the ticks', () => {
	const there = plan({ a: 'new', b: 'exists', c: 'blocked', d: 'new' });

	it('start on what has nothing in its way', () => {
		expect([...firstPicks(there)]).toEqual(['a', 'd']);
	});

	it('ask for the ticked files, replacing only those already there', () => {
		expect(requestOf(there, new Set(['a', 'b', 'c']))).toEqual({
			files: ['a', 'b'],
			replace: ['b'],
			tag: 'the-tag'
		});
	});

	it('over a changed plan keep what was unticked so, and ask every Replace again', () => {
		const now = plan({ a: 'exists', b: 'exists', d: 'new', e: 'new' });
		expect([...picksAfter(there, new Set(['a', 'b']), now)]).toEqual(['e']);
	});
});
