package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"samuelks.com/quicklook"
	"samuelks.com/tracker"
	"samuelks.com/tracker/mixer"
)

const (
	songRate = 44100
	// maxSongFrames is 10 minutes, which makes a file of about 100 MB for Quick Look.
	maxSongFrames = 10 * 60 * songRate
	// minSongGrowth is the space for samples to start with, for about 48 seconds of stereo.
	minSongGrowth = 1 << 22
	// maxSongTime is how long a song can take to render. It's below the default of quicklook.Limits.Time, so that the
	// start of a complex song still plays on a slow Mac.
	maxSongTime = 8 * time.Second
)

// previewTracker plays a tracker module once, and shows its details. A very long or complex song plays up to a limit.
func previewTracker(ctx context.Context, req *quicklook.Request) (quicklook.Preview, error) {
	deadline := time.Now().Add(maxSongTime)
	f, err := os.Open(req.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	song, err := tracker.Load(f, 1)
	if err != nil {
		return nil, err
	}
	player, err := song.NewPlayer(songRate, &mixer.PlayerOptions{})
	if err != nil {
		return nil, err
	}
	samples, err := renderSong(ctx, player, maxSongFrames, deadline)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !hasSound(samples) {
		return nil, errors.Join(errNoSound, err)
	}
	if err != nil {
		slog.WarnContext(ctx, "Song is incomplete", "seconds", len(samples)/2/songRate, "error", err)
	}
	title := fmt.Sprintf("%s • %d channels • %s", song.Format(), song.Channels(), filepath.Base(req.Path))
	if name := song.Title(); name != "" {
		title = name + " • " + title
	}
	info := newSongInfo(song, time.Duration(len(samples)/2)*time.Second/songRate)
	picture, err := info.draw()
	if err != nil {
		return nil, err
	}
	return &quicklook.AudioPreview{
		Title: title, SampleRate: songRate, Channels: 2, Samples: samples, Picture: picture,
	}, nil
}

// renderSong returns the song as interleaved stereo. With an error it returns the part before it.
func renderSong(ctx context.Context, p tracker.Player, maxFrames int, deadline time.Time) ([]int16, error) {
	var samples []int16
	left, right := make([]float32, 4096), make([]float32, 4096)
	for ctx.Err() == nil {
		size := min(len(left), maxFrames-len(samples)/2)
		if size == 0 {
			return samples, errSoundSize
		}
		if time.Now().After(deadline) {
			return samples, errors.New("song takes too long to render")
		}
		n, err := p.Process([][]float32{left[:size], right[:size]})
		if len(samples)+2*n > cap(samples) {
			// Append grows large slices in smaller steps, which copies a long song many times.
			samples = slices.Grow(samples, max(len(samples), minSongGrowth))
		}
		for i := range n {
			samples = append(samples, toInt16(left[i]), toInt16(right[i]))
		}
		if errors.Is(err, mixer.ErrEndOfSong) {
			return samples, nil
		}
		if err != nil {
			return samples, err
		}
	}
	return samples, ctx.Err()
}

func toInt16(v float32) int16 {
	return int16(max(-1, min(1, v)) * 32767)
}

// hasSound reports whether any sample isn't silent. Songs for AdLib instruments are, since tracker doesn't play them.
func hasSound(samples []int16) bool {
	for _, s := range samples {
		if s != 0 {
			return true
		}
	}
	return false
}
