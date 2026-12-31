package main

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"samuelks.com/quicklook"
)

func TestIncomplete(t *testing.T) {
	for _, name := range []string{"image.neo", "image.pi1", "image.pc2", "image.msp", "image.ras"} {
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		contentType := typeForFile(t, name)
		render := func(b []byte) (image.Image, error) {
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, b, 0o600); err != nil {
				t.Fatal(err)
			}
			p, err := quicklook.Render(t.Context(), path, contentType)
			if err != nil {
				return nil, err
			}
			return p.(*quicklook.ImagePreview).Image, nil
		}
		whole, err := render(b)
		if err != nil {
			t.Fatal(err)
		}
		part, err := render(b[:len(b)/2])
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if part.Bounds() != whole.Bounds() || part.At(500%part.Bounds().Dx(), 20) != whole.At(500%whole.Bounds().Dx(), 20) {
			t.Errorf("%s: the start of the picture is missing", name)
		}
		if _, err := render(b[:20]); err == nil {
			t.Errorf("%s: no error for an incomplete header", name)
		}
	}
}
