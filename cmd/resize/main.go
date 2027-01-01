// The sandbox accepts only image bytes and dimensions, with no host mounts.
package main

import (
	"crypto/sha256"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"strconv"
)

func resize(in io.Reader, out io.Writer, w, h int) error {
	if w < 1 || h < 1 || w > 16384 || h > 16384 || int64(w)*int64(h) > 40000000 {
		return fmt.Errorf("invalid target")
	}
	hash := sha256.New()
	stream := io.TeeReader(in, hash)
	src, _, err := image.Decode(stream)
	if err != nil {
		return err
	}
	if _, err = io.Copy(io.Discard, stream); err != nil {
		return err
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, src.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
		}
	}
	if _, err = out.Write(hash.Sum(nil)); err != nil {
		return err
	}
	return png.Encode(out, dst)
}
func main() {
	if len(os.Args) != 3 {
		os.Exit(2)
	}
	w, _ := strconv.Atoi(os.Args[1])
	h, _ := strconv.Atoi(os.Args[2])
	if err := resize(os.Stdin, os.Stdout, w, h); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
