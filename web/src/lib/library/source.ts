/** The contract's types, by name: see `api/openapi.yaml`. Real tags are messy, so much is optional. */

import type { CoverEvent, CoverSource } from '#lib/albumcover/types.ts';
import type { ArtSaveSource } from '#lib/artsave/types.ts';
import type { ArtworkSource } from '#lib/choose/types.ts';
import type { DuplicatesSource } from '#lib/duplicates/types.ts';
import type { MetadataStatusSource } from '#lib/metadata/types.ts';
import type { OrganizeEvent, OrganizeSource } from '#lib/organize/types.ts';
import type { ReplayGainEvent, ReplayGainSource } from '#lib/replaygain/types.ts';
import type { ThemeChoice } from '#lib/theme/theme.svelte.ts';
import type { AlbumOrder, ArtistOrder, ArtistSongs, LibrarySort, Sort } from './sorts.ts';

export interface User {
	id: number;
	name: string;
	role: 'admin' | 'user';
	createdAt: string;
}

/** A user, as the session sees them: what `/me` says, and logging in doesn't. */
export interface Me extends User {
	/** An administrator, on a server with tag writes on. */
	canEditTags: boolean;
	/** May move songs to Trash: an administrator, on a server with tag writes on. */
	canTrash: boolean;
	/** May run the organizer: the same rule. Without it an administrator still previews. */
	canOrganize: boolean;
}

/** What `POST /admin/trash` moves: songs, or whole albums. */
export type TrashMove = { tracks: readonly string[] } | { albums: readonly string[] };

/** What a move to Trash, or out of it, changed: the songs, and the albums they were on. */
export interface TrashChange {
	tracks: string[];
	albums: string[];
}

/** A song waiting in Trash. */
export interface TrashedTrack {
	id: string;
	title: string;
	/** Its file's size, in bytes. */
	size: number;
	trashedAt: string;
	/** When it goes for good: 30 days after it came. */
	purgeAt: string;
	/** Who moved it, by name. Absent when that account is gone. */
	trashedBy?: string;
}

/** An album's songs in Trash. */
export interface TrashAlbum {
	id: string;
	title: string;
	artist: string;
	artwork?: Artwork;
	tracks: TrashedTrack[];
}

/** `GET /admin/trash`: the albums, the one moved to most lately first. */
export interface Trash {
	count: number;
	bytes: number;
	retentionDays: number;
	albums: TrashAlbum[];
}

/** What `POST /admin/trash/empty` deletes for good. */
export type TrashEmpty = { tracks: readonly string[] } | { all: true };

export interface Artwork {
	/** Names the cover for `GET /artwork/{hash}`. */
	hash: string;
	/** `#f28c28`, the fox, means the cover has no color of its own. */
	accent: string;
	ground: string;
	/** Of the source image. */
	width: number;
	height: number;
}

/** An album's list entry: everything a page needs for its first frame. */
export interface AlbumEntry {
	id: string;
	title: string;
	artist: string;
	year?: number;
	trackCount: number;
	compilation: boolean;
	artwork?: Artwork;
	/** The title as it sorts. Everything below serves the Albums page. */
	sortName?: string;
	/** Who the album sorts under. Only an album list says. */
	sortArtist?: string;
	addedAt?: string;
	/** Split, cleaned and spelled one way across the library. The most used on it come first. */
	displayGenres?: string[];
}

export interface AlbumPage {
	albums: AlbumEntry[];
	/** Absent on the last page. */
	nextCursor?: string;
}

export interface ReplayGain {
	trackGain?: number;
	albumGain?: number;
	trackPeak?: number;
	albumPeak?: number;
	/** The file's tags, or Kitsune's own measure of a file with no gain tagged. */
	source: 'tags' | 'measured';
}

export interface Track {
	id: string;
	title: string;
	artists: string[];
	discNo?: number;
	trackNo?: number;
	durationMs: number;
	format: string;
	sampleRate?: number;
	bitDepth?: number;
	replayGain?: ReplayGain;
	trackTotal?: number;
	discTotal?: number;
	/** The disc's name, as this track is tagged. */
	discSubtitle?: string;
	year?: number;
	genres: string[];
	/** Changes when the file does. It isn't the stream's ETag. */
	etag: string;
	/** The caller's rating, ½ to 5 in halves. Absent when unrated. */
	stars?: number;
}

export interface Album extends AlbumEntry {
	/** Who `artist` links to. Empty for a compilation or Various Artists: then it's plain text. */
	artists: ArtistLink[];
	tracks: Track[];
	durationMs: number;
	/** Distinct and sorted. */
	formats: string[];
	addedAt: string;
	/** Every genre of the tracks as tagged, each once, in track order. */
	genres: string[];
	/** Sent back as `If-Match` to edit this album. */
	etag: string;
	/** In disc order, the songs with no disc number last: one for an album on one disc. */
	discs: Disc[];
	/** What it has beside its cover. The server always says; a fixture may leave it out. */
	extras?: AlbumExtras;
}

/** An image for `GET /artwork/{hash}`, with its colors to lay its ground before it decodes. */
export interface Picture extends Artwork {
	/** Its renditions are PNG, with transparency: a logo's, a disc's. */
	alpha: boolean;
}

/** What a source asks to be said of what it gave. The library's own files ask nothing. */
export interface Credit {
	author?: string;
	license?: string;
	licenseUrl?: string;
	pageUrl?: string;
}

/** An artist's image or an album's extra, with where it came from. */
export interface ExtraImage extends Picture {
	/** `folder`: a file in the library's folders; `pinned`: an administrator's choice. */
	source: 'folder' | 'fanart' | 'audiodb' | 'wikimedia' | 'pinned' | 'coverartarchive';
	credit?: Credit;
	/** Where a pinned image came from, so its credit can still name its source. */
	pinnedFrom?: 'folder' | 'fanart' | 'wikimedia' | 'upload';
}

/** One disc's art; `disc` 0 is every disc's. */
export interface DiscArt {
	disc: number;
	image: ExtraImage;
}

/** An album's disc art and back cover. */
export interface AlbumExtras {
	/** Every disc's first (`disc` 0), then by disc. */
	discs: DiscArt[];
	back?: ExtraImage;
	/**
	 * Where `artwork` came from; absent with none. The server says `files` until it fetches covers
	 * from the Cover Art Archive, which the album page then credits.
	 */
	coverSource?: 'files' | 'coverartarchive';
}

/**
 * One disc of an album, as its songs say. Songs with no disc number are on disc 1 when no song has
 * one; beside songs that have one, they are a group of their own, last, with no `no`.
 */
export interface Disc {
	/** From 1. Absent for the songs with no disc number beside songs that have one. */
	no?: number;
	/** Its subtitle, from its first song that has one. */
	name?: string;
	songs: number;
	durationMs: number;
}

/** Everything `GET /albums/{id}/tags` names. Album, artists, album artists and compilation group a track. */
export type TagField =
	| 'title'
	| 'album'
	| 'artists'
	| 'albumArtists'
	| 'compilation'
	| 'track'
	| 'trackTotal'
	| 'disc'
	| 'discTotal'
	| 'discSubtitle'
	| 'date'
	| 'genres'
	| 'composers'
	| 'conductor'
	| 'lyricist'
	| 'performers'
	| 'remixer'
	| 'grouping'
	| 'label'
	| 'catalogNumber'
	| 'barcode'
	| 'isrc'
	| 'originalDate'
	| 'language'
	| 'bpm'
	| 'key'
	| 'copyright'
	| 'comment'
	| 'lyrics'
	| 'sortTitle'
	| 'sortArtist'
	| 'sortAlbum'
	| 'sortAlbumArtist'
	| 'musicbrainzAlbumId'
	| 'musicbrainzReleaseGroupId'
	| 'musicbrainzAlbumArtistId'
	| 'musicbrainzArtistId'
	| 'musicbrainzRecordingId'
	| 'musicbrainzTrackId';

