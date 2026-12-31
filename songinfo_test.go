package main

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"samuelks.com/tracker"
	"samuelks.com/tracker/it"
	"samuelks.com/tracker/mod"
	"samuelks.com/tracker/s3m"
	"samuelks.com/tracker/xm"
)

func TestSongInfo(t *testing.T) {
	const length = 125*time.Second + 600*time.Millisecond
	instruments := []*it.Instrument{{Name: "an instrument"}}
	samples := []*it.Sample{{Name: "a sample"}}
	for name, tc := range map[string]struct {
		song    tracker.Module
		details []string
		names   string
	}{
		"MOD": {
			&mod.Mod{Type: "M.K.", ChannelCount: 4, Instruments: []*mod.Instrument{{Name: "caf\xe9"}, {Name: " "}}},
			[]string{"MOD M.K. · 2:06", "4 channels · 0 patterns · 0 positions · speed 6 · 125 BPM"},
			"Samples 1:café",
		},
		"MOD from a PC": {
			&mod.Mod{Type: "M.K.", ChannelCount: 4, Instruments: []*mod.Instrument{{Name: "Pyh\x84"}, {Name: "\x01\xe1"}}},
			[]string{"MOD M.K. · 2:06", "4 channels · 0 patterns · 0 positions · speed 6 · 125 BPM"},
			"Samples 1:Pyhä 2: ß",
		},
		"S3M": {
			&s3m.Module{InitialSpeed: 3, InitialTempo: 130, Instruments: []*s3m.Instrument{{Name: "a"}}},
			[]string{"S3M · 2:06", "0 channels · 0 patterns · 0 positions · speed 3 · 130 BPM"},
			"Instruments 1:a",
		},
		"XM": {
			&xm.Module{Tracker: "FastTracker v2.00   ", ChannelCount: 8, Instruments: []*xm.Instrument{
				{Name: "a", Samples: []*xm.Sample{{Name: "b"}, {Name: ""}}},
				{Name: "", Samples: []*xm.Sample{{Name: "c"}}},
			}},
			[]string{"XM · 2:06 · FastTracker v2.00", "8 channels · 0 patterns · 0 positions"},
			"Instruments 1:a Samples 1:b 2: 3:c",
		},
		"IT with samples": {
			&it.Module{Instruments: instruments, Samples: samples, InitialSpeed: 6, InitialTempo: 125},
			[]string{"IT · 2:06", "0 channels · 0 patterns · 0 positions · speed 6 · 125 BPM"},
			"Samples 1:a sample",
		},
		"IT with instruments": {
			&it.Module{Flags: it.FlagInstruments, Instruments: instruments, Samples: samples},
			[]string{"IT · 2:06", "0 channels · 0 patterns · 0 positions"},
			"Instruments 1:an instrument Samples 1:a sample",
		},
	} {
		t.Run(name, func(t *testing.T) {
			info := newSongInfo(tc.song, length)
			if !slices.Equal(info.details, tc.details) {
				t.Errorf("details = %q, want %q", info.details, tc.details)
			}
			var names []string
			for _, list := range info.names {
				names = append(names, list.title)
				for _, n := range list.names {
					names = append(names, fmt.Sprintf("%d:%s", n.number, n.name))
				}
			}
			if got := strings.Join(names, " "); got != tc.names {
				t.Errorf("names = %q, want %q", got, tc.names)
			}
		})
	}
}

func TestSongInfoEmptyNames(t *testing.T) {
	var info songInfo
	var names []numberedName
	for i, name := range []string{"", "a", "", "", "b", "", " ", "", "c", ""} {
		names = append(names, numberedName{i + 1, name})
	}
	info.addNames("Samples", names)
	want := []numberedName{{1, ""}, {2, "a"}, {3, ""}, {4, ""}, {5, "b"}, {}, {9, "c"}}
	if len(info.names) != 1 || !slices.Equal(info.names[0].names, want) {
		t.Errorf("got %v, want %v", info.names, want)
	}
	info.addNames("Instruments", names[:1])
	if len(info.names) != 1 {
		t.Error("added a list without names")
	}
}

func TestSongInfoSize(t *testing.T) {
	for count, want := range map[int]image.Point{
		0:    {1152, 864},
		41:   {1152, 864}, // with the title of the list
		42:   {1728, 1280},
		5000: {3456, 2592}, // more than fit
	} {
		info := songInfo{title: strings.Repeat("long", 100), details: []string{"", ""}}
		var names []numberedName
		for i := range count {
			names = append(names, numberedName{i + 1, "\u65e5 a name that's too long for its column"})
		}
		info.addNames("Samples", names)
		m, err := info.draw()
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Bounds().Size(); got != want {
			t.Errorf("%d names: size = %v, want %v", count, got, want)
		}
	}
}
