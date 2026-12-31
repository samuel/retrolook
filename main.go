// Command retrolook is a Quick Look extension for old graphics and sound formats.
package main

import (
	"samuelks.com/atarist/degas"
	"samuelks.com/atarist/neochrome"
	"samuelks.com/ilbm"
	"samuelks.com/macpaint"
	"samuelks.com/msp"
	"samuelks.com/pcx"
	"samuelks.com/pcx/dcx"
	"samuelks.com/psp"
	"samuelks.com/quicklook"
	"samuelks.com/sunraster"
)

func init() {
	quicklook.Handle("com.descolada.retrolook.pcx", quicklook.ImageHandler(pcx.Decode, pcx.DecodeConfig))
	quicklook.Handle("com.descolada.retrolook.dcx", quicklook.ImageHandler(dcx.Decode, dcx.DecodeConfig))
	quicklook.Handle("com.descolada.retrolook.paintshoppro", quicklook.ImageHandler(psp.Decode, psp.DecodeConfig))
	quicklook.Handle("com.descolada.retrolook.macpaint", quicklook.ImageHandler(macpaint.Decode, macpaint.DecodeConfig))
	quicklook.Handle("com.descolada.retrolook.ansi", quicklook.Handler{Preview: previewANSI, Thumbnail: thumbnailANSI})
	quicklook.Handle("com.descolada.retrolook.binarytext", quicklook.Handler{Preview: previewBinaryText, Match: matchBinaryText})
	quicklook.Handle("com.descolada.retrolook.xbin", quicklook.Handler{Preview: previewANSI, Thumbnail: thumbnailANSI, Match: matchXBin})
	quicklook.Handle("public.flc-animation", quicklook.Handler{Preview: previewFLIC, Thumbnail: thumbnailFLIC})
	quicklook.Handle("com.descolada.retrolook.ilbm", quicklook.ImageHandler(ilbm.Decode, ilbm.DecodeConfig))
	quicklook.Handle("com.descolada.retrolook.degas", atariHandler(degas.Decode, degas.DecodeConfig))
	quicklook.Handle("com.descolada.retrolook.neochrome", atariHandler(neochrome.Decode, neochrome.DecodeConfig))
	quicklook.Handle("com.descolada.retrolook.msp", quicklook.ImageHandler(allowIncomplete(msp.Decode), msp.DecodeConfig))
	quicklook.Handle("com.descolada.retrolook.sunraster",
		quicklook.ImageHandler(allowIncomplete(sunraster.Decode), sunraster.DecodeConfig))
	quicklook.Handle("com.descolada.retrolook.wmf", quicklook.Handler{Preview: previewWMF, Thumbnail: thumbnailWMF})
	quicklook.Handle("com.descolada.retrolook.ripscrip", quicklook.Handler{Preview: previewRIP, Thumbnail: thumbnailRIP})
	quicklook.Handle("com.descolada.retrolook.voc", quicklook.Handler{Preview: previewVOC})
	quicklook.Handle("org.videolan.voc", quicklook.Handler{Preview: previewVOC}) // when VLC is installed
	for _, id := range []string{
		"com.descolada.retrolook.tracker",
		// When VLC or IINA is installed.
		"org.videolan.mod", "org.videolan.s3m", "org.videolan.xm", "org.videolan.it", "io.iina.xm",
	} {
		quicklook.Handle(id, quicklook.Handler{Preview: previewTracker})
	}
}

func main() {
	quicklook.EnlargeImages(quicklook.EnlargeAuto)
	quicklook.AudioPicture(true)
	quicklook.ImageBackground(quicklook.BackgroundCheckerboard)
	quicklook.Main()
}
