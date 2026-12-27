package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"samuelks.com/quicklook"
	"samuelks.com/wmf"
)

const typeWMF = "com.descolada.retrolook.wmf"

func renderWMFPage(t *testing.T, path string) (*quicklook.DataPreview, quicklook.Attachment) {
	t.Helper()
	p, err := quicklook.Render(t.Context(), path, typeForFile(t, path))
	if err != nil {
		t.Fatal(err)
	}
	dp := p.(*quicklook.DataPreview)
	if dp.ContentType != quicklook.TypeHTML {
		t.Errorf("content type = %q, want %q", dp.ContentType, quicklook.TypeHTML)
	}
	return dp, dp.Attachments[pageImage]
}

// checkDrawing checks the colors at a few places in an image of drawing.wmf. The edges of shapes can differ between
// processors.
func checkDrawing(t *testing.T, m image.Image) {
	t.Helper()
	b := m.Bounds()
	for name, tc := range map[string]struct {
		x, y int // in the units of the drawing, which is 400x300
		want color.RGBA
	}{
		"background": {20, 20, color.RGBA{255, 255, 255, 255}},
		"roof":       {200, 90, color.RGBA{220, 20, 60, 255}},
		"wall":       {110, 200, color.RGBA{250, 200, 50, 255}},
		"window":     {200, 210, color.RGBA{40, 100, 200, 255}},
	} {
		got := color.RGBAModel.Convert(m.At(b.Min.X+tc.x*b.Dx()/400, b.Min.Y+tc.y*b.Dy()/300))
		if got != tc.want {
			t.Errorf("%s = %v, want %v", name, got, tc.want)
		}
	}
}

func writeWMF(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWMF(t *testing.T) {
	content, err := os.ReadFile("testdata/drawing.wmf")
	if err != nil {
		t.Fatal(err)
	}
	var compressed bytes.Buffer
	z := gzip.NewWriter(&compressed)
	if _, err := z.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"wmf": "testdata/drawing.wmf",
		"wmz": writeWMF(t, "a.wmz", compressed.Bytes()),
		// The end of the file is missing, but not the shapes.
		"damaged": writeWMF(t, "a.wmf", content[:len(content)-4]),
	} {
		t.Run(name, func(t *testing.T) {
			dp, a := renderWMFPage(t, path)
			if dp.Width != 800 || dp.Height != 600 {
				t.Errorf("size = %dx%d, want 800x600", dp.Width, dp.Height)
			}
			if a.ContentType != "public.svg-image" {
				t.Errorf("content type of the image = %q", a.ContentType)
			}
			d := xml.NewDecoder(bytes.NewReader(a.Data))
			for {
				if _, err := d.Token(); errors.Is(err, io.EOF) {
					break
				} else if err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Contains(a.Data, []byte("#dc143c")) {
				t.Errorf("SVG doesn't have the color of the roof: %s", a.Data)
			}

			thumb, err := quicklook.RenderThumbnail(t.Context(), path, typeWMF, 256, 256)
			if err != nil {
				t.Fatal(err)
			}
			if thumb.Bounds().Size() != image.Pt(256, 192) {
				t.Errorf("thumbnail size = %v, want 256x192", thumb.Bounds().Size())
			}
			checkDrawing(t, thumb)
		})
	}
}

// TestWMFFloodFill checks a drawing that can't be shown as an SVG.
func TestWMFFloodFill(t *testing.T) {
	r, err := os.Open("testdata/drawing.wmf")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close() //nolint:errcheck // read-only
	f, err := wmf.Parse(r)
	if err != nil {
		t.Fatal(err)
	}
	f.Records = append(f.Records, wmf.FloodFill{Point: wmf.Point{X: 200, Y: 210}})
	var b bytes.Buffer
	if err := f.Encode(&b); err != nil {
		t.Fatal(err)
	}
	dp, a := renderWMFPage(t, writeWMF(t, "a.wmf", b.Bytes()))
	if dp.Width != 800 || dp.Height != 600 {
		t.Errorf("size = %dx%d, want 800x600", dp.Width, dp.Height)
	}
	if a.ContentType != "public.png" {
		t.Fatalf("content type of the image = %q", a.ContentType)
	}
	m, err := png.Decode(bytes.NewReader(a.Data))
	if err != nil {
		t.Fatal(err)
	}
	if m.Bounds().Size() != image.Pt(1600, 1200) {
		t.Errorf("image size = %v, want 1600x1200", m.Bounds().Size())
	}
	checkDrawing(t, m)
}

func TestWMFInvalid(t *testing.T) {
	path := writeWMF(t, "a.wmf", []byte("not a metafile, but long enough to have a header"))
	if _, err := quicklook.Render(t.Context(), path, typeWMF); err == nil {
		t.Error("expected an error for the preview")
	}
	if _, err := quicklook.RenderThumbnail(t.Context(), path, typeWMF, 64, 64); err == nil {
		t.Error("expected an error for the thumbnail")
	}
}

func TestWMFCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := quicklook.Request{Path: "testdata/drawing.wmf", ContentType: typeWMF}
	if _, err := previewWMF(ctx, &req); !errors.Is(err, context.Canceled) {
		t.Errorf("preview: got %v", err)
	}
	thumb := quicklook.ThumbnailRequest{Request: req, MaxWidth: 64, MaxHeight: 64}
	if _, err := thumbnailWMF(ctx, &thumb); !errors.Is(err, context.Canceled) {
		t.Errorf("thumbnail: got %v", err)
	}
}
