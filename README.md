# RetroLook

RetroLook adds Quick Look previews and thumbnails for old graphics and sound formats to Finder on macOS:

| Format         | Extensions |
| -------------- | ---------- |
| PCX image | `.pcx` |
| DCX image (several PCX images, such as a fax) | `.dcx` |
| PaintShop Pro image | `.psp`, `.pspimage` |
| MacPaint image | `.mac` |
| ANSI art | `.ans`, `.ansi` |
| XBin art (text art with its own font and colors) | `.xb` |
| RIPscrip drawing (BBS graphics) | `.rip` |
| ILBM image (Deluxe Paint) | `.iff`, `.lbm`, `.ilbm` |
| DEGAS image (Atari ST) | `.pi1`, `.pi2`, `.pi3`, `.pc1`, `.pc2`, `.pc3` |
| NEOchrome image (Atari ST) | `.neo` |
| Microsoft Paint image (Windows 1 and 2) | `.msp` |
| Sun raster image | `.ras`, `.sun`, `.im1`, `.im8`, `.im24`, `.im32` |
| Windows Metafile (clip art) | `.wmf`, `.wmz` |
| FLIC animation (Autodesk Animator) | `.fli`, `.flc` |
| Creative Voice sound (Sound Blaster) | `.voc` |
| Tracker module (ProTracker, Scream Tracker 3, FastTracker 2, and Impulse Tracker) | `.mod`, `.s3m`, `.xm`, `.it` |

Previews of DCX files show the first image.

FLIC files may not have thumbnails, because macOS 27 uses its own thumbnails for video and doesn't support FLIC.

Sounds play in Quick Look with the usual controls, but don't have thumbnails. Sections of a Creative Voice file that
repeat play once.

Tracker modules also play once, for up to 10 minutes. The preview shows the title, details such as the number of
channels, and the names of the samples and instruments, which many authors used for a message. Impulse Tracker
modules can also have a separate message, which is above the names. AdLib instruments in Scream Tracker 3 modules are
silent. A large module can take a few seconds to appear.

## Installing

RetroLook is built from source on your Mac. It needs macOS 15 or later, Go, and Xcode or its command line
tools:

```sh
go install samuelks.com/quicklook/cmd/goql@latest
goql install samuelks.com/retrolook
```

If the shell can't find `goql`, add Go's directory for programs to your `PATH`, which is usually `~/go/bin`.

To update or remove it:

```sh
goql upgrade RetroLook
goql uninstall RetroLook
```

## Opening files

RetroLook also opens these files itself, and can zoom in on images. Use "Open With" in Finder, or open RetroLook from
`~/Applications` and drop a file on its window.

This is the way to see BinaryText art (`.bin`). It has no Quick Look previews, because many other kinds of files are
named `.bin`. RetroLook recognizes the files that have a SAUCE record. For others, choose "BinaryText art" at the top
of the window. If the art looks slanted or scrambled, change "BinaryText width" there too.

## Settings

To change how previews look, open RetroLook from `~/Applications`, or use `goql`:

```sh
goql settings RetroLook              # show the settings
goql settings RetroLook enlarge 4x   # change one
```

- `enlarge`: previews enlarge small images with sharp pixels, just enough to fill the window (`auto`). Choose
  `2x`, `4x`, or `8x` to enlarge more, or `off`.
- `binarytext-width`: the number of columns that BinaryText art without a SAUCE record opens with, from `40` to
  `320`. The usual width is `160`. You can choose another one for a file in its window.
- `background`: transparent images are in front of a `checkerboard`. Choose `white`, `black`, or `none` to see
  the window behind them.

- `audio-picture`: previews of tracker modules show their details (`on`). Choose `off` to only see the controls for
  audio in Quick Look.

The `audio-picture` and `enlarge` settings only apply to Quick Look. The other settings don't apply to sounds, or to
FLIC animations, RIPscrip drawings, and Windows Metafiles, which always fill the window. Metafiles have a white
background. RIPscrip drawings are stretched so that circles are round.

## Troubleshooting

If a file doesn't show a preview, run `goql doctor FILE` in a copy of this repository.

## Developing

RetroLook uses the [quicklook](https://github.com/samuel/go-quicklook) package. The file types are in
`quicklook.json` and their handlers in `main.go`.

```sh
go test ./...
go test . -update                 # rewrite the expected images
goql render testdata/image.pcx    # save a preview without Quick Look
goql install                      # build and install this copy
```

## License

[MIT](LICENSE)
