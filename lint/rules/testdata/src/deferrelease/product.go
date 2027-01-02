package deferrelease

import (
	"context"
	"sync"
)

type closer interface{ Close() error }

type T struct {
	mu     sync.Mutex
	other  sync.Mutex
	rw     sync.RWMutex
	c      closer
	cancel context.CancelFunc
}

func (t *T) goodLock() {
	t.mu.Lock()
	defer t.mu.Unlock()
}

func (t *T) goodRLock() {
	t.rw.RLock()
	defer t.rw.RUnlock()
}

func (t *T) goodBranch(b bool) {
	if b {
		t.mu.Lock()
		defer t.mu.Unlock()
	}
}

func (t *T) goodFuncLiteral() (err error) {
	defer func() { err = t.c.Close() }()
	return nil
}

func goodClose(c closer) {
	defer c.Close()
}

func goodCancel(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_ = ctx
}

func goodReturnedCancel(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(ctx, 1)
	return ctx, cancel
}

func goodCompositeCancel(ctx context.Context) T {
	_, cancel := context.WithCancel(ctx)
	return T{cancel: cancel}
}

func (t *T) goodStoredCancel(ctx context.Context) {
	_, cancel := context.WithCancel(ctx)
	t.cancel = cancel
}

func (t *T) Close() error {
	return t.c.Close()
}

func (t *T) Stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	_ = t.c.Close()
}

func goodCleanup(t interface{ Cleanup(func()) }, c closer) {
	t.Cleanup(func() { _ = c.Close() })
}

func (t *T) earlyUnlock() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.mu.Unlock() // want `Unlock of t.mu outside defer: defer the release`
}

func (t *T) missingDefer() {
	t.mu.Lock()   // want `Lock of t.mu is not followed by defer Unlock: add defer t.mu.Unlock\(\)`
	t.mu.Unlock() // want `Unlock of t.mu outside defer`
}

func (t *T) statementBetween() {
	t.mu.Lock() // want `Lock of t.mu is not followed by defer Unlock`
	_ = t
	defer t.mu.Unlock()
}

func (t *T) otherReceiver() {
	t.mu.Lock() // want `Lock of t.mu is not followed by defer Unlock`
	defer t.other.Unlock()
}

func (t *T) rlockWithUnlock() {
	t.rw.RLock() // want `RLock of t.rw is not followed by defer RUnlock`
	defer t.rw.Unlock()
}

func (t *T) unlockInClosure() {
	t.mu.Lock()
	defer t.mu.Unlock()
	func() {
		t.mu.Unlock() // want `Unlock of t.mu outside defer`
	}()
}

func lockInCases(t *T, n int, done chan struct{}) {
	switch n {
	case 0:
		t.mu.Lock() // want `Lock of t.mu is not followed by defer Unlock`
	}
	select {
	case <-done:
		t.mu.Lock() // want `Lock of t.mu is not followed by defer Unlock`
	}
}

func closeOutside(c closer) {
	_ = c.Close() // want `Close of c outside defer`
}

func rollbackOutside(tx interface{ Rollback(context.Context) error }) {
	_ = tx.Rollback(context.Background()) // want `Rollback of tx outside defer`
}

func releaseOutside(r interface{ Release() }) {
	r.Release() // want `Release of r outside defer`
}

func closeInClosure(c closer) {
	func() { _ = c.Close() }() // want `Close of c outside defer`
}

func (t *T) closeOfField() {
	_ = t.c.Close() // want `Close of t.c outside defer`
}

type U struct{}

func (u *U) Close(c closer) {
	_ = c.Close() // want `Close of c outside defer`
}

func cancelLate(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx) // want `cancel function cancel is not followed by defer cancel\(\): add it`
	_ = ctx
	defer cancel()
}

func cancelCalled(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_ = ctx
	cancel() // want `cancel function cancel called outside defer`
}
