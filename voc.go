package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"samuelks.com/quicklook"
	"samuelks.com/voc"
)

// maxVOCSamples limits the size of the decoded audio, since a few bytes can stand for a long silence. It's about 75
// minutes at 11025 Hz.
const maxVOCSamples = 50_000_000

var (
	errNoSound   = errors.New("file has no sound")
	errSoundSize = errors.New("sound is too long")
)

// previewVOC plays the file. Repeated sections play once. A damaged or very long file plays up to that point.
func previewVOC(ctx context.Context, req *quicklook.Request) (quicklook.Preview, error) {
	f, err := os.Open(req.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	track, err := newVOCTrack(ctx, f)
	if err != nil {
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	err = track.decode(ctx, f)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(track.samples) == 0 {
		return nil, errors.Join(errNoSound, err)
	}
	if err != nil {
		slog.WarnContext(ctx, "VOC sound is incomplete", "samples", len(track.samples), "error", err)
	}
	channels := "Mono"
	if track.channels == 2 {
		channels = "Stereo"
	}
	return &quicklook.AudioPreview{
		Title:      fmt.Sprintf("%d Hz • %s • %s", track.sampleRate, channels, filepath.Base(req.Path)),
		SampleRate: track.sampleRate,
		Channels:   track.channels,
		Samples:    track.samples,
	}, nil
}

// vocTrack is the audio of a file. Each block of a file can have its own sample rate and number of channels, and
// they're all converted to the highest ones.
type vocTrack struct {
	sampleRate int
	channels   int
	samples    []int16
	maxSamples int

	// Audio that has to be resampled is collected until its format changes.
	run voc.Audio
}

// newVOCTrack returns an empty track with the format for the sounds in a file.
func newVOCTrack(ctx context.Context, f io.ReadSeeker) (*vocTrack, error) {
	r, err := voc.NewReader(f)
	if err != nil {
		return nil, err
	}
	t := &vocTrack{maxSamples: maxVOCSamples}
	for ctx.Err() == nil {
		block, err := r.Next()
		if err != nil {
			if t.channels == 0 {
				return nil, errors.Join(errNoSound, err)
			}
			// The sounds before the error can still play.
			return t, nil
		}
		if s, ok := block.(voc.SoundData); ok {
			t.sampleRate = max(t.sampleRate, int(s.SampleRate))
			t.channels = max(t.channels, s.Channels)
		}
	}
	return nil, ctx.Err()
}

func (t *vocTrack) decode(ctx context.Context, f io.ReadSeeker) error {
	r, err := voc.NewReader(f)
	if err != nil {
		return err
	}
	d := voc.NewDecoder(r)
	for ctx.Err() == nil {
		v, err := d.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return errors.Join(err, t.flush())
		}
		if a, ok := v.(voc.Audio); ok {
			if err := t.add(a); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

func (t *vocTrack) add(a voc.Audio) error {
	if a.SampleRate != t.run.SampleRate || a.Channels != t.run.Channels || a.Silent {
		if err := t.flush(); err != nil {
			return err
		}
	}
	switch {
	case a.Silent:
		frames, err := t.grow(len(a.Samples)/a.Channels, a.SampleRate)
		t.samples = append(t.samples, make([]int16, frames*t.channels)...)
		return err
	case int(a.SampleRate) == t.sampleRate && a.Channels == t.channels:
		frames, err := t.grow(len(a.Samples)/a.Channels, a.SampleRate)
		t.samples = append(t.samples, a.Samples[:frames*t.channels]...)
		return err
	}
	t.run.SampleRate, t.run.Channels = a.SampleRate, a.Channels
	t.run.Samples = append(t.run.Samples, a.Samples...)
	if len(t.run.Samples) > t.maxSamples {
		return errors.Join(errSoundSize, t.flush())
	}
	return nil
}

// grow returns how many frames of the track are as long as frames at another rate. It returns fewer and an error if the
// track would be too long.
func (t *vocTrack) grow(frames int, sampleRate uint32) (int, error) {
	n := (int64(frames)*int64(t.sampleRate) + int64(sampleRate)/2) / int64(sampleRate)
	if left := int64((t.maxSamples - len(t.samples)) / t.channels); n > left {
		return int(left), errSoundSize
	}
	return int(n), nil
}

// flush adds the collected audio to the track.
func (t *vocTrack) flush() error {
	src, channels := t.run.Samples, t.run.Channels
	if len(src) == 0 {
		return nil
	}
	last := len(src)/channels - 1
	frames, err := t.grow(last+1, t.run.SampleRate)
	step := float64(t.run.SampleRate) / float64(t.sampleRate)
	for i := range frames {
		pos := float64(i) * step
		a := min(int(pos), last)
		b, fraction := min(a+1, last), pos-float64(a)
		for c := range t.channels {
			c = min(c, channels-1) // mono plays on both sides
			from, to := float64(src[a*channels+c]), float64(src[b*channels+c])
			t.samples = append(t.samples, int16(from+(to-from)*fraction))
		}
	}
	t.run = voc.Audio{Samples: src[:0]}
	return err
}
