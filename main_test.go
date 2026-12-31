package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"samuelks.com/ansi"
	"samuelks.com/quicklook"
)

var update = flag.Bool("update", false, "update golden files")

// typeForFile returns the content type that the manifest declares for a file.
func typeForFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("quicklook.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Types []struct {
			ID         string
			Extensions []string
		}
	}
	if err := json.Unmarshal(b, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, typ := range manifest.Types {
		if slices.Contains(typ.Extensions, strings.TrimPrefix(filepath.Ext(name), ".")) {
			return typ.ID
		}
	}
	t.Fatalf("no type for %s", name)
	return ""
}

func TestSamples(t *testing.T) {
	for name, title := range map[string]string{
		"image.pcx":       "64×48 • 16 Color • image.pcx",
		"transparent.pcx": "64×48 • RGB • transparent.pcx",
		"image.psp":       "80×80 • 128 Color • image.psp",
		"image.pspimage":  "80×80 • 128 Color • image.pspimage",
		"image.mac":       "576×720 • 2 Color • image.mac",
		"image.ans":       "Test Image • image.ans • Example",
		"image.xb":        "Test Image • image.xb • Example",
		"ham8.iff":        "32×16 • RGB • ham8.iff",
		"pbm.lbm":         "21×6 • 256 Color • pbm.lbm",
		"mask.ilbm":       "24×8 • RGB • mask.ilbm",
		"image.pi1":       "320×200 • 16 Color • image.pi1",
		"image.pc2":       "640×400 • 4 Color • image.pc2",
		"image.pc3":       "640×400 • 2 Color • image.pc3",
		"image.neo":       "320×200 • 16 Color • image.neo",
		"image.msp":       "630×400 • 2 Color • image.msp",
		"image.ras":       "320×200 • 256 Color • image.ras",
		"image.dcx":       "320×200 • 256 Color • image.dcx",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name)
			contentType := typeForFile(t, name)
			p, err := quicklook.Render(t.Context(), path, contentType)
			if err != nil {
				t.Fatal(err)
			}
			ip := p.(*quicklook.ImagePreview)
			if ip.Title != title {
				t.Errorf("title = %q, want %q", ip.Title, title)
			}
			checkGolden(t, ip.Image, path+".png")
			if _, err := quicklook.RenderThumbnail(t.Context(), path, contentType, 64, 64); err != nil {
				t.Errorf("thumbnail: %v", err)
			}
		})
	}
}

