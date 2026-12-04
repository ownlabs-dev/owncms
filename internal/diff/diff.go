// Package diff compares two texts line by line, for showing what changed
// between two revisions of an entry.
package diff

import "strings"

// Line is one line of a comparison: Op is "=" (in both), "-" (only in the
// older text) or "+" (only in the newer one).
type Line struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// maxCells bounds the work of one comparison (lines of a times lines of
// b). Beyond it, after the common start and end are taken off, the rest is
// shown as removed and added as a whole.
const maxCells = 4_000_000

// Lines compares a and b line by line with the longest common
// subsequence of their lines.
func Lines(a, b string) []Line {
	al, bl := split(a), split(b)
	var out []Line
	// The common start and end need no table.
	pre := 0
	for pre < len(al) && pre < len(bl) && al[pre] == bl[pre] {
		pre++
	}
	suf := 0
	for suf < len(al)-pre && suf < len(bl)-pre && al[len(al)-1-suf] == bl[len(bl)-1-suf] {
		suf++
	}
	for _, l := range al[:pre] {
		out = append(out, Line{"=", l})
	}
	am, bm := al[pre:len(al)-suf], bl[pre:len(bl)-suf]
	if len(am)*len(bm) > maxCells {
		for _, l := range am {
			out = append(out, Line{"-", l})
		}
		for _, l := range bm {
			out = append(out, Line{"+", l})
		}
	} else {
		out = append(out, lcs(am, bm)...)
	}
	for _, l := range al[len(al)-suf:] {
		out = append(out, Line{"=", l})
	}
	return out
}

func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

// lcs compares two lists of lines with a table of common lengths.
func lcs(a, b []string) []Line {
	n, m := len(a), len(b)
	// t[i][j] is the length of the longest common subsequence of a[i:] and
	// b[j:], kept in one slice.
	t := make([]int32, (n+1)*(m+1))
	at := func(i, j int) int32 { return t[i*(m+1)+j] }
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			v := max(at(i+1, j), at(i, j+1))
			if a[i] == b[j] {
				v = at(i+1, j+1) + 1
			}
			t[i*(m+1)+j] = v
		}
	}
	var out []Line
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, Line{"=", a[i]})
			i++
			j++
		case at(i+1, j) >= at(i, j+1):
			out = append(out, Line{"-", a[i]})
			i++
		default:
			out = append(out, Line{"+", b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, Line{"-", a[i]})
	}
	for ; j < m; j++ {
		out = append(out, Line{"+", b[j]})
	}
	return out
}
