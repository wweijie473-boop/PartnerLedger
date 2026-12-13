package api

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"

	xdraw "golang.org/x/image/draw"
)

const (
	maxSealUploadBytes = 6 << 20
	maxSealInputDim    = 4096
	maxSealOutputDim   = 512
)

// extractSealImage converts a raw uploaded image (transparent PNG, clean white-background seal,
// or a phone photo / scanned page containing a red company seal over paper & black text) into
// a clean, tightly cropped, transparent-background NRGBA image sized to <= 512px.
func extractSealImage(raw []byte, decoded image.Image, format string) image.Image {
	if format == "jpeg" {
		if orient := jpegExifOrientation(raw); orient > 1 {
			decoded = applyOrientation(decoded, orient)
		}
	}
	return prepareSealImage(decoded)
}

// prepareSealImage processes a decoded image into a clean transparent seal overlay.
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

	// Case 1: Already transparent PNG — preserve original pixels & colors, trim excessive blank margins.
	if hasTransparency {
		trimmed := trimTransparentMargins(src, 8)
		return fitSealBounds(trimmed, maxSealOutputDim)
	}

	// Case 2: Opaque image containing a red company seal (white/grey/yellow paper, shadows, black text, full page photo).
	if extracted, ok := extractRedSeal(src); ok {
		return fitSealBounds(extracted, maxSealOutputDim)
	}

	// Case 3: Non-red opaque seal (e.g., blue digital seal) on clean white background.
	if hasLightPaperBorder(src) {
		stripLightPaper(src)
		trimmed := trimTransparentMargins(src, 12)
		return fitSealBounds(trimmed, maxSealOutputDim)
	}

	return fitSealBounds(src, maxSealOutputDim)
}

func redInkScore(c color.NRGBA) int {
	r, g, b := int(c.R), int(c.G), int(c.B)
	if r < 72 {
		return 0
	}
	rg := r - g
	rb := r - b
	if rg <= 0 || rb <= 0 {
		return 0
	}
	// Reject warm yellow/orange/wood backgrounds where G is much higher than B.
	gb := g - b
	if gb > 18 && rg*10 < gb*11 {
		return 0
	}
	return min(rg, rb)
}