/** Values by field, the same in every format. Numbers are decimal text. */
export type FieldValues = Partial<Record<TagField, string[]>>;

/** A tag no field covers, under its format's own key. */
export interface RawTag {
	key: string;
	values: string[];
	/** Gain, a fingerprint, or a value too long to show whole. */
	readOnly?: boolean;
}

/** One file's tags, as a tag editor shows them. */
export interface TrackTags {
	id: string;
	/** The file's base name. */
	file: string;
	fields: FieldValues;
	/** Fields to show and not edit, such as timestamped lyrics. */
	readOnly?: TagField[];
	tags: RawTag[];
}

/** What the files hold, in album order. */
export interface AlbumTags {
	/** The album's `If-Match` value. */
	etag: string;
	tracks: TrackTags[];
}

/** A change to a file's tags. */
export interface TagEdit {
	set?: FieldValues;
	/** Any field but `title`. A field also in `set` is a 400. */
	clear?: TagField[];
	/** By key. Empty values remove the tag. */
	tags?: { key: string; values: string[] }[];
}

/** `all` goes to every track, and `tracks` on top of it: a field in both takes the track's. */
export interface AlbumEdit {
	all?: TagEdit;
	tracks?: ({ id: string } & TagEdit)[];
}

/**
 * An edit of songs that may lie on several albums, as `POST /edits` takes it: `all` goes to every
 * track named, each one's own on top, and `albums` gives the etag of every album they're on.
 */
export interface TracksEdit {
	albums: { id: string; etag: string }[];
	all?: TagEdit;
	tracks: ({ id: string } & TagEdit)[];
}

/** Where each song of an edit is now: a song given another album has moved to it. */
export interface EditedTracks {
	tracks: { id: string; albumId: string }[];
}

/** An artist, as much as it takes to link to one. */
export interface ArtistLink {
	id: string;
	name: string;
}

/** An artist who owns an album, as the list of them shows it. */
export interface ArtistEntry extends ArtistLink {
	/** The albums it owns. */
	albumCount: number;
}

/** An artist in the list of them all, with what the list sorts by. */
export interface ListedArtist extends ArtistEntry {
	/** When the newest album it owns arrived. */
	addedAt: string;
	/** How often the caller played the songs of the albums it owns. */
	plays: number;
	/** Its thumb, as {@link ArtistDetail.images} has it; absent with none. */
	thumb?: Picture;
}

/** An artist's chosen images, each absent when it has none. */
export interface ArtistImages {
	thumb?: ExtraImage;
	background?: ExtraImage;
	logo?: ExtraImage;
	banner?: ExtraImage;
}

/** An artist's bio, as plain text: `body` in paragraphs split by blank lines, `summary` its first. */
export interface ArtistBio {
	summary: string;
	body: string;
	source: 'nfo' | 'wikipedia' | 'lastfm' | 'audiodb';
	/** The page it came from. */
	url?: string;
	license?: string;
	licenseUrl?: string;
	lang?: string;
}

export interface ArtistDetail extends ArtistEntry {
	/** The albums it owns, newest first. */
	albums: AlbumEntry[];
	/** The other albums it has a track on, newest first. */
	appearsOn: AlbumEntry[];
	/** The songs it is on, as an artist or an album artist: those {@link LibrarySource.artistSongs} lists. */
	songCount: number;
	/** Its MusicBrainz ID; absent when unknown. */
	mbid?: string;
	images: ArtistImages;
	bio?: ArtistBio;
}

/** A track a search found. Everything about it leads to its album. */
export interface TrackHit {
	id: string;
	title: string;
	artists: string[];
	albumId: string;
	album: string;
	durationMs: number;
	artwork?: Artwork;
}

/** What a search found, best first in each group. */
export interface SearchResults {
	artists: ArtistLink[];
	albums: AlbumEntry[];
	tracks: TrackHit[];
}

/** A song in the library list: as much as a row shows, and what it takes to find the rest. */
export interface LibraryTrack {
	id: string;
	title: string;
	durationMs: number;
	artists: string[];
	discNo?: number;
	trackNo?: number;
	/** The caller's rating, ½ to 5 in halves. Absent when unrated. */
	stars?: number;
	/** Everything below comes only when {@link IndexField}s ask for it, and is absent with nothing to say. */
	albumArtists?: string[];
	/** Split and spelled as an album's `displayGenres` are. */
	displayGenres?: string[];
	year?: number;
	composers?: string[];
	/** Such as `FLAC`, with `sampleRate`, `bitDepth` and `bitrate`. */
	format?: string;
	sampleRate?: number;
	bitDepth?: number;
	/** kbps. */
	bitrate?: number;
	addedAt?: string;
	/** The caller's. */
	plays?: number;
	lastPlayedAt?: string;
	/**
	 * The gain it plays at, in dB: its tags', or for a file with none Kitsune's measure of it.
	 * Absent when it has neither.
	 */
	trackGain?: number;
	/** Where `trackGain` comes from, as `ReplayGain.source` says it. There exactly when it is. */
	trackGainSource?: ReplayGain['source'];
	/** The caller's shuffle rules on it. */
	shuffle?: ShuffleMark;
}

/** What a person's shuffle rules say of one song, on the Library list. */
export interface ShuffleMark {
	/** The run it's combined in, its place from 1, and how many songs the run has. */
	run?: string;
	position?: number;
	length?: number;
	/** Shuffle never picks it. */
	excluded?: boolean;
}

/** Songs that always play together in shuffle, in order. */
export interface ShuffleRun {
	id: string;
	tracks: string[];
}

/** A person's rules touching some songs: every run holding one, whole, and which they left out. */
export interface ShuffleRules {
	runs: ShuffleRun[];
	excluded: string[];
}

/** What a shuffle draws from: the library, a Library filter, an album, an artist, or songs named. */
export type ShuffleScope =
	| { kind: 'library' | 'rated' }
	| { kind: 'album' | 'artist' | 'playlist'; id: string }
	| { kind: 'tracks'; tracks: string[] };

/** Finite plays every unit once; endless goes on, page by page. */
export type ShuffleMode = 'finite' | 'endless';

/** What `POST /me/shuffles` takes. */
export interface ShuffleStart {
	scope: ShuffleScope;
	mode: ShuffleMode;
	/** The song to lead with: the one already playing. */
	first?: string;
	seed?: number;
}

/** Why a pick came up: its weight's factors, each a multiplier. The client words them. */
export interface ShuffleWhy {
	/** The mean of its rated songs; 0 unrated. */
	stars: number;
	rating: number;
	/** Whether it has come up before. */
	played: boolean;
	sinceDays: number;
	recency: number;
	/** Whether skips and listen time count. */
	memory: boolean;
	earlySkips: number;
	skipMemory: number;
	starts: number;
	skips: number;
	skipRate: number;
	listens: number;
	/** How much of it those heard, on average, from 0 to 1. */
	heard: number;
	listen: number;
	/** Flow's factor, 1 for none, leaning from `after`. */
	flow: number;
	after?: ArtistLink;
	similarity?: number;
}

/** One pick: a song, or songs combined, in the order they play, and why it came up. */
export interface ShufflePick {
	songs: TrackHit[];
	why: ShuffleWhy;
}

