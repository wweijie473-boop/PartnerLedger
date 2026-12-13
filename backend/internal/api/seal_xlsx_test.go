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
	_, _, _, cornerAlpha := decoded.At(0, 0).RGBA()
	if cornerAlpha != 0 {
		t.Fatalf("expected white paper corner to become transparent, got alpha=%d", cornerAlpha)
	}
	r, g, _, centerAlpha := decoded.At(20, 20).RGBA()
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
