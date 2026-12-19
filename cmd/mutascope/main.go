// Command mutascope is a companion to Mutagen file synchronization.
package main

import (
	"os"

	"github.com/frnhr/mutascope/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
