package interpreter

import (
	"testing"

	"chronospp/object"
)

func TestIndexOutOfBoundsFeedback(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"array-read-positive", "let a = [1, 2, 3]\na[3]", "index out of bounds: 3 (length 3)"},
		{"array-read-negative", "let a = [1, 2, 3]\na[-4]", "index out of bounds: -4 (length 3)"},
		{"string-read-positive", `"abc"[3]`, "index out of bounds: 3 (length 3)"},
		{"string-read-negative", `"中文"[-3]`, "index out of bounds: -3 (length 2)"},
		{"array-write-positive", "let a = [1]\na[1] = 2", "index out of bounds: 1 (length 1)"},
		{"array-write-negative", "let a = [1]\na[-1] = 2", "index out of bounds: -1 (length 1)"},
		{"array-compound-read", "let a = [1]\na[1] += 2", "index out of bounds: 1 (length 1)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := evalErrSrc(t, tt.src)
			err, ok := res.(*object.Error)
			if !ok {
				t.Fatalf("expected error %q, got %s", tt.want, res.Inspect())
			}
			if err.Message != tt.want {
				t.Fatalf("error = %q, want %q", err.Message, tt.want)
			}
		})
	}
}

func TestIndexBoundsValidCasesStillWork(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"negative-array", "let a = [1, 2, 3]\na[-1]", "3"},
		{"negative-string", `"hello"[-1]`, "o"},
		{"hash-missing", "let h = {\"a\": 1}\nh[\"missing\"]", "nil"},
		{"slice-clamps", "let a = [1, 2, 3]\na[1:99]", "[2, 3]"},
		{"write-valid", "let a = [1, 2]\na[1] = 9\na", "[1, 9]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := testEval(t, tt.src)
			if isError(got) {
				t.Fatalf("unexpected error: %s", got.Inspect())
			}
			if got.Inspect() != tt.want {
				t.Fatalf("got %s, want %s", got.Inspect(), tt.want)
			}
		})
	}
}
