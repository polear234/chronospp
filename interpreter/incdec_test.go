package interpreter

import (
	"strings"
	"testing"
)

func TestIncDecStatementSugar(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"post-inc", "let x = 1\nx++\nx", "2"},
		{"post-dec", "let x = 1\nx--\nx", "0"},
		{"index", "let a = [1, 2, 3]\na[0]++\na[2]--\na", "[2, 2, 2]"},
		{"dict", "let d = {\"k\": 5}\nd[\"k\"]++\nd[\"k\"]", "6"},
		{"property", "class C {\n n = 3\n}\nlet c = new C()\nc.n++\nc.n", "4"},
		{"method-this", "class C {\n n = 3\n fn bump() { this.n++; return this.n }\n}\nlet c = new C()\nc.n++\nlet r = c.bump()\n[c.n, r]", "[5, 5]"},
		{"float", "let f = 1.5\nf++\nf", "2.5"},
		{"loop", "let i = 0\nlet s = 0\nwhile i < 3 { s += i; i++ }\n[i, s]", "[3, 3]"},
		{"string-sugar", "let s = \"a\"\ns++\ns", "a1"},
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

func TestIncDecSugarPropagatesTargetError(t *testing.T) {
	res := evalErrSrc(t, "let a = [1]\na[5]++")
	if !isError(res) {
		t.Fatalf("expected index out of bounds error, got %s", res.Inspect())
	}
	if !strings.Contains(res.Inspect(), "index out of bounds") {
		t.Errorf("unexpected error: %s", res.Inspect())
	}
}
