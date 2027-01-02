package main

import (
	// register the profiles
	_ "net/http/pprof" // want `blank import "net/http/pprof"`
)

func main() {}
