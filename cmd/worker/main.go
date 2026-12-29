package main

import (
	"os"

	"github.com/ghanapayeng/PymGrid/internal/command"
)

func main() {
	os.Exit(command.Run("worker", os.Args[1:], os.Stdout, os.Stderr))
}
