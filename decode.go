package main

import (
	"errors"
	"image"
	"io"
	"log/slog"

	"samuelks.com/quicklook"
)

// allowIncomplete makes decode succeed if it returns part of an image because the file is damaged.
func allowIncomplete(decode func(io.Reader) (image.Image, error)) func(io.Reader) (image.Image, error) {
	return func(r io.Reader) (image.Image, error) {
		m, err := decode(r)
		if m != nil && errors.Is(err, io.ErrUnexpectedEOF) {
			slog.Warn("Image is incomplete")
			return m, nil
		}
		return m, err
	}
}

// atariHandler returns a handler for pictures of the Atari ST.
func atariHandler(
	decode func(io.Reader) (image.Image, error), decodeConfig func(io.Reader) (image.Config, error),
) quicklook.Handler {
	return quicklook.ImageHandler(
		func(r io.Reader) (image.Image, error) {
			m, err := allowIncomplete(decode)(r)
			if err != nil {
				return nil, err
			}
			if p, ok := m.(*image.Paletted); ok && isMediumResolution(p.Rect.Dx(), p.Rect.Dy()) {
				return doubleLines(p), nil
			}
			return m, nil
		},
		func(r io.Reader) (image.Config, error) {
			cfg, err := decodeConfig(r)
			if isMediumResolution(cfg.Width, cfg.Height) {
				cfg.Height *= 2
			}
			return cfg, err
		},
	)
}

// isMediumResolution reports whether the pixels were twice as high as wide on the screen.
func isMediumResolution(width, height int) bool {
	return width == 640 && height == 200
}

// doubleLines returns an image with each line twice.
func doubleLines(m *image.Paletted) *image.Paletted {
	d := image.NewPaletted(image.Rect(0, 0, m.Rect.Dx(), m.Rect.Dy()*2), m.Palette)
	for y := range d.Rect.Dy() {
		copy(d.Pix[y*d.Stride:(y+1)*d.Stride], m.Pix[y/2*m.Stride:])
	}
	return d
}
