package order // want `remaining of package internal/api/order lists uses that are no longer violations: delete these lines\n- "Handler: internal/store.Promoted"\n- "Gone: internal/store.Store"$`

import "example.com/app/internal/store"

type reader interface{ Get() }

// Handler keeps the listed use of Store; the use of Promoted is fixed.
type Handler struct {
	store    *store.Store
	promoted reader
}

func (h Handler) Set(s *store.Store) {} // want `"Handler.Set: internal/store.Store"`
