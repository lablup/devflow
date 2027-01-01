package globalstate

import (
	"testing"

	"globalstate/dep"
	. "globalstate/dep"
)

var shared int

type box struct{ n int }

func TestRestore(t *testing.T) {
	old := limit
	limit = 3 // want `^write to package variable limit: pass the value as an argument or field$`
	t.Cleanup(func() {
		limit = old // want `write to package variable limit`
	})
}

func TestWrites(t *testing.T) {
	limit += 1             // want `package variable limit`
	limit++                // want `package variable limit`
	limit--                // want `package variable limit`
	(limit) = 1            // want `package variable limit`
	names["a"] = 1         // want `package variable names`
	names["a"]++           // want `package variable names`
	list[0] = 1            // want `package variable list`
	list[1:][0] = 1        // want `package variable list`
	list = append(list, 1) // want `package variable list`
	config.name = "a"      // want `package variable config`
	config.tags[0] = "a"   // want `package variable config`
	*pointer = 1           // want `package variable pointer`
	current.name = "a"     // want `package variable current`
	(*current).name = "a"  // want `package variable current`
	*&limit = 1            // want `package variable limit`
	table[0].n = 1         // want `package variable table`
	anything.(*box).n = 1  // want `package variable anything`
	delete(names, "a")     // want `package variable names`
	clear(names)           // want `package variable names`
	clear(list)            // want `package variable list`
	shared = 1             // want `package variable shared`
	limit, shared = 1, 2   // want `package variable limit` `package variable shared`
	for limit = range 3 {  // want `package variable limit`
	}
	for _, shared = range list { // want `package variable shared`
	}
}

func TestImported(t *testing.T) {
	dep.Limit = 1          // want `^write to package variable dep.Limit: `
	dep.Names["a"] = 1     // want `package variable dep.Names`
	dep.Config.Name = "a"  // want `package variable dep.Config`
	delete(dep.Names, "a") // want `package variable dep.Names`
	Limit++                // want `package variable dep.Limit`
}

var declared, other = 1, map[string]int{}

var _ = limit

var closure = func() {
	limit = 1 // want `package variable limit`
}

func TestLocals(t *testing.T) {
	limit := 0
	limit = 1
	limit++
	names := map[string]int{}
	names["a"] = 1
	delete(names, "a")
	clear(names)
	var local struct {
		config  struct{ name string }
		current *int
	}
	local.config.name = "a"
	*local.current = 1
	var x int
	p := &x
	*p = 1
	_ = shared
	_, x = shared, shared
	// Aliases are not followed.
	alias := &shared
	*alias = 1
	shadow := dep.Names
	shadow["a"] = 1
	for i := range list {
		_ = i
	}
}
