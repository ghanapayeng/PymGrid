package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/ghanapayeng/PymGrid/internal/resize"
)

func main() {
	if len(os.Args) != 3 {
		os.Exit(2)
	}
	w, _ := strconv.Atoi(os.Args[1])
	h, _ := strconv.Atoi(os.Args[2])
	if err := resize.Encode(os.Stdin, os.Stdout, w, h); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
