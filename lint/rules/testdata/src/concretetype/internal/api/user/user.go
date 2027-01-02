package user

import (
	"example.com/app/internal/clients/mail"
	"example.com/app/internal/other"
	"example.com/app/internal/store"
)

type getter interface{ Get() }

// Own interfaces, values and types of unlisted packages pass.
type Allowed struct {
	store  getter
	reader store.Reader
	row    store.Row
	hidden store.Hidden
	kind   store.Kind
	thing  other.Thing
}

func NewAllowed(s getter, rows []store.Row) (store.Reader, error) { return s, nil }

type Handler struct {
	store  *store.Store                   // want `"Handler: internal/store.Store" uses a concrete type`
	client mail.Client                    // want `"Handler: internal/clients/mail.Client" uses a concrete type`
	list   []*store.Store                 // want `"Handler: internal/store.Store"`
	byName map[string]chan store.Promoted // want `"Handler: internal/store.Promoted"`
	box    *store.Box[int]                // want `"Handler: internal/store.Box"`
	alias  store.Alias                    // want `"Handler: internal/store.Store"`
	boxes  generic[store.Store]           // want `"Handler: internal/store.Store"`
	nested struct {
		s store.Store // want `"Handler: internal/store.Store"`
	}
	call func(func(*store.Store)) // want `"Handler: internal/store.Store"`
}

type Embedding struct {
	*store.Store // want `"Embedding: internal/store.Store"`
}

type local = store.Store

type generic[T any] struct{ v T }

func NewHandler(
	s *store.Store, // want `"NewHandler: internal/store.Store"`
	l local, // want `"NewHandler: internal/store.Store"`
	all ...*store.Store, // want `"NewHandler: internal/store.Store"`
) (
	*Handler,
	*store.Store, // want `"NewHandler: internal/store.Store"`
) {
	return nil, nil
}

func (h *Handler) Use(s *store.Store) {} // want `"Handler.Use: internal/store.Store"`

func (g generic[T]) Use(s *store.Store) {} // want `"generic.Use: internal/store.Store"`

type Func func(*store.Store) // want `"Func: internal/store.Store"`

type Source interface {
	Open() *store.Store // want `"Source: internal/store.Store"`
}

var first, second func(*store.Store) // want `"first: internal/store.Store"`

var literal = func(*store.Store) {} // want `"literal: internal/store.Store"`

// The types of variables are not checked.
var global *store.Store

func body() {
	var s *store.Store = store.Open()
	_ = s
	_ = func(*store.Store) {} // want `"body: internal/store.Store"`
}
