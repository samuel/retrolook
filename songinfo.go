package main

import (
	"fmt"
	"image"
	"strings"
	"time"
	"unicode/utf8"

	"samuelks.com/ansi"
	"samuelks.com/tracker"
	"samuelks.com/tracker/it"
	"samuelks.com/tracker/mod"
	"samuelks.com/tracker/s3m"
	"samuelks.com/tracker/xm"
)

// Indexes into ansi.VGAPalette.
const (
	black    = 0
	cyan     = 6
	gray     = 7
	darkGray = 8
	yellow   = 11
	white    = 15
)

// Sizes of the picture in characters.
const (
	songMargin = 2
	// songNameWidth is the length of the longest name in a module, which is in S3M files.
	songNameWidth   = 28
	songNumberWidth = 4 // a number and a space
	songColumnWidth = songNumberWidth + songNameWidth + 4
	songHeaderRows  = 5 // with an empty row above and below
	// More columns would be too small to read.
	minSongColumns, maxSongColumns = 2, 6
	// Most messages have shorter lines, but some have a line for each paragraph.
	songMessageWidth = 80
	maxSongMessage   = 45 // lines
)

// songInfo describes a song. The authors often used the names for a message.
type songInfo struct {
	title   string
	details []string // up to 2 lines
	message []string // lines of up to songMessageWidth
	names   []nameList
}

type nameList struct {
	title string
	names []numberedName
}

type numberedName struct {
	number int // 0 stands for several empty names
	name   string
}

func newSongInfo(song tracker.Module, length time.Duration) songInfo {
	info := songInfo{title: song.Title()}
	var speed, tempo int
	var program string
	title, names := "Samples", song.InstrumentNames()
	var samples []numberedName // if the format also has instruments
	switch m := song.(type) {
	case *mod.Mod:
		speed, tempo = mod.DefaultSpeed, mod.DefaultBPM
		if fromPC := modNamesFromPC(m); fromPC != nil {
			names = fromPC
		}
	case *s3m.Module:
		speed, tempo = m.InitialSpeed, m.InitialTempo
		title = "Instruments"
	case *xm.Module:
		speed, tempo = m.InitialSpeed, m.InitialTempo
		program = decodeCP437(m.Tracker)
		title = "Instruments"
		n := 0
		for _, inst := range m.Instruments {
			for _, s := range inst.Samples {
				n++
				samples = append(samples, numberedName{n, decodeCP437(s.Name)})
			}
		}
	case *it.Module:
		info.message = wrapMessage(m.MessageLines())
		speed, tempo = int(m.InitialSpeed), int(m.InitialTempo)
		if m.Flags&it.FlagInstruments != 0 {
			title = "Instruments"
			for i, s := range m.Samples {
				samples = append(samples, numberedName{i + 1, decodeCP437(s.Name)})
			}
		}
	}

	seconds := int(length.Round(time.Second).Seconds())
	first := []string{song.Format(), fmt.Sprintf("%d:%02d", seconds/60, seconds%60)}
	if program != "" {
		first = append(first, program)
	}
	second := []string{
		fmt.Sprintf("%d channels", song.Channels()),
		fmt.Sprintf("%d patterns", song.PatternCount()),
		fmt.Sprintf("%d positions", song.OrderCount()),
	}
	if speed != 0 && tempo != 0 {
		second = append(second, fmt.Sprintf("speed %d", speed), fmt.Sprintf("%d BPM", tempo))
	}
	info.details = []string{strings.Join(first, " · "), strings.Join(second, " · ")}

	numbered := make([]numberedName, len(names))
	for i, name := range names {
		numbered[i] = numberedName{i + 1, name}
	}
	info.addNames(title, numbered)
	info.addNames("Samples", samples)
	return info
}

// modNamesFromPC returns the names of a MOD that was written on a PC, or nil if nothing shows that it was. The format
// comes from the Amiga, whose character set has no printable characters from 0x80 to 0x9f.
func modNamesFromPC(m *mod.Mod) []string {
	fromPC := false
	names := make([]string, len(m.Instruments))
	for i, inst := range m.Instruments {
		names[i] = decodeCP437(inst.Name)
		for _, c := range []byte(inst.Name) {
			fromPC = fromPC || c >= 0x80 && c < 0xa0
		}
	}
	if !fromPC {
		return nil
	}
	return names
}

// wrapMessage splits long lines between words. It leaves out empty lines at the start, and replaces three or more in a row
// with one. A message that's too long ends with the number of lines that are missing.
func wrapMessage(message []string) []string {
	var lines []string
	empty := 0
	for _, line := range message {
		if strings.TrimSpace(line) == "" {
			empty++
			continue
		}
		if empty > maxEmptyLines {
			empty = 1
		}
		if len(lines) != 0 {
			lines = append(lines, make([]string, empty)...)
		}
		empty = 0
		rest := []rune(line)
		for len(rest) > songMessageWidth {
			end := songMessageWidth
			for i := end; i > 0; i-- {
				if rest[i] == ' ' {
					end = i
					break
				}
			}
			lines = append(lines, string(rest[:end]))
			rest = []rune(strings.TrimLeft(string(rest[end:]), " "))
		}
		lines = append(lines, string(rest))
	}
	if len(lines) > maxSongMessage {
		more := len(lines) - maxSongMessage + 1
		lines = append(lines[:maxSongMessage-1], fmt.Sprintf("(%d more lines)", more))
	}
	return lines
}

