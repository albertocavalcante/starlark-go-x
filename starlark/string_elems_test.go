// Copyright 2027 Alberto Cavalcante. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package starlark_test

import (
	"strings"
	"testing"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func evalElems(expr string, asList bool) (starlark.Value, error) {
	thread := &starlark.Thread{StringElemsAsList: asList}
	return starlark.EvalOptions(&syntax.FileOptions{}, thread, "elems.star", expr, nil)
}

func TestStringElemsAsList(t *testing.T) {
	for expr, want := range map[string]string{
		`type("ab.c".elems())`:                               `"list"`,
		`"ab.c".elems()`:                                     `["a", "b", ".", "c"]`,
		`"ab.c".elems() == ["a", "b", ".", "c"]`:             `True`,
		`"ab.c".elems() == "ab.c".elems()`:                   `True`,
		`"ab.c".elems()[0] + "ab.c".elems()[-1]`:             `"ac"`,
		`"ab.c".elems()[1:3]`:                                `["b", "."]`,
		`"ab.c".elems()[::2]`:                                `["a", "."]`,
		`"ab.c".elems()[::-1]`:                               `["c", ".", "b", "a"]`,
		`len("ab.c".elems())`:                                `4`,
		`"b" in "ab.c".elems()`:                              `True`,
		`"x" in "ab.c".elems()`:                              `False`,
		`[c for c in "ab".elems()]`:                          `["a", "b"]`,
		`"ab".elems() + ["c"]`:                               `["a", "b", "c"]`,
		`"ab".elems().index("b")`:                            `1`,
		`bool("".elems())`:                                   `False`,
		`len("é".elems())`:                                   `2`, // one string per byte
		`(lambda x: (x.append("c"), x))("ab".elems()[:])[1]`: `["a", "b", "c"]`,

		// The other iterables of a string stay as they are.
		`type("ab".elem_ords())`:  `"string.elems"`,
		`type("ab".codepoints())`: `"string.codepoints"`,
	} {
		got, err := evalElems(expr, true)
		if err != nil {
			t.Errorf("%s: %v", expr, err)
		} else if got.String() != want {
			t.Errorf("%s = %s, want %s", expr, got, want)
		}
	}

	for expr, want := range map[string]string{
		`"ab".elems().append("c")`: "frozen",
		`{"ab".elems(): 1}`:        "unhashable",
		`"ab".elems()[2]`:          "out of range",
	} {
		if got, err := evalElems(expr, true); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, %v; want an error with %q", expr, got, err, want)
		}
	}
}

// A function uses the option of the thread that calls it, not of the thread that
// loaded its module.
func TestStringElemsCallingThread(t *testing.T) {
	for _, asList := range []bool{false, true} {
		loader := &starlark.Thread{StringElemsAsList: !asList}
		globals, err := starlark.ExecFileOptions(&syntax.FileOptions{}, loader, "elems.star", `
def kind():
    return type("ab".elems())
`, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := starlark.String("string.elems")
		if asList {
			want = "list"
		}
		caller := &starlark.Thread{StringElemsAsList: asList}
		if got, err := starlark.Call(caller, globals["kind"], nil, nil); err != nil || got != want {
			t.Errorf("StringElemsAsList %t: type = %v, %v; want %s", asList, got, err, want)
		}
	}
}

// Like other builtins, elems does not charge the budget. See fork/BUDGET.md.
func TestStringElemsUncharged(t *testing.T) {
	thread := &starlark.Thread{
		StringElemsAsList: true,
		Budget:            starlark.NewBudget(starlark.BudgetUsage{Bytes: 1, Elements: 1}),
	}
	got, err := starlark.EvalOptions(&syntax.FileOptions{}, thread, "elems.star", `"abcd".elems()`, nil)
	if err != nil || got.(*starlark.List).Len() != 4 || thread.Budget.Usage() != (starlark.BudgetUsage{}) {
		t.Errorf("elems = %v, %v, usage %+v; want four strings and no charge", got, err, thread.Budget.Usage())
	}
}

func TestStringElemsDefault(t *testing.T) {
	for expr, want := range map[string]string{
		`type("ab".elems())`: `"string.elems"`,
		`"ab".elems()`:       `"ab".elems()`,
		`list("ab".elems())`: `["a", "b"]`,
	} {
		if got, err := evalElems(expr, false); err != nil || got.String() != want {
			t.Errorf("%s = %v, %v; want %s", expr, got, err, want)
		}
	}
	if got, err := evalElems(`"ab".elems()[:]`, false); err == nil {
		t.Errorf("a slice = %v, want an error", got)
	}
}