/** A page of a shuffle. The next is asked for after `to`. */
export interface ShufflePage {
	id: string;
	mode: ShuffleMode;
	from: number;
	to: number;
	/** How many songs it picks from. */
	songs: number;
	/** A finite shuffle has nothing after this page. */
	done: boolean;
	picks: ShufflePick[];
}

/** The coarse form of a browser: what a remembered record says it was saved on. */
export type DeviceForm = 'phone' | 'tablet' | 'computer';

/**
 * What kind of queue a remembered record holds: one album's songs in the order playing, songs
 * picked from several albums, a list's songs (taken in so far, then `later`), or a shuffle's
 * current song or run.
 */
export type PlaybackKind = 'album' | 'songs' | 'list' | 'shuffle';

/** What the player does at the end of the queue (`all` goes round again), or of a song (`one`). */
export type Repeat = 'off' | 'all' | 'one';

/** Where this browser is, as `PUT /me/playback` takes it: track IDs only. */
export interface PlaybackSave {
	kind: PlaybackKind;
	tracks: string[];
	/** For a list: the songs it only names so far. */
	later?: string[];
	/** The current song's place in `tracks`. */
	index: number;
	positionMs: number;
	/** Album gain applies. */
	ordered: boolean;
	/** The album a queue goes on from, down the Library list. */
	continues?: string;
	/** For a shuffle: its session, and the position right after the songs saved. */
	shuffle?: { id: string; after: number };
	/** Absent is off. */
	repeat?: Repeat;
	/** The player's own shuffle: its seed, and the queue's own order from the current song on. */
	shuffled?: { seed: number; order: string[] };
	clientId: string;
	device: DeviceForm;
}

/** A remembered song, with its album as it is now. */
export interface PlaybackSong {
	id: string;
	albumId: string;
}

/** Where the person left off, as `GET /me/playback` gives it: gone songs left out. */
export interface PlaybackRecord {
	kind: PlaybackKind;
	tracks: PlaybackSong[];
	later?: PlaybackSong[];
	index: number;
	positionMs: number;
	ordered: boolean;
	/** The song saved as current is gone: `index` is the next that exists, at 0 ms. */
	moved: boolean;
	continues?: string;
	shuffle?: { id: string; after: number; scope: ShuffleScope; mode: ShuffleMode };
	/** The server always says; a record from before it is off. */
	repeat?: Repeat;
	/** The player's own shuffle, its order as the library has it now. */
	shuffled?: { seed: number; order: PlaybackSong[] };
	clientId: string;
	device: DeviceForm;
	/** When it was saved, Unix ms. */
	updatedAt: number;
}

/** What `GET /library/index?fields=` can add to each track. */
export type IndexField =
	| 'albumArtist'
	| 'genre'
	| 'year'
	| 'composer'
	| 'format'
	| 'bitrate'
	| 'added'
	| 'plays'
	| 'lastPlayed'
	| 'gain'
	| 'shuffle';

/** The preferences a person keeps on the server, by key, with what each holds. */
export interface Prefs {
	'library.columns': ColumnsPref;
	'ui.theme': ThemeChoice;
	/** How much ratings matter to shuffle, from 0 to 1. */
	'shuffle.ratings': number;
	/** How much the next song leans toward one that suits the last, from 0 to 1. */
	'shuffle.flow': number;
	/** Whether shuffle learns from skips and how much of a song is heard. */
	'shuffle.memory': boolean;
	/** How the Library orders its artists and their albums; artist pages take the albums' order. */
	'library.sort': LibrarySort;
	'albums.sort': Sort<AlbumOrder>;
	'artists.sort': Sort<ArtistOrder>;
	/** Whether artists file under the sort names their sort tags give; else as shown, past "The". */
	'artists.sort_tags': boolean;
	/** How an artist page's full song list runs, for every artist. */
	'artist.songs': ArtistSongs;
	/** The gain in dB, from -20 to 0, a song plays at while it has no ReplayGain. */
	'playback.untagged_gain': number;
}

export type PrefKey = keyof Prefs;

/**
 * A song column a person may choose. Checkbox, time and ⋯ are always there, in their places; the
 * number and the title are always there too, but may be moved ({@link MovableId}).
 */
export type ColumnId =
	| 'artist'
	| 'albumArtist'
	| 'album'
	| 'genre'
	| 'year'
	| 'rating'
	| 'plays'
	| 'lastPlayed'
	| 'added'
	| 'composer'
	| 'format'
	| 'bitrate'
	| 'gain';

/** The number and the title: always shown, never chosen or sized, but placed like any column. */
export type FrameId = 'number' | 'title';

/** What an order places: the columns chosen, and the number and the title among them. */
export type MovableId = ColumnId | FrameId;

/** `library.columns`: the columns shown, in their order, and the Artist switch. */
export interface ColumnsPref {
	/** The server puts back a number or a title an old value lacks, so both are always here. */
	order: MovableId[];
	/** Leave Artist empty where the track's artists are the album's. */
	artistWhenDifferent: boolean;
	/** The widths columns were dragged to, at the base size step. One not named has its default. */
	widths?: Partial<Record<ColumnId, number>>;
}

export interface LibraryAlbum {
	id: string;
	title: string;
	artist: string;
	compilation: boolean;
	year?: number;
	artwork?: Artwork;
	tracks: LibraryTrack[];
	/** Only when they say what the songs don't: more than one disc, or one with a name. */
	discs?: Disc[];
	/** Only in an index of some albums: the album before this one in the whole index, `''` when first. */
	after?: string;
}

export interface LibraryArtist {
	/** Absent for a group with nobody to link to, such as Various Artists. */
	id?: string;
	name: string;
	/** Who it files under, which decides its letter. */
	sortName: string;
	albums: LibraryAlbum[];
}

/** Every song, by artist and album, in the order they're shown. */
export interface LibraryIndex {
	artists: LibraryArtist[];
}

export interface LibraryFacts {
	albums: number;
	tracks: number;
	durationMs: number;
	roots: number;
	/** Files the scanner could not read. */
	issues: number;
	issueCounts: IssueCounts;
	scan: ScanStatus;
	/** The background pass that fingerprints files after a scan. Both 0 while none runs; the fixtures leave it out. */
	fingerprints?: FingerprintStatus;
	/** The background pass that measures songs with no ReplayGain, and what it has measured. */
	loudness?: LoudnessStatus;
}

export interface LoudnessStatus {
	/** Files read, of `total` waiting when the pass began; both 0 while none runs. */
	done: number;
	total: number;
	/** Songs with no ReplayGain tags. */
	ungained: number;
	/** Of those, the ones Kitsune has measured. */
	measured: number;
	/** Of those, the ones it can't measure yet. */
	unmeasurable: number;
}

export interface FingerprintStatus {
	done: number;
	total: number;
}

/** A server setting's key, as server.toml spells it. */
export type SettingKey =
	| 'lastfm.api_key'
	| 'lastfm.shared_secret'
	| 'library.roots'
	| 'library.tag_writes'
	| 'library.quick_scan'
	| 'library.missing_grace'
	| 'log.level'
	| 'server.base_url'
	| 'server.trusted_proxies'
	| MetadataKey;

/** The artist pass's settings, which the Server page's Artist art and bios section sets. */
export type MetadataKey =
	| 'metadata.remote'
	| 'metadata.fanarttv'
	| 'metadata.wikipedia'
	| 'metadata.lastfm_bios'
	| 'metadata.coverartarchive'
	| 'metadata.language'
	| 'fanarttv.api_key'
	| 'fanarttv.client_key';

