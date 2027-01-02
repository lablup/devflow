package resultcount

type T struct{}

func two() (int, error) { return 0, nil }

func lookup() (string, bool, error) { return "", false, nil }

func named() (v string, ok bool, err error) { return }

type Finder interface{ Find() ([]int, bool, error) }

func three() (int, int, error) { return 0, 0, nil } // want `3 results, want at most 2 or \(T, bool, error\): return a struct`

func boolFirst() (bool, string, error) { return false, "", nil } // want `3 results`

func notError() (string, bool, int) { return "", false, 0 } // want `3 results`

func grouped() (a, b int, err error) { return } // want `3 results`

func four() (int, string, bool, error) { return 0, "", false, nil } // want `4 results`

func (T) method() (int, int, int) { return 0, 0, 0 } // want `3 results`

var _ = func() (int, int, int) { return 0, 0, 0 } // want `3 results`

type I interface {
	F() (int, int, int) // want `3 results`
}

type F func() (int, int, int) // want `3 results`
