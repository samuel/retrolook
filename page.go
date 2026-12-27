package main

import "samuelks.com/quicklook"

const pageImage = "image"

// imagePage returns an HTML preview that fits an image to the window. It's for images that Quick Look doesn't show
// properly by themselves. The style is CSS for the image.
func imagePage(image quicklook.Attachment, style string, width, height int) *quicklook.DataPreview {
	return &quicklook.DataPreview{
		ContentType: quicklook.TypeHTML,
		Data: []byte(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<style>
html, body { margin: 0; height: 100%; overflow: hidden; }
img { display: block; width: 100%; height: 100%; object-fit: contain; ` + style + ` }
</style>
</head>
<body><img src="cid:` + pageImage + `" alt=""></body>
</html>
`),
		Width:       width,
		Height:      height,
		Attachments: map[string]quicklook.Attachment{pageImage: image},
	}
}
