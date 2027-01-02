package app // want `remaining of package internal/server/app lists uses that are no longer violations: delete these lines\n- "App: internal/store.Store"$`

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
