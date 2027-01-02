package start

import "sync"

type group struct{}

func (group) Go(func() error)         {}
func (group) TryGo(func() error) bool { return true }

type runner struct{}

func (runner) Go(int)               {}
func (runner) TryGo(string, func()) {}

func work() {}

func start(g group, r runner) {
	go work()      // want "go statement: start goroutines in a package that goroutine.allow lists"
	go func() {}() // want "go statement"
	var wg sync.WaitGroup
	wg.Go(work)                          // want "Go call starts a goroutine"
	g.Go(func() error { return nil })    // want "Go call starts a goroutine"
	g.TryGo(func() error { return nil }) // want "TryGo call starts a goroutine"
	r.Go(1)
	r.TryGo("name", work)
	work()
}
