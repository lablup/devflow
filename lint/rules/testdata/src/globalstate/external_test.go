package globalstate_test

import (
	"testing"

	"globalstate/dep"
)

func TestExternal(t *testing.T) {
	dep.Limit = 1 // want `package variable dep.Limit`
}
