// Package command provides common startup flags for PymGrid binaries.
package command

import (
	"flag"
	"fmt"
	"io"
)

// Version can be set at build time with -ldflags -X.
var Version = "dev"

func Run(name string, args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	version := flags.Bool("version", false, "print the build version")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "%s: unexpected argument %q\n", name, flags.Arg(0))
		return 2
	}
	if *version {
		fmt.Fprintln(out, name, Version)
	} else {
		flags.Usage()
	}
	return 0
}
