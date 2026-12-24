package interpreter

import (
	"strings"
	"testing"
)

func TestCompoundModuloAssignment(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"variable", "let x = 10\nx %= 3\nx", "1"},
		{"negative", "let x = -7\nx %= 3\nx", "-1"},
		{"index", "let a = [10, 11]\na[1] %= 4\na[1]", "3"},
		{"hash", "let d = {\"k\": 10}\nd[\"k\"] %= 3\nd[\"k\"]", "1"},
		{"property", "class Box {\n    n = 10\n}\nlet b = new Box()\nb.n %= 4\nb.n", "2"},
		{"rhs-before-old", "let calls = 0\nfn next() { calls += 1; return 3 }\nlet x = 10\nx %= next()\n[x, calls]", "[1, 1]"},
		{"float", "let x = 10.5\nx %= 3\nx", "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalErrSrc(t, tt.src)
			if isError(got) {
				t.Fatalf("unexpected error: %s", got.Inspect())
			}
			if got.Inspect() != tt.want {
				t.Errorf("got %s, want %s", got.Inspect(), tt.want)
			}
		})
	}
}

func TestCompoundModuloAssignmentByZero(t *testing.T) {
	res := evalErrSrc(t, "let x = 5\nx %= 0")
	if !isError(res) {
		t.Fatalf("expected modulo by zero error, got %s", res.Inspect())
	}
	if !strings.Contains(res.Inspect(), "modulo by zero") {
		t.Errorf("unexpected error: %s", res.Inspect())
	}
}
