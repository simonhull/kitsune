// Package server is Kitsune's native HTTP API, written by hand against
// api/openapi.yaml. The kitsune-server binary serves it.
//
// Routing uses [http.ServeMux] method and path patterns, which share the
// contract's {name} placeholder syntax, so a route's pattern is the spec's
// method and path verbatim. A test asserts that every operation in the
// contract has a route registered under exactly that pattern.
package server

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/simonhull/kitsune/internal/artwork"
	"github.com/simonhull/kitsune/internal/auth"
	"github.com/simonhull/kitsune/internal/events"
	"github.com/simonhull/kitsune/internal/library"
	"github.com/simonhull/kitsune/internal/matching"
	"github.com/simonhull/kitsune/internal/scrape"
	"github.com/simonhull/kitsune/internal/scrobbler"
	"github.com/simonhull/kitsune/internal/settings"
	"github.com/simonhull/kitsune/internal/shuffler"
	"github.com/simonhull/kitsune/internal/store"
	"github.com/simonhull/kitsune/internal/stream"
)

// ErrStarting is what a [Config] Ready func returns while the server is still
// coming up. Clients poll through it, so it is logged at Debug, not as a fault.
var ErrStarting = errors.New("initial scan not finished")

// Config holds the server's dependencies.
type Config struct {
	Auth          *auth.Service               // Required; New panics if nil.
	Logger        *slog.Logger                // Nil discards.
	Now           func() time.Time            // Nil means time.Now. Used by the login limiter and to bound a play's time.
	ClientIP      func(*http.Request) string  // Nil means the host part of RemoteAddr.
	SecureCookies bool                        // Mark cookies Secure even without TLS (HTTPS proxy in front).
	BasePath      string                      // "" or a path such as "/music": serve under it. New panics on a malformed one.
	Ready         func(context.Context) error // Nil means always ready. Backs GET /readyz.
	Artwork       *artwork.Cache              // Nil means every GET /artwork/{hash} is a 404.
	Library       *store.Store                // Required; New panics if nil. Backs the browse routes.
	Scanner       *library.Scanner            // Required; New panics if nil. Applies tag edits, reports scans, and owns the live roots and tag writes.
	// StartScan claims a scan and runs it in the background; required, New panics if
	// nil. It returns [library.ErrScanRunning] while one runs, and another error when
	// the server is stopping.
	StartScan func(library.Mode) error
	Genres    *library.Genres // Nil means no album shows a genre.
	// Context bounds tag edits. Nil means context.Background. An edit runs on it and
	// not on the request, so a client that goes away can't stop an album midway.
	Context context.Context //nolint:containedctx // The server's lifetime, not a request's.
	// Web is the built client, served for what isn't the API. Nil means none. A
	// BasePath leaves it out: the client's paths are fixed to the root of a host.
	Web fs.FS
	// Lastfm sends plays, now playing and loves to Last.fm. Nil, or one with no
	// client, means Last.fm is not set up here.
	Lastfm *scrobbler.Scrobbler
	// PublicURL is the address browsers reach the server at, base path included,
	// such as "https://example.com/music": Last.fm sends them back there. "" means
	// the host each request names.
	PublicURL string
	// SetupCode is the code that makes the first account from outside the
	// server's network. "" means the server started with accounts, so setup is
	// done. It never appears in a response.
	SetupCode string
	// Settings holds the live settings an administrator changes on the Server
	// page; required, New panics if nil.
	Settings *settings.Service
	// Listen is the address the server listens on, and ListenFromFile says
	// server.toml set it. GET /admin/settings shows both, and Version.
	Listen         string
	ListenFromFile bool
	Version        string
	// FolderRoot is what GET /admin/folders calls /. "" means the real /; tests
	// point it at a temporary folder.
	FolderRoot string
	// DataDir and ConfigDir are Kitsune's own folders: the picker shows them and
	// never lets them be chosen. "" means none.
	DataDir, ConfigDir string
	// Watcher follows the library folders; GET /admin/settings says how. Nil
	// means none, and no folder says.
	Watcher *library.Watcher
	// Matcher finds albums' releases for POST /albums/{id}/matches and GET
	// /matches/{id}. Nil means matching isn't set up: they answer 503.
	Matcher *matching.Matcher
	// Events is what GET /events streams, and where the handlers say what they
	// changed. Nil means a hub of the server's own, which only its handlers
	// publish to.
	Events *events.Hub
	// Work runs fn as the app's background work, so shutdown waits for it: an
	// organize run, which outlives its request. It returns an error when the
	// server is stopping. Required; New panics if nil.
	Work func(fn func(context.Context)) error
	// Streams counts the track files streams hold open, which the scanner asks
	// before it writes one in place. Nil counts nothing.
	Streams *stream.Files
	// Scraper is the artist pass: GET /admin/metadata reports it, and opening
	// an artist with no art asks it at a person's priority. Nil means it isn't
	// set up: the report answers 503.
	Scraper *scrape.Scraper
}

