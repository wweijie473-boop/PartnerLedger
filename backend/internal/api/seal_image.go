package api

import (
	"bytes"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
)

// prepareSealImage removes a uniform white/near-white paper background from opaque
// scanned/JPG seals so the stamp overlaps signature text cleanly, while preserving
// seals that already contain alpha transparency or non-white backgrounds.
func prepareSealImage(decoded image.Image) image.Image {
	bounds := decoded.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return decoded
	}
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	hasTransparency := false
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(decoded.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			if c.A < 250 {
				hasTransparency = true
			}
			src.SetNRGBA(x, y, c)
		}
	}
	if hasTransparency || !hasLightPaperBorder(src) {
		return src
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.NRGBAAt(x, y)
			r, g, b := int(c.R), int(c.G), int(c.B)
			minC := min(r, min(g, b))
			maxC := max(r, max(g, b))
			sat := maxC - minC
			if minC >= 235 && sat <= 24 {
				src.SetNRGBA(x, y, color.NRGBA{R: c.R, G: c.G, B: c.B, A: 0})
				continue
			}
			// Smoothly fade anti-aliased near-white edge pixels into transparency.
			if minC >= 200 && sat <= 42 {
				luma := (299*r + 587*g + 114*b) / 1000
				if luma >= 212 {
					alpha := (235 - minC) * 255 / 35
					if alpha < 0 {
						alpha = 0
					}
					if alpha > 255 {
						alpha = 255
					}
					// Lightly recover ink chroma from white-matted edges.
					ur := unmatteChannel(r, alpha)
					ug := unmatteChannel(g, alpha)
					ub := unmatteChannel(b, alpha)
					src.SetNRGBA(x, y, color.NRGBA{R: ur, G: ug, B: ub, A: uint8(alpha)})
				}
			}
		}
	}
	return src
}

func unmatteChannel(val, alpha int) uint8 {
	if alpha <= 0 {
		return 0
	}
	if alpha >= 255 {
		return uint8(val)
	}
	// Invert white-background compositing: val = fg*a + 255*(1-a) => fg = (val - 255*(1-a)) / a
	recovered := (val*255 - 255*(255-alpha)) / alpha
	if recovered < 0 {
		return 0
	}
	if recovered > 255 {
		return 255
	}
	return uint8(recovered)
}

func hasLightPaperBorder(img *image.NRGBA) bool {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	isNearWhite := func(c color.NRGBA) bool {
		r, g, b := int(c.R), int(c.G), int(c.B)
		minC := min(r, min(g, b))
		maxC := max(r, max(g, b))
		return minC >= 225 && maxC-minC <= 28
	}
	corners := [][2]int{{0, 0}, {w - 1, 0}, {0, h - 1}, {w - 1, h - 1}}
	whiteCorners := 0
	for _, pt := range corners {
		if isNearWhite(img.NRGBAAt(pt[0], pt[1])) {
			whiteCorners++
		}
	}
	if whiteCorners < 3 {
		return false
	}
	samples, whiteSamples := 0, 0
	stepX := max(1, w/16)
	stepY := max(1, h/16)
	for x := 0; x < w; x += stepX {
		for _, y := range []int{0, h - 1} {
			samples++
			if isNearWhite(img.NRGBAAt(x, y)) {
				whiteSamples++
			}
		}
	}
	for y := 0; y < h; y += stepY {
		for _, x := range []int{0, w - 1} {
			samples++
			if isNearWhite(img.NRGBAAt(x, y)) {
				whiteSamples++
			}
		}
	}
	return samples > 0 && whiteSamples*4 >= samples*3
}

// sealOverlayPNG ensures any stored seal (including legacy opaque white-background PNGs)
// is rendered with a transparent background when overlaid on print/Excel signature blocks.
func sealOverlayPNG(raw []byte) []byte {
	if len(raw) == 0 {
		return nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return raw
	}
	processed := prepareSealImage(decoded)
	var out bytes.Buffer
	if err := png.Encode(&out, processed); err != nil {
		return raw
	}
	return out.Bytes()
}
