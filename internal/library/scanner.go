package library

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/simonhull/audiometa"

	"github.com/simonhull/kitsune/internal/artwork"
	"github.com/simonhull/kitsune/internal/store"
)

// ErrScanRunning means a scan was asked for while another was running.
var ErrScanRunning = errors.New("a scan is already running")

// Mode says which files a scan reads.
type Mode int

const (
	// Quick reads new and changed files.
	Quick Mode = iota
	// Full reads every file.
	Full
)

// String returns the mode's lowercase name.
func (m Mode) String() string {
	if m == Full {
		return "full"
	}
	return "quick"
}

// ParseMode returns the mode with the name [Mode.String] gives it.
func ParseMode(name string) (Mode, bool) {
	switch name {
	case Quick.String():
		return Quick, true
	case Full.String():
		return Full, true
	}
	return Quick, false
}

// Options configures [NewScanner].
type Options struct {
	Roots        []string
	MissingGrace time.Duration
	Workers      int              // Zero means runtime.NumCPU().
	Logger       *slog.Logger     // Nil discards.
	Now          func() time.Time // Nil means time.Now.
	Artwork      *artwork.Cache   // Nil skips album art.
	TagWrites    bool             // Files may be rewritten. Off, a scan changes nothing under the roots.
	Write        WriteFunc        // Nil means audiometa.WriteContext.
	Genres       *Genres          // Refreshed after scans and edits. Nil means a private one.
	QuickScan    Daily            // When Run scans every day.
	Notify       Notifier         // Hears what the scanner changes. Nil hears nothing.
	Streams      OpenFiles        // Which files streams hold open, asked before a write in place. Nil is none.
	// OrganizeStep, nil but in tests, is told each step of an organize run, as
	// the library's own tests' fault hook is: one that blocks holds the run
	// there, so a test can act on a run that is still going.
	OrganizeStep func(step, rel string) error
	// GainStep is the same for a ReplayGain run.
	GainStep func(step, rel string)
	// ArtSaveStep is the same for a save of artwork to a folder.
	ArtSaveStep func(step, name string)
	// CoverStep is the same for a cover write.
	CoverStep func(step, rel string)
	// Reader names the tag reader, stamped on the issues it raises so that a
	// newer one reads their files again. Empty means audiometa's version.
	Reader string
}

// WriteFunc saves edit to the audio file at path, as [audiometa.WriteContext] does.
type WriteFunc func(ctx context.Context, path string, edit func(*audiometa.File) error, opts ...audiometa.WriteOption) error

// Stats counts what a scan did.
type Stats struct {
	Seen, Read, Added, Updated, Moved, Missing, Issues int
	Deleted                                            int64 // Tracks past the grace period.
	Pruned                                             store.Pruned
	SkippedRoots                                       int
	Covers                                             int // Albums the scan found a cover for.
	Swept                                              int // Temp files left by an interrupted edit, removed.
	Hashed                                             int // New files fingerprinted to look for a move.
	Playlists                                          int // Playlist files read.
	Extras                                             int // Artist and album images and bios set or taken away.
	PlaylistsGone                                      int // File playlists deleted with their files.
}

// Scanner keeps the store in step with the library roots. It is safe for
// concurrent use, but runs one scan at a time.
type Scanner struct {
	st        *store.Store
	reader    string // The tag reader's version: see [Options.Reader].
	workers   int
	batchSize int // Tracks plus issues per write; tests lower it.
	log       *slog.Logger
	now       func() time.Time
	artwork   *artwork.Cache
	write     WriteFunc
	claim     *libraryLock // Held by the one scan, from its claim to its end.
	genres    *Genres
	lock      *libraryLock // Held by a running scan or edit, or a batch of the fingerprint pass.
	progress  atomic.Pointer[Progress]
	cfg       atomic.Pointer[Live]      // Swapped only under the library lock.
	daily     atomic.Pointer[Daily]     // When the day's quick scan runs.
	redaily   chan struct{}             // Holds a token when daily has moved.
	rerooted  chan struct{}             // Holds a token when the roots have changed, for the watcher.
	scanEnded chan struct{}             // Holds a token when a scan has ended, for the watcher.
	walkedAt  atomic.Pointer[time.Time] // When the latest scan began walking every root.

	notify       Notifier
	libraryNote  throttle // When the notifier last heard of changed albums.
	scanNote     throttle // ...of a scan's progress.
	passNote     throttle // ...of the pass's.
	loudnessNote throttle // ...of the loudness pass's.

	fingerprint  fingerprintFunc                     // Reads a file's fingerprint; tests replace it.
	fingerprints atomic.Pointer[FingerprintProgress] // The pass's progress.
	wantPass     chan struct{}                       // Holds a token when tracks may wait for a fingerprint.
	passing      sync.Mutex                          // Held by the one fingerprint pass, and a loudness batch.

	measure      measureFunc                      // Measures a file's loudness; tests replace it.
	loudness     atomic.Pointer[LoudnessProgress] // The loudness pass's progress.
	wantLoudness chan struct{}                    // Holds a token when files may wait for a measure.
	measuring    sync.Mutex                       // Held by the one loudness pass.

	organizeCfg  atomic.Pointer[OrganizeConfig] // How the organizer files songs.
	organizing   atomic.Pointer[organizeTask]   // The run going now, if any.
	organizeNote throttle                       // When the notifier last heard of a run's progress.
	edits        editsPending                   // Songs edits leave the organizer.
	dupes        atomic.Pointer[keptDuplicates] // The last find of duplicates, while it holds.
	// organizeFault, nil but in tests, is told each step of a run: it may stop
	// the run there, as a crash would, or fail a move.
	organizeFault func(step, rel string) error

	badExtras badExtras // Artist and album files that served nothing.

	gaining  atomic.Pointer[gainTask] // The ReplayGain run going now, if any.
	gainNote throttle                 // When the notifier last heard of its progress.
	streams  OpenFiles                // Which files streams hold open; nil is none.
	// gainFault, nil but in tests, is told each step of a ReplayGain run: it
	// may stop the run there by panicking, as a crash would.
	gainFault func(step, rel string)
	// artSaveFault, nil but in tests, is told each step of a save of artwork
	// or its undo: it may stop it there by panicking, as a crash would.
	artSaveFault func(step, name string)

	covering  atomic.Pointer[coverTask] // The cover write going now, if any.
	coverNote throttle                  // When the notifier last heard of its progress.
	// coverFault, nil but in tests, is told each step of a cover write: it may
	// stop the write there by panicking, as a crash would.
	coverFault func(step, rel string)
}

