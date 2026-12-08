package media

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestPrepareMakesThumbnailAndKeepsTransparency(t *testing.T) {
	var source bytes.Buffer
	picture := image.NewNRGBA(image.Rect(0, 144, 1440, 864))
	picture.SetNRGBA(0, 144, color.NRGBA{R: 255, A: 128})
	if err := png.Encode(&source, picture); err != nil {
		t.Fatal(err)
	}
	got, err := Prepare(source.Bytes())
	if err != nil || got.ContentType != "image/png" {
		t.Fatalf("unexpected encoding: %s, %v", got.ContentType, err)
	}
	for _, variant := range []struct {
		body          []byte
		width, height int
	}{{got.Full, 1280, 640}, {got.Thumb, 360, 180}} {
		decoded, err := png.Decode(bytes.NewReader(variant.body))
		if err != nil {
			t.Fatal(err)
		}
		if size := decoded.Bounds().Size(); size != image.Pt(variant.width, variant.height) {
			t.Fatalf("unexpected image size: %v", size)
		}
		if _, _, _, a := decoded.At(variant.width-1, variant.height-1).RGBA(); a != 0 {
			t.Fatal("transparent background was lost")
		}
	}
}

func TestPrepareRejectsNonImage(t *testing.T) {
	if _, err := Prepare([]byte("<svg/>")); err == nil {
		t.Fatal("non-raster content must be rejected")
	}
}
