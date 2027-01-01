package plan

// Split divides targets into groups: one group, or none without targets.
func Split(targets []Target) []Group {
	if len(targets) == 0 {
		return []Group{}
	}
	return []Group{{Name: "1", Targets: targets}}
}
