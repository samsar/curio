package ask

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shown writes blocks compactly, for the table below: p(…) a paragraph,
// pre(…) code, ul(…) a list, olN(…) one numbered from N, li(…) an item,
// its runs joined by +: "…" text, b"…" bold, c"…" code, @N or @T2 a
// citation.
func shown(blocks []Block) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		parts = append(parts, shownBlock(b))
	}
	return strings.Join(parts, " ")
}

func shownBlock(b Block) string {
	switch b.Kind {
	case BlockParagraph:
		return "p(" + shownRuns(b.Runs) + ")"
	case BlockCode:
		return "pre(" + shownRuns(b.Runs) + ")"
	case BlockList:
	}
	head := "ul("
	if b.Ordered {
		head = "ol" + strconv.Itoa(b.Start) + "("
	}
	items := make([]string, 0, len(b.Items))
	for _, it := range b.Items {
		parts := []string{shownRuns(it.Runs)}
		for _, nested := range it.Lists {
			parts = append(parts, shownBlock(nested))
		}
		items = append(items, "li("+strings.Join(parts, ", ")+")")
	}
	return head + strings.Join(items, ", ") + ")"
}

func shownRuns(runs []Run) string {
	parts := make([]string, 0, len(runs))
	for _, r := range runs {
		switch r.Kind {
		case RunText:
			parts = append(parts, strconv.Quote(r.Text))
		case RunBold:
			parts = append(parts, "b"+strconv.Quote(r.Text))
		case RunCode:
			parts = append(parts, "c"+strconv.Quote(r.Text))
		case RunCitation:
			if r.Cite.Marker != "" {
				parts = append(parts, "@"+r.Cite.Marker)
			} else {
				parts = append(parts, "@"+strconv.Itoa(r.Cite.N))
			}
		}
	}
	return strings.Join(parts, "+")
}

// citedIn is every citation of answer cite reads, of up to 99 sources, and
// of the interests' rows: where a test's answer cites, as an ask places
// them.
func citedIn(answer string) []CitedAt {
	at := slices.Concat(cite(answer, 99).At, citeMarkers(answer, "T", 99).At)
	slices.SortFunc(at, func(a, b CitedAt) int { return a.Start - b.Start })
	return at
}

