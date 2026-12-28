// Copyright (c) 2026 Alberto Cavalcante. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package spell

import (
	"sort"
	"testing"
)

// resolverNearest is the resolver's original behavior: it sorts all visible
// names before asking Nearest to choose the first closest candidate.
func resolverNearest(x string, globals, locals []string) string {
	names := append([]string(nil), globals...)
	names = append(names, locals...)
	sort.Strings(names)
	return Nearest(x, names)
}

func TestIndexNearest(t *testing.T) {
	tests := []struct {
		name    string
		globals []string
		locals  []string
		queries []string
	}{
		{"empty", nil, nil, []string{"", "missing", "_"}},
		{"case and underscores", []string{"Foo_Bar", "fooBar", "FOO_BAR", "other"}, []string{"foo_bar"}, []string{"foobar", "FOO__BAR", "foo_baz"}},
		{"unicode", []string{"Éclair", "é_clair", "日本語", "Ångström"}, []string{"éclair", "日本人"}, []string{"ÉCLAIR", "日本語", "日本文", "ångström"}},
		{"ties and duplicates", []string{"cat", "bat", "cat"}, []string{"hat", "bat"}, []string{"mat", "cat", "dat"}},
		{"thresholds", []string{"", "a", "ab", "abc", "abcd", "abxy", "verylongname"}, nil, []string{"", "_", "a", "z", "ab", "zz", "abcd", "abcz", "abzz", "verylongnam"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var index Index
			for _, name := range tt.globals {
				index.Add(name)
			}
			for _, query := range tt.queries {
				want := resolverNearest(query, tt.globals, tt.locals)
				// Repetition also exercises any memoized result.
				for i := 0; i < 2; i++ {
					if got := index.Nearest(query, tt.locals); got != want {
						t.Errorf("Nearest(%q, %q) = %q, want %q", query, tt.locals, got, want)
					}
				}
			}
		})
	}
}

func TestIndexScopeAndGlobalChanges(t *testing.T) {
	var index Index
	var globals []string
	check := func(query string, locals []string) {
		t.Helper()
		want := resolverNearest(query, globals, locals)
		if got := index.Nearest(query, locals); got != want {
			t.Errorf("Nearest(%q, %q), globals %q = %q, want %q", query, locals, globals, got, want)
		}
	}
	add := func(name string) {
		index.Add(name)
		globals = append(globals, name)
	}

	// Cache a miss, then introduce a matching global.
	check("widget", nil)
	add("widget")
	check("widget", nil)

	// Cache a result, then add a lexically earlier equal-distance candidate.
	add("cat")
	check("mat", nil)
	add("bat")
	check("mat", nil)

	// Change the same backing slice and return to earlier scopes.
	locals := []string{"hat"}
	check("mat", locals)
	locals[0] = "aat"
	check("mat", locals)
	check("mat", []string{"hat"})
	check("mat", nil)
	check("mat", []string{"zoo", "aat"})
	check("mat", []string{"aat", "zoo"})
	add("aat")
	check("mat", nil)
	check("mat", locals)
}

func TestIndexDifferential(t *testing.T) {
	// A small deterministic cross-product covers different lengths, folded
	// names, ordering and local scopes without relying on random seeds.
	names := []string{"", "a", "b", "ab", "ba", "aa", "A_B", "ab_", "é", "É", "猫"}
	var index Index
	var globals []string
	for _, global := range names {
		index.Add(global)
		globals = append(globals, global)
		for _, query := range names {
			for _, local := range names {
				locals := []string{local}
				want := resolverNearest(query, globals, locals)
				if got := index.Nearest(query, locals); got != want {
					t.Fatalf("Nearest(%q, %q), globals %q = %q, want %q", query, locals, globals, got, want)
				}
			}
		}
	}
}

func TestNearestKeepsInputOrderOnTie(t *testing.T) {
	for _, candidates := range [][]string{{"cat", "bat"}, {"bat", "cat"}} {
		if got := Nearest("mat", candidates); got != candidates[0] {
			t.Errorf("Nearest(%q, %q) = %q, want first candidate %q", "mat", candidates, got, candidates[0])
		}
	}
}
