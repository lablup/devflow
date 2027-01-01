// Command devflow plans, runs and judges the checks of a repository.
package main

import (
	"os"

	"github.com/lablup/devflow/internal/cli"
)

func main() {
	os.Exit(cli.Run(".", os.Args[1:], os.Stdout, os.Stderr))
}