// NewScanner returns a scanner that writes to st.
func NewScanner(st *store.Store, opts Options) *Scanner { //nolint:gocritic // hugeParam: Options is built once at startup; a value keeps every caller a plain literal.
	s := &Scanner{
		st: st, reader: cmp.Or(opts.Reader, audiometa.GetVersion()), workers: opts.Workers,
		batchSize: defaultBatchSize, log: opts.Logger, now: opts.Now, artwork: opts.Artwork,
		write: opts.Write, genres: opts.Genres, claim: newLibraryLock(), lock: newLibraryLock(), organizeFault: opts.OrganizeStep,
		gainFault: opts.GainStep, artSaveFault: opts.ArtSaveStep, coverFault: opts.CoverStep,
		fingerprint: readFingerprint, wantPass: make(chan struct{}, 1), redaily: make(chan struct{}, 1),
		measure: measureFile, wantLoudness: make(chan struct{}, 1), edits: editsPending{want: make(chan struct{}, 1)},
		rerooted: make(chan struct{}, 1), scanEnded: make(chan struct{}, 1),
	}
	if s.workers <= 0 {
		s.workers = runtime.NumCPU()
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.now == nil {
		s.now = time.Now
	}
	s.streams = opts.Streams
	s.notify = opts.Notify
	if s.notify == nil {
		s.notify = noNotify{}
	}
	if s.genres == nil {
		s.genres = NewGenres(st)
	}
	if s.write == nil {
		s.write = audiometa.WriteContext
	}
	s.progress.Store(&Progress{})
	s.cfg.Store(&Live{Roots: opts.Roots, MissingGrace: opts.MissingGrace, TagWrites: opts.TagWrites})
	daily := opts.QuickScan
	s.daily.Store(&daily)
	s.fingerprints.Store(&FingerprintProgress{})
	s.loudness.Store(&LoudnessProgress{})
	organizeDefaults := DefaultOrganize()
	s.organizeCfg.Store(&organizeDefaults)
	return s
}

// Claim reserves the scanner for one scan without waiting, so a caller can
// refuse a request before starting anything. It returns [ErrScanRunning] while
// another scan holds the scanner. Otherwise the caller must call the returned
// func once, on any goroutine: it runs the scan as [Scanner.Scan] does, logs how
// it went and gives the scanner back. [Scanner.Progress] shows the scan from the
// moment Claim returns.
func (s *Scanner) Claim(mode Mode) (func(context.Context) (Stats, error), error) {
	if !s.claim.tryLock(heldByScan) {
		return nil, ErrScanRunning
	}
	return s.claimed(mode), nil
}

// Scan walks the roots, reads the files mode asks for and updates the store.
// It returns [ErrScanRunning] while another scan runs, and waits for an edit to
// finish. A canceled ctx ends the scan with an error wrapping ctx.Err();
// everything read by then is stored.
func (s *Scanner) Scan(ctx context.Context, mode Mode) (Stats, error) {
	run, err := s.Claim(mode)
	if err != nil {
		return Stats{}, err
	}
	return run(ctx)
}

// run is one scan, with the claim held, which it gives back.
func (s *Scanner) run(ctx context.Context, mode Mode) (Stats, error) {
	defer s.claim.unlock()
	start := time.Now()
	stats, err := s.exclusiveScan(ctx, mode)
	if ctxErr := ctx.Err(); err != nil && ctxErr != nil {
		err = fmt.Errorf("scan: %w", ctxErr) // A canceled query says only "interrupted".
	}
	s.logScan(ctx, mode, &stats, err, time.Since(start))
	s.ended(&stats, err)
	s.notifyLibrary(true)
	s.notifyScan(true)
	s.askForPass()
	signal(s.scanEnded)
	return stats, err
}

// exclusiveScan waits for the library lock and scans holding it.
func (s *Scanner) exclusiveScan(ctx context.Context, mode Mode) (Stats, error) {
	if err := s.lock.lock(ctx, heldByScan); err != nil {
		return Stats{}, fmt.Errorf("scan: %w", err)
	}
	defer s.lock.unlock()
	return s.scan(ctx, mode)
}

// scan is one scan, with the library lock held.
func (s *Scanner) scan(ctx context.Context, mode Mode) (Stats, error) {
	if len(s.live().Roots) == 0 {
		// A lost config file must not start deleting the library.
		known, err := s.st.KnownRoots(ctx)
		if err != nil {
			return Stats{}, fmt.Errorf("scan: %w", err)
		}
		if len(known) > 0 {
			s.log.WarnContext(ctx, "no library roots configured; leaving the library untouched", "knownRoots", len(known))
		}
		return Stats{}, nil
	}
	walked := time.Now()
	s.walkedAt.Store(&walked)
	sv, err := s.survey(ctx, mode)
	if err != nil {
		return Stats{}, fmt.Errorf("scan: survey: %w", err)
	}
	defer s.refreshNames(ctx)
	s.publish(func(p *Progress) { p.Total = len(sv.Jobs) })
	s.notifyScan(false)
	defer s.refreshGenres(ctx)
	stats := Stats{Seen: sv.Seen, SkippedRoots: sv.SkippedRoots}
	if err = s.applySurvey(ctx, sv, &stats); err != nil {
		return stats, fmt.Errorf("scan: %w", err)
	}
	hold, err := s.read(ctx, sv.Jobs, &stats)
	if err != nil {
		return stats, fmt.Errorf("scan: %w", err)
	}
	if err = s.readBeside(ctx, sv, mode, &stats); err != nil {
		return stats, fmt.Errorf("scan: %w", err)
	}
	if err = s.finish(ctx, sv.HoldDeletes || hold, &stats); err != nil {
		return stats, fmt.Errorf("scan: %w", err)
	}
	return stats, nil
}

// readBeside reads what lies beside the songs, once they are stored: the
// playlist files, then the artist and album folders' images and bios.
func (s *Scanner) readBeside(ctx context.Context, sv *surveyed, mode Mode, stats *Stats) error {
	if err := s.readPlaylists(ctx, sv.Playlists, mode, stats.Added+stats.Moved > 0, stats); err != nil {
		return err
	}
	return s.readExtras(ctx, sv.Extras, mode, stats)
}

// refreshNames brings search up to date after a scan, whatever its outcome,
// since a failed scan may have stored names too. A failure leaves search stale
// until the next scan, which costs less than failing this one.
func (s *Scanner) refreshNames(ctx context.Context) {
	if err := s.st.RefreshNames(ctx); err != nil && ctx.Err() == nil {
		s.log.WarnContext(ctx, "refreshing search names failed", "err", err)
	}
}

// refreshGenres brings genres up to date after a scan or an edit, whatever its
// outcome. A failure leaves them stale until the next one.
func (s *Scanner) refreshGenres(ctx context.Context) {
	if err := s.genres.Refresh(ctx); err != nil && ctx.Err() == nil {
		s.log.WarnContext(ctx, "refreshing genres failed", "err", err)
	}
}

// finish runs after a complete read: it deletes the tracks that have been
// missing past the grace period, unless hold says an outage may be hiding
// files, and prunes the albums and artists nothing uses.
func (s *Scanner) finish(ctx context.Context, hold bool, stats *Stats) error {
	if hold {
		s.log.WarnContext(ctx, "not deleting missing tracks: a library root or folder was unreadable or a missing track's file is unreadable")
	} else {
		n, err := s.st.DeleteMissingBefore(ctx, s.now().Add(-s.live().MissingGrace))
		if err != nil {
			return fmt.Errorf("delete missing: %w", err)
		}
		stats.Deleted = n
	}
	pruned, err := s.st.PruneOrphans(ctx)
	if err != nil {
		return fmt.Errorf("prune: %w", err)
	}
	stats.Pruned = pruned
	s.deleteArtwork(ctx, pruned.Artwork)
	return nil
}

// deleteArtwork removes the renditions of images no album uses any more. A
// failure is logged: leftover files cost disk, never a scan.
func (s *Scanner) deleteArtwork(ctx context.Context, hashes [][32]byte) {
	if s.artwork == nil {
		return
	}
	for _, h := range hashes {
		if err := s.artwork.Delete(h); err != nil {
			s.log.WarnContext(ctx, "deleting a pruned cover failed", "err", err)
		}
	}
}

// signal leaves a token in ch, a channel of capacity one, unless one is
// already waiting there: its reader looks at the latest state, not one per token.
func signal(ch chan<- struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// walkedSince reports whether a scan began walking every root after t.
func (s *Scanner) walkedSince(t time.Time) bool {
	at := s.walkedAt.Load()
	return at != nil && at.After(t)
}
