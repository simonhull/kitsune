package server

import (
	"encoding/json/v2"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/simonhull/kitsune/api"
	"github.com/simonhull/kitsune/internal/matching/musicbrainztest"
	"github.com/simonhull/kitsune/internal/scrape/fanarttv/fanarttvtest"
	"github.com/simonhull/kitsune/internal/store"
)

// saveRuns is how many artists the save's budget times, one each.
const saveRuns = 20

// TestArtSaveSpeed times Save artwork to folder for an artist with all four
// images at their real sizes (a 1000 px thumb, a 3840 × 2160 background, an
// 800 × 310 logo and a 1000 × 185 banner), against stand-ins that answer at
// once: the plan checked, each original fetched again and checked against its
// hash, the four files written and synced, and the folder read back, whose
// images are the very ones rendered already. Kitsune's own cost, without the
// gates' waits.
func TestArtSaveSpeed(t *testing.T) { //nolint:paralleltest // Timed: a speed test measures a server alone, never beside another.
	b, limit := speedBudget(t, "art-save")
	root := t.TempDir()
	ss := &saveServer{root: root, scrapeServer: newScrapeServerWith(t, &testServerOptions{LibraryRoot: root, TagWrites: true})}
	ss.token = ss.tokenFor(t, store.RoleAdmin)
	took := make([]time.Duration, 0, saveRuns)
	for i := range saveRuns {
		id, _ := ss.savedSubject(t, i)
		mbid := musicbrainztest.ID("saved " + strconv.Itoa(i))
		ss.ft.Add(fanarttvtest.Artist{
			MBID:          mbid,
			Thumbs:        []fanarttvtest.Image{{ID: "1", Lang: "en", Width: 1000, Height: 1000}},
			Backgrounds4K: []fanarttvtest.Image{{ID: "2", Width: 3840, Height: 2160}},
			HDLogos:       []fanarttvtest.Image{{ID: "3", Lang: "en", Width: 800, Height: 310}},
			Banners:       []fanarttvtest.Image{{ID: "4", Width: 1000, Height: 185}},
		})
		base := ss.ft.URL + "/fanart/music/" + mbid + "/"
		for _, path := range []string{"artistthumb/1.jpg", "artist4kbackground/2.jpg", "hdmusiclogo/3.png", "musicbanner/4.jpg"} {
			fetchAll(t, ss.ft.Client(), base+path) // Drawn now, so the save times Kitsune.
		}
		if err := ss.Scraper.Refresh(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		ss.Scraper.Pass(t.Context())
		p := ss.plan(t, artistSavePath(id))
		if len(p.Files) != 4 {
			t.Fatalf("artist %d: %d files offered, want 4", i, len(p.Files))
		}
		start := time.Now()
		r := ss.post(t, artistSavePath(id), saveBody(&p, p.Tag))
		took = append(took, time.Since(start))
		var saved api.ArtSaved
		if err := json.Unmarshal(r.Body, &saved); r.Status != http.StatusOK || err != nil {
			t.Fatalf("artist %d: status %d: %s", i, r.Status, r.Body)
		}
		for _, f := range saved.Files {
			if !f.Written || f.Bytes != "original" {
				t.Fatalf("artist %d: %+v, want written from the original", i, f)
			}
		}
	}
	holdSpeed(t, b, limit, took)
}
