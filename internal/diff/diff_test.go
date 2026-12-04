package diff

import (
	"strings"
	"testing"
)

func render(lines []Line) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.Op + l.Text + "\n")
	}
	return b.String()
}

func TestLines(t *testing.T) {
	for _, c := range []struct{ a, b, want string }{
		{"", "", ""},
		{"a", "a", "=a\n"},
		{"", "new", "+new\n"},
		{"old", "", "-old\n"},
		{"a\nb\nc", "a\nB\nc", "=a\n-b\n+B\n=c\n"},
		{"# Title\n\nOne.\nTwo.", "# Title\n\nOne.\nOne and a half.\nTwo.", "=# Title\n=\n=One.\n+One and a half.\n=Two.\n"},
		{"x\r\ny", "x\ny", "=x\n=y\n"},
	} {
		if got := render(Lines(c.a, c.b)); got != c.want {
			t.Errorf("%q → %q:\n%s\nwant\n%s", c.a, c.b, got, c.want)
		}
	}
}

// TestBounded: two long texts with nothing in common are compared without
// the table and still give every line.
func TestBounded(t *testing.T) {
	a := strings.Repeat("a line\n", 3000)
	b := strings.Repeat("another line\n", 3000)
	got := Lines(a, b)
	minus, plus := 0, 0
	for _, l := range got {
		switch l.Op {
		case "-":
			minus++
		case "+":
			plus++
		}
	}
	if minus != 3000 || plus != 3000 {
		t.Fatalf("%d removed, %d added", minus, plus)
	}
}

func FuzzLines(f *testing.F) {
	f.Add("a\nb\nc", "a\nc\nd")
	f.Fuzz(func(t *testing.T, a, b string) {
		if len(a) > 2000 || len(b) > 2000 {
			return
		}
		// The older text is the "=" and "-" lines, the newer the "=" and "+".
		var older, newer []string
		for _, l := range Lines(a, b) {
			if l.Op != "+" {
				older = append(older, l.Text)
			}
			if l.Op != "-" {
				newer = append(newer, l.Text)
			}
		}
		norm := func(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
		if strings.Join(older, "\n") != norm(a) || strings.Join(newer, "\n") != norm(b) {
			t.Fatalf("does not rebuild %q and %q", a, b)
		}
	})
}
