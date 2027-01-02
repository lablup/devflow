package app // want `"App: internal/store.Store" in remaining of package internal/server/app is no longer a violation`

import (
	"example.com/app/internal/api/user"
	"example.com/app/internal/store"
)

// The assembly package constructs and passes implementations.
type App struct{ store *store.Store }

func New() (*App, *user.Handler) {
	s := &store.Store{}
	h, _ := user.NewHandler(s, *s)
	return &App{store: s}, h
}

func Store(a *App) *store.Store { return a.store }