// TestFormat: the subset, and nothing else of Markdown, as the writers
// write it.
func TestFormat(t *testing.T) {
	for _, tc := range []struct{ name, answer, want string }{
		{"nothing", "", ""},
		{"blank lines only", "\n \n\t\n", ""},
		{"a paragraph", "Plain words.", `p("Plain words.")`},
		{"paragraphs", "One.\n\nTwo.\n\n\n\nThree.", `p("One.") p("Two.") p("Three.")`},
		{"a line break kept", "Line one\nline two", `p("Line one\nline two")`},
		{"indentation of a first line", "   Indented.", `p("Indented.")`},
		{"bold", "**Bold** words, **more**.", `p(b"Bold"+" words, "+b"more"+".")`},
		{"bold inside a word", "a**b**c", `p("a"+b"b"+"c")`},
		{"bold across a line break", "**one\ntwo**", `p(b"one\ntwo")`},
		{"bold unclosed", "an **unclosed bold", `p("an **unclosed bold")`},
		{"bold after a space, closing", "**a **b**", `p("**a "+b"b")`},
		{"bold before a space, opening", "** not bold **", `p("** not bold **")`},
		{"bold before a space, opening, closed", "** a**", `p("** a**")`},
		{"bold before a tab, opening", "**\ta**", `p("**\ta**")`},
		{"bold before a no-break space, opening", "**\u00a0a**", `p("**\u00a0a**")`},
		{"bold after a line break, closing", "**a\n**", `p("**a\n**")`},
		{"bold after a no-break space, closing", "**a\u00a0**", `p("**a\u00a0**")`},
		{"bold empty", "****", `p("****")`},
		{"three asterisks", "***x***", `p("*"+b"x"+"*")`},
		{"four between two bolds", "**a****b**", `p(b"ab")`},
		{"two that closed don't open", "**a**b**", `p(b"a"+"b**")`},
		{"three that closed don't open", "**a***b**", `p(b"a"+"*b**")`},
		{"bold between digits, as CommonMark reads it", "2**3 is 8 and 3**2", `p("2"+b"3 is 8 and 3"+"2")`},
		{"bold pairs", "**a** **b**", `p(b"a"+" "+b"b")`},
		{"emphasis by one mark is text", "*one* and _under_ and __two__", `p("*one* and _under_ and __two__")`},
		{"code", "Run `go test` now.", `p("Run "+c"go test"+" now.")`},
		{"code holding bold's marks", "`**not bold**`", `p(c"**not bold**")`},
		{"code of two backticks", "``a ` b``", `p(c"a ` + "`" + ` b")`},
		{"code unclosed", "an `unclosed code", `p("an ` + "`" + `unclosed code")`},
		{"code across bold's close", "**a `b** c`", `p("**a "+c"b** c")`},
		{"code in bold", "**a `b` c**", `p(b"a "+c"b"+b" c")`},
		{"code of a different length", "`a`` b", `p("` + "`" + `a` + "``" + ` b")`},
		{"a bullet list", "- one\n- two", `ul(li("one"), li("two"))`},
		{"asterisk bullets, the writer's spacing", "*   **Term:** what it is.\n*   Another.",
			`ul(li(b"Term:"+" what it is."), li("Another."))`},
		{"a tab after the bullet", "-\tone", `ul(li("one"))`},
		{"a numbered list", "1. one\n2. two", `ol1(li("one"), li("two"))`},
		{"a numbered list from 3", "3. three\n4. four", `ol3(li("three"), li("four"))`},
		{"a numbered list from 10", "10. ten", `ol10(li("ten"))`},
		{"a number of ten digits is text", "1234567890. x", `p("1234567890. x")`},
		{"a list after a paragraph's line", "Here they are:\n- one\n- two",
			`p("Here they are:") ul(li("one"), li("two"))`},
		{"a numbered list from 1 after a paragraph's line", "Steps:\n1. first", `p("Steps:") ol1(li("first"))`},
		{"a number other than 1 inside a paragraph", "In the year\n2024. it rained.", `p("In the year\n2024. it rained.")`},
		{"a loose list", "1. one\n\n2. two\n\n\n3. three", `ol1(li("one"), li("two"), li("three"))`},
		{"an item's line without indentation", "- one\ngoes on", `ul(li("one\ngoes on"))`},
		{"an item's line indented", "- one\n  goes on", `ul(li("one\n  goes on"))`},
		{"an item's second paragraph", "1. **Step**\n\n   What it does.\n2. Next",
			`ol1(li(b"Step"+"\n\n   What it does."), li("Next"))`},
		{"a paragraph after a list", "- one\n\nAfter.", `ul(li("one")) p("After.")`},
		{"bold across an item's paragraphs isn't", "- **a\n\n  b**", `ul(li("**a\n\n  b**"))`},
		{"a list of the other kind", "- one\n1. two", `ul(li("one")) ol1(li("two"))`},
		{"a nested list", "*   **Kinds:**\n    *   one.\n    *   two.\n*   After.",
			`ul(li(b"Kinds:", ul(li("one."), li("two."))), li("After."))`},
		{"a nested numbered list", "- steps\n  1. first\n  2. second", `ul(li("steps", ol1(li("first"), li("second"))))`},
		{"a nested list of a tab", "- a\n\t- b", `ul(li("a", ul(li("b"))))`},
		{"a bullet indented by one, not nested", "- a\n - b", `ul(li("a"), li("b"))`},
		{"a nested list of the other kind, another list", "- a\n  1. x\n  - y", `ul(li("a", ol1(li("x")), ul(li("y"))))`},
		{"nested lists of changing kinds", "1. a\n   - x\n   2. y\n   3. z\n2. b",
			`ol1(li("a", ul(li("x")), ol2(li("y"), li("z"))), li("b"))`},
		{"nesting past one level is the first's", "- a\n  - b\n    - c\n      - d",
			`ul(li("a", ul(li("b"), li("c"), li("d"))))`},
		{"a nested item's line", "- a\n  - b\n  goes on", `ul(li("a", ul(li("b\n  goes on"))))`},
		{"an item with a marker for text", "- - x", `ul(li("- x"))`},
		{"a marker without text is text", "- \n-", `p("- \n-")`},
		{"a minus sign is text", "-1 is less than 0", `p("-1 is less than 0")`},
		{"a rule is text", "* * *", `p("* * *")`},
		{"a rule of minus signs is text", "- - -", `p("- - -")`},
		{"a rule between paragraphs", "One.\n\n*  *\t*\n\nTwo.", `p("One.") p("*  *\t*") p("Two.")`},
		{"a rule under an item, its text", "- a\n- - -\n  * * * *", `ul(li("a\n- - -\n  * * * *"))`},
		{"two marks, an item", "* *", `ul(li("*"))`},
		{"marks of two kinds, an item", "- * -", `ul(li("* -"))`},
		{"marks then words, an item", "- - - and more", `ul(li("- - and more"))`},
		{"code fenced", "```go\nfmt.Println(1)\n  indented\n```", `pre("fmt.Println(1)\n  indented")`},
		{"code fenced by more", "````\n```\n````", `pre("` + "```" + `")`},
		{"code fenced, a blank line in it", "```\na\n\nb\n```", `pre("a\n\nb")`},
		{"code fenced empty", "```\n```", ""},
		{"code fenced blank", "```\n\n  \n```", ""},
		{"code fenced, its info string after a space", " ``` go\nx\n```", `pre("x")`},
		{"code fence unclosed", "```\ncode\n- not a list", `p("` + "```" + `\ncode") ul(li("not a list"))`},
		{"code fence with words after", "``` not a fence\nx\n```", `p(c" not a fence\nx\n")`},
		{"code fence in a list", "- a\n  ```\n  x\n    y\n  ```\n- b", `ul(li("a")) pre("x\n  y") ul(li("b"))`},
		{"code fence in a list after a blank line", "- a\n\n  ```\n  x\n  ```\n- b", `ul(li("a")) pre("x") ul(li("b"))`},
		{"code fence after a paragraph's line", "Code:\n```\nx\n```", `p("Code:") pre("x")`},
		{"the rest of Markdown is text", "# Heading\n> quote\n| a | b |\n---\n[link](https://example.com)\n" +
			"![image](x.png)\n<b>html</b> &amp; \\*",
			`p("# Heading\n> quote\n| a | b |\n---\n[link](https://example.com)\n![image](x.png)\n<b>html</b> &amp; \\*")`},
		{"CRLF", "a\r\n\r\n- b\r\n- c\r\n", `p("a") ul(li("b"), li("c"))`},
		{"CRLF inside a paragraph", "a\r\nb", `p("a\r\nb")`},
		{"CRLF in code", "```\r\nx\r\ny\r\n```\r\n", `pre("x\ny")`},
		{"bidi and controls", "\u202e**x**\u0000 \u2066y\u2069", `p("\u202e"+b"x"+"\x00 \u2066y\u2069")`},
		{"invalid UTF-8", "\xff**\xfe**", `p("\xff"+b"\xfe")`},
		{"a citation", "A fact [1].", `p("A fact ["+@1+"].")`},
		{"citations in a group and a range", "Facts [1, 2] and [3-5].",
			`p("Facts ["+@1+", "+@2+"] and ["+@3+"-"+@5+"].")`},
		{"a citation in bold", "**Key [2]** fact", `p(b"Key ["+@2+b"]"+" fact")`},
		{"a citation in code", "`x[1]`", `p(c"x["+@1+c"]")`},
		{"a citation in an item", "- one [1]\n  - two [2]", `ul(li("one ["+@1+"]", ul(li("two ["+@2+"]"))))`},
		{"a citation in code fenced", "```\nx [1]\n```", `pre("x ["+@1+"]")`},
		{"a row's citation", "Grew [T2].", `p("Grew ["+@T2+"].")`},
		{"a link's text is no citation", "[1](https://example.com) [2]", `p("[1](https://example.com) ["+@2+"]")`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			blocks := Format(tc.answer, citedIn(tc.answer))
			assert.Equal(t, tc.want, shown(blocks))
			assertFormatted(t, tc.answer, citedIn(tc.answer))
		})
	}
}