// extractRedSeal locates the main red seal cluster inside an opaque image, strips paper,
// shadows, and black printed text/lines, and tightly crops around the seal.
func extractRedSeal(src *image.NRGBA) (*image.NRGBA, bool) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	const strongThresh = 34
	const weakThresh = 16

	strongCount := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if redInkScore(src.NRGBAAt(x, y)) >= strongThresh {
				strongCount++
			}
		}
	}
	minPixels := max(24, (w*h)/25000)
	if strongCount < minPixels {
		return nil, false
	}

	// Downsample into a coarse grid to locate the dominant compact red seal region,
	// ignoring stray noise dots and thin horizontal letterhead bars.
	cell := max(2, min(w, h)/96)
	gw := (w + cell - 1) / cell
	gh := (h + cell - 1) / cell
	gridCounts := make([]int, gw*gh)
	for y := 0; y < h; y++ {
		gy := y / cell
		rowOff := gy * gw
		for x := 0; x < w; x++ {
			if redInkScore(src.NRGBAAt(x, y)) >= strongThresh {
				gridCounts[rowOff+x/cell]++
			}
		}
	}

	active := make([]bool, gw*gh)
	cellMin := 1
	if cell >= 6 {
		cellMin = 2
	}
	for i, cnt := range gridCounts {
		if cnt >= cellMin {
			active[i] = true
		}
	}
	// Dilate active grid cells by 2 cells so ring, star, and text separated by white gaps
	// or crossed by black printed lines merge into a single seal component.
	dilated := make([]bool, gw*gh)
	const dilateR = 2
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			if !active[gy*gw+gx] {
				continue
			}
			for dy := -dilateR; dy <= dilateR; dy++ {
				ny := gy + dy
				if ny < 0 || ny >= gh {
					continue
				}
				for dx := -dilateR; dx <= dilateR; dx++ {
					nx := gx + dx
					if nx >= 0 && nx < gw {
						dilated[ny*gw+nx] = true
					}
				}
			}
		}
	}

	// Connected components on the dilated grid.
	compID := make([]int, gw*gh)
	type compStats struct {
		id                         int
		redPixels                  int
		minX, minY, maxX, maxY     int
		score                      float64
	}
	var best compStats
	nextID := 0
	queue := make([]int, 0, 256)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			idx := gy*gw + gx
			if !dilated[idx] || compID[idx] != 0 {
				continue
			}
			nextID++
			compID[idx] = nextID
			queue = append(queue[:0], idx)
			st := compStats{id: nextID, minX: gx, maxX: gx, minY: gy, maxY: gy}
			for head := 0; head < len(queue); head++ {
				cur := queue[head]
				cx, cy := cur%gw, cur/gw
				if active[cur] {
					st.redPixels += gridCounts[cur]
					if cx < st.minX {
						st.minX = cx
					}
					if cx > st.maxX {
						st.maxX = cx
					}
					if cy < st.minY {
						st.minY = cy
					}
					if cy > st.maxY {
						st.maxY = cy
					}
				}
				for dy := -1; dy <= 1; dy++ {
					ny := cy + dy
					if ny < 0 || ny >= gh {
						continue
					}
					for dx := -1; dx <= 1; dx++ {
						if dx == 0 && dy == 0 {
							continue
						}
						nx := cx + dx
						if nx < 0 || nx >= gw {
							continue
						}
						nidx := ny*gw + nx
						if dilated[nidx] && compID[nidx] == 0 {
							compID[nidx] = nextID
							queue = append(queue, nidx)
						}
					}
				}
			}
			if st.redPixels < minPixels {
				continue
			}
			bw := float64(st.maxX - st.minX + 1)
			bh := float64(st.maxY - st.minY + 1)
			aspect := max(bw, bh) / max(1.0, min(bw, bh))
			weight := 1.0
			if aspect > 3.2 {
				// Penalize thin red letterhead rules so circular/oval seals win.
				weight = 1.0 / (aspect * aspect)
			}
			st.score = float64(st.redPixels) * weight
			if st.score > best.score {
				best = st
			}
		}
	}
	if best.id == 0 {
		return nil, false
	}

	// Compute tight pixel bounding box for the winning component.
	minX, minY := w, h
	maxX, maxY := -1, -1
	for y := max(0, (best.minY-1)*cell); y < min(h, (best.maxY+2)*cell); y++ {
		gy := y / cell
		for x := max(0, (best.minX-1)*cell); x < min(w, (best.maxX+2)*cell); x++ {
			if compID[gy*gw+x/cell] != best.id {
				continue
			}
			if redInkScore(src.NRGBAAt(x, y)) >= strongThresh {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return nil, false
	}

	// Add clean uniform padding (~4%) and square-center nearly circular seals.
	bw := maxX - minX + 1
	bh := maxY - minY + 1
	pad := max(2, max(bw, bh)/24)
	cropW := bw + pad*2
	cropH := bh + pad*2
	outW, outH := cropW, cropH
	if float64(max(bw, bh))/float64(max(1, min(bw, bh))) <= 1.25 {
		side := max(cropW, cropH)
		outW, outH = side, side
	}
	offX := (outW - bw) / 2
	offY := (outH - bh) / 2

	// Estimate local paper brightness around the seal for accurate anti-aliased edge unmatting.
	bgR, bgG, bgB := estimateLocalPaper(src, max(0, minX-pad), max(0, minY-pad), min(w-1, maxX+pad), min(h-1, maxY+pad))

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for dy := 0; dy < outH; dy++ {
		sy := minY + dy - offY
		if sy < 0 || sy >= h {
			continue
		}
		gy := sy / cell
		for dx := 0; dx < outW; dx++ {
			sx := minX + dx - offX
			if sx < 0 || sx >= w {
				continue
			}
			if compID[gy*gw+sx/cell] != best.id {
				continue
			}
			c := src.NRGBAAt(sx, sy)
			score := redInkScore(c)
			if score <= weakThresh {
				continue
			}
			var alpha int
			if score >= 58 {
				alpha = 255
			} else {
				alpha = (score - weakThresh) * 255 / (58 - weakThresh)
			}
			if alpha <= 0 {
				continue
			}
			if alpha > 255 {
				alpha = 255
			}
			// Recover clean red ink color by removing local paper background contribution.
			ur := unmatteAgainst(int(c.R), bgR, alpha)
			ug := unmatteAgainst(int(c.G), bgG, alpha)
			ub := unmatteAgainst(int(c.B), bgB, alpha)
			out.SetNRGBA(dx, dy, color.NRGBA{R: ur, G: ug, B: ub, A: uint8(alpha)})
		}
	}
	return out, true
}

func estimateLocalPaper(src *image.NRGBA, x0, y0, x1, y1 int) (int, int, int) {
	var sumR, sumG, sumB, count int64
	step := max(1, max(x1-x0, y1-y0)/48)
	for y := y0; y <= y1; y += step {
		for x := x0; x <= x1; x += step {
			c := src.NRGBAAt(x, y)
			r, g, b := int(c.R), int(c.G), int(c.B)
			// Only average bright neutral paper pixels (exclude dark text and red ink).
			if min(r, min(g, b)) >= 145 && redInkScore(c) < 16 {
				sumR += int64(r)
				sumG += int64(g)
				sumB += int64(b)
				count++
			}
		}
	}
	if count == 0 {
		return 255, 255, 255
	}
	return int(sumR / count), int(sumG / count), int(sumB / count)
}

func unmatteAgainst(val, bg, alpha int) uint8 {
	if alpha <= 0 {
		return 0
	}
	if alpha >= 255 {
		return uint8(val)
	}
	recovered := (val*255 - bg*(255-alpha)) / alpha
	if recovered < 0 {
		return 0
	}
	if recovered > 255 {
		return 255
	}
	return uint8(recovered)
}

func stripLightPaper(src *image.NRGBA) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.NRGBAAt(x, y)
			r, g, bl := int(c.R), int(c.G), int(c.B)
			minC := min(r, min(g, bl))
			maxC := max(r, max(g, bl))
			sat := maxC - minC
			if minC >= 235 && sat <= 24 {
				src.SetNRGBA(x, y, color.NRGBA{R: c.R, G: c.G, B: c.B, A: 0})
				continue
			}
			if minC >= 200 && sat <= 42 {
				luma := (299*r + 587*g + 114*bl) / 1000
				if luma >= 212 {
					alpha := (235 - minC) * 255 / 35
					if alpha < 0 {
						alpha = 0
					}
					if alpha > 255 {
						alpha = 255
					}
					src.SetNRGBA(x, y, color.NRGBA{
						R: unmatteAgainst(r, 255, alpha),
						G: unmatteAgainst(g, 255, alpha),
						B: unmatteAgainst(bl, 255, alpha),
						A: uint8(alpha),
					})
				}
			}
		}
	}
}

