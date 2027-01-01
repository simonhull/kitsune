package artwork

import (
	"bytes"
	"fmt"
	"image"
)

// What an image's encoding is, as [Inspect] reads it.
const (
	FormatJPEG = "jpeg"
	FormatPNG  = "png"
	FormatWebP = "webp"
)

// fitQuality is the quality of a cover [Fit] makes: one written into songs,
// looked at large, so a step above the renditions'.
const fitQuality = 90

// Info is what an image's header says.
type Info struct {
	Width, Height int
	Format        string // FormatJPEG, FormatPNG or FormatWebP.
}

// MIME returns the image's media type.
func (i Info) MIME() string { return "image/" + i.Format }

// Inspect reads the header of data, without decoding its pixels.
//
// It returns [ErrBadImage] for data that is not a JPEG, PNG or WebP, and
// [ErrTooLarge] for more than 64 million pixels.
func Inspect(data []byte) (Info, error) {
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Info{}, fmt.Errorf("%w: %w", ErrBadImage, err)
	}
	if format != FormatJPEG && format != FormatPNG && format != FormatWebP {
		return Info{}, fmt.Errorf("%w: %s", ErrBadImage, format)
	}
	cfg, err := readConfig(data)
	if err != nil {
		return Info{}, err
	}
	return Info{Width: cfg.Width, Height: cfg.Height, Format: format}, nil
}

// Fit re-encodes data as a JPEG whose longest side is at most longest pixels,
// never upscaled, with transparency flattened onto the ground. It returns the
// JPEG and what it is.
//
// Unlike [Cache.Put] it waits for no other render: its caller makes one at a
// time. It returns the errors of [Inspect], and [ErrBadImage] for data that
// doesn't decode.
func Fit(data []byte, longest int) ([]byte, Info, error) {
	info, err := Inspect(data)
	if err != nil {
		return nil, Info{}, err
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, Info{}, fmt.Errorf("%w: %w", ErrBadImage, err)
	}
	st := rendition{w: info.Width, h: info.Height}
	if max(info.Width, info.Height) > longest {
		st = fit(longest, info.Width, info.Height)
	}
	out, err := encodeJPEG(scaled(src, st, false), fitQuality)
	if err != nil {
		return nil, Info{}, fmt.Errorf("artwork: fit: %w", err)
	}
	return out, Info{Width: st.w, Height: st.h, Format: FormatJPEG}, nil
}
