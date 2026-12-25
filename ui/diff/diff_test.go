package diff

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func numbered(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

func texts(h Hunk) []string {
	var out []string
	for _, l := range h.Lines {
		marker := " "
		switch l.Op {
		case Insert:
			marker = "+"
		case Delete:
			marker = "-"
		}
		out = append(out, marker+l.Text)
	}
	return out
}

func TestLines(t *testing.T) {
	t.Run("equal texts have no hunks", func(t *testing.T) {
		assert.Empty(t, Lines(numbered(10), numbered(10)))
		assert.Empty(t, Lines("", ""))
	})

	t.Run("a changed line, with its context", func(t *testing.T) {
		a := numbered(20)
		b := strings.Replace(a, "line 10\n", "line ten\n", 1)

		hunks := Lines(a, b)

		assert.Len(t, hunks, 1)
		assert.Equal(t, Hunk{OldStart: 7, OldLines: 7, NewStart: 7, NewLines: 7, Lines: hunks[0].Lines}, hunks[0])
		assert.Equal(t, []string{
			" line 7", " line 8", " line 9", "-line 10", "+line ten", " line 11", " line 12", " line 13",
		}, texts(hunks[0]))
		assert.Equal(t, "@@ -7,7 +7,7 @@", header(hunks[0]))
	})

	t.Run("line numbers", func(t *testing.T) {
		hunks := Lines("a\nb\nc\n", "a\nx\nb\nc\n")

		assert.Equal(t, []Line{
			{Equal, "a", 1, 1},
			{Insert, "x", 0, 2},
			{Equal, "b", 2, 3},
			{Equal, "c", 3, 4},
		}, hunks[0].Lines)
	})

	t.Run("added lines", func(t *testing.T) {
		hunks := Lines("a\nb\n", "a\nb\nc\nd\n")

		assert.Equal(t, []string{" a", " b", "+c", "+d"}, texts(hunks[0]))
		added, removed := Counts(hunks)
		assert.Equal(t, 2, added)
		assert.Equal(t, 0, removed)
	})

	t.Run("removed lines", func(t *testing.T) {
		hunks := Lines("a\nb\nc\n", "a\n")

		assert.Equal(t, []string{" a", "-b", "-c"}, texts(hunks[0]))
		added, removed := Counts(hunks)
		assert.Equal(t, 0, added)
		assert.Equal(t, 2, removed)
	})

	t.Run("an empty side", func(t *testing.T) {
		hunks := Lines("", "a\nb\n")

		assert.Equal(t, "@@ -0,0 +1,2 @@", header(hunks[0]))
		assert.Equal(t, []string{"+a", "+b"}, texts(hunks[0]))

		hunks = Lines("a\nb\n", "")

		assert.Equal(t, "@@ -1,2 +0,0 @@", header(hunks[0]))
		assert.Equal(t, []string{"-a", "-b"}, texts(hunks[0]))
	})

	t.Run("a blank line is a line", func(t *testing.T) {
		hunks := Lines("a\n\nb\n", "a\nb\n")

		assert.Equal(t, []string{" a", "-", " b"}, texts(hunks[0]))
	})

	t.Run("the missing final newline does not matter", func(t *testing.T) {
		assert.Empty(t, Lines("a\nb", "a\nb\n"))
	})

	t.Run("changes far apart are separate hunks", func(t *testing.T) {
		a := numbered(40)
		b := strings.Replace(strings.Replace(a, "line 5\n", "five\n", 1), "line 35\n", "thirty five\n", 1)

		hunks := Lines(a, b)

		assert.Len(t, hunks, 2)
		assert.Equal(t, 2, hunks[0].OldStart)
		assert.Equal(t, 32, hunks[1].OldStart)
	})

	t.Run("changes close together share a hunk", func(t *testing.T) {
		a := numbered(40)
		b := strings.Replace(strings.Replace(a, "line 10\n", "ten\n", 1), "line 16\n", "sixteen\n", 1)

		hunks := Lines(a, b)

		assert.Len(t, hunks, 1)
		assert.Equal(t, 7, hunks[0].OldStart)
		assert.Equal(t, 13, hunks[0].OldLines)
	})

	t.Run("it finds a shortest script", func(t *testing.T) {
		// the classic example of Myers
		hunks := Lines("A\nB\nC\nA\nB\nB\nA\n", "C\nB\nA\nB\nA\nC\n")

		added, removed := Counts(hunks)
		// 7 and 6 lines with 4 in common
		assert.Equal(t, 5, added+removed)
	})

	t.Run("the script turns the old text into the new one", func(t *testing.T) {
		rnd := rand.New(rand.NewSource(1))
		alphabet := []string{"a", "b", "c", "d", ""}
		random := func() []string {
			out := make([]string, rnd.Intn(25))
			for i := range out {
				out[i] = alphabet[rnd.Intn(len(alphabet))]
			}
			return out
		}
		for range 500 {
			a, b := random(), random()

			var gotA, gotB []string
			for _, l := range script(a, b) {
				if l.Op != Insert {
					gotA = append(gotA, l.Text)
				}
				if l.Op != Delete {
					gotB = append(gotB, l.Text)
				}
			}

			assert.Len(t, script(a, b), len(a)+len(b)-lcs(a, b), "not the shortest script of %q and %q", a, b)
			assert.Equal(t, len(a), len(gotA))
			assert.Equal(t, len(b), len(gotB))
			assert.Equal(t, strings.Join(a, "\n"), strings.Join(gotA, "\n"))
			assert.Equal(t, strings.Join(b, "\n"), strings.Join(gotB, "\n"))
		}
	})
}

// lcs is the length of the longest common subsequence of a and b.
func lcs(a, b []string) int {
	table := make([][]int, len(a)+1)
	for i := range table {
		table[i] = make([]int, len(b)+1)
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				table[i][j] = table[i-1][j-1] + 1
			} else {
				table[i][j] = max(table[i-1][j], table[i][j-1])
			}
		}
	}
	return table[len(a)][len(b)]
}

