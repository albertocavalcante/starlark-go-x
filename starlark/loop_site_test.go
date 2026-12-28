// Copyright 2026 Alberto Cavalcante. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package starlark_test

import (
	"bytes"
	"runtime"
	"testing"
	"weak"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func loopProgram(t testing.TB, src string, opts starlark.CompileOptions) *starlark.Program {
	t.Helper()
	_, prog, err := starlark.SourceProgramWithCompileOptions(&syntax.FileOptions{}, opts, "same.star", src, starlark.StringDict{}.Has)
	if err != nil {
		t.Fatal(err)
	}
	return prog
}

func TestLoopSiteIdentity(t *testing.T) {
	const src = `def factory(n):
    def inner():
        return ["é🚀" for x in range(n) for y in range(2)]
    return inner
a = factory(2)()
b = factory(3)()
`
	seen := make(map[starlark.LoopID]bool)
	for _, coverage := range []bool{false, true} {
		for range 2 {
			opts := starlark.CompileOptions{LoopSites: true, StatementCoverage: coverage}
			prog := loopProgram(t, src, opts)
			ids := make(map[int32]starlark.LoopID)
			for range 2 {
				counts := make(map[int32]int)
				thread := &starlark.Thread{}
				thread.OnIteration = func(fn *starlark.Function, pc uint32, advanced bool) {
					id, pos, ok := fn.LoopSiteAt(pc)
					if !ok || id == (starlark.LoopID{}) || pos.Filename() != "same.star" || pos.Line != 3 {
						t.Fatalf("missing or incorrect loop site at pc %d: %v", pc, pos)
					}
					if old, found := ids[pos.Col]; found {
						if old != id {
							t.Fatal("identity changed across calls or initializations")
						}
					} else {
						if seen[id] {
							t.Fatal("distinct loops share an identity")
						}
						seen[id] = true
						ids[pos.Col] = id
					}
					if advanced {
						counts[pos.Col]++
					}
					for _, other := range []uint32{pc - 1, pc + 1, ^uint32(0)} {
						checkMissingLoopSite(t, fn, other)
					}
				}
				if _, err := prog.Init(thread, nil); err != nil {
					t.Fatal(err)
				}
				if len(ids) != 2 || counts[22] != 5 || counts[40] != 10 {
					t.Fatalf("coverage=%t advances by rune column %v", coverage, counts)
				}
				t.Logf("coverage=%t advances by rune column %v", coverage, counts)
			}
		}
	}
}

func checkMissingLoopSite(t *testing.T, fn *starlark.Function, pc uint32) {
	t.Helper()
	id, pos, ok := fn.LoopSiteAt(pc)
	if ok || id != (starlark.LoopID{}) || pos != (syntax.Position{}) {
		t.Errorf("unexpected loop site at pc %d", pc)
	}
}

func TestLoopSiteOptions(t *testing.T) {
	const src = `def f():
    for x in range(3):
        if x == 1:
            break
    return x
    for y in []:
        pass
result = f()
`
	for _, coverage := range []bool{false, true} {
		var steps uint64
		for _, enabled := range []bool{false, true} {
			prog := loopProgram(t, src, starlark.CompileOptions{
				StatementCoverage: coverage,
				LoopSites:         enabled,
			})
			var buf bytes.Buffer
			err := prog.Write(&buf)
			if enabled || coverage {
				if err != starlark.ErrInstrumentedProgramSerialization || buf.Len() != 0 {
					t.Fatalf("instrumented Write: %v, %d bytes", err, buf.Len())
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				prog, err = starlark.CompiledProgram(&buf)
				if err != nil {
					t.Fatal(err)
				}
			}
			decisions := 0
			thread := &starlark.Thread{}
			thread.OnIteration = func(fn *starlark.Function, pc uint32, advanced bool) {
				decisions++
				if !advanced {
					t.Error("unexpected exhaustion after break")
				}
				if !enabled {
					checkMissingLoopSite(t, fn, pc)
					return
				}
				id, pos, ok := fn.LoopSiteAt(pc)
				if !ok || pos.Line != 2 || pos.Col != 5 {
					t.Fatalf("unexpected for statement at %v", pos)
				}
				if decisions == 1 {
					allocs := testing.AllocsPerRun(100, func() {
						if got, _, _ := fn.LoopSiteAt(pc); got != id {
							t.Fatal("unstable loop identity")
						}
					})
					if allocs != 0 {
						t.Errorf("lookup allocated %g times", allocs)
					}
				}
			}
			globals, err := prog.Init(thread, nil)
			if err != nil || decisions != 2 || globals["result"] != starlark.MakeInt(1) {
				t.Fatalf("Init: %v, decisions=%d, globals=%v", err, decisions, globals)
			}
			if !enabled {
				steps = thread.ExecutionSteps()
			} else if steps != thread.ExecutionSteps() {
				t.Errorf("steps changed from %d to %d", steps, thread.ExecutionSteps())
			}
		}
	}
}

func TestLoopSiteUnavailable(t *testing.T) {
	opts := starlark.CompileOptions{LoopSites: true}
	empty := loopProgram(t, "", opts)
	var buf bytes.Buffer
	if err := empty.Write(&buf); err != starlark.ErrInstrumentedProgramSerialization || buf.Len() != 0 {
		t.Fatalf("empty instrumented Write: %v, %d bytes", err, buf.Len())
	}

	// A generated syntax tree may have no position for a clause.
	file, err := new(syntax.FileOptions).Parse("generated.star", "a = [x for x in []]", 0)
	if err != nil {
		t.Fatal(err)
	}
	syntax.Walk(file, func(n syntax.Node) bool {
		if clause, ok := n.(*syntax.ForClause); ok {
			clause.For = syntax.Position{}
		}
		return true
	})
	prog, err := starlark.FileProgramWithCompileOptions(file, starlark.StringDict{}.Has, opts)
	if err != nil {
		t.Fatal(err)
	}
	var decisions int
	thread := &starlark.Thread{}
	thread.OnIteration = func(fn *starlark.Function, pc uint32, advanced bool) {
		decisions++
		checkMissingLoopSite(t, fn, pc)
	}
	if _, err := prog.Init(thread, nil); err != nil || decisions != 1 {
		t.Fatalf("empty loop: %d decisions, %v", decisions, err)
	}
}

func TestLoopSiteRetention(t *testing.T) {
	id, fn, module, prog, payload := observeClosure(t)
	for range 5 {
		runtime.GC()
		if fn.Value() == nil && module.Value() == nil && prog.Value() == nil && payload.Value() == nil {
			break
		}
	}
	if fn.Value() != nil || module.Value() != nil || prog.Value() != nil || payload.Value() != nil {
		t.Error("closure, module, program or payload still live after collection")
	}
	runtime.KeepAlive(id)
}

func observeClosure(t *testing.T) (starlark.LoopID, weak.Pointer[starlark.Function], weak.Pointer[starlark.Module], weak.Pointer[starlark.Program], weak.Pointer[starlark.List]) {
	t.Helper()
	prog := loopProgram(t, `def factory(xs):
    def inner():
        return [x for x in xs]
    return inner
payload = [1,2,3]
f = factory(payload)
result = f()
`, starlark.CompileOptions{LoopSites: true})
	var id starlark.LoopID
	thread := &starlark.Thread{}
	thread.OnIteration = func(fn *starlark.Function, pc uint32, _ bool) { id, _, _ = fn.LoopSiteAt(pc) }
	globals, err := prog.Init(thread, nil)
	if err != nil || id == (starlark.LoopID{}) {
		t.Fatalf("missing loop ID or evaluation failed: %v", err)
	}
	fn := globals["f"].(*starlark.Function)
	return id, weak.Make(fn), weak.Make(fn.Module()), weak.Make(prog), weak.Make(globals["payload"].(*starlark.List))
}

func BenchmarkLoopSites(b *testing.B) {
	const src = `result = [x for x in range(100)]`
	for _, tc := range []struct {
		name        string
		sites, hook bool
	}{
		{"default", false, false},
		{"metadata", true, false},
		{"callback", false, true},
		{"lookup", true, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			opts := starlark.CompileOptions{LoopSites: tc.sites}
			if !tc.hook {
				b.Run("compile", func(b *testing.B) {
					for b.Loop() {
						loopProgram(b, src, opts)
					}
				})
			}
			prog := loopProgram(b, src, opts)
			b.Run("eval", func(b *testing.B) {
				thread := &starlark.Thread{}
				count := 0
				if tc.hook {
					thread.OnIteration = func(fn *starlark.Function, pc uint32, _ bool) {
						if tc.sites {
							if _, _, ok := fn.LoopSiteAt(pc); !ok {
								b.Fatal("missing loop site")
							}
						}
						count++
					}
				}
				for b.Loop() {
					if _, err := prog.Init(thread, nil); err != nil {
						b.Fatal(err)
					}
				}
				if tc.hook && count != 101*b.N {
					b.Fatal("wrong iteration count")
				}
			})
		})
	}
}
