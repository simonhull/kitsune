import { describe, expect, it } from 'vitest';
import { estimatedFitBytes, fitted, keepable, mostBytes, refusal, startingSize } from './size.ts';

/** A PNG, and what Fit's JPEG of it weighs: a photo's estimate unless told. */
const png = (
	width: number,
	height: number,
	bytes: number,
	fitBytes = estimatedFitBytes({ width, height })
) => ({ width, height, bytes, type: 'image/png', fitBytes });

describe('Fit', () => {
	it('brings the long side to 1200 px, keeping the shape', () => {
		expect(fitted({ width: 1600, height: 1000 })).toEqual({ width: 1200, height: 750 });
		expect(fitted({ width: 1000, height: 3000 })).toEqual({ width: 400, height: 1200 });
	});

	it('never makes an image larger', () => {
		expect(fitted({ width: 600, height: 600 })).toEqual({ width: 600, height: 600 });
		expect(fitted({ width: 1200, height: 900 })).toEqual({ width: 1200, height: 900 });
	});

	it('is estimated as about what a photo weighs as a JPEG at quality 90', () => {
		expect(estimatedFitBytes({ width: 3000, height: 3000 })).toBe(432_000);
		expect(estimatedFitBytes({ width: 100, height: 100 })).toBe(3000);
	});
});

describe('the size the confirm starts on', () => {
	it('is Fit for a large, photo-like JPEG, which Fit makes lighter', () => {
		const photo = { width: 4000, height: 3000, bytes: 3_200_000, type: 'image/jpeg' };
		expect(startingSize({ ...photo, fitBytes: 310_000 })).toBe('fit');
		expect(startingSize(png(1201, 800, 900_000, 250_000))).toBe('fit');
	});

	it('is As uploaded for a tiny, flat PNG over 1200 px, which Fit would only make heavier', () => {
		expect(startingSize(png(1600, 1600, 16_000, 30_000))).toBe('original');
		expect(startingSize(png(1600, 1600, 16_000, 16_000))).toBe('original');
	});

	it('is Fit for an image heavier than 1 MB, however small, only when Fit is lighter', () => {
		expect(startingSize(png(1000, 1000, 1_000_001, 300_000))).toBe('fit');
		expect(startingSize(png(1000, 1000, 1_000_001, 1_100_000))).toBe('original');
	});

	it('is As uploaded for a small, light image', () => {
		expect(startingSize(png(1200, 1200, 1_000_000))).toBe('original');
		expect(startingSize({ ...png(500, 500, 80_000), type: 'image/jpeg' })).toBe('original');
	});

	it('is always Fit for a WebP, which can’t be kept as it is', () => {
		// Even one Fit makes heavier: As uploaded can't be chosen for it.
		const webp = { ...png(300, 300, 20_000, 40_000), type: 'image/webp' };
		expect(keepable(webp)).toBe(false);
		expect(startingSize(webp)).toBe('fit');
	});
});

describe('what the server takes', () => {
	it('is a JPEG, PNG or WebP up to 32 MiB', () => {
		expect(refusal({ type: 'image/jpeg', bytes: mostBytes })).toBeNull();
		expect(refusal({ type: 'image/webp', bytes: 1 })).toBeNull();
		expect(refusal({ type: 'image/png', bytes: mostBytes + 1 })).toBe('size');
		expect(refusal({ type: 'image/gif', bytes: 1 })).toBe('type');
		expect(refusal({ type: '', bytes: 1 })).toBe('type');
	});
});
