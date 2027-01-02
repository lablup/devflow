package main

import "sync"

var mu sync.Mutex

func main() {
	mu.Lock()   // want `Lock of mu is not followed by defer Unlock`
	mu.Unlock() // want `Unlock of mu outside defer`
}
