package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"

	"samuelks.com/ansi"
	"samuelks.com/quicklook"
	"samuelks.com/ripscrip"
)

const (
	// maxRIPFileSize is much more than drawings need. They were made to be sent by modem.
	maxRIPFileSize = 1 << 20
	// ripScale is how much wider the image is than the preview, so that it's sharp on Retina displays.
	ripScale = 2
)

func previewRIP(ctx context.Context, req *quicklook.Request) (quicklook.Preview, error) {
	m, sauce, err := renderRIP(ctx, req.Path)
	if err != nil {
		return nil, err
	}
	a, err := quicklook.ImageAttachment(m)
	if err != nil {
		return nil, err
	}
	p := imagePage(a, "", m.Bounds().Dx()/ripScale, m.Bounds().Dy()/ripScale)
	p.Title = sauceTitle(sauce, req.Path)
	return p, nil
}

func thumbnailRIP(ctx context.Context, req *quicklook.ThumbnailRequest) (image.Image, error) {
	m, _, err := renderRIP(ctx, req.Path)
	return m, err
}

// renderRIP draws a file at ripScale times the size of the preview. It skips commands that are malformed or that need other
// files, such as icons.
func renderRIP(ctx context.Context, path string) (image.Image, *ansi.SAUCE, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	if fi.Size() > maxRIPFileSize {
		return nil, nil, fmt.Errorf("%w: file is %d bytes", quicklook.ErrTooLarge, fi.Size())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	// The result is less high than wide.
	if err := quicklook.CheckImageSize(ctx, ripScale*ripscrip.EGAWidth, ripScale*ripscrip.EGAWidth); err != nil {
		return nil, nil, err
	}
	sauce, content := ansi.ParseSAUCE(b)
	m, err := drawRIP(ctx, content)
	if err != nil {
		return nil, nil, err
	}
	return ripscrip.Stretch(m, ripScale*ripscrip.EGAWidth), sauce, nil
}

func drawRIP(ctx context.Context, content []byte) (*image.Paletted, error) {
	p := ripscrip.NewParser(bytes.NewReader(content))
	r := ripscrip.NewRenderer(ripscrip.WithLogger(slog.Default()))
	var found bool
	for p.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cmd, err := p.Command()
		if _, ok := errors.AsType[ripscrip.SyntaxError](err); ok {
			continue
		}
		if err != nil {
			return nil, err
		}
		switch cmd.(type) {
		case *ripscrip.UnknownCommand, *ripscrip.RawText:
			continue
		}
		if err := r.ExecuteCommand(cmd); errors.Is(err, ripscrip.ErrNoMore) {
			break
		} else if err != nil {
			return nil, err
		}
		found = true
	}
	if err := p.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("file has no RIPscrip commands")
	}
	return r.Image(), nil
}
