package checked

type T struct{ v any } // want "any: declare a concrete type"

type M map[string]any // want "any"

type A = any // want "any"

type I interface{} // want `interface\{\}: declare a concrete type`

type C[K comparable, V any] struct{}

func (C[K, V]) Method() {}

type Number interface{ ~int | ~string }

type Named interface{ Number }

func param(v any) {} // want "any"

func variadic(v ...interface{}) {} // want `interface\{\}`

func result() any { return nil } // want "any"

func argument(c C[string, any]) {} // want "any"

func convert(v int) { _ = any(v) } // want "any"

func generic[T any, U interface{}](t T, u U) {}

type scanner struct{}

func (s *scanner) Scan(src any) error { return nil }

type slice struct{}

func (s *slice) Scan(src []any) error { return nil } // want "any"

func Scan(src any) error { return nil } // want "any"

func local() int {
	any := 1
	return any
}

func named(any int) int { return any }
