package globalstate

import (
	"log/slog"
	"os"
	"testing"
)

func init() {
	shared = 1
	_ = os.Setenv("A", "1")
	func() { limit = 1 }()
}

func TestMain(m *testing.M) {
	shared = 2
	_ = os.Setenv("A", "1")
	slog.SetDefault(slog.Default())
	func() { limit = 2 }()
	code := m.Run()
	shared = 0
	os.Exit(code)
}

type setup struct{}

// A method named init is not the init function.
func (setup) init() {
	limit = 1 // want `package variable limit`
}