/** Where a setting's value came from. `default`: nothing has set it. */
export type SettingSource = 'default' | 'web' | 'server.toml' | 'env' | 'flag';

export interface Setting<T> {
	value: T;
	source: SettingSource;
	/** The source for a person, such as `KITSUNE_LASTFM_API_KEY`. Absent for `default` and `web`. */
	from?: string;
	/** A change applies only after a restart. */
	restartRequired?: boolean;
	/** Changed since the server started, so waiting for one. */
	pendingRestart?: boolean;
}

/** A write-only setting: nothing returns its value. */
export interface SecretSetting {
	set: boolean;
	source: SettingSource;
	from?: string;
}

/** Only `folder` can be added; the rest are the library's, or Kitsune's own. */
export type FolderKind = 'folder' | 'library' | 'inside' | 'holds' | 'data' | 'config';

/** `GET /admin/folders`: what the server sees in a folder. Directories only. */
export interface FolderListing {
	path: string;
	/** Absent at `/`. */
	parent?: string;
	kind: FolderKind;
	folders: { name: string; path: string; kind: FolderKind }[];
	/** Counted for a second or two at most: with `complete` false, at least this. */
	audio: { files: number; folders: number; complete: boolean };
}

/** A library folder and what it holds now. */
export interface LibraryFolder {
	path: string;
	tracks: number;
	bytes: number;
	/** How the server follows it for new music. Absent until it has looked. */
	watch?: FolderWatch;
}

/** How the server follows a library folder: told of every change, looking every 5 minutes, or not. */
export interface FolderWatch {
	mode: 'watching' | 'polling' | 'off';
	/** Why it isn't watched: a network or FUSE filesystem, the OS's watch limit, or a missing folder. */
	reason?: 'network' | 'watch-limit' | 'missing';
	/** The filesystem's type, such as `cifs`, for `network`. */
	filesystem?: string;
}

/** `library` on `GET /events`: albums added, changed or gone, or `all` when too many did to list. */
export interface LibraryEvent {
	albums: string[];
	all: boolean;
}

/** `marks` on `GET /events`: a song's rating, `stars` ½ to 5 in halves, 0 for none. */
export interface MarksEvent {
	kind: 'tracks';
	id: string;
	stars: number;
}

/** What `GET /events` carries, by event name. Each says what changed, never the thing itself. */
export interface ServerEvents {
	ready: Record<string, never>;
	resync: Record<string, never>;
	library: LibraryEvent;
	scan: ScanStatus;
	fingerprints: FingerprintStatus;
	loudness: LoudnessStatus;
	marks: MarksEvent;
	prefs: { key: string };
	'shuffle-rules': Record<string, never>;
	shuffle: { id: string; to: number };
	listening: { trackId: string; clientId?: string };
	lastfm: Record<string, never>;
	settings: { keys: string[] };
	playlists: { ids: string[] };
	organize: OrganizeEvent;
	replaygain: ReplayGainEvent;
	/** Artists whose images or bio changed: a page holding one reads it again. */
	artists: { ids: string[] };
	/** A cover write's progress, to administrators. */
	cover: CoverEvent;
}

export type ServerEventKind = keyof ServerEvents;

/** An album as a playlist shows it: in its mosaic, or beside its songs. */
export interface PlaylistAlbum {
	id: string;
	title: string;
	artist: string;
	year?: number;
	compilation: boolean;
	artwork?: Artwork;
}

/**
 * One of the person's playlists, as `GET /me/playlists` lists it. Its counts are of songs in the
 * library: one in Trash leaves them until it comes back.
 */
export interface PlaylistSummary {
	id: string;
	name: string;
	/**
	 * `navidrome` for one an import brought over; `file` for one read from a playlist file in the
	 * library, which everyone sees and nothing here changes.
	 */
	source: 'kitsune' | 'navidrome' | 'file';
	/** Rules choose its songs, each time it's read: nothing is added to it, and nothing moves. */
	smart: boolean;
	/** A smart playlist's rules; absent for a regular one. */
	rules?: SmartRules;
	/** Entries: a song in twice counts twice. */
	songCount: number;
	albumCount: number;
	durationMs: number;
	/** Its first albums in its order, each once, at most four. */
	mosaic: PlaylistAlbum[];
	createdAt: string;
	updatedAt: string;
	/** When songs were last added; absent before any were. */
	addedAt?: string;
	/** With `holding`: how many of those songs it holds, each once. */
	holds?: number;
	/** Where a file playlist comes from; absent for any other. */
	file?: PlaylistFile;
}

/** Where a file playlist comes from. No library folder is ever named. */
export interface PlaylistFile {
	/** Relative to its library folder: "Playlists/Night drive.m3u8". */
	path: string;
	format: 'm3u' | 'm3u8';
	/** Lines that found no song, those past the limit included. */
	notFound: number;
	/** Lines past what Kitsune reads of a file, counted only. */
	pastLimit: number;
	/** When Kitsune last read it. */
	readAt: string;
	/** The file's own modification time. */
	modifiedAt: string;
}

/** Why a line of a playlist file found no song. */
export type MissingReason = 'noSong' | 'outside' | 'notFile' | 'trashed';

/**
 * A line of a playlist file that found no song. `text` is the line as written, but an absolute path
 * outside the library is only its end ("…/Dawn Escapes/07 Moonlit.mp3"), and a web address only its
 * scheme ("https://…").
 */
export interface MissingLine {
	line: number;
	text: string;
	/** The `#EXTINF` before it. */
	title?: string;
	seconds?: number;
	reason: MissingReason;
	/** With `noSong`: a song in the same folder with the same name and another extension. */
	otherExtension?: string;
}

/** Where to save a playlist as a file: a folder under one of the library's roots. */
export interface PlaylistSave {
	/** One of `library.roots`. */
	root: string;
	/** Relative to the root; empty is the root itself. */
	folder: string;
	/** `.m3u8` is added when it lacks it. */
	name: string;
	replace?: boolean;
}

/** What a save wrote. */
export interface PlaylistSaved {
	name: string;
	folder: string;
	songCount: number;
	/** Songs in another library folder, which a path relative to this one can't name. */
	leftOut: number;
}

/** The file a save found in its way. */
export interface ExistingFile {
	name: string;
	/** The next name free beside it: "Falling Up 2.m3u8". */
	freeName: string;
	modifiedAt: string;
	/** The file playlist Kitsune reads from it, once it has. */
	playlist?: string;
	playlistName?: string;
	songCount?: number;
}

/** One place in a playlist: a song in twice is two entries, each with its own ID. */
export interface PlaylistEntry {
	id: string;
	albumId: string;
	track: LibraryTrack;
}

/** `GET /me/playlists/{id}`: the playlist, its entries in order and their albums. */
export interface PlaylistDetail extends PlaylistSummary {
	entries: PlaylistEntry[];
	albums: PlaylistAlbum[];
	/** A file playlist's lines that found no song, in the file's order. */
	missing?: MissingLine[];
}

/** What to put in a playlist: at the end, or just before the entry `before`. */
export interface PlaylistAdd {
	tracks: readonly string[];
	/** Adds songs the playlist holds already; without it they're skipped. */
	again?: boolean;
	before?: string;
}

/** What an add or a make did, and the playlist after it. */
export interface PlaylistAdded {
	playlist: PlaylistSummary;
	added: { id: string; track: string }[];
	/** Songs left out as already there, each once, in the order given. */
	skipped: string[];
}

