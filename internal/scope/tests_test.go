package scope

import (
	"slices"
	"testing"
)

func TestNameMatches(t *testing.T) {
	tracked := []string{
		"web/src/a.test.ts", "web/src/a.test.tsx", "web/pkg/src/a.test.ts", "web/app/src/a.test.tsx",
		"web/src/b.test.ts", "other/src/a.test.ts",
	}
	got := NameMatches("web", []string{"web/src/a.test.ts"}, tracked)
	if want := []string{"src/a.test.tsx", "pkg/src/a.test.ts", "app/src/a.test.tsx"}; !slices.Equal(got, want) {
		t.Fatal(got)
	}
	// With the root app, "src/a.test.tsx" would also exclude the changed file of app.
	got = NameMatches("web", []string{"web/src/a.test.ts", "web/app/src/a.test.tsx"}, tracked)
	if want := []string{"pkg/src/a.test.ts"}; !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
