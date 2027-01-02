// Copyright 2027 Alberto Cavalcante. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package repl_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"go.starlark.net/repl"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func TestLoadKeepsStringElemsAsList(t *testing.T) {
	dir := t.TempDir()
	inner := filepath.Join(dir, "inner.star")
	outer := filepath.Join(dir, "outer.star")
	for file, src := range map[string]string{
		inner: `kind = type("ab".elems())`,
		outer: fmt.Sprintf("load(%q, inner = \"kind\")\nkind = inner", inner),
	} {
		if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for asList, want := range map[bool]starlark.String{false: "string.elems", true: "list"} {
		thread := &starlark.Thread{
			Load:              repl.MakeLoadOptions(&syntax.FileOptions{}),
			StringElemsAsList: asList,
		}
		globals, err := thread.Load(thread, outer)
		if err != nil {
			t.Fatal(err)
		}
		if got := globals["kind"]; got != want {
			t.Errorf("StringElemsAsList %t: type in a module loaded by a module = %v, want %s", asList, got, want)
		}
	}
}
