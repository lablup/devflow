package vars

import (
	"errors"
	"fmt"
)

const limit = 3

var size = 3 // want "package variable size: use a const"

var (
	a    = 1    // want "package variable a"
	b, c = 2, 3 // want "package variable b, c"
)

type I interface{ M() }

type T struct{}

func (T) M() {}

var _ I = T{} // want "package variable _"

var _ = func() int { return 0 } // want "package variable _"

var ErrNotFound = errors.New("not found")

var (
	ErrBad   = fmt.Errorf("bad: %d", limit)
	ErrOther = errors.New("other")
)

var ErrWrapped = wrap(errors.New("x")) // want "package variable ErrWrapped"

var notFound = errors.New("x") // want "package variable notFound"

var ErrNil error // want "package variable ErrNil"

func wrap(err error) error { return err }

func local() {
	var x = 1
	_ = x
}
