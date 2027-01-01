package plan

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/lablup/devflow/config"
)

// maxTiming is the longest timing, in seconds, that counts: one day.
const maxTiming = 24 * 60 * 60

// usable reports whether a recorded timing counts. Others are treated as missing
// and not as an error: timings only group the targets and never decide a pass.
func usable(seconds float64) bool {
	return seconds >= 0 && seconds <= maxTiming
}

// Estimate sets the expected run time of each target from timings, seconds per
// target name. A target without a usable timing gets the median of the targets that
// have one, or of all timings if none has.
func Estimate(targets []Target, timings map[string]float64) {
	var known []float64
	for _, t := range targets {
		if s, ok := timings[t.Name]; ok && usable(s) {
			known = append(known, s)
		}
	}
	if len(known) == 0 {
		for _, s := range timings {
			if usable(s) {
				known = append(known, s)
			}
		}
	}
	fallback := median(known)
	for i := range targets {
		s, ok := timings[targets[i].Name]
		if !ok || !usable(s) {
			s = fallback
		}
		targets[i].EstimateSeconds = s
	}
}

// median sorts values and returns their median, or 0 without values.
func median(values []float64) float64 {
	n := len(values)
	if n == 0 {
		return 0
	}
	slices.Sort(values)
	if n%2 == 1 {
		return values[n/2]
	}
	return (values[n/2-1] + values[n/2]) / 2
}

// Split divides targets into groups of similar expected run time, and says why
// it made that many. There are no groups without targets, and no group is empty.
func Split(targets []Target, split config.Split) (groups []Group, why string) {
	// Longest first, which also fixes the order of the sum.
	sorted := slices.Clone(targets)
	slices.SortFunc(sorted, func(a, b Target) int {
		return cmp.Or(cmp.Compare(b.EstimateSeconds, a.EstimateSeconds), cmp.Compare(a.Name, b.Name))
	})
	var total float64
	for _, t := range sorted {
		total += t.EstimateSeconds
	}
	minutes := total / 60

	n := 0
	if len(sorted) > 0 {
		// Limited as a float: the quotient may not fit an int.
		limit := float64(min(split.MaxGroups, len(sorted)))
		n = int(max(1, min(limit, math.Ceil(minutes/split.TargetMinutes))))
	}
	groups = make([]Group, n)
	sums := make([]float64, n)
	for i := range groups {
		groups[i].Name = strconv.Itoa(i + 1)
	}
	for i, t := range sorted {
		// The first n targets open one group each, so that none stays empty
		// when some take no time.
		g := i
		if i >= n {
			g = slices.Index(sums, slices.Min(sums))
		}
		groups[g].Targets = append(groups[g].Targets, t)
		sums[g] += t.EstimateSeconds
	}
	for _, g := range groups {
		slices.SortFunc(g.Targets, func(a, b Target) int { return cmp.Compare(a.Name, b.Name) })
	}
	why = fmt.Sprintf("%d groups (estimated %.2f min in total, target %g min per group, at most %d groups)",
		n, minutes, split.TargetMinutes, split.MaxGroups)
	return groups, why
}
