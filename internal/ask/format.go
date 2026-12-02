package ask

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// An answer is formatted in a Markdown subset, the one formatRule names to
// the writer, and nothing else of Markdown is read: paragraphs, split by a
// blank line; bullet lists ("- " or "* ") and numbered lists ("1. "), one
// level of them nested in an item; **bold**; `code`; and code fenced by
// three or more backticks. A heading, a rule ("* * *"), a link, an image,
// a table, a block quote, raw HTML, an escape, an entity or emphasis by a
// single * or _ is its own text, and so is a marker left unclosed. The
// answer's text is never changed: every run is a stretch of it as
// written, and only the subset's markers, the indentation and the line
// breaks between blocks are left out. The writer's answers are what is
// formatted, so the rules follow what models write, not CommonMark's every
// case: a list may follow a paragraph's line without a blank line between,
// a bullet anywhere and a numbered list from 1, as a model writes "Here
// are the points:" then its list; and an item's lines, indented or not,
// are its own until a blank line, after which only an indented line
// continues it.

// BlockKind is what a block of a formatted answer is.
type BlockKind string

// The blocks.
const (
	BlockParagraph BlockKind = "paragraph"
	BlockList      BlockKind = "list"
	BlockCode      BlockKind = "code"
)

// RunKind is what a run of a block's text is.
type RunKind string

// The runs.
const (
	RunText     RunKind = "text"
	RunBold     RunKind = "bold"
	RunCode     RunKind = "code"
	RunCitation RunKind = "citation"
)

// Run is a stretch of an answer's text as written, in one style: plain,
// bold or code; or a citation's number, whose Cite is the CitedAt it was
// placed from, saying what it cites. A citation written in bold or in
// code is a citation run all the same, so it is linked wherever it
// stands.
type Run struct {
	Kind RunKind
	Text string
	Cite CitedAt
}

// Block is one block of a formatted answer: a paragraph or a fenced code
// block, of Runs; or a list, ordered from Start or not, of Items.
type Block struct {
	Kind    BlockKind
	Runs    []Run
	Ordered bool
	Start   int
	Items   []Item
}

// Item is one item of a list: its text, and the lists nested in it, one
// after another where their markers' kind changes, whose items hold no
// list of their own (Lists[i].Items[j].Lists is empty).
type Item struct {
	Runs  []Run
	Lists []Block
}

// Format is answer as blocks in the subset above, each citation of cited
// (where the answer's citations are written, as CitationsOf places them)
// a run of its own wherever it is written: in a list's item, in bold, in
// code. A place out of the answer, empty, or overlapping one placed before
// it is left out. Its time is linear in the answer's length, whatever the
// answer holds.
func Format(answer string, cited []CitedAt) []Block {
	blocks, _ := format(answer, cited)
	return blocks
}

// piece is a stretch of the answer, [from, to) in bytes, as one kind of
// run, and the citation it is, for a citation's.
type piece struct {
	from, to int
	kind     RunKind
	cite     CitedAt
}

// format is Format, with every piece of the answer's text the blocks hold,
// in the order they hold them, which is the answer's: what the tests read
// to check that the runs are the answer less the markers.
func format(answer string, cited []CitedAt) ([]Block, []piece) {
	p := &formatter{s: answer, lines: splitLines(answer)}
	p.closers = closersAfter(answer, p.lines)
	p.parse()
	p.placeCitations(cited)
	return p.build()
}

// line is one line of the answer: its text [start, end), without its
// ending ("\n" or "\r\n"); where its text begins after its indentation,
// body; how many columns that indentation is, a tab to the next multiple
// of four; and where the next line starts.
type line struct {
	start, end, body, next, indent int
}

// blank reports whether l holds nothing but spaces and tabs.
func (l line) blank() bool { return l.body == l.end }

// splitLines are s's lines; a last line without its ending is one too.
func splitLines(s string) []line {
	var out []line
	for start := 0; start < len(s); {
		next := len(s)
		end := next
		if i := strings.IndexByte(s[start:], '\n'); i >= 0 {
			end = start + i
			next = end + 1
		}
		if end > start && s[end-1] == '\r' {
			end--
		}
		body, indent := start, 0
		for ; body < end && (s[body] == ' ' || s[body] == '\t'); body++ {
			if s[body] == '\t' {
				indent = (indent/4 + 1) * 4
			} else {
				indent++
			}
		}
		out = append(out, line{start: start, end: end, body: body, next: next, indent: indent})
		start = next
	}
	return out
}

