package globalstate

import (
	"log"
	"log/slog"
	"os"
)

var (
	limit  int
	names  = map[string]int{}
	list   []int
	config struct {
		name string
		tags []string
	}
	pointer  = &limit
	current  *struct{ name string }
	table    [2]struct{ n int }
	anything any
)

// Run changes global state outside a test file, which is not reported.
func Run() {
	_ = os.Setenv("A", "1")
	_ = os.Chdir("..")
	slog.SetDefault(slog.Default())
	log.SetFlags(0)
	limit = 1
}
