package main

import (
	"fmt"
	"os"

	"silk/internal/app"
)

// Release builds supply this through -ldflags.
var version = "dev"

func main() {
	if err := app.Run(os.Args[1:], os.Stdout, version); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
