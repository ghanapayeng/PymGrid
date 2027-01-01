package main

import (
	"fmt"
	"github.com/ghanapayeng/PymGrid/internal/resize"
	"io"
	"os"
	"strconv"
)

func resizeImage(in io.Reader, out io.Writer, w, h int) error { return resize.Encode(in, out, w, h) }
func main() {
	if len(os.Args) != 3 {
		os.Exit(2)
	}
	w, _ := strconv.Atoi(os.Args[1])
	h, _ := strconv.Atoi(os.Args[2])
	if err := resizeImage(os.Stdin, os.Stdout, w, h); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
