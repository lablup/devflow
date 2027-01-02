package mail // want `"Gone: internal/store.Store" in remaining of package internal/clients/mail is no longer a violation`

import "example.com/app/internal/store"

// Client is an implementation.
type Client struct {
	store *store.Store // want `"Client: internal/store.Store" uses a concrete type of another package`
}

func (*Client) Send() {}
