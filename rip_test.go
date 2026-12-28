package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"samuelks.com/quicklook"
)

const typeRIP = "com.descolada.retrolook.ripscrip"

func writeRIP(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.rip")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// renderRIPPage returns the title and image of a preview.
func renderRIPPage(t *testing.T, path string) (string, image.Image) {
	t.Helper()
	p, err := quicklook.Render(t.Context(), path, typeForFile(t, path))
	if err != nil {
		t.Fatal(err)
	}
	dp := p.(*quicklook.DataPreview)
	if dp.Width != 640 || dp.Height != 453 {
		t.Errorf("size = %dx%d, want 640x453", dp.Width, dp.Height)
	}
	m, err := png.Decode(bytes.NewReader(dp.Attachments[pageImage].Data))
	if err != nil {
		t.Fatal(err)
	}
	return dp.Title, m
}

func TestRIP(t *testing.T) {
	const path = "testdata/drawing.rip"
	title, m := renderRIPPage(t, path)
	if title != "drawing.rip" {
		t.Errorf("title = %q", title)
	}
	checkGolden(t, m, path+".png")

	thumb, err := quicklook.RenderThumbnail(t.Context(), path, typeRIP, 256, 256)
	if err != nil {
		t.Fatal(err)
	}
	if b := thumb.Bounds(); b.Dy() != (b.Dx()*906+1279)/1280 {
		t.Errorf("thumbnail size = %v, want the shape of 1280x906", b.Size())
	}
}

func TestRIPSauce(t *testing.T) {
	record := make([]byte, 128)
	copy(record, "SAUCE00")
	copy(record[7:], "Title"+strings.Repeat(" ", 30))
	copy(record[42:], "Author"+strings.Repeat(" ", 14))
	record[94], record[95] = 1, 3 // RIPscrip
	title, _ := renderRIPPage(t, writeRIP(t, "!|c0F|B00000A0A\r\n\x1a"+string(record)))
	if want := "Title • a.rip • Author"; title != want {
		t.Errorf("title = %q, want %q", title, want)
	}
}

func TestRIPMalformed(t *testing.T) {
	// The second command has invalid numbers and the third doesn't exist.
	_, m := renderRIPPage(t, writeRIP(t, "!|S010F|L??|G00|B0000HR9P\r\n"))
	if got, want := color.RGBAModel.Convert(m.At(640, 453)), (color.RGBA{255, 255, 255, 255}); got != want {
		t.Errorf("color = %v, want %v", got, want)
	}
}

func TestRIPErrors(t *testing.T) {
	for name, content := range map[string]string{
		"empty": "",
		"text":  "Not a drawing.\r\n",
		"other": "RIFF\x00\x00\x00\x00\x01\x02\xff|\x00",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeRIP(t, content)
			if _, err := quicklook.Render(t.Context(), path, typeRIP); err == nil {
				t.Error("expected an error for the preview")
			}
			if _, err := quicklook.RenderThumbnail(t.Context(), path, typeRIP, 64, 64); err == nil {
				t.Error("expected an error for the thumbnail")
			}
		})
	}

	path := writeRIP(t, "!"+strings.Repeat("|c0F", maxRIPFileSize/4)+"\r\n")
	if _, err := quicklook.Render(t.Context(), path, typeRIP); !errors.Is(err, quicklook.ErrTooLarge) {
		t.Errorf("large file: got %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := quicklook.Request{Path: "testdata/drawing.rip", ContentType: typeRIP}
	if _, err := previewRIP(ctx, &req); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: got %v", err)
	}
}