func checkGolden(t *testing.T, got image.Image, path string) {
	t.Helper()
	if *update {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(png.Encode(f, got), f.Close()); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // read-only
	want, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	gb, wb := got.Bounds(), want.Bounds()
	if gb.Size() != wb.Size() {
		t.Fatalf("size = %v, want %v", gb.Size(), wb.Size())
	}
	for y := range gb.Dy() {
		for x := range gb.Dx() {
			g := color.NRGBAModel.Convert(got.At(gb.Min.X+x, gb.Min.Y+y))
			w := color.NRGBAModel.Convert(want.At(wb.Min.X+x, wb.Min.Y+y))
			if g != w {
				t.Fatalf("pixel (%d, %d) = %v, want %v", x, y, g, w)
			}
		}
	}
}

func renderText(t *testing.T, text string) (quicklook.Preview, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.ans")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return quicklook.Render(t.Context(), path, typeForFile(t, path))
}

func TestANSITooLarge(t *testing.T) {
	for name, text := range map[string]string{
		"cells":       strings.Repeat("\x1b[65535B", 1000) + "x",
		"pixels":      "\x1b[60000;1Hx" + strings.Repeat("y", 79),
		"line breaks": strings.Repeat("\n", 300_000) + "x",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := renderText(t, text); !errors.Is(err, quicklook.ErrTooLarge) {
				t.Errorf("got %v", err)
			}
		})
	}
	if _, err := renderText(t, "\x1b[0m"); err == nil {
		t.Error("expected an error for a file without text")
	}
	for name, text := range map[string]string{
		"moving up and down": strings.Repeat("\x1b[500B\x1b[500A", 1000) + "x",
		"saved position":     "\x1b[s" + strings.Repeat("\x1b[65535B", 10) + "\x1b[ux",
	} {
		if _, err := renderText(t, text); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestANSICanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := renderANSI(ctx, "testdata/image.ans", parseANSI); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// sauceRecord returns a record without a title.
func sauceRecord(dataType, fileType byte) string {
	record := make([]byte, 128)
	copy(record, "SAUCE00")
	record[94], record[95] = dataType, fileType
	return string(record)
}

func TestBinaryTextWidth(t *testing.T) {
	const cells = 320
	content := strings.Repeat("\xdb\x01", cells)
	for _, tc := range []struct {
		name, content, width string // the default if width is empty
		want                 image.Point
	}{
		{"default", content, "", image.Pt(160*8, 2*16)},
		{"chosen", content, "80", image.Pt(80*8, 4*16)},
		{"incomplete row", content, "180", image.Pt(180*8, 2*16)},
		{"record", content + "\x1a" + sauceRecord(5, 20), "80", image.Pt(40*8, 8*16)},
		{"record of another format", content + "\x1a" + sauceRecord(1, 1), "80", image.Pt(80*8, 4*16)},
	} {
		path := filepath.Join(t.TempDir(), "art.bin")
		if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx := t.Context()
		if tc.width != "" {
			ctx = binaryTextWidth.With(ctx, tc.width)
		}
		p, err := quicklook.Render(ctx, path, "com.descolada.retrolook.binarytext")
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := p.(*quicklook.ImagePreview).Image.Bounds().Size(); got != tc.want {
			t.Errorf("%s: size = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMatch(t *testing.T) {
	xbin, err := os.ReadFile("testdata/image.xb")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, content      string
		binaryText, isXBin bool
	}{
		{"BinaryText", "\xdb\x01\x1a" + sauceRecord(5, 1), true, false},
		{"BinaryText without a record", "\xdb\x01", false, false},
		{"ANSI", "text\x1a" + sauceRecord(1, 1), false, false},
		{"XBin", string(xbin), false, true},
		{"empty", "", false, false},
	} {
		req := &quicklook.Request{Path: filepath.Join(t.TempDir(), "file.bin")}
		if err := os.WriteFile(req.Path, []byte(tc.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := matchBinaryText(t.Context(), req); got != tc.binaryText {
			t.Errorf("%s: matchBinaryText = %t", tc.name, got)
		}
		if got := matchXBin(t.Context(), req); got != tc.isXBin {
			t.Errorf("%s: matchXBin = %t", tc.name, got)
		}
	}
}

func TestBinaryText(t *testing.T) {
	// 20 columns and 2 rows of a full block in blue and red.
	cells := strings.Repeat("\xdb\x01", 20) + strings.Repeat("\xdb\x04", 20)
	p, err := renderText(t, cells+"\x1a"+sauceRecord(5, 10))
	if err != nil {
		t.Fatal(err)
	}
	m := p.(*quicklook.ImagePreview).Image
	if want := image.Pt(160, 32); m.Bounds().Size() != want {
		t.Fatalf("size = %v, want %v", m.Bounds().Size(), want)
	}
	for y, want := range map[int]color.RGBA{0: {0, 0, 170, 255}, 31: {170, 0, 0, 255}} {
		if got := color.RGBAModel.Convert(m.At(159, y)); got != want {
			t.Errorf("row %d = %v, want %v", y, got, want)
		}
	}
}

func TestXBinErrors(t *testing.T) {
	const magic = "XBIN\x1a"
	for name, tt := range map[string]struct {
		content string
		want    error // nil if any will do
	}{
		"no header":    {magic, nil},
		"no cells":     {magic + "\x00\x00\x00\x00\x10\x00", nil},
		"no font":      {magic + "\x01\x00\x01\x00\x10\x02", nil},
		"bitmap":       {"BM\x1a" + sauceRecord(2, 0), ansi.ErrUnsupportedFormat},
		"large width":  {magic + "\xff\xff\x01\x00\x10\x00", quicklook.ErrTooLarge},
		"large height": {magic + "\x01\x00\xff\xff\x10\x00", quicklook.ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := renderText(t, tt.content)
			if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestILBMOtherData(t *testing.T) {
	// IFF files can also have sound.
	path := filepath.Join(t.TempDir(), "a.iff")
	if err := os.WriteFile(path, []byte("FORM\x00\x00\x00\x108SVXBODY\x00\x00\x00\x04\x01\x02\x03\x04"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := quicklook.Render(t.Context(), path, typeForFile(t, path)); err == nil {
		t.Error("expected an error for a file with sound")
	}
}