func trimTransparentMargins(src *image.NRGBA, alphaMin uint8) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	minX, minY := w, h
	maxX, maxY := -1, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if src.NRGBAAt(x, y).A >= alphaMin {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return src
	}
	bw, bh := maxX-minX+1, maxY-minY+1
	// Skip trimming if the image is already tight.
	if minX <= 4 && minY <= 4 && w-1-maxX <= 4 && h-1-maxY <= 4 {
		return src
	}
	pad := max(2, max(bw, bh)/28)
	outW, outH := bw+pad*2, bh+pad*2
	if float64(max(bw, bh))/float64(max(1, min(bw, bh))) <= 1.2 {
		side := max(outW, outH)
		outW, outH = side, side
	}
	offX, offY := (outW-bw)/2, (outH-bh)/2
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for y := 0; y < bh; y++ {
		for x := 0; x < bw; x++ {
			out.SetNRGBA(offX+x, offY+y, src.NRGBAAt(minX+x, minY+y))
		}
	}
	return out
}

func fitSealBounds(src *image.NRGBA, maxDim int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim {
		return src
	}
	scale := float64(maxDim) / float64(max(w, h))
	dstW := max(1, int(math.Round(float64(w)*scale)))
	dstH := max(1, int(math.Round(float64(h)*scale)))
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	return dst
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

// jpegExifOrientation reads EXIF Orientation (tag 0x0112) from a JPEG APP1 segment if present.
func jpegExifOrientation(raw []byte) int {
	if len(raw) < 12 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}
	pos := 2
	for pos+4 <= len(raw) {
		if raw[pos] != 0xFF {
			return 1
		}
		marker := raw[pos+1]
		if marker == 0xDA || marker == 0xD9 {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(raw[pos+2 : pos+4]))
		if segLen < 2 || pos+2+segLen > len(raw) {
			return 1
		}
		if marker == 0xE1 && segLen > 8 && bytes.Equal(raw[pos+4:pos+10], []byte("Exif\x00\x00")) {
			tiff := raw[pos+10 : pos+2+segLen]
			if len(tiff) < 8 {
				return 1
			}
			var bo binary.ByteOrder
			switch string(tiff[0:2]) {
			case "II":
				bo = binary.LittleEndian
			case "MM":
				bo = binary.BigEndian
			default:
				return 1
			}
			ifdOff := int(bo.Uint32(tiff[4:8]))
			if ifdOff < 8 || ifdOff+2 > len(tiff) {
				return 1
			}
			entries := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
			for i := 0; i < entries; i++ {
				e := ifdOff + 2 + i*12
				if e+12 > len(tiff) {
					break
				}
				if bo.Uint16(tiff[e:e+2]) == 0x0112 {
					return int(bo.Uint16(tiff[e+8 : e+10]))
				}
			}
			return 1
		}
		pos += 2 + segLen
	}
	return 1
}

func applyOrientation(src image.Image, orient int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	switch orient {
	case 3: // 180 deg
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(w-1-x, h-1-y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 6: // 90 deg CW
		dst := image.NewNRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(h-1-y, x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 8: // 90 deg CCW
		dst := image.NewNRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(y, w-1-x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	default:
		return src
	}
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