// fenceMin is the fewest backticks that open or close a code block.
const fenceMin = 3

// backticks is how many backticks s holds from i on.
func backticks(s string, i, end int) int {
	n := 0
	for i+n < end && s[i+n] == '`' {
		n++
	}
	return n
}

// closerOf is how many backticks l is, when it is a line that can close a
// code block (fenceMin or more and nothing after them but spaces and
// tabs), else 0.
func closerOf(s string, l line) int {
	n := backticks(s, l.body, l.end)
	if n < fenceMin || strings.TrimRight(s[l.body+n:l.end], " \t") != "" {
		return 0
	}
	return n
}

// closersAfter is, for each line, the most backticks of a line after it
// that can close a code block (0 for none): an opening fence with more
// than that has no closer, which is known without looking for it, so a
// run of unclosed fences costs no more than its length.
func closersAfter(s string, lines []line) []int {
	out := make([]int, len(lines))
	most := 0
	for i := len(lines) - 1; i >= 0; i-- {
		out[i] = most
		most = max(most, closerOf(s, lines[i]))
	}
	return out
}

// isInfo reports whether s, what follows an opening fence's backticks, is
// a fence's info string: a language's name or nothing, which isn't shown.
// Anything else (a backtick, a bracket, a space inside) is no fence: such a
// line is text.
func isInfo(s string) bool {
	for i := range len(s) {
		switch c := s[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.IndexByte("_+#.-", c) >= 0:
		default:
			return false
		}
	}
	return true
}

// marker is a list item's marker on a line: whether it is numbered, its
// number, and where the item's text begins.
type marker struct {
	ordered bool
	number  int
	text    int
}

// maxNumberDigits bounds a numbered item's number, as CommonMark does.
const maxNumberDigits = 9

// markerOf is l's list marker, if it opens with one: "-" or "*", or one to
// nine digits and ".", then a space or a tab, then text. A rule is none.
func markerOf(s string, l line) (marker, bool) {
	i := l.body
	var m marker
	switch {
	case i < l.end && (s[i] == '-' || s[i] == '*'):
		if isRule(s, l, s[i]) {
			return marker{}, false
		}
		i++
	default:
		digits := 0
		for i < l.end && s[i] >= '0' && s[i] <= '9' && digits < maxNumberDigits+1 {
			m.number = 10*m.number + int(s[i]-'0')
			i++
			digits++
		}
		if digits == 0 || digits > maxNumberDigits || i >= l.end || s[i] != '.' {
			return marker{}, false
		}
		m.ordered = true
		i++
	}
	if i >= l.end || (s[i] != ' ' && s[i] != '\t') {
		return marker{}, false
	}
	for i < l.end && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i == l.end {
		return marker{}, false
	}
	m.text = i
	return m, true
}

// ruleMin is the fewest marks of a thematic break.
const ruleMin = 3

// isRule reports whether l is a thematic break of mark: ruleMin or more of
// it, and nothing else but spaces and tabs. A rule isn't in the subset, so
// "* * *" and "- - -" are their own text, never an item holding "* *".
func isRule(s string, l line, mark byte) bool {
	n := 0
	for i := l.body; i < l.end; i++ {
		switch s[i] {
		case mark:
			n++
		case ' ', '\t':
		default:
			return false
		}
	}
	return n >= ruleMin
}

// span is a stretch of the answer, [from, to) in bytes.
type span struct{ from, to int }

// draft is a block as parsed, before its inline runs are read and the
// citations placed: a paragraph's text, a code block's pieces, or a
// list's items.
type draft struct {
	kind    BlockKind
	text    []span
	pieces  []piece
	ordered bool
	start   int
	items   []*draftItem
}

// draftItem is an item as parsed: its text, a stretch for each of its
// paragraphs (lines that follow one another, a blank line between two),
// and its nested lists.
type draftItem struct {
	text   []span
	pieces []piece
	lists  []*draft
}

// formatter parses one answer.
type formatter struct {
	s       string
	lines   []line
	closers []int
	blocks  []*draft
}

// fenceAt is the line that closes the code block that line i opens, and
// whether it opens one: fenceMin or more backticks and an info string,
// closed by a later line of at least as many backticks and nothing else.
// Looking for the closer is paid for by the lines it finds, which the code
// block then holds.
func (p *formatter) fenceAt(i int) (int, bool) {
	l := p.lines[i]
	n := backticks(p.s, l.body, l.end)
	if n < fenceMin || p.closers[i] < n || !isInfo(strings.Trim(p.s[l.body+n:l.end], " \t")) {
		return 0, false
	}
	j := i + 1
	for closerOf(p.s, p.lines[j]) < n {
		j++
	}
	return j, true
}

