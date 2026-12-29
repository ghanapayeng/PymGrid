package main

import (
	"os"

	"github.com/ghanapayeng/PymGrid/internal/command"
)

func main() {
	os.Exit(command.Run("pymgrid", os.Args[1:], os.Stdout, os.Stderr))
}
