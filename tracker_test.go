package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"samuelks.com/quicklook"
	"samuelks.com/tracker/mixer"
	"samuelks.com/tracker/mod"
)

// testSong returns a song with a pattern that takes 7.68 seconds.
func testSong(name string, volume int) *mod.Mod {
	song := &mod.Mod{Type: "M.K.", Name: name, ChannelCount: 4, RestartPosition: 127, PatternTable: []int{0}, Upsampling: 1}
	wave := make([]float32, 64)
	for i := range wave {
		wave[i] = float32(math.Round(100*math.Sin(2*math.Pi*float64(i)/64))) / 128
	}
	song.Instruments = append(song.Instruments, &mod.Instrument{
		Name: "sine", Length: len(wave), Volume: volume, RepeatLength: len(wave), Sample: wave, Upsampling: 1,
	})
	for range 30 {
		song.Instruments = append(song.Instruments, &mod.Instrument{Upsampling: 1})
	}
	pattern := make([][]mod.Note, 64)
	for row := range pattern {
		pattern[row] = make([]mod.Note, 4)
		if row%4 == 0 {
			period := []int{428, 339, 285, 214}[row/4%4] // C, E, G, and C
			// The volume slides down by 2 on each tick.
			pattern[row][row/4%4] = mod.Note{Instrument: 1, Period: period, EffectCmd: 0xA, EffectData: 2}
		}
	}
	song.Patterns = [][][]mod.Note{pattern}
	return song
}

func writeSong(t *testing.T, path string, song *mod.Mod) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(mod.EncodeMod(f, song), f.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestTrackerSample(t *testing.T) {
	path := filepath.Join("testdata", "song.mod")
	if *update {
		writeSong(t, path, testSong("Test Song", 64))
	}
	p, err := quicklook.Render(t.Context(), path, typeForFile(t, path))
	if err != nil {
		t.Fatal(err)
	}
	a := p.(*quicklook.AudioPreview)
	if want := "Test Song • MOD M.K. • 4 channels • song.mod"; a.Title != want {
		t.Errorf("title = %q, want %q", a.Title, want)
	}
	if a.SampleRate != songRate || a.Channels != 2 {
		t.Errorf("got %d Hz, %d channels", a.SampleRate, a.Channels)
	}
	if seconds := float64(len(a.Samples)) / 2 / songRate; math.Abs(seconds-7.68) > 0.05 {
		t.Errorf("song takes %.2f seconds, want 7.68", seconds)
	}
	if !hasSound(a.Samples) {
		t.Error("song is silent")
	}
	checkGolden(t, a.Picture, path+".png")
}

// The format comes from the content, so every type has to accept a MOD file.
func TestTrackerTypes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "song")
	writeSong(t, path, testSong("", 64))
	types := []string{"org.videolan.mod", "org.videolan.s3m", "org.videolan.xm", "org.videolan.it", "io.iina.xm"}
	for _, ext := range []string{".mod", ".s3m", ".xm", ".it"} {
		types = append(types, typeForFile(t, ext))
	}
	for _, contentType := range types {
		p, err := quicklook.Render(t.Context(), path, contentType)
		if err != nil {
			t.Errorf("%s: %v", contentType, err)
			continue
		}
		if got, want := p.(*quicklook.AudioPreview).Title, "MOD M.K. • 4 channels • song"; got != want {
			t.Errorf("%s: title = %q, want %q", contentType, got, want)
		}
	}
}

func TestTrackerErrors(t *testing.T) {
	dir := t.TempDir()
	silent := filepath.Join(dir, "silent.mod")
	writeSong(t, silent, testSong("", 0))
	goMod := filepath.Join(dir, "go.mod")
	text := "module example.com/a\n\ngo 1.27.0\n" + strings.Repeat("\nrequire example.com/b v1.0.0\n", 100)
	if err := os.WriteFile(goMod, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]error{silent: errNoSound, goMod: mod.ErrInvalidFormat} {
		if _, err := quicklook.Render(t.Context(), path, typeForFile(t, path)); !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", filepath.Base(path), err, want)
		}
	}
}

func TestRenderSongLimits(t *testing.T) {
	newPlayer := func() *mod.Player {
		p, err := mod.NewPlayer(testSong("", 64), songRate, &mixer.PlayerOptions{Loop: true})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	samples, err := renderSong(t.Context(), newPlayer(), 5000, time.Now().Add(time.Minute))
	if !errors.Is(err, errSoundSize) || len(samples) != 2*5000 {
		t.Errorf("got %d samples and %v, want 10000 and %v", len(samples), err, errSoundSize)
	}
	if _, err := renderSong(t.Context(), newPlayer(), maxSongFrames, time.Now()); err == nil {
		t.Error("rendering went on after the deadline")
	}
}
