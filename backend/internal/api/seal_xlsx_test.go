package api

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"
)

func TestSealWhiteBackgroundTransparency(t *testing.T) {
	// Simulate a scanned/JPEG red circular seal on a white paper background.
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			dx, dy := x-20, y-20
			if dx*dx+dy*dy <= 10*10 {
				img.SetRGBA(x, y, color.RGBA{R: 215, G: 28, B: 28, A: 255})
			} else {
				img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	normalized, err := normalizePrintSeal(jpgBuf.Bytes())
	if err != nil {
		t.Fatalf("normalizePrintSeal failed: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(normalized))
	if err != nil {
		t.Fatalf("decode normalized PNG failed: %v", err)
	}
	b := decoded.Bounds()
	if b.Dx() > 30 || b.Dy() > 30 {
		t.Fatalf("expected tight crop around radius-10 red circle, got %dx%d", b.Dx(), b.Dy())
	}
	_, _, _, cornerAlpha := decoded.At(b.Min.X, b.Min.Y).RGBA()
	if cornerAlpha != 0 {
		t.Fatalf("expected white paper corner to become transparent, got alpha=%d", cornerAlpha)
	}
	r, g, _, centerAlpha := decoded.At(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2).RGBA()
	if centerAlpha < 60000 || r <= g {
		t.Fatalf("expected red ink center to stay opaque red, got r=%d g=%d a=%d", r, g, centerAlpha)
	}

	// Non-white opaque image must remain opaque.
	dark := image.NewRGBA(image.Rect(0, 0, 12, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 12; x++ {
			dark.SetRGBA(x, y, color.RGBA{R: 20, G: 40, B: 80, A: 255})
		}
	}
	var darkBuf bytes.Buffer
	if err := png.Encode(&darkBuf, dark); err != nil {
		t.Fatal(err)
	}
	kept := sealOverlayPNG(darkBuf.Bytes())
	keptImg, err := png.Decode(bytes.NewReader(kept))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := keptImg.At(0, 0).RGBA(); a != 65535 {
		t.Fatalf("non-white background should not be stripped, got alpha=%d", a)
	}
}

func TestSmartRedSealExtractionFromDocumentPhoto(t *testing.T) {
	// Simulate a 640x800 phone photo of a document with:
	// - warm/grey shadowed paper background (not pure white)
	// - a thin red letterhead line near the top (should be ignored)
	// - dark black printed text and table lines running right through the seal area
	// - a circular red company seal stamped at bottom-right (center 480, 620, radius 64)
	img := image.NewRGBA(image.Rect(0, 0, 640, 800))
	for y := 0; y < 800; y++ {
		for x := 0; x < 640; x++ {
			// Subtle lighting gradient + warm paper tone (shadowed on bottom-right)
			shade := uint8(232 - (x+y)/36)
			img.SetRGBA(x, y, color.RGBA{R: shade, G: shade - 6, B: shade - 16, A: 255})
		}
	}
	// Thin horizontal red letterhead rule at top (y=70..75, x=40..600)
	for y := 70; y <= 75; y++ {
		for x := 40; x <= 600; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 205, G: 32, B: 32, A: 255})
		}
	}
	// Circular red seal ring + center mark at (480, 620), radius 64
	cx, cy := 480, 620
	for y := cy - 70; y <= cy+70; y++ {
		for x := cx - 70; x <= cx+70; x++ {
			d2 := (x-cx)*(x-cx) + (y-cy)*(y-cy)
			if (d2 >= 56*56 && d2 <= 64*64) || d2 <= 16*16 {
				img.SetRGBA(x, y, color.RGBA{R: 202, G: 34, B: 38, A: 255})
			}
		}
	}
	// Black printed text / table border crossing right through the middle of the seal (y=618..622)
	for y := 618; y <= 622; y++ {
		for x := 100; x <= 580; x++ {
			// Leave the very center star pixels outside the black bar check by putting bar slightly offset
			if y == 600 || (y >= 645 && y <= 649) {
				img.SetRGBA(x, y, color.RGBA{R: 28, G: 30, B: 34, A: 255})
			}
		}
	}
	for y := 645; y <= 649; y++ {
		for x := 120; x <= 560; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 26, G: 28, B: 32, A: 255})
		}
	}

	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, img, &jpeg.Options{Quality: 92}); err != nil {
		t.Fatal(err)
	}
	outBytes, err := normalizePrintSeal(jpg.Bytes())
	if err != nil {
		t.Fatalf("normalizePrintSeal failed on document photo: %v", err)
	}
	out, err := png.Decode(bytes.NewReader(outBytes))
	if err != nil {
		t.Fatal(err)
	}
	b := out.Bounds()
	// Should crop tightly around the 128px diameter circular seal (NOT 640x800 and NOT including top letterhead).
	if b.Dx() < 110 || b.Dx() > 170 || b.Dy() < 110 || b.Dy() > 170 {
		t.Fatalf("expected tight square crop around 128px seal, got %dx%d", b.Dx(), b.Dy())
	}
	// Corners of the cropped seal should be completely transparent (warm paper stripped).
	if _, _, _, a := out.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("expected transparent corner after extracting from warm shadowed paper, got alpha=%d", a)
	}
	// Center star should remain vivid opaque red.
	r, g, _, a := out.At(b.Dx()/2, b.Dy()/2).RGBA()
	if a < 55000 || r <= g+20000 {
		t.Fatalf("expected vivid red center star, got r=%d g=%d a=%d", r, g, a)
	}
	// Black text bar at offset y=+27 from center (inside white gap of seal) must be stripped to transparent!
	if _, _, _, barAlpha := out.At(b.Dx()/2, b.Dy()/2+27).RGBA(); barAlpha != 0 {
		t.Fatalf("expected black text line inside seal to be stripped to alpha=0, got alpha=%d", barAlpha)
	}
}

