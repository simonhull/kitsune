import {
	AlbumNotFoundError,
	ArtistNotFoundError,
	EditError,
	LoginError,
	PasswordError,
	ResetError,
	ServerError,
	SettingsError,
	SetupError,
	TrashError,
	UnauthorizedError,
	type Trash,
	type TrashChange,
	type Album,
	type AlbumEdit,
	type AlbumPage,
	type AlbumSort,
	type AlbumTags,
	type ArtistDetail,
	type ListedArtist,
	type EditedTracks,
	type EditFailure,
	type EditStopped,
	type HeartsConverted,
	type HeartsSummary,
	type LastfmStatus,
	type LastfmSwitches,
	type LibraryFacts,
	type LibraryIndex,
	type History,
	type Listening,
	type LibrarySource,
	type LoginFailure,
	type PasswordFailure,
	type ResetFailure,
	type Account,
	type Me,
	type ListenReport,
	type PlayReport,
	type PlaybackRecord,
	type Prefs,
	type ScanIssues,
	type ScanStatus,
	type SearchResults,
	type SetupFailure,
	type FolderListing,
	type ServerSettings,
	type SettingKey,
	type SetupStatus,
	type ShufflePage,
	type ShuffleRules,
	type ShuffleRun,
	type TracksEdit,
	type PlaylistAdded,
	type PlaylistDetail,
	type PlaylistSaved,
	type PlaylistSummary,
	type ExistingFile,
	PlaylistExistsError,
	type SmartPreview,
	type User
} from './source.ts';

import { createCoverApi } from '#lib/albumcover/api.ts';
import { createArtSaveApi } from '#lib/artsave/api.ts';
import { createArtworkApi } from '#lib/choose/api.ts';
import { createDuplicatesApi } from '#lib/duplicates/api.ts';
import type { MetadataStatus } from '#lib/metadata/types.ts';
import { createOrganizeApi } from '#lib/organize/api.ts';
import { createReplayGainApi } from '#lib/replaygain/api.ts';

const base = '/api/v1';

/** When the server gives no usable `Retry-After`, come back in a minute. */
const defaultRetrySeconds = 60;

export interface ApiOptions {
	/** Called on every 401 except `/auth/login`'s own. Parallel calls all land here. */
	onUnauthorized: () => void;
	fetch?: typeof globalThis.fetch;
}

/** The URL of a cover rendition. */
export function artworkUrl(hash: string, size: number): string {
	return `${base}/artwork/${hash}?size=${String(size)}`;
}

