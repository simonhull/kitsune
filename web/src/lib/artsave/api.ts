import { UnauthorizedError } from '#lib/library/source.ts';
import {
	ArtSaveError,
	type ArtSaved,
	type ArtSavePlan,
	type ArtSaveSource,
	type ArtSaveSubject,
	type ArtUndone
} from './types.ts';

/** The save routes over the real API, on `call`, which sends a write's request header. */
export function createArtSaveApi(
	call: (path: string, init?: RequestInit) => Promise<Response>,
	onUnauthorized: () => void
): ArtSaveSource {
	async function ask<T>(path: string, init?: RequestInit): Promise<T> {
		let response: Response;
		try {
			response = await call(path, init);
		} catch {
			throw new ArtSaveError(0, '');
		}
		if (response.status === 401) {
			onUnauthorized();
			throw new UnauthorizedError();
		}
		if (!response.ok) {
			const problem = ((await response.json().catch(() => null)) ?? {}) as {
				detail?: string;
				plan?: ArtSavePlan;
			};
			throw new ArtSaveError(response.status, problem.detail ?? '', {
				retry: response.headers.has('Retry-After'),
				plan: problem.plan
			});
		}
		return (await response.json()) as T;
	}

	const path = ({ album, id }: ArtSaveSubject): string =>
		`/admin/${album ? 'albums' : 'artists'}/${encodeURIComponent(id)}/save`;

	return {
		plan: (subject) => ask<ArtSavePlan>(path(subject)),

		save: (subject, request) =>
			ask<ArtSaved>(path(subject), {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(request)
			}),

		undo: (id) =>
			ask<ArtUndone>(`/admin/artwork/saves/${encodeURIComponent(id)}/undo`, { method: 'POST' })
	};
}