/** Where a moved entry goes: just before one, or just after one. */
export type PlaylistPlace = { before: string } | { after: string };

/** What a smart rule reads of a song. `lib/library/smartlist.ts` holds what each takes. */
export type SmartField =
	| 'title'
	| 'album'
	| 'artist'
	| 'albumArtist'
	| 'genre'
	| 'year'
	| 'rating'
	| 'plays'
	| 'skips'
	| 'lastPlayed'
	| 'added'
	| 'length'
	| 'format'
	| 'bitrate'
	| 'playlist';

export type SmartOp =
	'is' | 'isNot' | 'contains' | 'notContains' | 'atLeast' | 'atMost' | 'inLast' | 'notInLast';

/** One condition. Text and pick fields hold a string; every other a whole number. */
export interface SmartRule {
	field: SmartField;
	op: SmartOp;
	value: string | number;
}

/** One level of group, with its own all or any. */
export interface SmartGroup {
	match: 'all' | 'any';
	rules: SmartRule[];
}

export type SmartCondition = SmartRule | SmartGroup;

export type SmartChooser =
	'random' | 'mostPlayed' | 'leastPlayed' | 'highestRated' | 'newest' | 'leastRecent';

export type SmartOrder =
	| 'chosen'
	| 'library'
	| 'title'
	| 'album'
	| 'year'
	| 'rating'
	| 'plays'
	| 'lastPlayed'
	| 'added'
	| 'random';

export interface SmartLimit {
	count: number;
	unit: 'songs' | 'minutes' | 'gb';
	by: SmartChooser;
}

/** A smart playlist's rules, as the contract's `SmartRules` spells them. */
export interface SmartRules {
	match: 'all' | 'any';
	rules: SmartCondition[];
	limit?: SmartLimit;
	/** Absent is the Library's order. */
	order?: SmartOrder;
}

/** `POST /me/playlists/preview`: what rules would choose. */
export interface SmartPreviewRequest {
	rules: SmartRules;
	/** The smart playlist being edited, whose seed a random choice follows. */
	id?: string;
	/** A new draft's seed. */
	seed?: number;
}

/** A song the rules editor's live card shows. */
export interface SmartSong {
	id: string;
	albumId: string;
	title: string;
	stars?: number;
	plays?: number;
	lastPlayedAt?: string;
}

/** What rules choose now. */
export interface SmartPreview {
	/** The limit applied. */
	songCount: number;
	/** Before the limit. */
	matchCount: number;
	albumCount: number;
	durationMs: number;
	mosaic: PlaylistAlbum[];
	/** The first, at most 40, in order. */
	songs: SmartSong[];
}

/** A change to a playlist: a new name, a smart playlist's new rules, or both. */
export interface PlaylistChange {
	name?: string;
	rules?: SmartRules;
}

/** `GET /admin/settings`. */
export interface ServerSettings {
	settings: {
		'lastfm.api_key': Setting<string>;
		'lastfm.shared_secret': SecretSetting;
		'library.roots': Setting<string[]>;
		'library.tag_writes': Setting<boolean>;
		/** HH:MM, local to the server. */
		'library.quick_scan': Setting<string>;
		/** A Go duration, such as `720h0m0s`. */
		'library.missing_grace': Setting<string>;
		'log.level': Setting<LogLevel>;
		'server.base_url': Setting<string>;
		'server.trusted_proxies': Setting<string[]>;
	} & Partial<OrganizeSettings> &
		MetadataSettings;
	listen: string;
	listenSource: 'server.toml' | 'default';
	version: string;
	folders: LibraryFolder[];
}

export type LogLevel = 'debug' | 'info' | 'warn' | 'error';

/** A library folder's own templates, for `organize.roots`. */
export interface FolderTemplates {
	template: string;
	compilations: string;
}

/** The organizer's settings, which its page sets, not the Server form. */
export interface OrganizeSettings {
	'organize.template': Setting<string>;
	'organize.compilations': Setting<string>;
	'organize.roots': Setting<Record<string, FolderTemplates>>;
	'organize.on_edit': Setting<boolean>;
	'organize.companions': Setting<boolean>;
	'organize.rewrite_playlists': Setting<boolean>;
}

/** The artist pass's settings: its switches, the bio language and fanart.tv's two write-only keys. */
export interface MetadataSettings {
	/** The master switch for every lookup on the internet. Off on a new server. */
	'metadata.remote': Setting<boolean>;
	'metadata.fanarttv': Setting<boolean>;
	'metadata.wikipedia': Setting<boolean>;
	/** Last.fm's bio of an artist no one else gave one; it needs `lastfm.api_key`. */
	'metadata.lastfm_bios': Setting<boolean>;
	/** The Cover Art Archive's covers for albums whose files have none. */
	'metadata.coverartarchive': Setting<boolean>;
	/** A two-letter code. */
	'metadata.language': Setting<string>;
	/** The project key. Kitsune ships none. */
	'fanarttv.api_key': SecretSetting;
	/** A person's own key, which brings new art sooner. */
	'fanarttv.client_key': SecretSetting;
}

/** The settings to change. Null clears one: it takes its default, and the next start seeds it. */
export type SettingsChange = Partial<{
	'lastfm.api_key': string | null;
	'lastfm.shared_secret': string | null;
	'library.roots': string[] | null;
	'library.tag_writes': boolean | null;
	'library.quick_scan': string | null;
	'library.missing_grace': string | null;
	'log.level': LogLevel | null;
	'server.base_url': string | null;
	'server.trusted_proxies': string[] | null;
	'organize.template': string | null;
	'organize.compilations': string | null;
	'organize.roots': Record<string, FolderTemplates> | null;
	'organize.on_edit': boolean | null;
	'organize.companions': boolean | null;
	'organize.rewrite_playlists': boolean | null;
	'metadata.remote': boolean | null;
	'metadata.fanarttv': boolean | null;
	'metadata.wikipedia': boolean | null;
	'metadata.lastfm_bios': boolean | null;
	'metadata.coverartarchive': boolean | null;
	'metadata.language': string | null;
	'fanarttv.api_key': string | null;
	'fanarttv.client_key': string | null;
}>;

export interface IssueCounts {
	/** An I/O or permission error stopped them. They are tried again every scan. */
	unreadable: number;
	/** Structurally broken. */
	corrupted: number;
	/** Of a format Kitsune can't read. */
	unsupported: number;
	/** Live tracks read with warnings. They play, and `issues` leaves them out. */
	warnings: number;
}

export type IssueKind = 'unreadable' | 'corrupted' | 'unsupported';

/** A file a scan had trouble with. */
export interface ScanIssue {
	/** Relative to its library root. */
	path: string;
	kind: IssueKind;
	message: string;
}

/** A track that plays, and that a scan had something to say about. */
export interface TrackWarned {
	trackId: string;
	/** Relative to its library root. */
	path: string;
	messages: string[];
}

export interface ScanIssues {
	issues: ScanIssue[];
	warnings: TrackWarned[];
}

export type ScanMode = 'quick' | 'full';

/** Why a scan didn't start. A scan already running is no refusal: there's a scan to watch. */
export type ScanRefusal = 'forbidden' | 'stopping' | 'unavailable';

/** Where scanning stands. Idle, only `last` says anything. */
export interface ScanStatus {
	state: 'idle' | 'running';
	mode?: ScanMode;
	read: number;
	/** Files the scan has to read. 0 until it has walked the roots. */
	total: number;
	startedAt?: string;
	/** Held in the server's memory: a restart starts over. */
	last?: ScanResult;
}

