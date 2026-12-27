package starlark_test

import (
	"fmt"
	"testing"

	"go.starlark.net/starlark"
)

func TestDebugFrameCapturedLocal(t *testing.T) {
	var (
		gotAssigned   starlark.Value
		gotUnassigned starlark.Value
		sawAssigned   bool
		sawUnassigned bool
	)

	predeclared := starlark.StringDict{
		"inspect": starlark.NewBuiltin("inspect", func(thread *starlark.Thread, _ *starlark.Builtin, _ starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
			if thread.CallStackDepth() < 2 {
				return nil, fmt.Errorf("inspect must be called from a Starlark function")
			}
			fr := thread.DebugFrame(1)
			for i := 0; i < fr.NumLocals(); i++ {
				bind, val := fr.Local(i)
				switch bind.Name {
				case "x":
					sawAssigned = true
					gotAssigned = val
				case "later":
					sawUnassigned = true
					gotUnassigned = val
				}
			}
			return starlark.None, nil
		}),
	}

	const src = `
def outer():
    x = 42
    inspect()
    later = "ready"
    g = lambda: (x, later)
    return g()

res = outer()
`
	thread := new(starlark.Thread)
	globals, err := starlark.ExecFile(thread, "captured.star", src, predeclared)
	if err != nil {
		t.Fatalf("ExecFile failed: %v", err)
	}
	if !sawAssigned || !sawUnassigned {
		t.Fatalf("missing locals (sawAssigned=%v, sawUnassigned=%v)", sawAssigned, sawUnassigned)
	}
	if gotAssigned == nil || gotAssigned.String() != "42" {
		t.Fatalf("captured assigned local x = %v (%T), want 42", gotAssigned, gotAssigned)
	}
	// Verify Truth and Hash do not panic (internal *cell panics with "unreachable").
	if !bool(gotAssigned.Truth()) {
		t.Fatalf("captured local x.Truth() = false, want true")
	}
	if _, err := gotAssigned.Hash(); err != nil {
		t.Fatalf("captured local x.Hash() failed: %v", err)
	}
	if gotUnassigned != nil {
		t.Fatalf("captured unassigned local later = %v (%T), want nil", gotUnassigned, gotUnassigned)
	}
	if got := globals["res"].String(); got != `(42, "ready")` {
		t.Fatalf("res = %s, want (42, \"ready\")", got)
	}
}
