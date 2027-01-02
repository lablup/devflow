package tagged

import "example.com/app/internal/store"

// The listed use is in tagged_excluded.go, so the entry is not reported; a new use is.
type Handler struct {
	promoted *store.Promoted // want `"Handler: internal/store.Promoted" uses a concrete type`
}
