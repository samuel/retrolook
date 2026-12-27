package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"samuelks.com/flic"
	"samuelks.com/gifopt"
	"samuelks.com/quicklook"
)

const (
	// maxFLICPixels limits the total size of the frames in a preview, which are all in memory. It's about 780
	// frames of 320x200.
	maxFLICPixels = 50_000_000
	// maxFLICThumbnailFrames is how many frames to search for one to use as the thumbnail.
	maxFLICThumbnailFrames = 100
	// minGIFDelay is the shortest delay in centiseconds that WebKit uses. It shows frames with a shorter one for
	// 10 centiseconds.
	minGIFDelay = 2
	// Small animations are enlarged to about this size.
	minFLICPreviewWidth, minFLICPreviewHeight = 360, 180

	flicAttachment = "animation"
	// flicHTML shows the GIF in a page because Quick Look only shows the first frame of a GIF by itself.
	flicHTML = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<style>
html, body { margin: 0; height: 100%; overflow: hidden; }
img { display: block; width: 100%; height: 100%; object-fit: contain; image-rendering: pixelated; }
</style>
</head>
<body><img src="cid:` + flicAttachment + `" alt=""></body>
</html>
`
)

// previewFLIC shows the animation as a GIF. A damaged or very long file shows the frames that could be rendered.
func previewFLIC(ctx context.Context, req *quicklook.Request) (quicklook.Preview, error) {
	f, err := os.Open(req.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	d, err := newFLICDecoder(ctx, f)
	if err != nil {
		return nil, err
	}
	width, height := int(d.Header.Width), int(d.Header.Height)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	r := &contextReader{ctx: ctx, r: bufio.NewReader(f)}
	g, err := flic.RenderGIF(r, &flic.Options{Resync: true, MaxPixels: maxFLICPixels})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if g == nil {
		if errors.Is(err, flic.ErrPixelLimit) {
			err = fmt.Errorf("%w: %w", quicklook.ErrTooLarge, err)
		}
		return nil, err
	}
	if err != nil {
		slog.WarnContext(ctx, "FLIC animation is incomplete", "frames", len(g.Image), "error", err)
	}
	for i, delay := range g.Delay {
		g.Delay[i] = max(delay, minGIFDelay)
	}
	frames := len(g.Image)
	var buf bytes.Buffer
	if err := gifopt.OptimizeGIF(ctx, &buf, g, &gifopt.Options{Level: gifopt.LevelFast}); err != nil {
		return nil, err
	}
	scale := max(1, min((minFLICPreviewWidth+width-1)/width, (minFLICPreviewHeight+height-1)/height))
	return &quicklook.DataPreview{
		Title:       fmt.Sprintf("%d×%d • %d Frames • %s", width, height, frames, filepath.Base(req.Path)),
		ContentType: quicklook.TypeHTML,
		Data:        []byte(flicHTML),
		Width:       width * scale,
		Height:      height * scale,
		Attachments: map[string]quicklook.Attachment{
			flicAttachment: {ContentType: "com.compuserve.gif", Data: buf.Bytes()},
		},
	}, nil
}

// thumbnailFLIC returns the first frame that isn't a single color, since many animations fade in.
func thumbnailFLIC(ctx context.Context, req *quicklook.ThumbnailRequest) (image.Image, error) {
	f, err := os.Open(req.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	d, err := newFLICDecoder(ctx, f)
	if err != nil {
		return nil, err
	}
	var frame *image.Paletted
	var errs []error
	var n int
	for m, err := range d.Frames() {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			errs = append(errs, err)
		}
		if m != nil {
			frame = m
			if !singleColor(m) {
				break
			}
		}
		if n++; n == maxFLICThumbnailFrames {
			break
		}
	}
	if frame == nil {
		return nil, errors.Join(append(errs, flic.ErrNoFrames)...)
	}
	return frame, nil
}

// newFLICDecoder reads the header of a file and checks the size of the image.
func newFLICDecoder(ctx context.Context, f *os.File) (*flic.Decoder, error) {
	d, err := flic.NewDecoder(&contextReader{ctx: ctx, r: bufio.NewReader(f)}, &flic.Options{Resync: true})
	if err != nil {
		return nil, err
	}
	if err := quicklook.CheckImageSize(ctx, int(d.Header.Width), int(d.Header.Height)); err != nil {
		return nil, err
	}
	return d, nil
}

func singleColor(m *image.Paletted) bool {
	// Different palette entries can have the same color.
	var same [256]bool
	first := color.NRGBAModel.Convert(m.Palette[m.Pix[0]])
	for i, c := range m.Palette {
		same[i] = color.NRGBAModel.Convert(c) == first
	}
	for _, p := range m.Pix {
		if !same[p] {
			return false
		}
	}
	return true
}
