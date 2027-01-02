package main

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/ghanapayeng/PymGrid/internal/resize"
)

func TestResize(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	src.Set(2, 2, color.White)
	for _, format := range []string{"jpeg", "png"} {
		var in, out bytes.Buffer
		if format == "jpeg" {
			jpeg.Encode(&in, src, nil)
		} else {
			png.Encode(&in, src)
		}
		hash := sha256.Sum256(in.Bytes())
		if err := resize.Encode(&in, &out, 2, 2); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out.Next(32), hash[:]) {
			t.Fatal("digest")
		}
		result, err := png.Decode(&out)
		if err != nil || result.Bounds() != image.Rect(0, 0, 2, 2) {
			t.Fatal("size", err)
		}
		r, _, _, _ := result.At(1, 1).RGBA()
		if r < 40000 {
			t.Fatal("unexpected pixel")
		}
	}
}
