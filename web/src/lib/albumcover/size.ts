/**
 * What an upload is and how it is written: its pixel size, Fit's size, and which of the two the
 * confirm starts on. Pure.
 */

import type { CoverSize } from './types.ts';

/** What the browser read of a chosen file. */
export interface CoverUpload {
	width: number;
	height: number;
	bytes: number;
	/** Its media type: `image/jpeg`, `image/png` or `image/webp`. */
	type: string;
	/**
	 * What Fit's JPEG weighs: the browser's own encode at quality 90, or {@link estimatedFitBytes}
	 * where it can't make one.
	 */
	fitBytes: number;
}

/** The long side Fit makes, as the server says in `fit`. */
export const fitPixels = 1200;

/** Past this an upload starts on Fit: it would add as much to every song. */
export const heavyBytes = 1_000_000;

/** The largest upload the server takes. */
export const mostBytes = 32 * 1024 * 1024;

/** The media types the server takes. */
export const uploadTypes = ['image/jpeg', 'image/png', 'image/webp'] as const;

/** About what a photo weighs as a JPEG at quality 90, per pixel: only where no encode can be made. */
const jpegBytesPerPixel = 0.3;

/** The size Fit makes of an upload: its long side at most `longest`, never larger than it was. */
export function fitted(
	{ width, height }: Pick<CoverUpload, 'width' | 'height'>,
	longest = fitPixels
): { width: number; height: number } {
	const side = Math.max(width, height);
	if (side <= longest) {
		return { width, height };
	}
	const scale = longest / side;
	return {
		width: Math.max(1, Math.round(width * scale)),
		height: Math.max(1, Math.round(height * scale))
	};
}

/** Whether As uploaded can be chosen: a WebP is always written fitted, as a JPEG. */
export function keepable({ type }: Pick<CoverUpload, 'type'>): boolean {
	return type !== 'image/webp';
}

/**
 * The size the confirm starts on. A WebP is always Fit: it can't be kept as it is. Otherwise Fit
 * when the upload is bigger than Fit makes or heavier than {@link heavyBytes}, and Fit's JPEG is
 * lighter than the upload: a cover is paid for in every song, and players read 1200 px well. A
 * flat image Fit would only make heavier (a large PNG of few colors) is kept as it was, and so is
 * a small, light one, which is already what Fit would make.
 */
export function startingSize(upload: CoverUpload, longest = fitPixels): CoverSize {
	if (!keepable(upload)) {
		return 'fit';
	}
	const big = Math.max(upload.width, upload.height) > longest || upload.bytes > heavyBytes;
	return big && upload.fitBytes < upload.bytes ? 'fit' : 'original';
}

/** About what Fit's JPEG of a photo weighs, with no encode to measure. */
export function estimatedFitBytes(
	upload: Pick<CoverUpload, 'width' | 'height'>,
	longest = fitPixels
): number {
	const { width, height } = fitted(upload, longest);
	return Math.round(width * height * jpegBytesPerPixel);
}

/** Whether the server would take a file of this type and size, or why not. */
export function refusal({
	type,
	bytes
}: Pick<CoverUpload, 'type' | 'bytes'>): 'type' | 'size' | null {
	if (!(uploadTypes as readonly string[]).includes(type)) {
		return 'type';
	}
	return bytes > mostBytes ? 'size' : null;
}
