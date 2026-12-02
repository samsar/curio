package ui

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// answerScriptLines and answerScriptColumns bound answer.js, in the
// repository's style: the blocks, the runs, the nested list and the event
// took 87 lines, and the cap leaves 8 for a fix. A larger answer.js is a
// reason to cut code, not to raise the cap.
const (
	answerScriptLines   = 95
	answerScriptColumns = 120
)

// answerBanned is what answer.js's code never uses, beside scriptBanned:
// nothing that sends anything, keeps anything, reaches a global, logs,
// styles, navigates, or sets a property or an attribute by a name it
// isn't written with.
var answerBanned = []string{"fetch(", "WebSocket", "EventSource", "sendBeacon", "indexedDB", "document.cookie",
	"window.", "globalThis", "console.", "debugger", "setHTML", "srcdoc", "setAttribute", "Object.assign", "Reflect.",
	"defineProperty", "insertAdjacent", ".style", "history.", "/ui/", "/v1/", "http:", "https:", "textContent"}

// answerRequired is what answer.js's code must hold: the answer it lays
// out, found once; the runs' only elements, in a table no line adds to;
// a run's text as text, empty for anything else; a citation's address from
// the function ask.js hands it alone, and every citation that leads
// somewhere a link to it, in the run's place; a list nested once at most,
// and a number for its start, set; code left to right; and the event it
// hears, on the answer alone, whose blocks replace the streamed text only
// when they are a list. What these hold is how the page behaves, which
// the browser check sees (a citation followed, a list from 3, code in an
// RTL answer); the source holds the lines that do it.
var answerRequired = []string{"const answer = document.querySelector('#ask .ask-answer');",
	"const tags = new Map([['bold', 'strong'], ['code', 'code']]);", "const tag = tags.get(r.type);",
	"const s = typeof r.text === 'string' ? r.text : '';", "const to = r.type === 'citation' ? href(r) : '';",
	"      if (to !== '') {\n        const a = own(el('a', s));\n        a.href = to;\n        return a;\n      }\n",
	"...(nested ? [] : listOf(item.lists).map(sub => list(sub, href, true)))",
	"    if (l.ordered === true && Number.isInteger(l.start)) {\n      node.start = l.start;\n    }\n",
	"    const pre = el('pre', ...runs(b.runs, href));\n    pre.dir = 'ltr';\n    return pre;\n",
	"answer.addEventListener('curio:answer', function (event) {",
	"if (Array.isArray(blocks) && typeof href === 'function') {",
	"answer.replaceChildren(...blocks.map(b => block(b, href)));"}

var (
	// answerElRE is a call of el, or its definition, and its first
	// argument, the element.
	answerElRE = regexp.MustCompile(`(?:^|[^\w.$])el\(([^,)]*)`)
	// answerTagRE is an element answer.js may make: one of a fixed few by
	// name, a list of either kind, or a run's, from tags.
	answerTagRE = regexp.MustCompile(`^('(p|ul|ol|li|pre|a)'|tag|l\.ordered === true \? 'ol' : 'ul')$`)
	// answerSetRE is a property set by assignment, and its value.
	answerSetRE = regexp.MustCompile(`\.([A-Za-z_$][\w$]*)\s*=([^=][^;]*);`)
	// answerIndexSetRE is a property set by a computed name.
	answerIndexSetRE = regexp.MustCompile(`\]\s*=[^=]`)
)

// answerSets are the only properties answer.js sets, each with the only
// values it may set it to: its own direction, or left to right for code;
// a citation's address, from ask.js; a numbered list's start, a number.
var answerSets = map[string][]string{"dir": {"'auto'", "'ltr'"}, "href": {"to"}, "start": {"l.start"}}

// answerProblems lists what in answer.js's source breaks its rules.
func answerProblems(src string) []string {
	var problems []string
	if n := strings.Count(src, "\n"); n > answerScriptLines {
		problems = append(problems, fmt.Sprintf("%d lines", n))
	}
	for i, line := range strings.Split(strings.TrimSuffix(src, "\n"), "\n") {
		if n := len([]rune(line)); n > answerScriptColumns {
			problems = append(problems, fmt.Sprintf("line %d: %d columns", i+1, n))
		}
	}
	code := strings.TrimSpace(jsCode(src))
	if !strings.HasPrefix(code, "(function () {\n  'use strict';\n") || !strings.HasSuffix(code, "\n})();") {
		problems = append(problems, "not one IIFE, strict from its first line")
	}
	for _, banned := range append(slices.Clone(scriptBanned), answerBanned...) {
		if strings.Contains(code, banned) {
			problems = append(problems, "uses "+banned)
		}
	}
	for _, re := range mapBannedRE {
		if m := re.FindString(code); m != "" {
			problems = append(problems, "uses "+m)
		}
	}
	for _, required := range answerRequired {
		if !strings.Contains(code, required) {
			problems = append(problems, "no "+required)
		}
	}
	if n := strings.Count(code, "createElement("); n != 1 || !strings.Contains(code, "document.createElement(tag);") {
		problems = append(problems, fmt.Sprintf("%d calls of createElement, not el's one", n))
	}
	if n := strings.Count(code, "tags."); n != 1 {
		problems = append(problems, fmt.Sprintf("%d uses of tags, not the one read", n))
	}
	if n := strings.Count(code, "answer."); n != 2 {
		problems = append(problems, fmt.Sprintf("%d uses of the answer, not its event and its replacing", n))
	}
	for _, m := range answerElRE.FindAllStringSubmatch(code, -1) {
		if arg := strings.TrimSpace(m[1]); !answerTagRE.MatchString(arg) {
			problems = append(problems, "an element named by "+arg)
		}
	}
	for _, m := range answerSetRE.FindAllStringSubmatch(code, -1) {
		if !slices.Contains(answerSets[m[1]], strings.TrimSpace(m[2])) {
			problems = append(problems, "sets "+m[1]+" to "+strings.TrimSpace(m[2]))
		}
	}
	if m := answerIndexSetRE.FindString(code); m != "" {
		problems = append(problems, "sets a property by a computed name: "+m)
	}
	return problems
}

