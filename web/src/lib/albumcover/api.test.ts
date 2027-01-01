import { describe, expect, it, vi } from 'vitest';
import { UnauthorizedError } from '#lib/library/source.ts';
import { createCoverApi } from './api.ts';
import { CoverError } from './types.ts';

function fake(answer: Response) {
	const call = vi.fn<(path: string, init?: RequestInit) => Promise<Response>>(() =>
		Promise.resolve(answer)
	);
	const expired = vi.fn<() => void>();
	return { call, expired, api: createCoverApi(call, expired) };
}

describe('the cover routes', () => {
	it('ask what an album shows', async () => {
		const { call, api } = fake(new Response('{"album":"a","songs":2,"fit":1200}'));
		await api.cover('a/b');
		expect(call.mock.calls[0]?.[0]).toBe('/admin/albums/a%2Fb/cover');
	});

	it('send the image itself, with its media type and size', async () => {
		const { call, api } = fake(new Response('{"id":"w"}', { status: 202 }));
		const image = new Blob(['png'], { type: 'image/png' });
		await api.write('a', image, 'original');
		const [path, init] = call.mock.calls[0] ?? [];
		expect(path).toBe('/admin/albums/a/cover?size=original');
		expect(init?.method).toBe('POST');
		expect(init?.body).toBe(image);
		expect(init?.headers).toEqual({ 'Content-Type': 'image/png' });
	});

	it('read a write and undo one', async () => {
		const { call, api } = fake(new Response('{"write":{},"left":[]}'));
		await api.detail('w');
		call.mockResolvedValueOnce(new Response('{"id":"u"}', { status: 202 }));
		await api.undo('w');
		expect(call.mock.calls.map(([path]) => path)).toEqual([
			'/admin/artwork/covers/w',
			'/admin/artwork/covers/w/undo'
		]);
	});

	it('tell a busy library from a refusal', async () => {
		const busy = fake(
			new Response('{"detail":"busy"}', { status: 409, headers: { 'Retry-After': '5' } })
		);
		await expect(busy.api.undo('w')).rejects.toMatchObject({
			status: 409,
			retry: true,
			detail: 'busy'
		});
		const bad = fake(new Response('{}', { status: 422 }));
		const refusal: unknown = await bad.api.write('a', new Blob(), 'fit').catch((e: unknown) => e);
		expect(refusal).toBeInstanceOf(CoverError);
		expect(refusal).toMatchObject({ retry: false });
	});

	it('say a session ended, and an answer that never came', async () => {
		const { api, expired } = fake(new Response('{}', { status: 401 }));
		await expect(api.cover('a')).rejects.toBeInstanceOf(UnauthorizedError);
		expect(expired).toHaveBeenCalledOnce();
		const lost = createCoverApi(() => Promise.reject(new Error('offline')), vi.fn());
		await expect(lost.cover('a')).rejects.toMatchObject({ status: 0 });
	});
});
