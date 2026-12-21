package starlark_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func TestStatementCoverageCompiledAndExecuted(t *testing.T) {
	src := "def outer(flag):\n    def never_called():\n        hidden = 3\n        return hidden\n    if flag:\n        hit = 1\n    else:\n        miss = 2\n    return 0\nouter(True)\n"
	_, prog, err := starlark.SourceProgramWithCompileOptions(&syntax.FileOptions{}, starlark.CompileOptions{StatementCoverage: true}, "test.star", src, nil)
	if err != nil {
		t.Fatal(err)
	}
	possible := map[int32]bool{}
	for _, pos := range prog.StatementPositions() {
		possible[pos.Line] = true
	}
	for _, line := range []int32{2, 3, 4, 5, 6, 8, 9, 10} {
		if !possible[line] {
			t.Errorf("missing compiled statement line %d: %v", line, possible)
		}
	}
	hits := map[int32]int{}
	thread := &starlark.Thread{Name: "coverage", OnExec: func(fn *starlark.Function, pc uint32) {
		if pos, ok := fn.StatementAt(pc); ok {
			hits[pos.Line]++
		}
	}}
	if _, err := prog.Init(thread, nil); err != nil {
		t.Fatal(err)
	}
	for _, line := range []int32{2, 5, 6, 9, 10} {
		if hits[line] == 0 {
			t.Errorf("line %d not hit: %v", line, hits)
		}
	}
	for _, line := range []int32{3, 4, 8} {
		if hits[line] != 0 {
			t.Errorf("line %d unexpectedly hit: %v", line, hits)
		}
	}
}

func TestStatementCoverageIncludesLargeFunctionsAndIsOptIn(t *testing.T) {
	var src strings.Builder
	src.WriteString("def f():\n")
	for i := range 5000 {
		fmt.Fprintf(&src, "    x = %d\n", i)
	}
	src.WriteString("    return x\nf()\n")
	_, instrumented, err := starlark.SourceProgramWithCompileOptions(&syntax.FileOptions{}, starlark.CompileOptions{StatementCoverage: true}, "large.star", src.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(instrumented.StatementPositions()); got < 5002 {
		t.Fatalf("only %d compiled positions", got)
	}
	var longest int
	thread := &starlark.Thread{OnExec: func(fn *starlark.Function, _ uint32) {
		if fn.CodeLen() > longest {
			longest = fn.CodeLen()
		}
	}}
	if _, err := instrumented.Init(thread, nil); err != nil {
		t.Fatal(err)
	}
	if longest <= 8192 {
		t.Fatalf("fixture too small: %d bytes", longest)
	}
	_, normal, err := starlark.SourceProgramOptions(&syntax.FileOptions{}, "large.star", src.String(), nil)
	if err != nil || len(normal.StatementPositions()) != 0 {
		t.Fatalf("default compilation instrumented: %v", err)
	}
	var encoded bytes.Buffer
	if err := normal.Write(&encoded); err != nil {
		t.Fatal(err)
	}
	_, zeroOptions, err := starlark.SourceProgramWithCompileOptions(&syntax.FileOptions{}, starlark.CompileOptions{}, "large.star", src.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var zeroEncoded bytes.Buffer
	if err := zeroOptions.Write(&zeroEncoded); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded.Bytes(), zeroEncoded.Bytes()) {
		t.Fatal("zero compile options changed default bytecode encoding")
	}
	if _, err := starlark.CompiledProgram(&encoded); err != nil {
		t.Fatal(err)
	}
	if err := instrumented.Write(&bytes.Buffer{}); !errors.Is(err, starlark.ErrInstrumentedProgramSerialization) {
		t.Fatalf("coverage metadata lost on write: %v", err)
	}
}

func TestStatementCoveragePreservesResultsAndReturnsCopies(t *testing.T) {
	src := "def f(n):\n    x = 0\n    for i in range(n):\n        x += i\n    return x\nresult = f(5)\n"
	var result string
	for _, enabled := range []bool{false, true} {
		_, program, err := starlark.SourceProgramWithCompileOptions(&syntax.FileOptions{}, starlark.CompileOptions{StatementCoverage: enabled}, "test.star", src, nil)
		if err != nil {
			t.Fatal(err)
		}
		globals, err := program.Init(&starlark.Thread{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := globals["result"].String()
		if !enabled {
			result = got
		} else if got != result {
			t.Fatalf("instrumentation changed result: %s vs %s", got, result)
		}
		positions := program.StatementPositions()
		if enabled {
			if len(positions) == 0 {
				t.Fatal("missing instrumented statements")
			}
			positions[0].Line = -1
			if program.StatementPositions()[0].Line == -1 {
				t.Fatal("caller mutated program metadata")
			}
		}
	}
}