// TestFormat_Citations: a citation is placed where cite says it is
// written, by code point, past any letters of several bytes; one out of
// the answer, empty or overlapping one placed before it is left out, and
// none is placed twice.
func TestFormat_Citations(t *testing.T) {
	answer := "Ünïcødé 日本 𝄞 [1], and [2]."
	at := cite(answer, 2).At
	require.Len(t, at, 2)
	assert.Equal(t, `p("Ünïcødé 日本 𝄞 ["+@1+"], and ["+@2+"].")`, shown(Format(answer, at)))
	for name, cited := range map[string][]CitedAt{
		"past the end":   {{Start: 100, End: 101, N: 1}},
		"empty":          {{Start: 2, End: 2, N: 1}},
		"backwards":      {{Start: 3, End: 2, N: 1}},
		"negative":       {{Start: -1, End: 1, N: 1}},
		"overlapping":    {at[0], {Start: at[0].Start, End: at[0].End, N: 2}},
		"in a list mark": {{Start: 0, End: 1, N: 1}},
	} {
		blocks := Format("- a", cited)
		if name != "in a list mark" {
			blocks = Format(answer, cited)
		}
		placed := 0
		forRuns(blocks, func(r Run) {
			if r.Kind == RunCitation {
				placed++
			}
		})
		if name == "overlapping" {
			assert.Equal(t, 1, placed, name)
			continue
		}
		assert.Zero(t, placed, name)
	}
	// Given out of order, the places are placed all the same.
	assert.Equal(t, `p("Ünïcødé 日本 𝄞 ["+@1+"], and ["+@2+"].")`, shown(Format(answer, []CitedAt{at[1], at[0]})))
}

