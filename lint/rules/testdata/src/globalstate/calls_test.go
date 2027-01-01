package globalstate

import (
	. "log"
	logging "log/slog"
	"os"
	"testing"

	"globalstate/dep"
)

func TestCalls(t *testing.T) {
	_ = os.Setenv("A", "1")               // want `^os.Setenv changes the environment of the test process: pass the value as an argument or field, or set cmd.Env of a subprocess$`
	_ = os.Unsetenv("A")                  // want `os.Unsetenv changes the environment`
	os.Clearenv()                         // want `os.Clearenv changes the environment`
	_ = os.Chdir("..")                    // want `^os.Chdir changes the working directory of the test process: pass the directory as an argument, or set cmd.Dir of a subprocess$`
	t.Setenv("A", "1")                    // want `testing Setenv changes the environment`
	t.Chdir("..")                         // want `testing Chdir changes the working directory`
	(*testing.T).Setenv(t, "A", "1")      // want `testing Setenv`
	logging.SetDefault(logging.Default()) // want `^log/slog.SetDefault changes the default logger of the test process: pass a logger as an argument$`
	SetOutput(os.Stderr)                  // want `log.SetOutput changes the default logger`
	SetFlags(0)                           // want `log.SetFlags changes the default logger`
	SetPrefix("x")                        // want `log.SetPrefix changes the default logger`
	defer os.Clearenv()                   // want `os.Clearenv`
	logging.SetLogLoggerLevel(0)          // want `^log/slog.SetLogLoggerLevel changes the default logger`
	Default().SetOutput(os.Stderr)        // want `^log.Default\(\).SetOutput changes the default logger`
	Default().SetFlags(0)                 // want `log.Default\(\).SetFlags changes the default logger`
	(Default()).SetPrefix("x")            // want `log.Default\(\).SetPrefix changes the default logger`
}

func BenchmarkCalls(b *testing.B) {
	b.Setenv("A", "1") // want `testing Setenv`
	b.Chdir("..")      // want `testing Chdir`
}

func FuzzCalls(f *testing.F) {
	f.Setenv("A", "1") // want `testing Setenv`
	f.Chdir("..")      // want `testing Chdir`
}

type suite struct{ *testing.T }

func helper(tb testing.TB, s suite) {
	tb.Setenv("A", "1") // want `testing Setenv`
	tb.Chdir("..")      // want `testing Chdir`
	s.Setenv("A", "1")  // want `testing Setenv`
}

type environment struct{}

func (environment) Setenv(key, value string) {}

func SetDefault() {}

func TestSameName(t *testing.T) {
	var env dep.Env
	env.Setenv("A", "1")
	env.Chdir("..")
	_ = dep.Setenv("A", "1")
	environment{}.Setenv("A", "1")
	SetDefault()
	logger := New(os.Stderr, "", 0)
	logger.SetOutput(os.Stdout)
	logger.SetFlags(0)
	logger.SetPrefix("x")
	New(os.Stderr, "", 0).SetFlags(0)
	// A default logger held in a local variable is not followed.
	standard := Default()
	standard.SetOutput(os.Stdout)
	standard.SetFlags(0)
	standard.SetPrefix("x")
	_ = Default().Flags()
	os := environment{}
	os.Setenv("A", "1")
}