// parse reads the answer's lines into blocks.
func (p *formatter) parse() {
	for i := 0; i < len(p.lines); {
		l := p.lines[i]
		if l.blank() {
			i++
			continue
		}
		if j, ok := p.fenceAt(i); ok {
			p.code(i, j)
			i = j + 1
			continue
		}
		if _, ok := markerOf(p.s, l); ok {
			i = p.list(i)
			continue
		}
		i = p.paragraph(i)
	}
}

// interrupts reports whether line i ends a paragraph above it: a code
// block, a bullet, or a numbered item numbered 1.
func (p *formatter) interrupts(i int) bool {
	if _, ok := p.fenceAt(i); ok {
		return true
	}
	m, ok := markerOf(p.s, p.lines[i])
	return ok && (!m.ordered || m.number == 1)
}

// paragraph reads the paragraph that begins at line i, through its last
// line, and returns the line after it.
func (p *formatter) paragraph(i int) int {
	j := i + 1
	for j < len(p.lines) && !p.lines[j].blank() && !p.interrupts(j) {
		j++
	}
	p.blocks = append(p.blocks, &draft{kind: BlockParagraph, text: []span{{p.lines[i].body, p.lines[j-1].end}}})
	return j
}

// code reads the code block that line i opens and line j closes: the lines
// between, each less as much indentation as the opening fence had. A code
// block of blank lines, or of none, is left out.
func (p *formatter) code(i, j int) {
	indent := p.lines[i].indent
	var pieces []piece
	shown := false
	for k := i + 1; k < j; k++ {
		l := p.lines[k]
		shown = shown || !l.blank()
		from, col := l.start, 0
		for from < l.end && col < indent && (p.s[from] == ' ' || p.s[from] == '\t') {
			if p.s[from] == '\t' {
				col = (col/4 + 1) * 4
			} else {
				col++
			}
			from++
		}
		pieces = appendPiece(pieces, piece{from: from, to: l.end, kind: RunText})
		if k+1 < j {
			pieces = append(pieces, piece{from: l.next - 1, to: l.next, kind: RunText})
		}
	}
	if shown {
		p.blocks = append(p.blocks, &draft{kind: BlockCode, pieces: pieces})
	}
}

// nestIndent is how much more than its list's first item a line's marker
// must be indented to open an item nested in the item above it. A list
// nested deeper than one level is read as the first level's: one level is
// what the writer's answers nest (a bullet's points under it), and a page
// at the answer's reading measure has no room for more.
const nestIndent = 2

// list reads the list that begins at line i, numbered or not as its first
// item is, and returns the line after it. An item of the other kind at the
// list's own level ends it, and so do a code block and, after a blank
// line, a line neither an item nor indented under one. A nested item of
// the other kind ends the list nested above it and begins another in the
// same item, as CommonMark reads it, so a numbered step's bullet note is
// no step. Any other line continues the last item, nested or not.
func (p *formatter) list(i int) int {
	first, _ := markerOf(p.s, p.lines[i])
	top := p.lines[i].indent
	list := &draft{kind: BlockList, ordered: first.ordered, start: first.number}
	p.blocks = append(p.blocks, list)
	var cur *draftItem // the item a line of text continues: the last, or the last nested in it
	for i < len(p.lines) {
		l := p.lines[i]
		if l.blank() {
			j := i + 1
			for j < len(p.lines) && p.lines[j].blank() {
				j++
			}
			if j == len(p.lines) {
				return j
			}
			if _, ok := p.fenceAt(j); ok {
				return j
			}
			if _, ok := markerOf(p.s, p.lines[j]); ok {
				i = j // the list goes on, its items apart
				continue
			}
			if p.lines[j].indent < top+nestIndent {
				return j
			}
			// Another paragraph of the last item's.
			cur.text = append(cur.text, span{p.lines[j].body, p.lines[j].end})
			i = j + 1
			continue
		}
		if _, ok := p.fenceAt(i); ok {
			return i
		}
		m, ok := markerOf(p.s, l)
		switch {
		case ok && l.indent >= top+nestIndent:
			parent := list.items[len(list.items)-1]
			if n := len(parent.lists); n == 0 || parent.lists[n-1].ordered != m.ordered {
				parent.lists = append(parent.lists, &draft{kind: BlockList, ordered: m.ordered, start: m.number})
			}
			nested := parent.lists[len(parent.lists)-1]
			cur = &draftItem{text: []span{{m.text, l.end}}}
			nested.items = append(nested.items, cur)
		case ok && m.ordered != list.ordered:
			return i
		case ok:
			cur = &draftItem{text: []span{{m.text, l.end}}}
			list.items = append(list.items, cur)
		default:
			cur.text[len(cur.text)-1].to = l.end
		}
		i++
	}
	return i
}