/** How the last scan to end went. */
export interface ScanResult {
	mode: ScanMode;
	outcome: 'finished' | 'failed';
	startedAt: string;
	endedAt: string;
	/** Audio files found under the roots. */
	seen: number;
	read: number;
	added: number;
	updated: number;
	moved: number;
	missing: number;
	deleted: number;
	/** Files this scan read and could not use. */
	issues: number;
	/** Roots left alone because they looked like an outage. */
	skippedRoots: number;
	/** Why it failed. Administrators only. */
	error?: string;
}

export type AlbumSort = 'added' | 'name';

/** One listen that counted, as `POST /me/plays` takes it. */
export interface PlayReport {
	trackId: string;
	/** When the listen started. */
	playedAt: string;
	source: string;
	/** Ours for this listen, so a retry counts once. */
	clientId: string;
}

/** How a listen ended. Only `skipped`, moving on before the end, counts against a song. */
export type ListenEnding = 'completed' | 'skipped' | 'stopped' | 'interrupted';

/** A listen's start, or with `ended`, its end, as `POST /me/listens` takes it. */
export interface ListenReport {
	/** Ours for this listen, shared by its start and end. */
	clientId: string;
	trackId: string;
	startedAt: string;
	/** The shuffle session it plays in. */
	shuffle?: string;
	ended?: ListenEnding;
	listenedMs?: number;
}

/** An album, and how many times its songs were played. */
export interface AlbumPlays {
	album: AlbumEntry;
	plays: number;
}

/** What Home shows of someone's plays. Each list holds at most 25 albums, and no plays means none. */
export interface History {
	/** Albums by their latest play, newest first. */
	recent: AlbumEntry[];
	/** Albums by their plays in the last 90 days, most first. */
	onRepeat: AlbumPlays[];
}

/** What someone has done with the library, counted. */
export interface Listening {
	/** Plays that counted. */
	plays: number;
	/** Tracks with stars. */
	rated: number;
}

/**
 * How a Last.fm connection stands: `waiting` while Last.fm isn't answering, `reconnect` once it has
 * stopped taking the session.
 */
export type LastfmState = 'ok' | 'waiting' | 'reconnect';

/** The caller's Last.fm connection. The session key never leaves the server. */
export interface LastfmStatus {
	/** False when the server has no Last.fm key. */
	configured: boolean;
	connected: boolean;
	/** The Last.fm user name, when connected. */
	name?: string;
	scrobble: boolean;
	nowPlaying: boolean;
	/** Whether ratings crossing `loveFrom` love and unlove songs on Last.fm. */
	loves: boolean;
	/**
	 * The love line, ½ to 5 in halves: a song rated at or over it is loved, one that falls under it
	 * unloved. 0 when not connected.
	 */
	loveFrom: number;
	state: LastfmState;
	/** Plays the server holds for Last.fm. */
	waiting: number;
	lastSentAt?: string;
	/** When a waiting outbox is next tried. */
	retryAt?: string;
}

/** The three switches and the love line. One left out stays as it is. */
export type LastfmSwitches = Partial<
	Pick<LastfmStatus, 'scrobble' | 'nowPlaying' | 'loves' | 'loveFrom'>
>;

/**
 * The hearts someone kept from before stars were the only like, for the You page's one-time card.
 * All zeros once there are none: then the card isn't drawn.
 */
export interface HeartsSummary {
	/** Hearted songs with stars of their own, which keep them. */
	tracksRated: number;
	/** Hearted songs with no stars, which the change rates. */
	tracksUnrated: number;
	albums: number;
	artists: number;
	/** The hearted, rated songs at 1★ to 5★, a half rounding up. */
	byStars: number[];
	/** Up to five of the unrated hearted songs, the latest hearted first. */
	preview: { id: string; title: string; artist?: string }[];
}

/** What turning hearts into stars wrote: songs rated, and hearts taken off by kind. */
export interface HeartsConverted {
	rated: number;
	tracks: number;
	albums: number;
	artists: number;
}

