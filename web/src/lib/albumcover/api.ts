import { UnauthorizedError } from '#lib/library/source.ts';
import {
	CoverError,
	type AlbumCover,
	type CoverSource,
	type CoverWrite,
	type CoverWriteDetail
} from './types.ts';

/** Choose cover's routes over the real API, on `call`, which sends a write's request header. */
export function createCoverApi(
	call: (path: string, init?: RequestInit) => Promise<Response>,
	onUnauthorized: () => void
): CoverSource {
	async function ask<T>(path: string, init?: RequestInit): Promise<T> {
		let response: Response;
		try {
			response = await call(path, init);
		} catch {
			throw new CoverError(0, '');
		}
		if (response.status === 401) {
			onUnauthorized();
			throw new UnauthorizedError();
		}
		if (!response.ok) {
			const problem = ((await response.json().catch(() => null)) ?? {}) as { detail?: string };
			throw new CoverError(
				response.status,
				problem.detail ?? '',
				response.headers.has('Retry-After')
			);
		}
		return (await response.json()) as T;
	}

	const albumPath = (id: string): string => `/admin/albums/${encodeURIComponent(id)}/cover`;
	const writePath = (id: string): string => `/admin/artwork/covers/${encodeURIComponent(id)}`;

	return {
		cover: (album) => ask<AlbumCover>(albumPath(album)),

		write: (album, image, size) =>
			// The image itself, with its own media type: the server says what it takes.
			ask<CoverWrite>(`${albumPath(album)}?size=${size}`, {
				method: 'POST',
				headers: { 'Content-Type': image.type === '' ? 'application/octet-stream' : image.type },
				body: image
			}),

		detail: (id) => ask<CoverWriteDetail>(writePath(id)),

		undo: (id) => ask<CoverWrite>(`${writePath(id)}/undo`, { method: 'POST' })
	};
}
