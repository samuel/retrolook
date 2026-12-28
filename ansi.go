package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"samuelks.com/ansi"
	"samuelks.com/quicklook"
)

const maxANSIFileSize = 16 << 20

func previewANSI(ctx context.Context, req *quicklook.Request) (quicklook.Preview, error) {
	img, sauce, err := renderANSI(ctx, req.Path)
	if err != nil {
		return nil, err
	}
	return &quicklook.ImagePreview{Title: sauceTitle(sauce, req.Path), Image: img}, nil
}

// thumbnailANSI shows the top of the image because many are too tall to recognize when they're
// scaled to fit.
func thumbnailANSI(ctx context.Context, req *quicklook.ThumbnailRequest) (image.Image, error) {
	img, _, err := renderANSI(ctx, req.Path)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	b.Max.Y = min(b.Max.Y, b.Min.Y+b.Dx())
	return img.SubImage(b), nil
}

func sauceTitle(sauce *ansi.SAUCE, path string) string {
	parts := []string{filepath.Base(path)}
	if sauce != nil {
		if sauce.Title != "" {
			parts = append([]string{sauce.Title}, parts...)
		}
		if sauce.Author != "" {
			parts = append(parts, sauce.Author)
		}
	}
	return strings.Join(parts, " • ")
}

// renderANSI draws ANSI art, an XBin file, or a BinaryText file. It goes by the content instead of
// the extension.
func renderANSI(ctx context.Context, path string) (*image.Paletted, *ansi.SAUCE, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	if fi.Size() > maxANSIFileSize {
		return nil, nil, fmt.Errorf("%w: file is %d bytes", quicklook.ErrTooLarge, fi.Size())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	art, err := parseANSI(ctx, b)
	if err != nil {
		return nil, nil, ansiError(err)
	}
	cells := art.Image
	if cells.Width == 0 || cells.Height == 0 {
		return nil, nil, errors.New("file has no text")
	}
	opts := art.ImageOptions(ansi.RenderImageOptions{Font: ansi.Font8x16})
	cellWidth := 8
	if opts.NineBit {
		cellWidth = 9
	}
	if err := quicklook.CheckImageSize(ctx, cells.Width*cellWidth, cells.Height*opts.Font.Height); err != nil {
		return nil, nil, err
	}
	img, err := ansi.RenderImage(cells, opts)
	if err != nil {
		return nil, nil, ansiError(err)
	}
	return img, art.SAUCE, nil
}

// parseANSI is like ansi.RenderBytes, but stops when the context is canceled.
func parseANSI(ctx context.Context, b []byte) (*ansi.Art, error) {
	cfg := ansi.RendererConfig{ScreenWidth: 80}
	sauce, content := ansi.ParseSAUCE(b)
	// The time to decode the other formats only depends on the size of the image, which is limited.
	if ansi.IsXBin(content) || !sauce.IsText() {
		return ansi.RenderBytes(b, cfg)
	}
	r := &contextReader{ctx: ctx, r: bytes.NewReader(content)}
	cells, err := ansi.RenderReader(r, sauce.Apply(cfg))
	if err != nil {
		return nil, err
	}
	return &ansi.Art{Image: cells, SAUCE: sauce}, nil
}

func ansiError(err error) error {
	if errors.Is(err, ansi.ErrImageTooLarge) {
		return fmt.Errorf("%w: %w", quicklook.ErrTooLarge, err)
	}
	return err
}

// matchBinaryText recognizes BinaryText files, which are usually named .bin. Only a SAUCE record identifies them.
func matchBinaryText(_ context.Context, req *quicklook.Request) bool {
	b, err := os.ReadFile(req.Path)
	if err != nil {
		return false
	}
	sauce, _ := ansi.ParseSAUCE(b)
	return sauce.IsBinaryText()
}

func matchXBin(_ context.Context, req *quicklook.Request) bool {
	b, err := os.ReadFile(req.Path)
	return err == nil && ansi.IsXBin(b)
}