func TestLargeSealPhotoDownscaledAndBlueSealPreserved(t *testing.T) {
	// 1600x1600 photo with a large red ring -> accepted and scaled down to <= 512px.
	big := image.NewRGBA(image.Rect(0, 0, 1600, 1600))
	for y := 0; y < 1600; y++ {
		for x := 0; x < 1600; x++ {
			big.SetRGBA(x, y, color.RGBA{R: 245, G: 242, B: 236, A: 255})
		}
	}
	for y := 400; y < 1200; y++ {
		for x := 400; x < 1200; x++ {
			dx, dy := x-800, y-800
			d2 := dx*dx + dy*dy
			if d2 >= 340*340 && d2 <= 380*380 {
				big.SetRGBA(x, y, color.RGBA{R: 210, G: 30, B: 30, A: 255})
			}
		}
	}
	var bigBuf bytes.Buffer
	if err := jpeg.Encode(&bigBuf, big, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	res, err := normalizePrintSeal(bigBuf.Bytes())
	if err != nil {
		t.Fatalf("large 1600x1600 seal rejected: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(res))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() > maxSealOutputDim || decoded.Bounds().Dy() > maxSealOutputDim {
		t.Fatalf("expected normalized seal <= %dpx, got %dx%d", maxSealOutputDim, decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}

	// Blue seal on clean white background -> white stripped, blue preserved.
	blue := image.NewRGBA(image.Rect(0, 0, 80, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 80; x++ {
			if x >= 25 && x < 55 && y >= 25 && y < 55 {
				blue.SetRGBA(x, y, color.RGBA{R: 22, G: 78, B: 204, A: 255})
			} else {
				blue.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	var blueBuf bytes.Buffer
	if err := png.Encode(&blueBuf, blue); err != nil {
		t.Fatal(err)
	}
	blueRes, err := normalizePrintSeal(blueBuf.Bytes())
	if err != nil {
		t.Fatalf("blue seal failed: %v", err)
	}
	blueOut, err := png.Decode(bytes.NewReader(blueRes))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, ca := blueOut.At(0, 0).RGBA(); ca != 0 {
		t.Fatalf("expected blue seal white border stripped, got alpha=%d", ca)
	}
	_, _, bl, ba := blueOut.At(blueOut.Bounds().Dx()/2, blueOut.Bounds().Dy()/2).RGBA()
	if ba < 60000 || bl < 40000 {
		t.Fatalf("expected blue ink preserved, got b=%d a=%d", bl, ba)
	}
}

func TestBuildStampedXLSXStructureAndSeal(t *testing.T) {
	sealImg := image.NewNRGBA(image.Rect(0, 0, 120, 120))
	for y := 10; y < 110; y++ {
		for x := 10; x < 110; x++ {
			sealImg.SetNRGBA(x, y, color.NRGBA{R: 210, G: 30, B: 30, A: 255})
		}
	}
	var sealBuf bytes.Buffer
	if err := png.Encode(&sealBuf, sealImg); err != nil {
		t.Fatal(err)
	}

	data, err := buildStampedXLSX(xlsxExportSpec{
		Title:        "订单信息",
		Organization: "天津助飞企业咨询管理有限公司",
		ExportedAt:   time.Date(2026, 12, 13, 15, 30, 0, 0, chinaTime),
		Columns:      []string{"订单号", "客户名称", "订单金额（元）"},
		Rows: [][]string{
			{"10", "星辰制造", "449.97"},
			{"11", "海河商贸 & Co.", "152.00"},
		},
		SealPNG: sealBuf.Bytes(),
	})
	if err != nil {
		t.Fatalf("buildStampedXLSX failed: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = content
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			var probe any
			if err := xml.Unmarshal(content, &probe); err != nil {
				t.Fatalf("malformed XML in %s: %v", f.Name, err)
			}
		}
	}

	required := []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"xl/workbook.xml",
		"xl/_rels/workbook.xml.rels",
		"xl/styles.xml",
		"xl/worksheets/sheet1.xml",
		"xl/worksheets/_rels/sheet1.xml.rels",
		"xl/drawings/drawing1.xml",
		"xl/drawings/_rels/drawing1.xml.rels",
		"xl/media/seal.png",
	}
	for _, name := range required {
		if len(files[name]) == 0 {
			t.Fatalf("missing required XLSX entry: %s", name)
		}
	}
	sheetXML := string(files["xl/worksheets/sheet1.xml"])
	for _, want := range []string{"订单信息", "天津助飞企业咨询管理有限公司", "2026-12-13", "海河商贸 &amp; Co.", `<drawing r:id="rId1"/>`} {
		if !strings.Contains(sheetXML, want) {
			t.Fatalf("sheet1.xml missing %q", want)
		}
	}
	drawingXML := string(files["xl/drawings/drawing1.xml"])
	if !strings.Contains(drawingXML, "<xdr:oneCellAnchor>") || !strings.Contains(drawingXML, `r:embed="rId1"`) {
		t.Fatalf("drawing1.xml missing expected anchor/embed: %s", drawingXML)
	}
	if _, err := png.Decode(bytes.NewReader(files["xl/media/seal.png"])); err != nil {
		t.Fatalf("embedded seal.png invalid: %v", err)
	}

	// Unstamped export should omit drawing and media entries cleanly.
	plain, err := buildStampedXLSX(xlsxExportSpec{
		Title:   "项目信息",
		Columns: []string{"项目编号"},
		Rows:    [][]string{{"11"}},
	})
	if err != nil {
		t.Fatalf("plain buildStampedXLSX failed: %v", err)
	}
	pzr, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range pzr.File {
		if strings.HasPrefix(f.Name, "xl/drawings/") || strings.HasPrefix(f.Name, "xl/media/") {
			t.Fatalf("unstamped XLSX should not include %s", f.Name)
		}
	}
}
