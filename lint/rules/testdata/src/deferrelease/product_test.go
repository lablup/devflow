package deferrelease

func inTest(c closer) {
	_ = c.Close() // want `Close of c outside defer`
}