/** Where every page gets its data: the real API, or the fixtures for tests and clips. */
export interface LibrarySource {
	/** Rejects with {@link UnauthorizedError} without a session. */
	me(): Promise<Me>;
	/** {@link LibrarySource.me} for work in the background: losing the session here goes nowhere. */
	sessionUser(): Promise<User>;
	/** Rejects with {@link ServerError} or {@link UnauthorizedError}, and goes nowhere either. */
	reportPlay(play: PlayReport): Promise<void>;
	/** A listen's start or end, for shuffle to learn from. Rejects as {@link LibrarySource.reportPlay} does. */
	reportListen(listen: ListenReport): Promise<void>;
	/** Rates a track ½ to 5, or clears it with null. Rejects with {@link ServerError}: 404 for an unknown ID. */
	setStars(trackId: string, stars: number | null): Promise<void>;
	/** The hearts the caller kept, for the one-time card. */
	heartsSummary(): Promise<HeartsSummary>;
	/** Turns the caller's hearts into stars, once: unrated hearted songs get `stars`, or none for null. */
	convertHearts(stars: number | null): Promise<HeartsConverted>;
	/** Rejects with {@link LoginError} when the session wasn't granted. */
	login(name: string, password: string): Promise<User>;
	/** Whether the first account is still to be made. Asks nobody to sign in. */
	setupStatus(): Promise<SetupStatus>;
	/** Makes the first account, an administrator, and signs in as it. Rejects with {@link SetupError}. */
	setup(name: string, password: string, code?: string): Promise<User>;
	/**
	 * Asks for a reset code for whoever is called `name`, which the server puts in its log. The answer
	 * is the same whether or not they exist. Rejects with {@link ResetError}: throttled or unavailable.
	 */
	requestReset(name: string): Promise<void>;
	/**
	 * Sets a new password with a reset code, ends every session of that person and signs in as them.
	 * Rejects with {@link ResetError}.
	 */
	confirmReset(name: string, code: string, password: string): Promise<User>;
	/**
	 * Changes the caller's password. This session stays; their others end. Rejects with
	 * {@link PasswordError}, or {@link UnauthorizedError} without a session.
	 */
	changePassword(current: string, password: string): Promise<void>;
	/** Every account, for administrators, with how each signs in. */
	accounts(): Promise<Account[]>;
	/**
	 * Sets someone else's password, for administrators, and ends their sessions. Rejects with
	 * {@link PasswordError}: `password` for one the server won't take.
	 */
	setPassword(userId: number, password: string): Promise<void>;
	/** Ends the session. */
	logout(): Promise<void>;
	/** Counts the caller's plays and rated tracks. */
	listening(): Promise<Listening>;
	/** The albums the caller played last, and has on repeat. */
	history(): Promise<History>;
	lastfm(): Promise<LastfmStatus>;
	/** The last.fm page to send the browser to. Rejects with a {@link ServerError}: 409 when not set up. */
	connectLastfm(): Promise<string>;
	/** Rejects with a {@link ServerError}: 404 when not connected. */
	setLastfm(patch: LastfmSwitches): Promise<LastfmStatus>;
	disconnectLastfm(): Promise<void>;
	/** Says a track started. Best effort, so it goes nowhere on a 401 either. */
	nowPlaying(trackId: string): Promise<void>;
	facts(): Promise<LibraryFacts>;
	/** Every song, with what `fields` asks for besides. */
	libraryIndex(fields?: readonly IndexField[]): Promise<LibraryIndex>;
	/**
	 * Just these albums, in the index's shape, each with its `after`: what a `library` event asks for.
	 * One that has no song any more isn't there.
	 */
	libraryIndexOf(albums: readonly string[], fields?: readonly IndexField[]): Promise<LibraryIndex>;
	/**
	 * The songs an artist is on, as an artist or an album artist, in the index's shape under one
	 * heading: the albums it owns, then those it appears on, each with just its songs. Rejects with
	 * {@link ArtistNotFoundError} for an unknown ID.
	 */
	artistSongs(id: string, fields?: readonly IndexField[]): Promise<LibraryIndex>;
	/** One of the caller's preferences, or null when it was never set. */
	pref<K extends PrefKey>(key: K): Promise<Prefs[K] | null>;
	/** Rejects with a {@link ServerError}: 400 for a value the server won't keep. */
	setPref<K extends PrefKey>(key: K, value: Prefs[K]): Promise<void>;
	/** Where the caller left off, or null when nothing is remembered or nothing of it is left. */
	playback(): Promise<PlaybackRecord | null>;
	/**
	 * Remembers where the caller is: the last write wins. Best effort, so it goes nowhere on a 401.
	 * `keepalive` lets it outlive the page.
	 */
	savePlayback(save: PlaybackSave, options: { keepalive: boolean }): Promise<void>;
	/** Reports whether the first scan has finished. */
	ready(): Promise<boolean>;
	albumsPage(sort: AlbumSort, cursor?: string, limit?: number): Promise<AlbumPage>;
	/** Rejects with {@link AlbumNotFoundError} for an unknown ID. */
	album(id: string): Promise<Album>;
	/** Every artist who owns an album, by name. Guests are found through search and links. */
	artists(): Promise<ListedArtist[]>;
	/** Rejects with {@link ArtistNotFoundError} for an unknown ID. */
	artist(id: string): Promise<ArtistDetail>;
	/** Finds artists, albums and tracks. Rejects with an `AbortError` when `signal` aborts. */
	search(query: string, signal?: AbortSignal): Promise<SearchResults>;
	/** Reads every tag of an album from its files. Rejects with {@link EditError}. */
	albumTags(id: string): Promise<AlbumTags>;
	/** Rejects with {@link EditError} unless the edit reached every file it named. */
	editAlbum(id: string, etag: string, edit: AlbumEdit): Promise<Album>;
	/** {@link LibrarySource.editAlbum} for songs on any albums. A stale album is named. */
	editTracks(edit: TracksEdit): Promise<EditedTracks>;
	/** The album a song is on now. Rejects with {@link EditError}: `gone` for an unknown one. */
	trackAlbum(trackId: string): Promise<string>;
	/** The caller's shuffle rules touching these songs. Rejects with {@link ServerError}. */
	shuffleRules(trackIds: readonly string[]): Promise<ShuffleRules>;
	/** Starts a shuffle, with its first page. Rejects with {@link ServerError}: 404 for an unknown album. */
	startShuffle(start: ShuffleStart): Promise<ShufflePage>;
	/** A shuffle's page after a position. Rejects with {@link ServerError}: 404 for one gone. */
	nextShuffle(id: string, after: number): Promise<ShufflePage>;
	/** Combines songs into one run, in order. Rejects with {@link ServerError}: 404 for an unknown song. */
	setRun(trackIds: readonly string[]): Promise<ShuffleRun>;
	/** Undoes a run. Rejects with {@link ServerError}. */
	deleteRun(id: string): Promise<void>;
	/** Leaves songs out of shuffle, or lets them back. Rejects with {@link ServerError}. */
	setExcluded(trackIds: readonly string[], on: boolean): Promise<void>;
	/** The URL a track's audio streams from. */
	streamUrl(trackId: string): string;
	/** Starts a scan. Rejects with a {@link ServerError}: 409 when one is running, 503 at shutdown. */
	startScan(mode: ScanMode): Promise<ScanStatus>;
	/** What scans had trouble with, for administrators. */
	issues(): Promise<ScanIssues>;
	/** Administrators only. */
	settings(): Promise<ServerSettings>;
	/** All of it or none: a refusal is a {@link SettingsError} naming the key. */
	changeSettings(change: SettingsChange): Promise<ServerSettings>;
	/** Administrators only. Rejects with a 404 `ServerError` for a folder the server can't read. */
	folders(path: string): Promise<FolderListing>;
	/** Moves songs to Trash, all or none. Rejects with {@link TrashError}. */
	trash(move: TrashMove): Promise<TrashChange>;
	/** What's in Trash. Administrators only. */
	trashList(): Promise<Trash>;
	/** Puts songs back where they were, all or none. Rejects with {@link TrashError}. */
	restoreTrash(trackIds: readonly string[]): Promise<TrashChange>;
	/** Deletes songs in Trash for good. Rejects with {@link TrashError}. */
	emptyTrash(target: TrashEmpty): Promise<number>;
	/**
	 * The caller's playlists, by name. With `holding`, each says how many of those songs it holds.
	 * Rejects with {@link ServerError}.
	 */
	playlists(holding?: readonly string[]): Promise<PlaylistSummary[]>;
	/** One of the caller's playlists, its songs in order. Rejects with {@link ServerError}: 404. */
	playlist(id: string): Promise<PlaylistDetail>;
	/** Makes a playlist, with songs or none. Rejects with {@link ServerError}: 422 for gone songs. */
	createPlaylist(name: string, tracks: readonly string[]): Promise<PlaylistAdded>;
	/** Rejects with {@link ServerError}: 400 for a name it won't take, 404. */
	renamePlaylist(id: string, name: string): Promise<PlaylistSummary>;
	/** Its songs stay in the library. Rejects with {@link ServerError}: 404. */
	deletePlaylist(id: string): Promise<void>;
	/** Puts songs in a playlist. Rejects with {@link ServerError}: 404, 422. */
	addToPlaylist(id: string, add: PlaylistAdd): Promise<PlaylistAdded>;
	/** Takes entries out, never the songs, and answers those it took. Rejects with {@link ServerError}. */
	removeFromPlaylist(id: string, entries: readonly string[]): Promise<string[]>;
	/** Moves an entry. Rejects with {@link ServerError}: 404 for one gone. */
	movePlaylistEntry(id: string, entry: string, place: PlaylistPlace): Promise<void>;
	/** Makes a smart playlist. Rejects with {@link ServerError}: 422 for rules it won't take. */
	createSmartPlaylist(name: string, rules: SmartRules, seed: number): Promise<PlaylistSummary>;
	/** Renames a playlist, or changes a smart one's rules. Rejects with {@link ServerError}: 409, 422. */
	changePlaylist(id: string, change: PlaylistChange): Promise<PlaylistSummary>;
	/** What rules would choose now. Rejects with {@link ServerError}: 422; aborts with the signal. */
	previewSmart(request: SmartPreviewRequest, signal?: AbortSignal): Promise<SmartPreview>;
	/** Pick again: a smart playlist's new seed. Rejects with {@link ServerError}: 404, 409. */
	reseedPlaylist(id: string): Promise<PlaylistSummary>;
	/** Copies a playlist, as it is now, to a new regular one. Rejects with {@link ServerError}: 404. */
	copyPlaylist(id: string): Promise<PlaylistSummary>;
	/** Where a playlist downloads as an .m3u8: a plain link the browser saves. */
	playlistFileUrl(id: string): string;
	/**
	 * Saves a playlist as an .m3u8 in a library folder. Administrators, with tag writes on. Rejects
	 * with {@link PlaylistExistsError} when the file is there and `replace` isn't set, else with
	 * {@link ServerError}: 409 for tag writes off or a busy library, 422 for a folder or name it won't
	 * take.
	 */
	savePlaylist(id: string, save: PlaylistSave): Promise<PlaylistSaved>;
	/** The organizer's routes, for administrators. */
	readonly organize: OrganizeSource;
	/** Duplicates' routes, for administrators. */
	readonly duplicates: DuplicatesSource;
	/** The ReplayGain routes, for administrators: writing Kitsune's measure into the files. */
	readonly replayGain: ReplayGainSource;
	/** Health's Metadata card: how the artist pass and its sources stand, for administrators. */
	readonly metadata: MetadataStatusSource;
	/** Choose artwork's routes, for administrators: an artist's candidates, pins, uploads and holds. */
	readonly artwork: ArtworkSource;
	/** Save artwork to folder's routes, for administrators. */
	readonly artSave: ArtSaveSource;
	/** Choose cover's routes, for administrators: an upload written into an album's songs. */
	readonly cover: CoverSource;
	/**
	 * Only the fixtures: calls `heard` with the artists whose art arrived, as the server's `artists`
	 * event says. Returns what stops it.
	 */
	artArrives?: (heard: (ids: string[]) => void) => () => void;
}

