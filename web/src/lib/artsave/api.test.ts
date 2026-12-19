import { describe, expect, it, vi } from 'vitest';
import { createArtSaveApi } from './api';
import { UnauthorizedError } from '#lib/library/source.ts';
import { ArtSaveError } from './types';

const choir = { album: false, id: 'a/b', name: 'Low Tide Choir' };

function fake(answer: Response) {
	const call = vi.fn<(path: string, init?: RequestInit) => Promise<Response>>(() =>
		Promise.resolve(answer)
	);
	const expired = vi.fn<() => void>();
	return { call, expired, api: createArtSaveApi(call, expired) };
}

describe('the save routes', () => {
	it('ask for the artist’s plan, or the album’s', async () => {
		const { call, api } = fake(new Response('{"files":[],"inFolder":[],"tag":"t"}'));
		await api.plan(choir);
		expect(call.mock.calls[0]?.[0]).toBe('/admin/artists/a%2Fb/save');
		call.mockResolvedValueOnce(new Response('{}'));
		await api.plan({ ...choir, album: true });
		expect(call.mock.calls[1]?.[0]).toBe('/admin/albums/a%2Fb/save');
	});

	it('send the ticked names, the replaced ones and the plan’s tag', async () => {
		const { call, api } = fake(new Response('{"files":[]}'));
		const request = { files: ['folder.jpg'], replace: [], tag: 't' };
		await api.save(choir, request);
		const init = call.mock.calls[0]?.[1];
		expect(init?.method).toBe('POST');
		expect(JSON.parse(String(init?.body))).toEqual(request);
	});

	it('tell a plan that changed from a busy library', async () => {
		const changed = fake(
			new Response('{"detail":"changed","plan":{"files":[],"inFolder":[],"tag":"u"}}', {
				status: 409
			})
		);
		const refusal: unknown = await changed.api
			.save(choir, { files: ['x'], replace: [], tag: 't' })
			.catch((error: unknown) => error);
		expect(refusal).toBeInstanceOf(ArtSaveError);
		expect(refusal).toMatchObject({ retry: false, plan: { tag: 'u' } });
		const busy = fake(new Response('{}', { status: 409, headers: { 'Retry-After': '5' } }));
		await expect(busy.api.undo('s')).rejects.toMatchObject({ retry: true, plan: undefined });
		expect(busy.call.mock.calls[0]?.[0]).toBe('/admin/artwork/saves/s/undo');
	});

	it('say a session ended', async () => {
		const { api, expired } = fake(new Response('{}', { status: 401 }));
		await expect(api.plan(choir)).rejects.toBeInstanceOf(UnauthorizedError);
		expect(expired).toHaveBeenCalledOnce();
	});
});