// forRuns calls fn with every run of blocks, in order.
func forRuns(blocks []Block, fn func(Run)) {
	for _, b := range blocks {
		for _, r := range b.Runs {
			fn(r)
		}
		for _, it := range b.Items {
			for _, r := range it.Runs {
				fn(r)
			}
			forRuns(it.Lists, fn)
		}
	}
}

// markersRE is what may be left out of an answer's text between two of
// its pieces: spaces and line breaks, a list's marker, bold's ** and the
// backticks of code or of a fence, with a fence's info string after them.
var markersRE = regexp.MustCompile("^(?:[ \t\r\n]|\\*\\*|```+[ \t]*[A-Za-z0-9_+#.-]*|`+|[-*][ \t]|[0-9]{1,9}\\.[ \t])*$")

// assertFormatted checks what every answer's blocks must be: the runs, in
// order, are the answer's own text, stretches of it in its order with only
// markersRE left out between them; every citation of cited is placed,
// once, in order; no run is empty; a list has items, and a nested list
// none of its own.
func assertFormatted(t testing.TB, answer string, cited []CitedAt) {
	t.Helper()
	blocks, pieces := format(answer, cited)
	var joined strings.Builder
	var citations []CitedAt
	forRuns(blocks, func(r Run) {
		if r.Text == "" {
			t.Errorf("an empty %s run in %q", r.Kind, answer)
		}
		joined.WriteString(r.Text)
		if r.Kind == RunCitation {
			citations = append(citations, r.Cite)
		}
	})
	var fromPieces strings.Builder
	at := 0
	for _, q := range pieces {
		if q.from < at || q.to <= q.from || q.to > len(answer) {
			t.Fatalf("a piece [%d, %d) after %d in %q", q.from, q.to, at, answer)
		}
		if gap := answer[at:q.from]; !markersRE.MatchString(gap) {
			t.Errorf("%q left out of %q", gap, answer)
		}
		fromPieces.WriteString(answer[q.from:q.to])
		at = q.to
	}
	if gap := answer[at:]; !markersRE.MatchString(gap) {
		t.Errorf("%q left out at the end of %q", gap, answer)
	}
	if joined.String() != fromPieces.String() {
		t.Errorf("the runs %q aren't the answer's pieces %q", joined.String(), fromPieces.String())
	}
	if !slices.Equal(citations, cited) {
		t.Errorf("citations placed %v, written %v, in %q", citations, cited, answer)
	}
	var check func(b Block, nested bool)
	check = func(b Block, nested bool) {
		switch b.Kind {
		case BlockParagraph, BlockCode:
			if len(b.Runs) == 0 || len(b.Items) > 0 {
				t.Errorf("a %s of %d runs and %d items in %q", b.Kind, len(b.Runs), len(b.Items), answer)
			}
		case BlockList:
			if len(b.Items) == 0 || len(b.Runs) > 0 {
				t.Errorf("a list of %d items and %d runs in %q", len(b.Items), len(b.Runs), answer)
			}
			for _, it := range b.Items {
				if len(it.Lists) > 0 && nested {
					t.Errorf("a list nested twice in %q", answer)
				}
				for _, l := range it.Lists {
					if l.Kind != BlockList {
						t.Errorf("a %s nested in an item in %q", l.Kind, answer)
					}
					check(l, true)
				}
			}
		}
	}
	for _, b := range blocks {
		check(b, false)
	}
}

