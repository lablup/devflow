package sub

import "sync"

func start(wg *sync.WaitGroup, f func()) {
	go f()
	wg.Go(f)
}
