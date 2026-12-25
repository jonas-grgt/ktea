// Package diff compares two texts line by line, like diff -u.
package diff

import "strings"

// Context is the number of unchanged lines shown around a change.
const Context = 3

// maxEdits is the number of changed lines up to which the shortest edit script is searched for. It takes memory
// quadratic in it. A text that changed more is shown as replaced as a whole, which is as readable as a diff of it.
const maxEdits = 1000

type Op int

const (
	Equal Op = iota
	Insert
	Delete
)

// Line is a line of a hunk. OldNo and NewNo are 1 based line numbers, 0 where the line is not part of that text.
type Line struct {
	Op    Op
	Text  string
	OldNo int
	NewNo int
}

// Hunk is a change with the unchanged lines around it.
type Hunk struct {
	OldStart, OldLines int
	NewStart, NewLines int
	Lines              []Line
}

// Lines returns the hunks that turn a into b, none when they are equal.
// Callers normalise the texts first, a difference in whitespace is a difference.
func Lines(a, b string) []Hunk {
	return hunks(script(split(a), split(b)))
}

// Counts returns the number of added and removed lines of the hunks.
func Counts(hunks []Hunk) (added, removed int) {
	for _, h := range hunks {
		for _, l := range h.Lines {
			switch l.Op {
			case Insert:
				added++
			case Delete:
				removed++
			}
		}
	}
	return added, removed
}

func split(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// script is the edit script that turns a into b, with the numbers of the lines.
func script(a, b []string) []Line {
	// what a and b share at their ends is not searched
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	endA, endB := len(a), len(b)
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA--
		endB--
	}

	var lines []Line
	oldNo, newNo := 1, 1
	emit := func(op Op, text string) {
		l := Line{Op: op, Text: text}
		if op != Insert {
			l.OldNo = oldNo
			oldNo++
		}
		if op != Delete {
			l.NewNo = newNo
			newNo++
		}
		lines = append(lines, l)
	}

	for _, text := range a[:start] {
		emit(Equal, text)
	}
	for _, op := range middle(a[start:endA], b[start:endB]) {
		emit(op.op, op.text)
	}
	for _, text := range a[endA:] {
		emit(Equal, text)
	}
	return lines
}

type edit struct {
	op   Op
	text string
}

// middle is the shortest edit script of two texts that have nothing in common at their ends,
// found with the algorithm of Myers (An O(ND) Difference Algorithm and Its Variations, 1986).
func middle(a, b []string) []edit {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return replace(a, b)
	}

	maxD := min(n+m, maxEdits)
	offset := maxD + 1
	v := make([]int, 2*maxD+3)
	// trace[d] is v as it was before round d, restricted to what round d reads
	var trace [][]int

	for d := 0; d <= maxD; d++ {
		snapshot := make([]int, 2*d+3)
		copy(snapshot, v[offset-d-1:offset+d+2])
		trace = append(trace, snapshot)

		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				return backtrack(a, b, trace, d)
			}
		}
	}
	return replace(a, b)
}

func replace(a, b []string) []edit {
	edits := make([]edit, 0, len(a)+len(b))
	for _, text := range a {
		edits = append(edits, edit{Delete, text})
	}
	for _, text := range b {
		edits = append(edits, edit{Insert, text})
	}
	return edits
}

func backtrack(a, b []string, trace [][]int, d int) []edit {
	var reversed []edit
	x, y := len(a), len(b)
	for ; d > 0; d-- {
		// trace[d] holds v from index -d-1 up
		prev := func(k int) int { return trace[d][k+d+1] }
		k := x - y
		var prevK int
		if k == -d || (k != d && prev(k-1) < prev(k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := prev(prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			reversed = append(reversed, edit{Equal, a[x]})
		}
		if x == prevX {
			y--
			reversed = append(reversed, edit{Insert, b[y]})
		} else {
			x--
			reversed = append(reversed, edit{Delete, a[x]})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		reversed = append(reversed, edit{Equal, a[x]})
	}
	edits := make([]edit, len(reversed))
	for i, e := range reversed {
		edits[len(reversed)-1-i] = e
	}
	return edits
}

// hunks groups the changes of the script, with Context lines around them.
func hunks(lines []Line) []Hunk {
	var result []Hunk
	for i := 0; i < len(lines); {
		if lines[i].Op == Equal {
			i++
			continue
		}
		from := max(0, i-Context)
		// extend while the next change is within reach of the context after this one
		end := i
		for j := i; j < len(lines); j++ {
			if lines[j].Op != Equal {
				end = j
			} else if j-end > 2*Context {
				break
			}
		}
		to := min(len(lines), end+Context+1)
		result = append(result, newHunk(lines[from:to]))
		i = to
	}
	return result
}

func newHunk(lines []Line) Hunk {
	h := Hunk{Lines: lines}
	for _, l := range lines {
		if l.Op != Insert {
			if h.OldLines == 0 {
				h.OldStart = l.OldNo
			}
			h.OldLines++
		}
		if l.Op != Delete {
			if h.NewLines == 0 {
				h.NewStart = l.NewNo
			}
			h.NewLines++
		}
	}
	return h
}
