package sub

func start(f func()) {
	go f() // want "go statement"
}
