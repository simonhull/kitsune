package artwork_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"testing"

	"github.com/simonhull/kitsune/internal/artwork"
)

// Inspect reads what an upload is from its header, and refuses anything a
// cover can't be.
func TestInspect(t *testing.T) {
	t.Parallel()
	webp, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	var g bytes.Buffer
	if err = gif.Encode(&g, solid(2, 2, color.White), nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data []byte
		want artwork.Info
		err  error
	}{
		{"jpeg", encodeJPEG(t, noisy(300, 200)), artwork.Info{Width: 300, Height: 200, Format: artwork.FormatJPEG}, nil},
		{"png", encodePNG(t, noisy(20, 40)), artwork.Info{Width: 20, Height: 40, Format: artwork.FormatPNG}, nil},
		{"webp", webp, artwork.Info{Width: 1, Height: 1, Format: artwork.FormatWebP}, nil},
		{"gif", g.Bytes(), artwork.Info{}, artwork.ErrBadImage},
		{"text", []byte("not an image"), artwork.Info{}, artwork.ErrBadImage},
		{"huge", pngHeader(8001, 8001), artwork.Info{}, artwork.ErrTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ierr := artwork.Inspect(tc.data)
			if tc.err != nil {
				if !errors.Is(ierr, tc.err) {
					t.Fatalf("Inspect = %v, want %v", ierr, tc.err)
				}
				return
			}
			if ierr != nil || got != tc.want {
				t.Fatalf("Inspect = %+v, %v; want %+v", got, ierr, tc.want)
			}
		})
	}
	if got := (artwork.Info{Format: artwork.FormatPNG}).MIME(); got != "image/png" {
		t.Errorf("MIME = %q", got)
	}
}

// Fit makes a JPEG no longer than asked on its longest side, never upscaled.
func TestFit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		data        []byte
		wantW, want int
	}{
		{"wide", encodePNG(t, noisy(2400, 1200)), 1200, 600},
		{"tall", encodeJPEG(t, noisy(500, 3000)), 200, 1200},
		{"small", encodePNG(t, noisy(800, 800)), 800, 800},
	} {
		out, info, err := artwork.Fit(tc.data, 1200)
		if err != nil {
			t.Fatalf("%s: Fit: %v", tc.name, err)
		}
		want := artwork.Info{Width: tc.wantW, Height: tc.want, Format: artwork.FormatJPEG}
		if got := decodedInfo(t, out); got != want || info != want {
			t.Errorf("%s: decoded %+v, said %+v, want %+v", tc.name, got, info, want)
		}
	}
	if _, _, err := artwork.Fit([]byte("nope"), 1200); !errors.Is(err, artwork.ErrBadImage) {
		t.Errorf("Fit of junk = %v, want ErrBadImage", err)
	}
}

// decodedInfo decodes data and says what it is.
func decodedInfo(t *testing.T, data []byte) artwork.Info {
	t.Helper()
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return artwork.Info{Width: img.Bounds().Dx(), Height: img.Bounds().Dy(), Format: format}
}
