// Package dep is imported by the test data.
package dep

var (
	Limit  int
	Names  = map[string]int{}
	Config struct{ Name string }
)

// Setenv has the name of os.Setenv.
func Setenv(key, value string) error { return nil }

type Env struct{}

func (Env) Setenv(key, value string) {}

func (Env) Chdir(dir string) {}