// maxEmptyLines is how many empty lines or names stay between others. They can separate paragraphs.
const maxEmptyLines = 2

// addNames adds a list if it has any names. Empty ones between others can separate paragraphs, so one or two of them
// stay, and an empty line without a number replaces more.
func (s *songInfo) addNames(title string, names []numberedName) {
	var kept, empty []numberedName
	for _, n := range names {
		if strings.TrimSpace(n.name) == "" {
			empty = append(empty, n)
			continue
		}
		if len(empty) > maxEmptyLines {
			empty = []numberedName{{}}
		}
		kept = append(append(kept, empty...), n)
		empty = nil
	}
	if len(kept) != 0 {
		s.names = append(s.names, nameList{title, kept})
	}
}

// decodeCP437 returns printable text for a name from a DOS program.
func decodeCP437(s string) string {
	runes := make([]rune, len(s))
	for i := range len(s) {
		runes[i] = ' '
		if s[i] >= ' ' && s[i] != 0x7f {
			runes[i] = ansi.PCASCIIToUnicode[s[i]]
		}
	}
	return strings.TrimRight(string(runes), " \u00a0")
}

var cp437Characters = func() map[rune]uint16 {
	m := make(map[rune]uint16, len(ansi.PCASCIIToUnicode))
	for i, r := range ansi.PCASCIIToUnicode {
		if _, ok := m[r]; !ok {
			m[r] = uint16(i)
		}
	}
	return m
}()

// songLine is a row of a column with names.
type songLine struct {
	number string
	text   string
	color  byte
}

// draw returns a picture with about the shape of a screen. It has more columns for more names, and leaves out the ones
// that don't fit in the last column.
func (s *songInfo) draw() (image.Image, error) {
	var lines []songLine
	for i, list := range s.names {
		if i != 0 {
			lines = append(lines, songLine{})
		}
		lines = append(lines, songLine{text: list.title, color: cyan})
		for _, n := range list.names {
			line := songLine{text: n.name, color: gray}
			if n.number != 0 {
				line.number = fmt.Sprintf("%*d", songNumberWidth-1, n.number)
			}
			lines = append(lines, line)
		}
	}

	top := songHeaderRows // of the names
	var messageWidth int
	if len(s.message) != 0 {
		top += len(s.message) + 1
		for _, line := range s.message {
			messageWidth = max(messageWidth, utf8.RuneCountInString(line))
		}
	}

	var width, height, rows int
	columns := minSongColumns
	for ; ; columns++ {
		width = songMargin*2 + columns*songColumnWidth - (songColumnWidth - songNumberWidth - songNameWidth)
		height = width * 3 / 8 // 4:3 with characters of 8x16 pixels
		rows = height - top - 1
		fits := len(lines) <= columns*rows && messageWidth <= width-2*songMargin && rows >= 0
		if fits || columns == maxSongColumns {
			break
		}
	}
	if space := columns * rows; len(lines) > space {
		more := len(lines) - space + 1
		lines = append(lines[:space-1:space-1], songLine{text: fmt.Sprintf("and %d more", more), color: cyan})
	}

	screen := &ansi.Image{Pix: make([]ansi.Pixel, width*height), Width: width, Height: height}
	for i := range screen.Pix {
		screen.Pix[i] = ansi.Pixel{C: ' ', ForegroundColor: gray, BackgroundColor: black}
	}
	write := func(x, y, maxLength int, text string, color byte) {
		for _, r := range text {
			if maxLength == 0 {
				return
			}
			c, ok := cp437Characters[r]
			if !ok {
				c = '?'
			}
			screen.Pix[y*width+x] = ansi.Pixel{C: c, ForegroundColor: color, BackgroundColor: black}
			x++
			maxLength--
		}
	}
	write(songMargin, 1, width-2*songMargin, s.title, yellow)
	for i, line := range s.details {
		write(songMargin, 2+i, width-2*songMargin, line, gray)
	}
	for i, line := range s.message {
		write(songMargin, songHeaderRows+i, width-2*songMargin, line, white)
	}
	for i, line := range lines {
		x, y := songMargin+i/rows*songColumnWidth, top+i%rows
		if line.number != "" {
			write(x, y, songNumberWidth, line.number, darkGray)
			x += songNumberWidth
		}
		write(x, y, songNameWidth, line.text, line.color)
	}
	m, err := ansi.RenderImage(screen, ansi.RenderImageOptions{Font: ansi.Font8x16})
	if err != nil {
		return nil, err
	}
	return doublePixels(m), nil
}

// doublePixels keeps the text sharp in a large window.
func doublePixels(m *image.Paletted) *image.Paletted {
	size := m.Rect.Size()
	out := image.NewPaletted(image.Rect(0, 0, size.X*2, size.Y*2), m.Palette)
	for y := range out.Rect.Dy() {
		src, dst := m.Pix[y/2*m.Stride:], out.Pix[y*out.Stride:][:out.Stride]
		for x := range dst {
			dst[x] = src[x/2]
		}
	}
	return out
}