// TestFormat_Hostile: answers no writer meant: a 1 MiB answer, and runs of
// markers that would cost a naive parser the square of their length. The
// rules hold for each, and each costs its length: an answer sixteen times
// as long takes well under sixteen squared times as long.
func TestFormat_Hostile(t *testing.T) {
	big := strings.Repeat("Some words **bold [1]** `code` and\n- an item [2]\n  - nested\n```\nx [1]\n```\n\n", 1<<14)
	require.Greater(t, len(big), 1<<20)
	assertFormatted(t, big, citedIn(big))

	for name, unit := range map[string]string{
		"asterisks":                strings.Repeat("*", 64),
		"openers that never close": "**a ",
		"backticks of every length": func() string {
			var b strings.Builder
			for n := 1; n <= 64; n++ {
				b.WriteString(strings.Repeat("`", n) + "a")
			}
			return b.String()
		}(),
		"unclosed fences":            "```a\n",
		"fences of falling length":   "`````````\n````````\n```````\n``````\n`````\n````\n",
		"nested items":               "- a\n  - b\n",
		"nested lists of both kinds": "- a\n  - b\n  1. c\n",
		"a rule's marks":             "* ",
		"rules":                      "- - -\n",
		"citations":                  "[1] ",
		"list markers":               "1. ",
		"blank lines":                "\n\n- a\n\n  b\n",
	} {
		small := strings.Repeat(unit, 4096/len(unit)+1)
		large := strings.Repeat(small, 16)
		assertFormatted(t, small, citedIn(small))
		ratio := growth(small, large, 64)
		assert.Less(t, ratio, 64.0, "%s: %d bytes took %.1f times as long as %d", name, len(large), ratio, len(small))
	}
}

// growth is how many times as long formatting large takes as formatting
// small: the least of up to three tries, ending at the first under bound.
// Each try times the two in turn, five rounds, and takes the least of
// each, so a machine that turns busy partway (CI runs packages side by
// side) slows both alike, where timing one and then the other made the
// later look slower. A parser that costs the square of its input fails
// every try: sixteen times the input takes about 256 times as long,
// against a linear one's 16.
func growth(small, large string, bound float64) float64 {
	smallCited, largeCited := citedIn(small), citedIn(large)
	ratio := math.Inf(1)
	for range 3 {
		s, l := time.Duration(math.MaxInt64), time.Duration(math.MaxInt64)
		for range 5 {
			s = min(s, formatOnce(small, smallCited))
			l = min(l, formatOnce(large, largeCited))
		}
		if ratio = min(ratio, float64(l)/float64(s)); ratio < bound {
			break
		}
	}
	return ratio
}

// formatOnce is how long formatting answer takes, at least a microsecond.
func formatOnce(answer string, cited []CitedAt) time.Duration {
	began := time.Now()
	Format(answer, cited)
	return max(time.Since(began), time.Microsecond)
}

// FuzzFormat: whatever the writer writes, the blocks are its own text
// less the subset's markers, every citation cite reads is placed once,
// and the blocks are well formed.
func FuzzFormat(f *testing.F) {
	for _, seed := range []string{"", "Plain.", "**b** `c` [1]", "- a\n  - b\n1. c", "```go\nx [1]\n```",
		"a\r\n\r\n* b\r\n", "**a **b** c**", "``a ` b``", "\u202e**x**", "1. **Step**\n\n   What [T2].",
		"- a\n  ```\n  x\n  ```", "*   **k:**\n    *   v [1, 2]", "- a\n  1. x\n  - y", "* * *\n- - -"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, answer string) {
		cited := citedIn(answer)
		assertFormatted(t, answer, cited)
		if utf8.ValidString(answer) {
			assert.Equal(t, shown(Format(answer, cited)), shown(Format(answer, cited)), "deterministic")
		}
	})
}

// TestFormat_PromptNamesTheSubset: every writer's prompt but the list
// route's names the subset Format reads, in the one rule, and what it
// leaves out; the list route's asks for plain sentences.
func TestFormat_PromptNamesTheSubset(t *testing.T) {
	for _, words := range []string{"paragraphs", "bullet", "numbered lists", "**bold**", "`code`", "fenced block",
		"no headings, italics, tables, block quotes or links"} {
		assert.Contains(t, formatRule, words)
	}
	for name, template := range map[string]string{"answer": answerTemplate, "evidence": evidenceTemplate,
		"interests": interestsTemplate} {
		assert.Equal(t, 1, strings.Count(template, formatRule), name)
		assert.NotContains(t, template, "plain sentences", name)
	}
	assert.NotContains(t, listTemplate, formatRule, "list")
	assert.Equal(t, 1, strings.Count(listTemplate, "\n- Answer in the language of the question, in plain sentences.\n"),
		"list")
	assert.Equal(t, len(probes), strings.Count(probeText(), formatRule), "every probe's prompt")
}
