package order // want `"Handler: internal/store.Promoted" in remaining of package internal/api/order is no longer a violation: delete the line - "Handler: internal/store.Promoted"`

import "example.com/app/internal/store"

type reader interface{ Get() }

// Handler keeps the listed use of Store; the use of Promoted is fixed.
type Handler struct {
	store    *store.Store
	promoted reader
}

func (h Handler) Set(s *store.Store) {} // want `"Handler.Set: internal/store.Store"`
