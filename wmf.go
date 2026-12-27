package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"log/slog"
	"os"

	"samuelks.com/quicklook"
	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
	"samuelks.com/wmf/raster"
	"samuelks.com/wmf/svg"
)

const (
	// wmfPreviewSize is the longest side of the preview's initial size.
	wmfPreviewSize = 800
	// maxSVGSize is the largest SVG to show. Bigger ones are slow to draw, so they're shown as an image instead.
	maxSVGSize = 16 << 20
)

// previewWMF shows the drawing as an SVG, which stays sharp at any size, or as an image if the SVG would be incomplete.
// The background is white because drawings are made for paper.
func previewWMF(ctx context.Context, req *quicklook.Request) (quicklook.Preview, error) {
	f, err := parseWMF(ctx, req.Path)
	if err != nil {
		return nil, err
	}
	size, err := fitWMF(ctx, f, wmfPreviewSize, wmfPreviewSize)
	if err != nil {
		return nil, err
	}
	a, err := wmfSVG(ctx, f, size)
	if err != nil {
		return nil, err
	}
	if a == nil {
		// Twice the size is sharp on Retina displays.
		m, err := renderWMF(ctx, f, size.Mul(2))
		if err != nil {
			return nil, err
		}
		img, err := quicklook.ImageAttachment(m)
		if err != nil {
			return nil, err
		}
		a = &img
	}
	return imagePage(*a, "background: white;", size.X, size.Y), nil
}

func thumbnailWMF(ctx context.Context, req *quicklook.ThumbnailRequest) (image.Image, error) {
	f, err := parseWMF(ctx, req.Path)
	if err != nil {
		return nil, err
	}
	size, err := fitWMF(ctx, f, req.MaxWidth, req.MaxHeight)
	if err != nil {
		return nil, err
	}
	return renderWMF(ctx, f, size)
}

// parseWMF reads a file. A damaged file has the records before the damage.
func parseWMF(ctx context.Context, path string) (*wmf.File, error) {
	r, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer r.Close() //nolint:errcheck // read-only
	f, err := wmf.Parse(newContextReader(ctx, r))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		if f == nil || len(f.Records) == 0 {
			return nil, err
		}
		slog.WarnContext(ctx, "WMF drawing is incomplete", "records", len(f.Records), "error", err)
	}
	return f, nil
}

// fitWMF returns the largest size with the shape of the drawing that fits in the maximum size.
func fitWMF(ctx context.Context, f *wmf.File, maxWidth, maxHeight int) (image.Point, error) {
	w, h, err := play.Size(ctx, f, nil)
	if err != nil {
		return image.Point{}, err
	}
	if w*maxHeight > h*maxWidth {
		return image.Pt(maxWidth, max(1, h*maxWidth/w)), nil
	}
	return image.Pt(max(1, w*maxHeight/h), maxHeight), nil
}

func renderWMF(ctx context.Context, f *wmf.File, size image.Point) (image.Image, error) {
	if err := quicklook.CheckImageSize(ctx, size.X, size.Y); err != nil {
		return nil, err
	}
	return raster.Render(ctx, f, &raster.Options{
		Width: size.X, Height: size.Y,
		Background: color.White,
	})
}

// wmfSVG returns the drawing as an SVG, or nil if it should be shown as an image.
func wmfSVG(ctx context.Context, f *wmf.File, size image.Point) (*quicklook.Attachment, error) {
	opts := play.Options{Width: size.X, Height: size.Y}
	var d svgChecker
	if err := play.Play(ctx, f, &d, &opts); err != nil {
		return nil, err
	}
	if d.incomplete {
		return nil, nil
	}
	var buf bytes.Buffer
	err := svg.Write(ctx, &buf, f, &svg.Options{Options: opts, Background: color.White, MaxSize: maxSVGSize})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		slog.WarnContext(ctx, "WMF drawing can't be shown as SVG", "error", err)
		return nil, nil
	}
	return &quicklook.Attachment{ContentType: "public.svg-image", Data: buf.Bytes()}, nil
}

// svgChecker finds out if a drawing uses something that package svg leaves out.
type svgChecker struct {
	incomplete bool
}

func (c *svgChecker) FillPath(*play.Path, play.FillRule, play.Brush, wmf.ROP2) {}
func (c *svgChecker) StrokePath(*play.Path, play.Pen, wmf.ROP2)                {}
func (c *svgChecker) SetClip(*play.Clip)                                       {}
func (c *svgChecker) FloodFill(play.Point, play.Flood)                         { c.incomplete = true }

func (c *svgChecker) Blit(b *play.Blit) {
	if b.Source != nil && b.ROP.UsesBrush() && (b.Brush.Hatched || b.Brush.Pattern != nil) {
		c.incomplete = true
	}
}
