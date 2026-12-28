// Modifications Copyright 2026 Alberto Cavalcante. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

// Package spell defines a simple spelling checker for use in attribute errors
// such as "no such field .foo; did you mean .food?".
package spell

import (
	"strings"
	"unicode"
)

// Nearest returns the element of candidates
// nearest to x using the Levenshtein metric,
// or "" if none were promising.
func Nearest(x string, candidates []string) string {
	x = fold(x)

	var best string
	bestD := (len(x) + 1) / 2 // allow up to 50% typos
	for _, c := range candidates {
		d := levenshtein(x, fold(c), bestD)
		if d < bestD {
			bestD = d
			best = c
		}
	}
	return best
}

// Ignore underscores and case when matching.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '_' {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

// Index reuses global spelling candidates across lookups in one resolver.
// The zero value is ready for use.
type Index struct {
	byLength map[int][]candidate
	memo     map[string]match
}

type candidate struct {
	name, folded string
}

type match struct {
	name string
	dist int
}

// Add registers a global. Even an equal-distance name can change a hint.
func (idx *Index) Add(name string) {
	if idx.byLength == nil {
		idx.byLength = make(map[int][]candidate)
	}
	s := fold(name)
	idx.byLength[len(s)] = append(idx.byLength[len(s)], candidate{name, s})
	idx.memo = nil
}

// Nearest is like Nearest on the sorted union of globals and locals.
// Only global results, including misses, are shared between scopes.
func (idx *Index) Nearest(x string, locals []string) string {
	x = fold(x)
	best, ok := idx.memo[x]
	if !ok {
		limit := (len(x) + 1) / 2
		best.dist = limit
		for length, names := range idx.byLength {
			// Each insertion or deletion changes the byte length by one.
			if abs(len(x)-length) >= limit {
				continue
			}
			for _, c := range names {
				best.consider(x, c.name, c.folded)
			}
		}
		if idx.memo == nil {
			idx.memo = make(map[string]match)
		}
		idx.memo[x] = best
	}
	for _, name := range locals {
		best.consider(x, name, fold(name))
	}
	return best.name
}

func (best *match) consider(x, name, folded string) {
	d := levenshtein(x, folded, best.dist)
	// The initial bound is exclusive. Once a match exists, break ties
	// by the original spelling, independently of map iteration order.
	if d < best.dist || d == best.dist && name < best.name {
		best.name, best.dist = name, d
	}
}

// levenshtein returns the non-negative Levenshtein edit distance
// between the byte strings x and y.
//
// If the computed distance exceeds max,
// the function may return early with an approximate value > max.
func levenshtein(x, y string, max int) int {
	// This implementation is derived from one by Laurent Le Brun in
	// Bazel that uses the single-row space efficiency trick
	// described at bitbucket.org/clearer/iosifovich.

	// Let x be the shorter string.
	if len(x) > len(y) {
		x, y = y, x
	}

	// Remove common prefix.
	for i := 0; i < len(x); i++ {
		if x[i] != y[i] {
			x = x[i:]
			y = y[i:]
			break
		}
	}
	if x == "" {
		return len(y)
	}

	if d := abs(len(x) - len(y)); d > max {
		return d // excessive length divergence
	}

	row := make([]int, len(y)+1)
	for i := range row {
		row[i] = i
	}

	for i := 1; i <= len(x); i++ {
		row[0] = i
		best := i
		prev := i - 1
		for j := 1; j <= len(y); j++ {
			a := prev + b2i(x[i-1] != y[j-1]) // substitution
			b := 1 + row[j-1]                 // deletion
			c := 1 + row[j]                   // insertion
			k := min(a, min(b, c))
			prev, row[j] = row[j], k
			best = min(best, k)
		}
		if best > max {
			return best
		}
	}
	return row[len(y)]
}

func b2i(b bool) int {
	if b {
		return 1
	} else {
		return 0
	}
}

func abs(x int) int {
	if x >= 0 {
		return x
	} else {
		return -x
	}
}
