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

func TestIncDecExpressionForms(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"post-inc", "let x = 5\nlet a = x++\n[a, x]", "[5, 6]"},
		{"pre-inc", "let x = 5\nlet b = ++x\n[b, x]", "[6, 6]"},
		{"post-dec", "let x = 5\nlet c = x--\n[c, x]", "[5, 4]"},
		{"pre-dec", "let x = 5\nlet d = --x\n[d, x]", "[4, 4]"},
		{"index", "let a = [10, 20]\nlet p = a[0]++\nlet q = ++a[1]\n[p, q, a]", "[10, 21, [11, 21]]"},
		{"dict", "let h = {\"k\": 3}\nlet r = h[\"k\"]--\nlet s = ++h[\"k\"]\n[r, s, h[\"k\"]]", "[3, 3, 3]"},
		{"property", "class C {\n n = 4\n}\nlet o = new C()\nlet u = o.n++\nlet v = --o.n\n[u, v, o.n]", "[4, 4, 4]"},
		{"float", "let f = 1.5\nlet w = f++\n[w, f]", "[1.5, 2.5]"},
		{"string", "let st = \"a\"\nlet y = st++\n[y, st]", "[a, a1]"},
		{"condition", "let i = 0\nlet out = []\nwhile i++ < 3 { out.push(i) }\nout", "[1, 2, 3]"},
		{"precedence", "let x = 2\nlet r = x++ + ++x\n[r, x]", "[6, 4]"},
		{"array-elements", "let x = 1\n[++x, x++, x]", "[2, 2, 3]"},
		{"statement-sugar-kept", "fn f() {\n let n = 1\n n++\n}\nf()", "2"},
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

func TestIncDecExpressionErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"missing-postfix", "let y = missing++", "identifier not found: missing"},
		{"missing-prefix", "let y = ++missing", "identifier not found: missing"},
		{"const-postfix", "const c = 1\nlet y = c++", "cannot reassign to constant: c"},
		{"const-prefix", "const c = 1\nlet y = ++c", "cannot reassign to constant: c"},
		{"index-out-of-bounds", "let a = [1]\nlet y = a[5]++", "index out of bounds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := evalErrSrc(t, tt.src)
			if !isError(res) {
				t.Fatalf("expected error containing %q, got %s", tt.want, res.Inspect())
			}
			if !strings.Contains(res.Inspect(), tt.want) {
				t.Errorf("error = %q, want contains %q", res.Inspect(), tt.want)
			}
		})
	}
}
