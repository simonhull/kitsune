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
}

/** The long side Fit makes, as the server says in `fit`. */
export const fitPixels = 1200;

/** Past this an upload starts on Fit: it would add as much to every song. */
export const heavyBytes = 1_000_000;

/** The largest upload the server takes. */
export const mostBytes = 32 * 1024 * 1024;

/** The media types the server takes. */
export const uploadTypes = ['image/jpeg', 'image/png', 'image/webp'] as const;

/** About what a photo weighs as a JPEG at quality 90, per pixel. */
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
 * The size the confirm starts on: Fit when the upload is bigger than Fit makes, heavier than
 * {@link heavyBytes} or a WebP, else As uploaded. A cover in every song is paid for in every song,
 * and players read 1200 px well; a small, light image is already what Fit would make, and is kept
 * as it was.
 */
export function startingSize(upload: CoverUpload, longest = fitPixels): CoverSize {
	const big = Math.max(upload.width, upload.height) > longest;
	return big || upload.bytes > heavyBytes || !keepable(upload) ? 'fit' : 'original';
}

/** About what Fit's JPEG weighs: what each song grows by. */
export function fitBytes(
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
