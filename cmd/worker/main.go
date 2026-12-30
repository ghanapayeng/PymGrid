package main

import (
	"fmt"
	"os"

	"github.com/ghanapayeng/PymGrid/internal/command"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "run" {
		if err := run(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 1 || os.Args[1] == "--help" {
		fmt.Fprintln(os.Stderr, "Usage: worker run NAME")
	}
	os.Exit(command.Run("worker", os.Args[1:], os.Stdout, os.Stderr))
}
