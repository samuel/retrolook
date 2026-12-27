package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"samuelks.com/quicklook"
)

const typeFLIC = "public.flc-animation"

func renderFLIC(t *testing.T, path string) (*quicklook.DataPreview, *gif.GIF) {
	t.Helper()
	p, err := quicklook.Render(t.Context(), path, typeFLIC)
	if err != nil {
		t.Fatal(err)
	}
	dp := p.(*quicklook.DataPreview)
	if dp.ContentType != quicklook.TypeHTML {
		t.Errorf("content type = %q, want %q", dp.ContentType, quicklook.TypeHTML)
	}
	g, err := gif.DecodeAll(bytes.NewReader(dp.Attachments[flicAttachment].Data))
	if err != nil {
		t.Fatal(err)
	}
	return dp, g
}

// stackFrames returns an image with the frames of an animation below each other.
func stackFrames(g *gif.GIF) image.Image {
	width, height := g.Config.Width, g.Config.Height
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	stack := image.NewNRGBA(image.Rect(0, 0, width, height*len(g.Image)))
	for i, m := range g.Image {
		previous := slices.Clone(canvas.Pix)
		draw.Draw(canvas, m.Bounds(), m, m.Bounds().Min, draw.Over)
		draw.Draw(stack, image.Rect(0, i*height, width, (i+1)*height), canvas, image.Point{}, draw.Src)
		switch g.Disposal[i] {
		case gif.DisposalBackground:
			draw.Draw(canvas, m.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(canvas.Pix, previous)
		}
	}
	return stack
}

func TestFLIC(t *testing.T) {
	for _, name := range []string{"animation.fli", "animation.flc"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name)
			dp, g := renderFLIC(t, path)
			if want := "64×48 • 9 Frames • " + name; dp.Title != want {
				t.Errorf("title = %q, want %q", dp.Title, want)
			}
			if dp.Width != 256 || dp.Height != 192 {
				t.Errorf("size = %dx%d, want 256x192", dp.Width, dp.Height)
			}
			if g.LoopCount != 0 {
				t.Errorf("loop count = %d, want 0", g.LoopCount)
			}
			for i, delay := range g.Delay {
				if delay != 10 {
					t.Errorf("delay of frame %d = %d, want 10", i, delay)
				}
			}
			frames := stackFrames(g)
			checkGolden(t, frames, path+".png")

			// The first frame is black, so the thumbnail is the second one.
			thumb, err := quicklook.RenderThumbnail(t.Context(), path, typeFLIC, 64, 64)
			if err != nil {
				t.Fatal(err)
			}
			if thumb.Bounds() != image.Rect(0, 0, 64, 48) {
				t.Fatalf("thumbnail bounds = %v", thumb.Bounds())
			}
			for y := range 48 {
				for x := range 64 {
					gr, gg, gb, _ := thumb.At(x, y).RGBA()
					wr, wg, wb, _ := frames.At(x, 48+y).RGBA()
					if gr != wr || gg != wg || gb != wb {
						t.Fatalf("thumbnail pixel (%d, %d) = %v, want %v", x, y, thumb.At(x, y), frames.At(x, 48+y))
					}
				}
			}
		})
	}
}

// changedFLIC writes a copy of a sample after changing it.
func changedFLIC(t *testing.T, change func(b []byte) []byte) string {
	t.Helper()
	b, err := os.ReadFile("testdata/animation.flc")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.flc")
	if err := os.WriteFile(path, change(b), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFLICDamaged(t *testing.T) {
	path := changedFLIC(t, func(b []byte) []byte { return b[:len(b)/2] })
	if _, g := renderFLIC(t, path); len(g.Image) == 0 || len(g.Image) >= 9 {
		t.Errorf("got %d frames", len(g.Image))
	}
	if _, err := quicklook.RenderThumbnail(t.Context(), path, typeFLIC, 64, 64); err != nil {
		t.Errorf("thumbnail: %v", err)
	}

	path = changedFLIC(t, func(b []byte) []byte { return b[:128] })
	if _, err := quicklook.Render(t.Context(), path, typeFLIC); err == nil {
		t.Error("expected an error for a file without frames")
	}
	if _, err := quicklook.RenderThumbnail(t.Context(), path, typeFLIC, 64, 64); err == nil {
		t.Error("expected an error for the thumbnail of a file without frames")
	}
}

func TestFLICFast(t *testing.T) {
	path := changedFLIC(t, func(b []byte) []byte {
		binary.LittleEndian.PutUint32(b[16:], 0)
		return b
	})
	_, g := renderFLIC(t, path)
	for i, delay := range g.Delay {
		if delay != minGIFDelay {
			t.Errorf("delay of frame %d = %d, want %d", i, delay, minGIFDelay)
		}
	}
}

func TestFLICTooLarge(t *testing.T) {
	for name, size := range map[string]uint16{
		"one frame":  8000,
		"any images": 65535,
	} {
		t.Run(name, func(t *testing.T) {
			path := changedFLIC(t, func(b []byte) []byte {
				binary.LittleEndian.PutUint16(b[8:], size)
				binary.LittleEndian.PutUint16(b[10:], size)
				return b
			})
			if _, err := quicklook.Render(t.Context(), path, typeFLIC); !errors.Is(err, quicklook.ErrTooLarge) {
				t.Errorf("got %v", err)
			}
		})
	}
}

func TestFLICCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := quicklook.Request{Path: "testdata/animation.flc", ContentType: typeFLIC}
	if _, err := previewFLIC(ctx, &req); !errors.Is(err, context.Canceled) {
		t.Errorf("preview: got %v", err)
	}
	if _, err := thumbnailFLIC(ctx, &quicklook.ThumbnailRequest{Request: req}); !errors.Is(err, context.Canceled) {
		t.Errorf("thumbnail: got %v", err)
	}
}