func TestLinesOfLargeTexts(t *testing.T) {
	t.Run("a few changes in many lines", func(t *testing.T) {
		a := numbered(10_000)
		b := strings.Replace(strings.Replace(a, "line 100\n", "changed\n", 1), "line 9000\n", "", 1)

		hunks := Lines(a, b)

		assert.Len(t, hunks, 2)
		added, removed := Counts(hunks)
		assert.Equal(t, 1, added)
		assert.Equal(t, 2, removed)
	})

	t.Run("many scattered changes", func(t *testing.T) {
		a := numbered(10_000)
		b := a
		for i := 50; i < 10_000; i += 50 {
			b = strings.Replace(b, fmt.Sprintf("line %d\n", i), fmt.Sprintf("edited %d\n", i), 1)
		}

		hunks := Lines(a, b)

		added, removed := Counts(hunks)
		assert.Equal(t, 199, added)
		assert.Equal(t, 199, removed)
	})

	t.Run("a text that was replaced as a whole", func(t *testing.T) {
		a := numbered(10_000)
		b := strings.ReplaceAll(a, "line", "other")

		hunks := Lines(a, b)

		assert.Len(t, hunks, 1)
		added, removed := Counts(hunks)
		assert.Equal(t, 10_000, added)
		assert.Equal(t, 10_000, removed)
	})
}

func TestRender(t *testing.T) {
	plain := func(rows []string) []string {
		out := make([]string, len(rows))
		for i, r := range rows {
			out[i] = ansi.Strip(r)
		}
		return out
	}

	t.Run("markers", func(t *testing.T) {
		rows := plain(Render(Lines("a\nb\nc\n", "a\nx\nc\n"), 40))

		assert.Equal(t, []string{"@@ -1,3 +1,3 @@", "  a", "- b", "+ x", "  c"}, rows)
	})

	t.Run("a long line is wrapped", func(t *testing.T) {
		rows := plain(Render(Lines("", strings.Repeat("x", 25)+"\n"), 17))

		assert.Equal(t, []string{"@@ -0,0 +1,1 @@", "+ " + strings.Repeat("x", 15), "  " + strings.Repeat("x", 10)}, rows)
	})

	t.Run("a tab is shown as spaces", func(t *testing.T) {
		rows := plain(Render(Lines("", "\tx\n"), 40))

		assert.Equal(t, "+     x", rows[1])
	})

	t.Run("a width that is too small is widened", func(t *testing.T) {
		rows := Render(Lines("", "abc\n"), 1)

		assert.Len(t, rows, 2)
	})

	t.Run("no hunks, no rows", func(t *testing.T) {
		assert.Empty(t, Render(nil, 80))
	})

	t.Run("wide characters are not cut in two", func(t *testing.T) {
		rows := plain(Render(Lines("", strings.Repeat("世", 10)+"\n"), 12))

		for _, row := range rows {
			assert.LessOrEqual(t, ansi.StringWidth(row), 12)
		}
	})
}