// answerMutations break one rule of answerProblems each, by a change made
// in answer.js.
var answerMutations = []struct{ name, from, to string }{
	{"an element named by the daemon", "own(el(tag, s))", "own(el(r.type, s))"},
	{"an element made by the block's type", "    const pre = el('pre', ...runs(b.runs, href));\n",
		"    const pre = el('pre', ...runs(b.runs, href));\n    document.createElement(b.type);\n"},
	{"a tag the daemon adds", "      const tag = tags.get(r.type);\n",
		"      tags.set(r.type, r.type);\n      const tag = tags.get(r.type);\n"},
	{"text parsed as HTML", "    node.append(...kids);", "    node.innerHTML = kids.join('');"},
	{"text parsed by a parser", "    node.append(...kids);", "    node.append(new DOMParser().parseFromString(kids[0], 'text/html'));"},
	{"text parsed by Document.parseHTMLUnsafe", "    node.append(...kids);",
		"    node.append(...Document.parseHTMLUnsafe(kids.join('')).body.childNodes);"},
	{"text parsed by Document.parseHTML", "    node.append(...kids);",
		"    node.append(...Document.parseHTML(kids.join('')).body.childNodes);"},
	{"blocks inserted as HTML", "answer.replaceChildren(...blocks.map(b => block(b, href)));",
		"answer.insertAdjacentHTML('beforeend', blocks.join(''));"},
	{"a run's text as written by the daemon, whatever it is", "const s = typeof r.text === 'string' ? r.text : '';",
		"const s = r.text;"},
	{"a link to the daemon's address", "a.href = to;", "a.href = r.href;"},
	{"a citation's address not ask.js's", "const to = r.type === 'citation' ? href(r) : '';",
		"const to = r.type === 'citation' ? r.text : '';"},
	{"a property the daemon names", "        a.href = to;\n", "        a.href = to;\n        a[r.name] = r.value;\n"},
	{"a run's fields copied onto its link", "        a.href = to;\n", "        Object.assign(a, r);\n"},
	{"an attribute set", "    pre.dir = 'ltr';", "    pre.setAttribute(b.name, b.value);"},
	{"a direction the daemon sets", "    node.dir = 'auto';", "    node.dir = r.dir;"},
	{"a style set", "    pre.dir = 'ltr';", "    pre.style.direction = 'ltr';"},
	{"a handler", "        a.href = to;\n", "        a.href = to;\n        a.onclick = r.text;\n"},
	{"a request sent", "        a.href = to;\n", "        a.href = to;\n        fetch(to);\n"},
	{"lists nested past one level", "list(sub, href, true)", "list(sub, href, false)"},
	{"a start that isn't a number", "l.ordered === true && Number.isInteger(l.start)", "l.ordered === true"},
	{"an event heard from anywhere", "answer.addEventListener('curio:answer'", "document.addEventListener('curio:answer'"},
	{"the streamed text replaced by nothing", "if (Array.isArray(blocks) && typeof href === 'function') {",
		"if (typeof href === 'function') {"},
	{"code read in the answer's direction", "    pre.dir = 'ltr';", "    pre.dir = 'auto';"},
	{"citations never linked", "      if (to !== '') {", "      if (to === '#') {"},
	{"a link without its address", "        a.href = to;\n", ""},
	{"a link made but not shown", "        return a;", "        return s;"},
	{"a list's start dropped", "      node.start = l.start;\n", ""},
	{"the answer added to, not replaced", "answer.replaceChildren(...blocks.map(b => block(b, href)));",
		"answer.replaceChildren(...blocks.map(b => block(b, href)));\n      answer.prepend(...[].concat(answer.childNodes));"},
}

// TestAnswerScript: answer.js is one strict IIFE, at most
// answerScriptLines lines of at most answerScriptColumns columns, that
// lays the done event's blocks out in the answer's place as answerProblems
// says: its elements a fixed few, every text as text, a link's address
// the one ask.js gives it, and no HTML read. Each of answerMutations, made
// in answer.js, fails it.
func TestAnswerScript(t *testing.T) {
	src, err := fs.ReadFile(files, "static/answer.js")
	require.NoError(t, err)
	assert.Empty(t, answerProblems(string(src)))
	for _, m := range answerMutations {
		require.Equal(t, 1, strings.Count(string(src), m.from), "%s: answer.js holds %q once", m.name, m.from)
		bad := strings.Replace(string(src), m.from, m.to, 1)
		assert.NotEmpty(t, answerProblems(bad), m.name)
	}
	assert.NotEmpty(t, answerProblems(string(src)+strings.Repeat("\n", answerScriptLines)), "too long")
	assert.NotEmpty(t, answerProblems(strings.Replace(string(src), "'use strict';", "", 1)), "not strict")
}
