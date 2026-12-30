package main

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"samuelks.com/quicklook"
	"samuelks.com/voc"
)

// vocFile returns a file with blocks, without a terminator.
func vocFile(blocks ...string) string {
	return "Creative Voice File\x1a\x1a\x00\x0a\x01\x29\x11" + strings.Join(blocks, "")
}

func vocBlock(kind byte, data string) string {
	size := binary.LittleEndian.AppendUint32(nil, uint32(len(data)))
	return string(kind) + string(size[:3]) + data
}

// vocSound returns a block of 16-bit samples.
func vocSound(sampleRate uint32, channels byte, samples ...int16) string {
	b := binary.LittleEndian.AppendUint32(nil, sampleRate)
	b = append(b, 16, channels, 4, 0, 0, 0, 0, 0)
	for _, s := range samples {
		b = binary.LittleEndian.AppendUint16(b, uint16(s))
	}
	return vocBlock(9, string(b))
}

// vocSilence returns a block of silence at 10 kHz.
func vocSilence(samples int) string {
	return vocBlock(3, string(append(binary.LittleEndian.AppendUint16(nil, uint16(samples-1)), 156)))
}

func renderVOC(t *testing.T, content string) (*quicklook.AudioPreview, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.voc")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := quicklook.Render(t.Context(), path, typeForFile(t, path))
	if err != nil {
		return nil, err
	}
	return p.(*quicklook.AudioPreview), nil
}

func TestVOCSample(t *testing.T) {
	path := filepath.Join("testdata", "sound.voc")
	p, err := quicklook.Render(t.Context(), path, typeForFile(t, path))
	if err != nil {
		t.Fatal(err)
	}
	a := p.(*quicklook.AudioPreview)
	if want := "11111 Hz • Mono • sound.voc"; a.Title != want {
		t.Errorf("title = %q, want %q", a.Title, want)
	}
	if len(a.Samples) != 8000 || slices.Max(a.Samples) < 10_000 {
		t.Errorf("got %d samples up to %d", len(a.Samples), slices.Max(a.Samples))
	}
}

func TestVOC(t *testing.T) {
	loud := vocSound(10_000, 1, 100, 200)
	for name, tc := range map[string]struct {
		blocks     []string
		sampleRate int
		channels   int
		want       []int16
	}{
		"mono":          {[]string{loud}, 10_000, 1, []int16{100, 200}},
		"stereo":        {[]string{vocSound(8000, 2, 1, 2, 3, 4)}, 8000, 2, []int16{1, 2, 3, 4}},
		"silence":       {[]string{vocSilence(1), loud, vocSilence(2)}, 10_000, 1, []int16{0, 100, 200, 0, 0}},
		"higher rate":   {[]string{loud, vocSound(20_000, 1, 1, 2)}, 20_000, 1, []int16{100, 150, 200, 200, 1, 2}},
		"longer gap":    {[]string{vocSound(20_000, 1, 1), vocSilence(2)}, 20_000, 1, []int16{1, 0, 0, 0, 0}},
		"more channels": {[]string{loud, vocSound(10_000, 2, 1, 2)}, 10_000, 2, []int16{100, 100, 200, 200, 1, 2}},
		"split run": {
			[]string{loud, vocSound(10_000, 1, 300, 400), vocSound(20_000, 1, 1)}, 20_000, 1,
			[]int16{100, 150, 200, 250, 300, 350, 400, 400, 1},
		},
		"repeat":            {[]string{vocBlock(6, "\xff\xff"), loud, vocBlock(7, "")}, 10_000, 1, []int16{100, 200}},
		"damaged":           {[]string{loud, "\x01\xff\xff\xff"}, 10_000, 1, []int16{100, 200}},
		"unsupported codec": {[]string{loud, vocBlock(1, "\x9c\x55\x00")}, 10_000, 1, []int16{100, 200}},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := renderVOC(t, vocFile(tc.blocks...))
			if err != nil {
				t.Fatal(err)
			}
			if p.SampleRate != tc.sampleRate || p.Channels != tc.channels || !slices.Equal(p.Samples, tc.want) {
				t.Errorf("got %d Hz, %d channels, %v, want %d Hz, %d channels, %v",
					p.SampleRate, p.Channels, p.Samples, tc.sampleRate, tc.channels, tc.want)
			}
		})
	}
}

func TestVOCErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		want    error
	}{
		"other file":        {"not a sound", voc.ErrMalformed},
		"no blocks":         {vocFile(), errNoSound},
		"only silence":      {vocFile(vocSilence(10)), errNoSound},
		"unsupported codec": {vocFile(vocBlock(1, "\x9c\x55\x00")), voc.ErrUnsupportedCodec},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := renderVOC(t, tc.content); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestVOCTooLong(t *testing.T) {
	for name, blocks := range map[string][]string{
		"silence":   {vocSound(10_000, 1, 1), vocSilence(65536)},
		"sound":     {vocSound(10_000, 1, make([]int16, 2000)...)},
		"resampled": {vocSound(10_000, 1, make([]int16, 600)...), vocSound(20_000, 1, 1)},
	} {
		t.Run(name, func(t *testing.T) {
			f := strings.NewReader(vocFile(blocks...))
			track, err := newVOCTrack(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			track.maxSamples = 1000
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			if err := track.decode(t.Context(), f); !errors.Is(err, errSoundSize) {
				t.Errorf("got %v, want %v", err, errSoundSize)
			}
			if len(track.samples) != 1000 {
				t.Errorf("got %d samples, want 1000", len(track.samples))
			}
		})
	}
}
