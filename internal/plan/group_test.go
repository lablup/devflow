package plan

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lablup/devflow/config"
)

var defaults = config.Split{MaxGroups: config.DefaultMaxGroups, TargetMinutes: config.DefaultTargetMinutes}

// targets makes targets "a", "b", ... with the expected seconds.
func targets(seconds ...float64) []Target {
	out := []Target{}
	for i, s := range seconds {
		out = append(out, Target{Name: string(rune('a' + i)), EstimateSeconds: s})
	}
	return out
}

// names spells the groups as "1:a,b 2:c".
func names(groups []Group) string {
	var out []string
	for _, g := range groups {
		var members []string
		for _, t := range g.Targets {
			members = append(members, t.Name)
		}
		out = append(out, g.Name+":"+strings.Join(members, ","))
	}
	return strings.Join(out, " ")
}

func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		split config.Split
		in    []Target
		want  string
	}{
		{"no targets", defaults, targets(), ""},
		{"20 minutes", defaults, targets(300, 300, 240, 180, 180), "1:a,e 2:b 3:c,d"},
		{"60 minutes", defaults, targets(600, 600, 600, 600, 600, 600), "1:a,e 2:b,f 3:c 4:d"},
		{"exact multiple", defaults, targets(420, 420), "1:a 2:b"},
		{"longest first", defaults, targets(60, 120, 600), "1:c 2:a,b"},
		{"fewer targets than groups", defaults, targets(3600, 3600), "1:a 2:b"},
		{"under the target", defaults, targets(1, 2, 3), "1:a,b,c"},
		{"all zero", defaults, targets(0, 0, 0), "1:a,b,c"},
		{"zeros after a long one", defaults, targets(0, 1000, 0, 0), "1:b 2:a,d 3:c"},
		{"limit", config.Split{MaxGroups: 1, TargetMinutes: 7}, targets(600, 600), "1:a,b"},
		{"tiny target", config.Split{MaxGroups: 2, TargetMinutes: 1e-300}, targets(1e10, 1e10, 1e10), "1:a,c 2:b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups, why := Split(tc.in, tc.split)
			if got := names(groups); got != tc.want {
				t.Fatalf("got %q, want %q (%s)", got, tc.want, why)
			}
			if groups == nil {
				t.Fatal("groups is nil")
			}
		})
	}
}

func TestSplitReason(t *testing.T) {
	for want, in := range map[string][]Target{
		"0 groups (estimated 0.00 min in total, target 7 min per group, at most 4 groups)":  targets(),
		"3 groups (estimated 20.00 min in total, target 7 min per group, at most 4 groups)": targets(400, 400, 400),
		"4 groups (estimated 60.00 min in total, target 7 min per group, at most 4 groups)": targets(900, 900, 900, 900),
	} {
		if _, why := Split(in, defaults); why != want {
			t.Errorf("got %q, want %q", why, want)
		}
	}
}

// Every target is in exactly one group, and the order of the input does not
// change the groups.
func TestSplitKeepsTargets(t *testing.T) {
	var in []Target
	for i := range 50 {
		name := fmt.Sprintf("p%02d", i)
		in = append(in, Target{Name: name, Hash: "h" + name, EstimateSeconds: float64(i % 7 * 30)})
	}
	original := slices.Clone(in)
	groups, _ := Split(in, defaults)
	if !reflect.DeepEqual(in, original) {
		t.Fatal("the input was changed")
	}
	var got []Target
	for _, g := range groups {
		got = append(got, g.Targets...)
	}
	slices.SortFunc(got, func(a, b Target) int { return strings.Compare(a.Name, b.Name) })
	if !reflect.DeepEqual(got, original) {
		t.Fatalf("got %+v", got)
	}
	slices.Reverse(in)
	if again, _ := Split(in, defaults); !reflect.DeepEqual(again, groups) {
		t.Fatalf("got %s, then %s", names(groups), names(again))
	}
}

// A timing out of range does not distort the estimates or the number of groups.
func TestUnusableTimings(t *testing.T) {
	for name, bad := range map[string]float64{"negative": -5000, "huge": 1e308} {
		t.Run(name, func(t *testing.T) {
			in := targets(0, 0, 0)
			// z is not selected and does not count either.
			Estimate(in, map[string]float64{"a": bad, "b": 600, "c": 300, "z": bad})
			got := []float64{in[0].EstimateSeconds, in[1].EstimateSeconds, in[2].EstimateSeconds}
			if want := []float64{450, 600, 300}; !slices.Equal(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
			// 1350 seconds at 420 per group are 4 groups, limited by the 3 targets.
			if groups, why := Split(in, defaults); len(groups) != 3 {
				t.Fatalf("got %q (%s)", names(groups), why)
			}
		})
	}
}

func TestEstimate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timings map[string]float64
		want    []float64
	}{
		{"recorded", map[string]float64{"a": 1, "b": 2, "c": 3}, []float64{1, 2, 3}},
		{"median of the selected, odd", map[string]float64{"a": 5, "z": 100}, []float64{5, 5, 5}},
		{"median of the selected, even", map[string]float64{"a": 10, "b": 30, "z": 900}, []float64{10, 30, 20}},
		{"median of all timings", map[string]float64{"x": 1, "y": 7, "z": 100}, []float64{7, 7, 7}},
		{"no timings", nil, []float64{0, 0, 0}},
		{"one day counts", map[string]float64{"a": 86400, "b": 0, "c": 86401}, []float64{86400, 0, 43200}},
		{"no usable timings", map[string]float64{"a": -1, "z": 1e308}, []float64{0, 0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := targets(-1, -1, -1)
			Estimate(in, tc.timings)
			got := []float64{in[0].EstimateSeconds, in[1].EstimateSeconds, in[2].EstimateSeconds}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