// Server serves the API. It is safe for concurrent use.
type Server struct {
	mux     *http.ServeMux
	handler http.Handler
	outside http.Handler // Answers what is outside the API.

	auth          *auth.Service
	log           *slog.Logger
	now           func() time.Time
	clientIP      func(*http.Request) string
	secureCookies bool
	basePath      string
	ready         func(context.Context) error
	artwork       *artwork.Cache
	library       *store.Store
	scanner       *library.Scanner
	startScan     func(library.Mode) error
	genres        *library.Genres
	editContext   context.Context //nolint:containedctx // Config.Context: the server's lifetime, not a request's.
	limiter       *loginLimiter
	resetLimiter  *loginLimiter // Reset-code requests, apart from logins, so asking can't lock anyone out.
	lastfm        *scrobbler.Scrobbler
	publicURL     string
	lastfmStates  lastfmStates
	setup         *setupState
	settings      *settings.Service
	listen        string
	listenFile    bool
	version       string
	folderRoot    string
	dataDir       string
	configDir     string
	watcher       *library.Watcher
	events        *events.Hub
	shuffles      *shuffler.Service
	matcher       *matching.Matcher
	work          func(fn func(context.Context)) error
	previews      previews // Organize previews, kept for their pages and runs.
	streams       *stream.Files
	scraper       *scrape.Scraper
}

// route is one contract operation: its ServeMux pattern, which is the spec's
// method and path, whether it skips authentication (security: []), and whether
// only administrators may call it.
type route struct {
	pattern string
	public  bool
	admin   bool
	handle  http.HandlerFunc
}