/** A save found a file where it was going: nothing was written. */
export class PlaylistExistsError extends Error {
	override name = 'PlaylistExistsError';
	readonly status = 409;
	readonly exists: ExistingFile;

	constructor(exists: ExistingFile) {
		super(`${exists.name} is there already`);
		this.exists = exists;
	}
}

/** Trash refused a move, a restore or an empty. `detail` is the server's, ready to show. */
export class TrashError extends Error {
	override name = 'TrashError';
	readonly status: number;
	readonly detail: string;

	/** `status` 0 means no answer came. */
	constructor(status: number, detail: string) {
		super(detail === '' ? `trash: the server answered ${String(status)}` : detail);
		this.status = status;
		this.detail = detail;
	}
}

export class AlbumNotFoundError extends Error {
	override name = 'AlbumNotFoundError';

	constructor(id: string) {
		super(`no album with ID ${id}`);
	}
}

export class ArtistNotFoundError extends Error {
	override name = 'ArtistNotFoundError';

	constructor(id: string) {
		super(`no artist with ID ${id}`);
	}
}

/** The session is missing or over. The app has already been sent to `/login`. */
export class UnauthorizedError extends Error {
	override name = 'UnauthorizedError';

	constructor() {
		super('no session');
	}
}

/** The server answered with something other than what the contract promises for success. */
export class ServerError extends Error {
	override name = 'ServerError';
	readonly status: number;

	constructor(status: number) {
		super(`the server answered ${String(status)}`);
		this.status = status;
	}
}

/** A change the server refused. `detail` names the key and why, never the value. */
export class SettingsError extends Error {
	override name = 'SettingsError';
	/** The key refused, when the server named one it knows. */
	readonly key: SettingKey | undefined;
	readonly detail: string;

	constructor(detail: string, key: SettingKey | undefined) {
		super(detail);
		this.detail = detail;
		this.key = key;
	}
}

export type LoginFailure =
	| { kind: 'credentials' }
	/** Rate limited: the server said when to come back. */
	| { kind: 'throttled'; retryAfterSeconds: number }
	/** A bad request, a server error, or no answer at all. */
	| { kind: 'unavailable' };

export class LoginError extends Error {
	override name = 'LoginError';
	readonly failure: LoginFailure;

	constructor(failure: LoginFailure) {
		super(`login failed: ${failure.kind}`);
		this.failure = failure;
	}
}

export type ResetFailure =
	/** The code is wrong, used, replaced or stale, or nobody has the name: the server can't say which. */
	| { kind: 'code' }
	/** Too short or too long, as the server measures it. */
	| { kind: 'password' }
	/** Too many tries, or too many codes asked for: the server said when to come back. */
	| { kind: 'throttled'; retryAfterSeconds: number }
	/** A server error, or no answer at all. */
	| { kind: 'unavailable' };

export class ResetError extends Error {
	override name = 'ResetError';
	readonly failure: ResetFailure;

	constructor(failure: ResetFailure) {
		super(`reset failed: ${failure.kind}`);
		this.failure = failure;
	}
}

export type PasswordFailure =
	/** The current password isn't the caller's. */
	| { kind: 'current' }
	/** Too short or too long, as the server measures it. */
	| { kind: 'password' }
	/** Too many wrong current passwords: the server said when to come back. */
	| { kind: 'throttled'; retryAfterSeconds: number }
	/** A server error, or no answer at all. */
	| { kind: 'unavailable' };

export class PasswordError extends Error {
	override name = 'PasswordError';
	readonly failure: PasswordFailure;

	constructor(failure: PasswordFailure) {
		super(`password not set: ${failure.kind}`);
		this.failure = failure;
	}
}

/** An account as an administrator sees it. */
export interface Account {
	user: User;
	/** When the newest of their sessions was last used. Absent when there's none. */
	lastSeen?: string;
	/** How many sessions they have live: a device each, near enough. */
	sessions: number;
}

/** What `GET /setup` says. */
export interface SetupStatus {
	/** The server has no accounts yet. False for good once it has one. */
	needed: boolean;
	/** Making it needs the setup code from the server's log: this browser is outside its network. */
	codeRequired: boolean;
}

export type SetupFailure =
	/** An account exists: someone finished first, or setup was never open. */
	| { kind: 'done' }
	/** The setup code was missing or wrong. */
	| { kind: 'code' }
	/** Too short or too long, as the server measures it. */
	| { kind: 'password' }
	/** A name the server won't take. */
	| { kind: 'name' }
	/** Too many wrong codes: the server said when to come back. */
	| { kind: 'throttled'; retryAfterSeconds: number }
	/** A server error, or no answer at all. */
	| { kind: 'unavailable' };

export class SetupError extends Error {
	override name = 'SetupError';
	readonly failure: SetupFailure;

	constructor(failure: SetupFailure) {
		super(`setup failed: ${failure.kind}`);
		this.failure = failure;
	}
}

/** An edit the server stopped. Each track is atomic; an album isn't. */
export interface EditStopped {
	/** The server's reason. */
	detail: string;
	/** The tracks that hold the edit. Empty when it never started. */
	changed: string[];
	/** The tracks that don't. */
	remaining: string[];
}

export type EditFailure =
	/** A scan or another edit holds the library: the server said when to come back. */
	| { kind: 'busy'; retryAfterSeconds: number }
	/** The ETag isn't current, or a file no longer matches what the server knows. */
	| { kind: 'stale'; album?: string }
	/** A file changed under a write already running. */
	| ({ kind: 'stale' } & EditStopped)
	/** Not an administrator, or tag writes are off. */
	| { kind: 'forbidden' }
	/** No such album any more. */
	| { kind: 'gone' }
	/** A file of the album is gone, and a scan has yet to notice. */
	| { kind: 'missing' }
	/** The files can't take this edit. */
	| ({ kind: 'refused' } & EditStopped)
	/** The server may not rewrite a file. */
	| ({ kind: 'unwritable' } & EditStopped)
	/** Something unexpected, on the server's side. */
	| ({ kind: 'failed' } & EditStopped)
	/** No answer, or one the contract doesn't promise. The edit may or may not have landed. */
	| { kind: 'unavailable' };

export class EditError extends Error {
	override name = 'EditError';
	readonly failure: EditFailure;

	constructor(failure: EditFailure) {
		super(`edit failed: ${failure.kind}`);
		this.failure = failure;
	}
}
