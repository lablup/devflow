package mail // want `remaining of package internal/clients/mail lists uses that are no longer violations: delete these lines\n- "Gone: internal/store.Store"$`

import "example.com/app/internal/store"

// Client is an implementation.
type Client struct {
	store *store.Store // want `"Client: internal/store.Store" uses a concrete type of another package`
}

func (*Client) Send() {}