// appendPiece appends q to pieces unless it is empty.
func appendPiece(pieces []piece, q piece) []piece {
	if q.to <= q.from {
		return pieces
	}
	return append(pieces, q)
}

// textPieces are the pieces of text, a stretch for each paragraph, read
// for their inline runs; the blank line between two paragraphs is text of
// its own, which keeps them apart.
func (p *formatter) textPieces(text []span) []piece {
	var out []piece
	for k, t := range text {
		if k > 0 {
			out = appendPiece(out, piece{from: text[k-1].to, to: t.from, kind: RunText})
		}
		out = append(out, p.inline(t.from, t.to)...)
	}
	return out
}

// inline is the pieces of the text [from, to): its code spans, then its
// bold, then the rest as text. A code span is a run of backticks to the
// next run of as many, its text taken as written, ** in it included. Bold
// is ** before a character that isn't a space to the nearest ** after
// one, outside code; it nests in nothing, and an opening ** whose bold
// never closes is text. Each run of backticks and of asterisks is looked
// at once, so a text of nothing but markers costs its length.
func (p *formatter) inline(from, to int) []piece {
	s := p.s
	codes, inner := p.codeSpans(from, to)
	// bold holds each pair's two "**", where each begins.
	var bold []int
	open := -1 // where the "**" that would open bold begins
	c := 0     // the next code span
	for i := from; i < to; {
		if c < len(codes) && i == codes[c].from {
			i = codes[c].to
			c++
			continue
		}
		if s[i] != '*' {
			i++
			continue
		}
		j := i
		for j < to && s[j] == '*' {
			j++
		}
		if j-i >= 2 {
			closes := i > from && !spaceBefore(s, from, i) && open >= 0 && i > open+2
			if closes {
				bold = append(bold, open, i)
				open = -1
			}
			// A run's last two asterisks open, unless its first two
			// closed and too few are left.
			if j < to && !spaceAt(s, j, to) && (!closes || j-i >= 4) {
				open = j - 2
			}
		}
		i = j
	}
	var out []piece
	kind, cursor := RunText, from
	for b, k := 0, 0; b < len(bold) || k < len(codes); {
		if b < len(bold) && (k == len(codes) || bold[b] < codes[k].from) {
			out = appendPiece(out, piece{from: cursor, to: bold[b], kind: kind})
			cursor = bold[b] + 2
			kind = RunBold
			if b%2 == 1 {
				kind = RunText
			}
			b++
			continue
		}
		out = appendPiece(out, piece{from: cursor, to: codes[k].from, kind: kind})
		out = append(out, piece{from: inner[k].from, to: inner[k].to, kind: RunCode})
		cursor = codes[k].to
		k++
	}
	return appendPiece(out, piece{from: cursor, to: to, kind: kind})
}

// codeSpans are the code spans of [from, to), their backticks included,
// and their text. A run of backticks opens one when a later run of as many
// follows, and those between are its text. Each length's runs are a queue
// read once, so finding the next run of a length costs nothing twice.
func (p *formatter) codeSpans(from, to int) (codes, inner []span) {
	type ticks struct{ at, n int }
	var runs []ticks
	for i := from; i < to; {
		if p.s[i] != '`' {
			i++
			continue
		}
		n := backticks(p.s, i, to)
		runs = append(runs, ticks{i, n})
		i += n
	}
	byLength := map[int][]int{}
	for k, r := range runs {
		byLength[r.n] = append(byLength[r.n], k)
	}
	read := map[int]int{}
	for k := 0; k < len(runs); {
		r := runs[k]
		queue, h := byLength[r.n], read[r.n]
		for h < len(queue) && queue[h] <= k {
			h++
		}
		read[r.n] = h
		if h == len(queue) {
			k++
			continue
		}
		closing := runs[queue[h]]
		codes = append(codes, span{r.at, closing.at + closing.n})
		inner = append(inner, span{r.at + r.n, closing.at})
		k = queue[h] + 1
	}
	return codes, inner
}

