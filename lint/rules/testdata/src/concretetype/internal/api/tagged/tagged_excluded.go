//go:build excluded

package tagged

import "example.com/app/internal/store"

type Excluded struct{ store *store.Store }