// New returns a server for cfg.
//
// New panics if cfg.Auth, cfg.Library, cfg.Scanner, cfg.StartScan, cfg.Work or cfg.Settings is nil or
// cfg.BasePath is malformed, which are programming errors.
func New(cfg Config) *Server { //nolint:gocritic // hugeParam: Config is built once at startup; a value keeps every caller a plain literal.
	checkConfig(&cfg)
	s := &Server{
		mux:           http.NewServeMux(),
		auth:          cfg.Auth,
		log:           cfg.Logger,
		now:           cfg.Now,
		clientIP:      cfg.ClientIP,
		secureCookies: cfg.SecureCookies,
		basePath:      cfg.BasePath,
		ready:         cfg.Ready,
		artwork:       cfg.Artwork,
		library:       cfg.Library,
		scanner:       cfg.Scanner,
		startScan:     cfg.StartScan,
		genres:        cfg.Genres,
		editContext:   cfg.Context,
		limiter:       newLoginLimiter(maxLimiterKeys),
		resetLimiter:  newLoginLimiter(maxLimiterKeys),
		lastfm:        cfg.Lastfm,
		publicURL:     cfg.PublicURL,
		streams:       cfg.Streams,
		lastfmStates:  lastfmStates{byUser: map[int64]pendingState{}},
		setup:         newSetupState(cfg.SetupCode),
		settings:      cfg.Settings,
		listen:        cfg.Listen,
		listenFile:    cfg.ListenFromFile,
		version:       cfg.Version,
		folderRoot:    cmp.Or(cfg.FolderRoot, "/"),
		dataDir:       cfg.DataDir,
		configDir:     cfg.ConfigDir,
		watcher:       cfg.Watcher,
		events:        cfg.Events,
		matcher:       cfg.Matcher,
		work:          cfg.Work,
		scraper:       cfg.Scraper,
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.now == nil {
		s.now = time.Now
	}
	s.fillDefaults(cfg.Library)
	s.shuffles = shuffler.New(cfg.Library, s.genres, s.now)
	s.outside = http.NotFoundHandler()
	if cfg.Web != nil && cfg.BasePath == "" {
		s.outside = webHandler(cfg.Web)
	}
	for _, rt := range s.routes() {
		s.mux.Handle(rt.pattern, s.guarded(&rt))
	}
	s.handler = withRequestID(s.withAccessLog(withProblems(s.withBasePath(s.mux))))
	return s
}

// checkConfig panics on a Config that New can't use.
func checkConfig(cfg *Config) {
	if cfg.Auth == nil {
		panic("server: Config.Auth is required")
	}
	if cfg.Library == nil {
		panic("server: Config.Library is required")
	}
	if cfg.Scanner == nil {
		panic("server: Config.Scanner is required")
	}
	if cfg.Work == nil {
		panic("server: Config.Work is required")
	}
	if cfg.StartScan == nil {
		panic("server: Config.StartScan is required")
	}
	if cfg.Settings == nil {
		panic("server: Config.Settings is required")
	}
	if b := cfg.BasePath; b != "" && (!strings.HasPrefix(b, "/") || strings.HasSuffix(b, "/")) {
		panic("server: Config.BasePath must be empty, or start with / and not end with /")
	}
}

// remoteHost returns the host part of r.RemoteAddr, or all of it when it has
// no port.
func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ServeHTTP implements [http.Handler].
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// fillDefaults gives what the Config left out its default.
func (s *Server) fillDefaults(st *store.Store) {
	if s.clientIP == nil {
		s.clientIP = remoteHost
	}
	if s.editContext == nil {
		s.editContext = context.Background()
	}
	if s.events == nil {
		s.events = events.New(events.Options{})
	}
	if s.genres == nil {
		s.genres = library.NewGenres(st)
	}
}

// guarded returns rt's handler behind the checks its route asks for.
func (s *Server) guarded(rt *route) http.Handler {
	switch {
	case rt.public:
		return rt.handle
	case rt.admin:
		return s.authenticate(requireAdmin(rt.handle))
	}
	return s.authenticate(rt.handle)
}

// routes lists every operation in the contract.
func (s *Server) routes() []route {
	return slices.Concat(s.serverRoutes(), s.meRoutes(), s.libraryRoutes())
}

// serverRoutes are the public routes and the administrator's.
func (s *Server) serverRoutes() []route {
	return []route{
		{pattern: "GET /healthz", public: true, handle: s.getHealth},
		{pattern: "GET /readyz", public: true, handle: s.getReady},
		{pattern: "POST /auth/login", public: true, handle: s.login},
		{pattern: "POST /auth/reset", public: true, handle: s.postReset},
		{pattern: "POST /auth/reset/confirm", public: true, handle: s.postResetConfirm},
		{pattern: "GET /setup", public: true, handle: s.getSetup},
		{pattern: "POST /setup", public: true, handle: s.postSetup},
		{pattern: "POST /auth/logout", handle: s.logout},
		{pattern: "GET /admin/library/issues", admin: true, handle: s.getIssues},
		{pattern: "POST /admin/library/scan", admin: true, handle: s.postScan},
		{pattern: "GET /admin/settings", admin: true, handle: s.getSettings},
		{pattern: "PATCH /admin/settings", admin: true, handle: s.patchSettings},
		{pattern: "GET /admin/folders", admin: true, handle: s.getFolders},
		{pattern: "GET /admin/trash", admin: true, handle: s.getTrash},
		{pattern: "POST /admin/trash", admin: true, handle: s.postTrash},
		{pattern: "POST /admin/trash/restore", admin: true, handle: s.postTrashRestore},
		{pattern: "POST /admin/trash/empty", admin: true, handle: s.postTrashEmpty},
		{pattern: "POST /admin/playlists/{id}/save", admin: true, handle: s.postPlaylistSave},
		{pattern: "POST /admin/organize/preview", admin: true, handle: s.postOrganizePreview},
		{pattern: "GET /admin/organize/examples", admin: true, handle: s.getOrganizeExamples},
		{pattern: "GET /admin/organize/previews/{id}", admin: true, handle: s.getOrganizePreview},
		{pattern: "GET /admin/organize/runs", admin: true, handle: s.getOrganizeRuns},
		{pattern: "POST /admin/organize/runs", admin: true, handle: s.postOrganizeRun},
		{pattern: "GET /admin/organize/runs/{id}", admin: true, handle: s.getOrganizeRun},
		{pattern: "POST /admin/organize/runs/{id}/stop", admin: true, handle: s.postOrganizeRunStop},
		{pattern: "POST /admin/organize/runs/{id}/undo", admin: true, handle: s.postOrganizeRunUndo},
		{pattern: "GET /admin/replaygain", admin: true, handle: s.getReplayGain},
		{pattern: "POST /admin/replaygain/runs", admin: true, handle: s.postReplayGainRun},
		{pattern: "GET /admin/replaygain/runs/{id}", admin: true, handle: s.getReplayGainRun},
		{pattern: "POST /admin/replaygain/runs/{id}/stop", admin: true, handle: s.postReplayGainRunStop},
		{pattern: "POST /admin/replaygain/runs/{id}/undo", admin: true, handle: s.postReplayGainRunUndo},
		{pattern: "GET /admin/duplicates", admin: true, handle: s.getDuplicates},
		{pattern: "GET /admin/duplicates/{group}", admin: true, handle: s.getDuplicate},
		{pattern: "POST /admin/duplicates/{group}/merge", admin: true, handle: s.postDuplicateMerge},
		{pattern: "POST /admin/duplicates/{group}/dismiss", admin: true, handle: s.postDuplicateDismiss},
		{pattern: "DELETE /admin/duplicates/{group}/dismiss", admin: true, handle: s.deleteDuplicateDismiss},
		{pattern: "GET /admin/metadata", admin: true, handle: s.getMetadata},
		{pattern: "GET /admin/artists/{id}/images", admin: true, handle: s.getArtistImageCandidates},
		{pattern: "PUT /admin/artists/{id}/images/{kind}", admin: true, handle: s.putArtistImagePin},
		{pattern: "DELETE /admin/artists/{id}/images/{kind}", admin: true, handle: s.deleteArtistImagePin},
		{pattern: "POST /admin/artists/{id}/images/{kind}/upload", admin: true, handle: s.postArtistImageUpload},
		{pattern: "POST /admin/artists/{id}/refresh", admin: true, handle: s.postArtistRefresh},
		{pattern: "POST /admin/artists/{id}/reject", admin: true, handle: s.postArtistReject},
		{pattern: "GET /admin/artists/{id}/save", admin: true, handle: s.getArtistArtSave},
		{pattern: "POST /admin/artists/{id}/save", admin: true, handle: s.postArtistArtSave},
		{pattern: "GET /admin/albums/{id}/save", admin: true, handle: s.getAlbumArtSave},
		{pattern: "POST /admin/albums/{id}/save", admin: true, handle: s.postAlbumArtSave},
		{pattern: "POST /admin/artwork/saves/{id}/undo", admin: true, handle: s.postArtSaveUndo},
		{pattern: "GET /admin/albums/{id}/cover", admin: true, handle: s.getAlbumCover},
		{pattern: "POST /admin/albums/{id}/cover", admin: true, handle: s.postAlbumCover},
		{pattern: "GET /admin/artwork/covers/{id}", admin: true, handle: s.getCoverWrite},
		{pattern: "POST /admin/artwork/covers/{id}/undo", admin: true, handle: s.postCoverUndo},
		{pattern: "GET /admin/users", admin: true, handle: s.getUsers},
		{pattern: "POST /admin/users/{id}/password", admin: true, handle: s.postUserPassword},
		{pattern: "GET /lastfm/callback", public: true, handle: s.lastfmCallback},
	}
}

// meRoutes are the caller's own.
func (s *Server) meRoutes() []route {
	return []route{
		{pattern: "GET /me", handle: s.getMe},
		{pattern: "POST /me/password", handle: s.postMyPassword},
		{pattern: "POST /me/plays", handle: s.postPlay},
		{pattern: "POST /me/listens", handle: s.postListen},
		{pattern: "GET /me/hearts/summary", handle: s.getHeartsSummary},
		{pattern: "POST /me/hearts/convert", handle: s.convertHearts},
		{pattern: "PUT /me/ratings/tracks/{id}", handle: s.putRating},
		{pattern: "DELETE /me/ratings/tracks/{id}", handle: s.deleteRating},
		{pattern: "GET /me/listening", handle: s.getListening},
		{pattern: "GET /me/home", handle: s.getHome},
		{pattern: "GET /me/prefs/{key}", handle: s.getPref},
		{pattern: "PUT /me/prefs/{key}", handle: s.putPref},
		{pattern: "GET /me/playback", handle: s.getPlayback},
		{pattern: "PUT /me/playback", handle: s.putPlayback},
		{pattern: "GET /me/shuffle/rules", handle: s.getShuffleRules},
		{pattern: "PUT /me/shuffle/runs", handle: s.putShuffleRun},
		{pattern: "DELETE /me/shuffle/runs/{id}", handle: s.deleteShuffleRun},
		{pattern: "PUT /me/shuffle/excluded", handle: s.putShuffleExcluded},
		{pattern: "DELETE /me/shuffle/excluded", handle: s.deleteShuffleExcluded},
		{pattern: "POST /me/shuffles", handle: s.postShuffle},
		{pattern: "GET /me/shuffles/{id}/next", handle: s.getShuffleNext},
		{pattern: "GET /me/playlists", handle: s.getPlaylists},
		{pattern: "POST /me/playlists", handle: s.postPlaylist},
		{pattern: "GET /me/playlists/{id}", handle: s.getPlaylist},
		{pattern: "PATCH /me/playlists/{id}", handle: s.patchPlaylist},
		{pattern: "DELETE /me/playlists/{id}", handle: s.deletePlaylist},
		{pattern: "POST /me/playlists/{id}/tracks", handle: s.postPlaylistTracks},
		{pattern: "DELETE /me/playlists/{id}/entries", handle: s.deletePlaylistEntries},
		{pattern: "POST /me/playlists/{id}/move", handle: s.postPlaylistMove},
		{pattern: "POST /me/playlists/preview", handle: s.postPlaylistPreview},
		{pattern: "POST /me/playlists/{id}/seed", handle: s.postPlaylistSeed},
		{pattern: "POST /me/playlists/{id}/copy", handle: s.postPlaylistCopy},
		{pattern: "GET /me/playlists/{id}/m3u", handle: s.getPlaylistM3U},
		{pattern: "GET /me/lastfm", handle: s.getLastfm},
		{pattern: "PATCH /me/lastfm", handle: s.patchLastfm},
		{pattern: "DELETE /me/lastfm", handle: s.deleteLastfm},
		{pattern: "POST /me/lastfm/connect", handle: s.connectLastfm},
		{pattern: "POST /me/now-playing", handle: s.postNowPlaying},
		{pattern: "GET /events", handle: s.getEvents},
	}
}

// libraryRoutes read and edit the library.
func (s *Server) libraryRoutes() []route {
	return []route{
		{pattern: "GET /artwork/{hash}", handle: s.getArtwork},
		{pattern: "GET /albums", handle: s.getAlbums},
		{pattern: "GET /albums/{id}", handle: s.getAlbum},
		{pattern: "POST /albums/{id}/edits", admin: true, handle: s.postAlbumEdit},
		{pattern: "POST /edits", admin: true, handle: s.postEdits},
		{pattern: "GET /albums/{id}/tags", admin: true, handle: s.getAlbumTags},
		{pattern: "POST /albums/{id}/matches", admin: true, handle: s.postAlbumMatches},
		{pattern: "GET /matches/{id}", admin: true, handle: s.getMatch},
		{pattern: "GET /matching/queue", admin: true, handle: s.getMatchingQueue},
		{pattern: "PUT /matching/albums/{id}", admin: true, handle: s.putMatchingAlbum},
		{pattern: "GET /artists", handle: s.getArtists},
		{pattern: "GET /artists/{id}", handle: s.getArtist},
		{pattern: "GET /library", handle: s.getLibrary},
		{pattern: "GET /library/index", handle: s.getLibraryIndex},
		{pattern: "GET /search", handle: s.getSearch},
		{pattern: "GET /tracks/{id}", handle: s.getTrack},
		{pattern: "GET /tracks/{id}/stream", handle: s.getTrackStream},
	}
}

// getHealth reports that the process is up.
func (*Server) getHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// getReady reports whether the server is ready to serve. A failure is logged
// but never described to the client: as a warning, unless it is [ErrStarting].
func (s *Server) getReady(w http.ResponseWriter, r *http.Request) {
	if s.ready != nil {
		if err := s.ready(r.Context()); err != nil {
			level := slog.LevelWarn
			if errors.Is(err, ErrStarting) {
				level = slog.LevelDebug
			}
			s.log.Log(r.Context(), level, "not ready", "requestId", requestID(r.Context()), "err", err)
			writeProblem(w, r, http.StatusServiceUnavailable, "not ready")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