/** A request with a JSON body. */
function jsonBody(method: string, body: unknown): RequestInit {
	return { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
}

/** What the server says about when to come back. */
function retrySeconds(response: Response): number {
	const seconds = Number(response.headers.get('Retry-After'));
	return seconds > 0 ? seconds : defaultRetrySeconds;
}

/** What stopped an edit. Only an edit that got as far as the files says how far it got. */
async function editFailureOf(response: Response): Promise<EditFailure> {
	switch (response.status) {
		case 404:
			return { kind: 'gone' };
		case 409:
			return { kind: 'busy', retryAfterSeconds: retrySeconds(response) };
	}
	const stopped = (await response.json().catch(() => null)) as
		(Partial<EditStopped> & { album?: string }) | null;
	const { detail = '', changed, remaining, album } = stopped ?? {};
	if (response.status === 412 && album !== undefined) {
		return { kind: 'stale', album };
	}
	if (changed === undefined || remaining === undefined) {
		switch (response.status) {
			case 403:
				return { kind: 'forbidden' };
			case 412:
				return { kind: 'stale' };
		}
		return { kind: 'unavailable' };
	}
	switch (response.status) {
		case 403:
			return { kind: 'unwritable', detail, changed, remaining };
		case 412:
			return { kind: 'stale', detail, changed, remaining };
		case 422:
			return { kind: 'refused', detail, changed, remaining };
	}
	return { kind: 'failed', detail, changed, remaining };
}

/** Why the tags couldn't be read. */
function tagsFailureOf({ status }: Response): EditFailure {
	switch (status) {
		case 403:
			return { kind: 'forbidden' };
		case 404:
			return { kind: 'gone' };
		case 409:
			return { kind: 'missing' };
	}
	return { kind: 'unavailable' };
}

/** Whether a 400 is the password rule's, which the auth service words as `password too …`. */
async function passwordRule(response: Response): Promise<boolean> {
	const { detail = '' } = ((await response.json().catch(() => null)) ?? {}) as { detail?: string };
	return detail.startsWith('password');
}

/** Why a reset was refused. A stale code and a wrong one are the same 403, by design. */
async function resetFailureOf(response: Response): Promise<ResetFailure> {
	switch (response.status) {
		case 403:
			return { kind: 'code' };
		case 429:
			return { kind: 'throttled', retryAfterSeconds: retrySeconds(response) };
		case 400:
			if (await passwordRule(response)) {
				return { kind: 'password' };
			}
	}
	return { kind: 'unavailable' };
}

/** Why a password wasn't changed or set. */
async function passwordFailureOf(response: Response): Promise<PasswordFailure> {
	switch (response.status) {
		case 403:
			return { kind: 'current' };
		case 429:
			return { kind: 'throttled', retryAfterSeconds: retrySeconds(response) };
		case 400:
			if (await passwordRule(response)) {
				return { kind: 'password' };
			}
	}
	return { kind: 'unavailable' };
}

/**
 * Why the first account wasn't made. A 400 names its rule in the detail, which comes from the
 * auth service's fixed messages, never from the input.
 */
async function setupFailureOf(response: Response): Promise<SetupFailure> {
	switch (response.status) {
		case 403:
			return { kind: 'code' };
		case 409:
			return { kind: 'done' };
		case 429:
			return { kind: 'throttled', retryAfterSeconds: retrySeconds(response) };
		case 400: {
			const { detail = '' } = ((await response.json().catch(() => null)) ?? {}) as {
				detail?: string;
			};
			if (detail.startsWith('invalid user name')) {
				return { kind: 'name' };
			}
			if (detail.startsWith('password')) {
				return { kind: 'password' };
			}
		}
	}
	return { kind: 'unavailable' };
}

/** The keys a settings refusal can name, as its detail begins. */
const settingKeys: readonly SettingKey[] = [
	'lastfm.api_key',
	'lastfm.shared_secret',
	'library.roots',
	'library.tag_writes',
	'library.quick_scan',
	'library.missing_grace',
	'log.level',
	'server.base_url',
	'server.trusted_proxies'
];

/** Reads a refused settings change: its detail is `key: why`. */
async function settingsErrorOf(response: Response): Promise<SettingsError> {
	const { detail = '' } = ((await response.json().catch(() => null)) ?? {}) as {
		detail?: string;
	};
	const key = settingKeys.find((each) => detail.startsWith(`${each}: `));
	return new SettingsError(key === undefined ? detail : detail.slice(key.length + 2), key);
}

/** Builds a {@link LibrarySource} over the real API, on the session cookie. */
export function createApiSource({
	onUnauthorized,
	fetch: send = fetch
}: ApiOptions): LibrarySource {
	function call(path: string, init: RequestInit = {}): Promise<Response> {
		const unsafe = init.method !== undefined && init.method !== 'GET';
		return send(`${base}${path}`, {
			...init,
			credentials: 'same-origin',
			headers: {
				...init.headers,
				// Without it the server refuses cookie-authenticated writes: a form can't set a header.
				...(unsafe ? { 'X-Kitsune-Request': '1' } : {})
			}
		});
	}

	async function read<T>(
		path: string,
		init?: RequestInit,
		unauthorized = onUnauthorized
	): Promise<T> {
		const response = await call(path, init);
		if (response.status === 401) {
			unauthorized();
			throw new UnauthorizedError();
		}
		if (!response.ok) {
			throw new ServerError(response.status);
		}
		return (response.status === 204 ? undefined : await response.json()) as T;
	}

	/** A write to Trash: its answer, or a {@link TrashError} with the server's detail. */
	async function toTrash<T>(path: string, body: unknown): Promise<T> {
		let response: Response;
		try {
			response = await call(path, {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(body)
			});
		} catch {
			throw new TrashError(0, '');
		}
		if (response.status === 401) {
			onUnauthorized();
			throw new UnauthorizedError();
		}
		if (!response.ok) {
			const { detail = '' } = ((await response.json().catch(() => null)) ?? {}) as {
				detail?: string;
			};
			throw new TrashError(response.status, detail);
		}
		return (await response.json()) as T;
	}

	/** Work in the background mustn't take the music away: the next thing asked for finds out. */
	const quietly = (): void => undefined;

	async function failureOf(response: Response): Promise<LoginFailure> {
		if (response.status === 401) {
			return { kind: 'credentials' };
		}
		if (response.status === 429) {
			return { kind: 'throttled', retryAfterSeconds: retrySeconds(response) };
		}
		return { kind: 'unavailable' };
	}

	/** Asks for something an edit depends on. A 401 goes to the door, as everywhere. */
	async function forEdit(
		path: string,
		failureFor: (response: Response) => EditFailure | Promise<EditFailure>,
		init?: RequestInit
	): Promise<Response> {
		let response: Response;
		try {
			response = await call(path, init);
		} catch {
			throw new EditError({ kind: 'unavailable' });
		}
		if (response.status === 401) {
			onUnauthorized();
			throw new UnauthorizedError();
		}
		if (!response.ok) {
			throw new EditError(await failureFor(response));
		}
		return response;
	}

	return {
		me: () => read<Me>('/me'),

		sessionUser: () => read<User>('/me', undefined, quietly),

		reportPlay: (play: PlayReport) =>
			read<undefined>(
				'/me/plays',
				{
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify(play)
				},
				quietly
			),

		reportListen: (listen: ListenReport) =>
			read<undefined>(
				'/me/listens',
				{
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify(listen)
				},
				quietly
			),

		setStars: (trackId: string, stars: number | null) =>
			read<undefined>(
				`/me/ratings/tracks/${encodeURIComponent(trackId)}`,
				stars === null
					? { method: 'DELETE' }
					: {
							method: 'PUT',
							headers: { 'Content-Type': 'application/json' },
							body: JSON.stringify({ stars })
						}
			),

		async login(name, password) {
			let response: Response;
			try {
				response = await call('/auth/login', {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ name, password, cookie: true })
				});
			} catch {
				throw new LoginError({ kind: 'unavailable' });
			}
			if (!response.ok) {
				throw new LoginError(await failureOf(response));
			}
			const { user } = (await response.json()) as { user: User };
			return user;
		},

		setupStatus: () => read<SetupStatus>('/setup'),

		async setup(name, password, code) {
			let response: Response;
			try {
				response = await call('/setup', {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify(code === undefined ? { name, password } : { name, password, code })
				});
			} catch {
				throw new SetupError({ kind: 'unavailable' });
			}
			if (!response.ok) {
				throw new SetupError(await setupFailureOf(response));
			}
			const { user } = (await response.json()) as { user: User };
			return user;
		},

		async requestReset(name) {
			let response: Response;
			try {
				response = await call('/auth/reset', {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ name })
				});
			} catch {
				throw new ResetError({ kind: 'unavailable' });
			}
			if (!response.ok) {
				throw new ResetError(await resetFailureOf(response));
			}
		},

		async confirmReset(name, code, password) {
			let response: Response;
			try {
				response = await call('/auth/reset/confirm', {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ name, code, new: password, cookie: true })
				});
			} catch {
				throw new ResetError({ kind: 'unavailable' });
			}
			if (!response.ok) {
				throw new ResetError(await resetFailureOf(response));
			}
			const { user } = (await response.json()) as { user: User };
			return user;
		},

		async changePassword(current, password) {
			let response: Response;
			try {
				response = await call('/me/password', {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ current, new: password })
				});
			} catch {
				throw new PasswordError({ kind: 'unavailable' });
			}
			if (response.status === 401) {
				onUnauthorized();
				throw new UnauthorizedError();
			}
			if (!response.ok) {
				throw new PasswordError(await passwordFailureOf(response));
			}
		},

		accounts: async () => (await read<{ users: Account[] }>('/admin/users')).users,

		async setPassword(userId, password) {
			let response: Response;
			try {
				response = await call(`/admin/users/${String(userId)}/password`, {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ new: password })
				});
			} catch {
				throw new PasswordError({ kind: 'unavailable' });
			}
			if (response.status === 401) {
				onUnauthorized();
				throw new UnauthorizedError();
			}
			if (!response.ok) {
				// A 403 here is never a current password: there isn't one to get wrong.
				const failure = await passwordFailureOf(response);
				throw new PasswordError(failure.kind === 'current' ? { kind: 'unavailable' } : failure);
			}
		},

		logout: () => read<undefined>('/auth/logout', { method: 'POST' }),

		listening: () => read<Listening>('/me/listening'),

		history: () => read<History>('/me/home'),

		lastfm: () => read<LastfmStatus>('/me/lastfm'),

		heartsSummary: () => read<HeartsSummary>('/me/hearts/summary'),

		convertHearts: (stars: number | null) =>
			read<HeartsConverted>('/me/hearts/convert', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ stars })
			}),

		async connectLastfm() {
			const { url } = await read<{ url: string }>('/me/lastfm/connect', { method: 'POST' });
			return url;
		},

		setLastfm: (patch: LastfmSwitches) =>
			read<LastfmStatus>('/me/lastfm', {
				method: 'PATCH',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(patch)
			}),

		disconnectLastfm: () => read<undefined>('/me/lastfm', { method: 'DELETE' }),

		nowPlaying: (trackId: string) =>
			read<undefined>(
				'/me/now-playing',
				{
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ trackId })
				},
				quietly
			),

		facts: () => read<LibraryFacts>('/library'),

		libraryIndex: (fields = []) =>
			read<LibraryIndex>(
				fields.length === 0 ? '/library/index' : `/library/index?fields=${fields.join(',')}`
			),

		libraryIndexOf: (albums, fields = []) => {
			const query = new URLSearchParams({ albums: albums.join(',') });
			if (fields.length > 0) {
				query.set('fields', fields.join(','));
			}
			return read<LibraryIndex>(`/library/index?${query.toString().replaceAll('%2C', ',')}`);
		},

		async artistSongs(id, fields = []) {
			const query = new URLSearchParams({ artist: id });
			if (fields.length > 0) {
				query.set('fields', fields.join(','));
			}
			try {
				return await read<LibraryIndex>(
					`/library/index?${query.toString().replaceAll('%2C', ',')}`
				);
			} catch (error) {
				if (error instanceof ServerError && error.status === 404) {
					throw new ArtistNotFoundError(id);
				}
				throw error;
			}
		},

		async pref(key) {
			try {
				return await read<Prefs[typeof key]>(`/me/prefs/${encodeURIComponent(key)}`);
			} catch (error) {
				if (error instanceof ServerError && error.status === 404) {
					return null;
				}
				throw error;
			}
		},

		setPref: (key, value) =>
			read<undefined>(`/me/prefs/${encodeURIComponent(key)}`, {
				method: 'PUT',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(value)
			}),

		async playback() {
			try {
				return await read<PlaybackRecord>('/me/playback');
			} catch (error) {
				if (error instanceof ServerError && error.status === 404) {
					return null;
				}
				throw error;
			}
		},

		savePlayback: (save, { keepalive }) =>
			read<undefined>(
				'/me/playback',
				{
					method: 'PUT',
					keepalive,
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify(save)
				},
				quietly
			),

		async ready() {
			return (await call('/readyz')).ok;
		},

		albumsPage(sort: AlbumSort, cursor?: string, limit?: number) {
			const query = new URLSearchParams({ sort });
			if (cursor !== undefined) {
				query.set('cursor', cursor);
			}
			if (limit !== undefined) {
				query.set('limit', String(limit));
			}
			return read<AlbumPage>(`/albums?${query.toString()}`);
		},

		async album(id) {
			try {
				return await read<Album>(`/albums/${encodeURIComponent(id)}`);
			} catch (error) {
				if (error instanceof ServerError && error.status === 404) {
					throw new AlbumNotFoundError(id);
				}
				throw error;
			}
		},

		async artists() {
			const { artists } = await read<{ artists: ListedArtist[] }>('/artists');
			return artists;
		},

		async artist(id) {
			try {
				return await read<ArtistDetail>(`/artists/${encodeURIComponent(id)}`);
			} catch (error) {
				if (error instanceof ServerError && error.status === 404) {
					throw new ArtistNotFoundError(id);
				}
				throw error;
			}
		},

		search(query, signal) {
			const search = new URLSearchParams({ q: query });
			return read<SearchResults>(`/search?${search.toString()}`, signal && { signal });
		},

		async albumTags(id) {
			const response = await forEdit(`/albums/${encodeURIComponent(id)}/tags`, tagsFailureOf);
			return (await response.json()) as AlbumTags;
		},

		// The ETag goes back as it came: comparison is strong, on the server.
		async editAlbum(id, etag, edit: AlbumEdit) {
			const response = await forEdit(`/albums/${encodeURIComponent(id)}/edits`, editFailureOf, {
				method: 'POST',
				headers: { 'Content-Type': 'application/json', 'If-Match': etag },
				body: JSON.stringify(edit)
			});
			return (await response.json()) as Album;
		},

		async editTracks(edit: TracksEdit) {
			const response = await forEdit('/edits', editFailureOf, {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(edit)
			});
			return (await response.json()) as EditedTracks;
		},

		shuffleRules: (trackIds) =>
			read<ShuffleRules>(`/me/shuffle/rules?tracks=${trackIds.map(encodeURIComponent).join(',')}`),

		startShuffle: (start) =>
			read<ShufflePage>('/me/shuffles', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(start)
			}),

		nextShuffle: (id, after) =>
			read<ShufflePage>(
				`/me/shuffles/${encodeURIComponent(id)}/next?after=${String(after)}`,
				undefined,
				quietly
			),

		setRun: (trackIds) =>
			read<ShuffleRun>('/me/shuffle/runs', {
				method: 'PUT',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ tracks: trackIds })
			}),

		deleteRun: (id) =>
			read<undefined>(`/me/shuffle/runs/${encodeURIComponent(id)}`, { method: 'DELETE' }),

		setExcluded: (trackIds, on) =>
			read<undefined>('/me/shuffle/excluded', {
				method: on ? 'PUT' : 'DELETE',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ tracks: trackIds })
			}),

		async trackAlbum(trackId) {
			const response = await forEdit(`/tracks/${encodeURIComponent(trackId)}`, tagsFailureOf);
			return ((await response.json()) as { albumId: string }).albumId;
		},

		streamUrl: (trackId) => `${base}/tracks/${encodeURIComponent(trackId)}/stream`,

		startScan: (mode) =>
			read<ScanStatus>('/admin/library/scan', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ mode })
			}),

		issues: () => read<ScanIssues>('/admin/library/issues'),

		settings: () => read<ServerSettings>('/admin/settings'),

		folders: (path) =>
			read<FolderListing>(`/admin/folders?${new URLSearchParams({ path }).toString()}`),

		trash: (move) => toTrash<TrashChange>('/admin/trash', move),

		trashList: () => read<Trash>('/admin/trash'),

		restoreTrash: (trackIds) => toTrash<TrashChange>('/admin/trash/restore', { tracks: trackIds }),

		async emptyTrash(target) {
			const { deleted } = await toTrash<{ deleted: number }>('/admin/trash/empty', target);
			return deleted;
		},

		async playlists(holding) {
			const query =
				holding === undefined ? '' : `?holding=${holding.map(encodeURIComponent).join(',')}`;
			const { playlists } = await read<{ playlists: PlaylistSummary[] }>(`/me/playlists${query}`);
			return playlists;
		},

		playlist: (id) => read<PlaylistDetail>(`/me/playlists/${encodeURIComponent(id)}`),

		createPlaylist: (name, tracks) =>
			read<PlaylistAdded>('/me/playlists', jsonBody('POST', { name, tracks })),

		renamePlaylist: (id, name) =>
			read<PlaylistSummary>(`/me/playlists/${encodeURIComponent(id)}`, jsonBody('PATCH', { name })),

		deletePlaylist: (id) =>
			read<undefined>(`/me/playlists/${encodeURIComponent(id)}`, { method: 'DELETE' }),

		addToPlaylist: (id, add) =>
			read<PlaylistAdded>(`/me/playlists/${encodeURIComponent(id)}/tracks`, jsonBody('POST', add)),

		async removeFromPlaylist(id, entries) {
			const answer = await read<{ entries: string[] }>(
				`/me/playlists/${encodeURIComponent(id)}/entries`,
				jsonBody('DELETE', { entries })
			);
			return answer.entries;
		},

		movePlaylistEntry: (id, entry, place) =>
			read<undefined>(
				`/me/playlists/${encodeURIComponent(id)}/move`,
				jsonBody('POST', { entry, ...place })
			),

		async createSmartPlaylist(name, rules, seed) {
			const made = await read<PlaylistAdded>(
				'/me/playlists',
				jsonBody('POST', { name, rules, seed })
			);
			return made.playlist;
		},

		changePlaylist: (id, change) =>
			read<PlaylistSummary>(`/me/playlists/${encodeURIComponent(id)}`, jsonBody('PATCH', change)),

		previewSmart: (request, signal) =>
			read<SmartPreview>('/me/playlists/preview', {
				...jsonBody('POST', request),
				...(signal === undefined ? {} : { signal })
			}),

		reseedPlaylist: (id) =>
			read<PlaylistSummary>(`/me/playlists/${encodeURIComponent(id)}/seed`, { method: 'POST' }),

		copyPlaylist: (id) =>
			read<PlaylistSummary>(`/me/playlists/${encodeURIComponent(id)}/copy`, { method: 'POST' }),

		playlistFileUrl: (id) => `${base}/me/playlists/${encodeURIComponent(id)}/m3u`,

		async savePlaylist(id, save) {
			const response = await call(
				`/admin/playlists/${encodeURIComponent(id)}/save`,
				jsonBody('POST', save)
			);
			if (response.status === 401) {
				onUnauthorized();
				throw new UnauthorizedError();
			}
			if (response.status === 409) {
				const problem = (await response.json().catch(() => null)) as {
					exists?: ExistingFile;
				} | null;
				if (problem?.exists !== undefined) {
					throw new PlaylistExistsError(problem.exists);
				}
			}
			if (!response.ok) {
				throw new ServerError(response.status);
			}
			return (await response.json()) as PlaylistSaved;
		},

		organize: createOrganizeApi(call, onUnauthorized),

		duplicates: createDuplicatesApi(call, onUnauthorized),

		replayGain: createReplayGainApi(call, onUnauthorized),

		metadata: { status: () => read<MetadataStatus>('/admin/metadata') },

		artwork: createArtworkApi(call, onUnauthorized),

		artSave: createArtSaveApi(call, onUnauthorized),
		cover: createCoverApi(call, onUnauthorized),

		async changeSettings(change) {
			const response = await call('/admin/settings', {
				method: 'PATCH',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(change)
			});
			if (response.status === 401) {
				onUnauthorized();
				throw new UnauthorizedError();
			}
			if (response.status === 400) {
				throw await settingsErrorOf(response);
			}
			if (!response.ok) {
				throw new ServerError(response.status);
			}
			return (await response.json()) as ServerSettings;
		}
	};
}