// spaceBefore reports whether the character before i, in [from, i), is a
// space.
func spaceBefore(s string, from, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(s[from:i])
	return unicode.IsSpace(r)
}

// spaceAt reports whether the character at i, in [i, to), is a space.
func spaceAt(s string, i, to int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:to])
	return unicode.IsSpace(r)
}

// citeSpan is a citation's place in bytes, and the citation.
type citeSpan struct {
	from, to int
	cite     CitedAt
}

// citeSpans are cited's places in s in bytes, in order: those out of s,
// empty, or overlapping one before them are left out.
func citeSpans(s string, cited []CitedAt) []citeSpan {
	sorted := slices.Clone(cited)
	slices.SortStableFunc(sorted, func(a, b CitedAt) int { return a.Start - b.Start })
	var out []citeSpan
	runes, bytes, placed := 0, 0, 0
	advance := func(to int) {
		for runes < to && bytes < len(s) {
			_, size := utf8.DecodeRuneInString(s[bytes:])
			bytes += size
			runes++
		}
	}
	for _, c := range sorted {
		if c.Start < placed || c.End <= c.Start {
			continue
		}
		advance(c.Start)
		from := bytes
		advance(c.End)
		if runes < c.End {
			break
		}
		out = append(out, citeSpan{from: from, to: bytes, cite: c})
		placed = c.End
	}
	return out
}

// placeCitations reads every block's text into pieces and makes each
// citation of cited a piece of its own, within the piece of text, bold or
// code it is written in.
func (p *formatter) placeCitations(cited []CitedAt) {
	var targets []*[]piece
	var add func(d *draft)
	add = func(d *draft) {
		if d.kind != BlockList {
			if d.kind == BlockParagraph {
				d.pieces = p.textPieces(d.text)
			}
			targets = append(targets, &d.pieces)
			return
		}
		for _, item := range d.items {
			item.pieces = p.textPieces(item.text)
			targets = append(targets, &item.pieces)
			for _, nested := range item.lists {
				add(nested)
			}
		}
	}
	for _, d := range p.blocks {
		add(d)
	}
	at := citeSpans(p.s, cited)
	k := 0
	for _, t := range targets {
		var out []piece
		for _, q := range *t {
			for k < len(at) && at[k].from < q.to {
				c := at[k]
				k++
				if c.from < q.from || c.to > q.to {
					continue // written where no text is shown: never, as cite reads citations
				}
				out = appendPiece(out, piece{from: q.from, to: c.from, kind: q.kind})
				out = append(out, piece{from: c.from, to: c.to, kind: RunCitation, cite: c.cite})
				q.from = c.to
			}
			out = appendPiece(out, q)
		}
		*t = out
	}
}

// build is the blocks as parsed, each run its pieces of one kind that
// follow one another joined, and every piece in the order the blocks
// hold them.
func (p *formatter) build() ([]Block, []piece) {
	var all []piece
	runs := func(pieces []piece) []Run {
		all = append(all, pieces...)
		var out []Run
		for k := 0; k < len(pieces); {
			q := pieces[k]
			if q.kind == RunCitation {
				out = append(out, Run{Kind: RunCitation, Text: p.s[q.from:q.to], Cite: q.cite})
				k++
				continue
			}
			var b strings.Builder
			j := k
			for ; j < len(pieces) && pieces[j].kind == q.kind; j++ {
				b.WriteString(p.s[pieces[j].from:pieces[j].to])
			}
			out = append(out, Run{Kind: q.kind, Text: b.String()})
			k = j
		}
		return out
	}
	var list func(d *draft) Block
	list = func(d *draft) Block {
		b := Block{Kind: BlockList, Ordered: d.ordered, Start: d.start}
		for _, it := range d.items {
			item := Item{Runs: runs(it.pieces)}
			for _, nested := range it.lists {
				item.Lists = append(item.Lists, list(nested))
			}
			b.Items = append(b.Items, item)
		}
		return b
	}
	blocks := make([]Block, 0, len(p.blocks))
	for _, d := range p.blocks {
		if d.kind == BlockList {
			blocks = append(blocks, list(d))
			continue
		}
		blocks = append(blocks, Block{Kind: d.kind, Runs: runs(d.pieces)})
	}
	return blocks, all
}
