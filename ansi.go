package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"samuelks.com/ansi"
	"samuelks.com/quicklook"
)

const maxANSIFileSize = 16 << 20

// binaryTextWidth is for BinaryText files without a SAUCE record. The format doesn't store its width.
var binaryTextWidth = quicklook.ChoiceSetting("binarytext-width", "BinaryText width", "160",
	"40", "80", "120", "132", "160", "180", "200", "240", "320")

func previewANSI(ctx context.Context, req *quicklook.Request) (quicklook.Preview, error) {
	img, sauce, err := renderANSI(ctx, req.Path, parseANSI)
	if err != nil {
		return nil, err
	}
	return &quicklook.ImagePreview{Title: sauceTitle(sauce, req.Path), Image: img}, nil
}

// previewBinaryText shows a file that the user opened as BinaryText, or that matchBinaryText recognized.
func previewBinaryText(ctx context.Context, req *quicklook.Request) (quicklook.Preview, error) {
	img, sauce, err := renderANSI(ctx, req.Path, parseBinaryText)
	if err != nil {
		return nil, err
	}
	return &quicklook.ImagePreview{Title: sauceTitle(sauce, req.Path), Image: img}, nil
}

// thumbnailANSI shows the top of the image because many are too tall to recognize when they're
// scaled to fit.
func thumbnailANSI(ctx context.Context, req *quicklook.ThumbnailRequest) (image.Image, error) {
	img, _, err := renderANSI(ctx, req.Path, parseANSI)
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

// renderANSI draws a file that parse decodes.
func renderANSI(ctx context.Context, path string, parse func(context.Context, []byte) (*ansi.Art, error)) (*image.Paletted, *ansi.SAUCE, error) {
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
	art, err := parse(ctx, b)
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

// parseANSI decodes ANSI art, an XBin file, or a BinaryText file with a SAUCE record. It goes by the content instead of
// the extension. It's like ansi.RenderBytes, but stops when the context is canceled.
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

// parseBinaryText decodes a file as BinaryText, also if nothing identifies it as such.
func parseBinaryText(ctx context.Context, b []byte) (*ansi.Art, error) {
	sauce, content := ansi.ParseSAUCE(b)
	var cfg ansi.RendererConfig
	if sauce.IsBinaryText() {
		cfg = sauce.Apply(cfg)
	} else {
		width, err := strconv.Atoi(binaryTextWidth.Value(ctx))
		if err != nil {
			return nil, err
		}
		cfg.ScreenWidth = width
	}
	cells, err := ansi.ParseBinaryText(content, cfg)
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

// matchBinaryText recognizes BinaryText files, which are usually named .bin, by their SAUCE record. The user has to
// choose the format of files without one.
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
