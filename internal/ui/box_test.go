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

// boxScriptLines and boxScriptColumns bound box.js, in the repository's
// style: the cue, the button, starting on Enter's swap alone, the three
// ways an answer stops, a page restored from the back/forward cache, the
// clamp and the example questions took 121 lines, and the cap leaves 4 for a fix.
const (
	boxScriptLines   = 125
	boxScriptColumns = 120
)

// boxBanned is what box.js's code (its comments aside) never uses, beside
// scriptBanned: nothing that sends anything, the ask being ask.js's alone,
// nor reads or changes an address, keeps state in the browser, reaches a
// global through window, logs, or styles inline.
var boxBanned = append(slices.Clone(scriptBanned), "fetch(", "sendBeacon", "WebSocket", "EventSource", "'POST'",
	"history.", "location", "window.", "globalThis", "console.", ".style", "/ui/", "/v1/", "http:", "https:",
	"htmx.", "indexedDB", "cookie")

// The heads of the statements boxProblems reads.
const (
	boxStartHead   = "start.addEventListener('click', function () {"
	boxSwapHead    = "document.addEventListener('htmx:afterSwap', function (event) {"
	boxRequestHead = "document.addEventListener('htmx:beforeRequest', function (event) {"
	boxExampleHead = "document.addEventListener('click', function (event) {"
	boxShowHead    = "function show(state) {"
	boxStopHead    = "function stop() {"
)

// boxRequired is what box.js's code must hold: an answer asked of ask.js
// by curio:ask with the page's cue, and stopped by curio:stop; a keystroke
// and leaving the page stopping it, and a page the back/forward cache
// restores offering it again; the cue read from #ask-cue alone;
// Show more opened by its click and by focus going into the answer, saying
// which it is, and offered only when the answer ended past the clamp; and
// an example's words, an example link's alone, submitted by a click of the
// form's own button, as Enter submits them: htmx sends the button it saw
// clicked (understand=1), which a bare submit of the form lacks; on a plain
// click alone.
var boxRequired = []string{"shell.dispatchEvent(new CustomEvent('curio:ask', {detail: c}));",
	"shell.dispatchEvent(new CustomEvent('curio:stop'));", "box.addEventListener('input', stop);",
	"addEventListener('pagehide', stop);", "addEventListener('pageshow', event => event.persisted && offer());",
	"document.getElementById('ask-cue')",
	"more.addEventListener('click', () => opened(shell.dataset.open !== 'true'));",
	"more.setAttribute('aria-expanded', String(open));", "body.addEventListener('focusin', () => opened(true));",
	"shell.dataset.clamped = String(body.scrollHeight > body.clientHeight + 1);",
	"const example = event.target.closest('a.example');",
	"if (example === null || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey ||",
	"box.value = example.dataset.question;", "submit.click();"}

// boxProblems lists what in box.js's source breaks its rules: those of
// boxBanned and boxRequired, and these, each read in the block it belongs
// to (askBlock):
//   - curio:ask, the one way to the model, is sent only by answer, which
//     only the button's click and the swap of Enter's answer call;
//   - the swap starts an answer only for the form's own request, Enter's,
//     whatever else htmx swaps (a keystroke's, a page's, the follow-up's),
//     once, as #results is swapped (htmx sends afterSwap for every element
//     it swaps in, those out of band too, each the event's target), and
//     only when the cue says so (auto), which Go writes for the person's
//     own Enter alone;
//   - the button asks only for a page with a cue, and puts focus on the
//     region, where the answer is read;
//   - nothing starts one as the page loads: the script ends by offering it;
//   - every request for #results stops the last answer, Enter's and a
//     keystroke's search's, which may go as Enter's page lands and would
//     put its results under Enter's answer, and a later page's; the
//     follow-up's, for #ranking, doesn't;
//   - stop ends the answer before it hides the region, which ask.js's end
//     would show again; show puts the region in its state with the clamp
//     of no answer, so a new answer never opens on the last one's;
//   - an example click takes the click from the link it follows.
func boxProblems(src string) []string {
	var problems []string
	if n := strings.Count(src, "\n"); n > boxScriptLines {
		problems = append(problems, fmt.Sprintf("%d lines", n))
	}
	for i, line := range strings.Split(strings.TrimSuffix(src, "\n"), "\n") {
		if n := len([]rune(line)); n > boxScriptColumns {
			problems = append(problems, fmt.Sprintf("line %d: %d columns", i+1, n))
		}
	}
	code := strings.TrimSpace(jsCode(src))
	if !strings.HasPrefix(code, "(function () {\n  'use strict';\n") || !strings.HasSuffix(code, "\n  offer();\n})();") {
		problems = append(problems, "not one strict IIFE that ends by offering the answer")
	}
	for _, banned := range boxBanned {
		if strings.Contains(code, banned) {
			problems = append(problems, "uses "+banned)
		}
	}
	for _, re := range mapBannedRE {
		if m := re.FindString(code); m != "" {
			problems = append(problems, "uses "+m)
		}
	}
	for _, required := range boxRequired {
		if !strings.Contains(code, required) {
			problems = append(problems, "no "+required)
		}
	}
	if n := strings.Count(code, "'curio:ask'"); n != 1 || !strings.Contains(askBlock(code, "function answer("),
		"'curio:ask'") {
		problems = append(problems, fmt.Sprintf("curio:ask sent %d times, not once, by answer", n))
	}
	swap := askBlock(code, boxSwapHead)
	calls, click, swapped := askCalls(code, "answer"), askCalls(askBlock(code, boxStartHead), "answer"),
		askCalls(swap, "answer")
	if len(calls) != 2 || len(click) != 1 || len(swapped) != 1 {
		problems = append(problems, fmt.Sprintf("%d calls of answer(, not one in the button's click and one in "+
			"the swap", len(calls)))
	}
	if body := askBody(swap); len(body) < 3 || !slices.Equal(body[:3], []string{
		"if (event.detail.requestConfig.elt !== form || event.target.id !== 'results') {", "return;", "}"}) {
		problems = append(problems, "the swap doesn't open by passing over every request but the form's, and "+
			"every element swapped in but #results")
	}
	if !askGuarded(swap, "answer(", boxAutoRE) {
		problems = append(problems, "the swap starts an answer without the cue's auto")
	}
	button := askBlock(code, boxStartHead)
	if !askGuarded(button, "answer(", boxCueRE) || !slices.Contains(askBody(button), "shell.focus();") {
		problems = append(problems, "the button asks without a cue, or leaves focus where it was")
	}
	if body := askBody(askBlock(code, boxRequestHead)); !slices.Equal(body, []string{
		"if (event.detail.requestConfig.target.id === 'results') {", "stop();", "}"}) {
		problems = append(problems, "a request for #results doesn't stop the answer, or another's does")
	}
	if body := askBody(askBlock(code, boxStopHead)); !slices.Equal(body, []string{
		"shell.dispatchEvent(new CustomEvent('curio:stop'));", "show('idle');"}) {
		problems = append(problems, "stop doesn't end the answer and then hide the region")
	}
	if body := askBody(askBlock(code, boxShowHead)); !slices.Equal(body, []string{"shell.dataset.state = state;",
		"shell.dataset.clamped = 'false';", "opened(false);"}) {
		problems = append(problems, "show doesn't put the region in its state, unclamped and closed")
	}
	if !slices.Contains(askBody(askBlock(code, boxExampleHead)), "event.preventDefault();") {
		problems = append(problems, "an example's click follows its link too")
	}
	return problems
}

// boxAutoRE is the guard that the page has a cue and it says auto, and
// boxCueRE that it has one.
var (
	boxAutoRE = regexp.MustCompile(`^if \(c !== null && c\.start === 'auto'\) \{$`)
	boxCueRE  = regexp.MustCompile(`^if \(c !== null\) \{$`)
)

// askGuarded reports whether the first line of code holding what is
// inside the statement that guard matches: the nearest line above it of a
// smaller indent, trimmed, which encloses it.
func askGuarded(code, what string, guard *regexp.Regexp) bool {
	lines := strings.Split(code, "\n")
	at := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, what) })
	if at < 0 {
		return false
	}
	indent := askIndent(lines[at])
	for i := at - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" && askIndent(lines[i]) < indent {
			return guard.MatchString(strings.TrimSpace(lines[i]))
		}
	}
	return false
}

// askIndent is how many spaces line opens with.
func askIndent(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

// boxMutations break one rule of boxProblems each, by replacing from,
// which box.js holds once, with to: each a way an answer would start by
// itself where it must not, or fail to stop, or an example not be Enter,
// or the region not show what it is doing.
var boxMutations = []struct{ name, from, to string }{
	{"started as the page loads", "  offer();\n})();", "  answer(cue());\n})();"},
	{"started as the page loads, offered too", "  offer();\n})();", "  answer(cue());\n  offer();\n})();"},
	{"started on any swap, a reload's restore, a page's or a keystroke's",
		"    if (event.detail.requestConfig.elt !== form || event.target.id !== 'results') {\n      return;\n    }\n", ""},
	{"started on a keystroke's swap", "requestConfig.elt !== form ||", "requestConfig.elt !== box ||"},
	{"started again for each element Enter's answer swaps in, out of band too", " || event.target.id !== 'results'",
		""},
	{"started whatever the cue says", "c !== null && c.start === 'auto'", "c !== null"},
	{"started on any htmx load, a history restore's among them", boxSwapHead,
		"document.addEventListener('htmx:load', function (event) {"},
	{"started on a history restore", "  offer();\n})();",
		"  document.addEventListener('htmx:historyRestore', () => answer(cue()));\n  offer();\n})();"},
	{"started as Back restores the page", "event.persisted && offer());", "event.persisted && answer(cue()));"},
	{"Back's restored page offering nothing", "  addEventListener('pageshow', event => event.persisted && offer());\n", ""},
	{"started by a focus", "  body.addEventListener('focusin', () => opened(true));",
		"  body.addEventListener('focusin', () => answer(cue()));"},
	{"asked without answer", "  box.addEventListener('input', stop);",
		"  box.addEventListener('change', () => shell.dispatchEvent(new CustomEvent('curio:ask', {detail: cue()})));"},
	{"a keystroke that leaves the answer going", "  box.addEventListener('input', stop);\n", ""},
	{"leaving the page with the answer going", "  addEventListener('pagehide', stop);\n", ""},
	{"a new Enter with the last answer going", "      stop();\n", ""},
	{"every request stopping the answer, the follow-up's among them", "requestConfig.target.id === 'results'", "true"},
	{"a keystroke's search sent as Enter's page lands leaving Enter's answer above its results",
		"requestConfig.target.id === 'results'", "requestConfig.elt === form"},
	{"a later page leaving the answer going above it", "requestConfig.target.id === 'results'",
		"requestConfig.elt === form || event.detail.requestConfig.elt === box"},
	{"the region hidden before the answer ends, which shows it again",
		"    shell.dispatchEvent(new CustomEvent('curio:stop'));\n    show('idle');",
		"    show('idle');\n    shell.dispatchEvent(new CustomEvent('curio:stop'));"},
	{"a region whose state never changes", "    shell.dataset.state = state;\n", ""},
	{"a new answer clamped as the last one was", "    shell.dataset.clamped = 'false';\n", ""},
	{"Show more saying the wrong state", "String(open));", "String(!open));"},
	{"the button asking with no cue", "    if (c !== null) {\n      answer(c);", "    {\n      answer(c);"},
	{"the button leaving focus where it was", "      answer(c);\n      shell.focus();", "      answer(c);"},
	{"any link taken for an example", "closest('a.example')", "closest('a')"},
	{"an example's click following its link too", "    event.preventDefault();\n    box.value", "    box.value"},
	{"an example that isn't Enter: no button clicked, no understand=1", "    submit.click();", "    form.requestSubmit(submit);"},
	{"an example taken from a click meant for a new tab", "event.button !== 0 || event.metaKey || ", ""},
	{"an example fetched", "    submit.click();", "    fetch(example.href);"},
}

// TestBoxScript: box.js is one strict IIFE, at most boxScriptLines lines
// of at most boxScriptColumns columns, that sends nothing and starts an
// answer only as boxProblems says: on the button's click, or as Enter's
// answer is swapped in when its cue says so, never as the page loads, on a
// keystroke's, a page's or a restore's swap, or on any other event. A
// keystroke, every request for #results and leaving the page stop it.
// Each of boxMutations, made in box.js, fails it.
func TestBoxScript(t *testing.T) {
	src, err := fs.ReadFile(files, "static/box.js")
	require.NoError(t, err)
	assert.Empty(t, boxProblems(string(src)))
	for _, m := range boxMutations {
		require.Equal(t, 1, strings.Count(string(src), m.from), "%s: box.js holds %q once", m.name, m.from)
		assert.NotEmpty(t, boxProblems(strings.Replace(string(src), m.from, m.to, 1)), m.name)
	}
	for _, bad := range []string{"x.innerHTML = y;", "setTimeout(f, 1);", "fetch(x);", "history.pushState(s, '', a);",
		"location.href = x;", "el.style.x = 1;", "eval(x);", "x.onclick = f;", "window.open(x);",
		"localStorage.setItem('k', 'v');", "htmx.ajax('GET', x);", "answer(cue());"} {
		bad := strings.Replace(string(src), "  offer();\n})();", "  "+bad+"\n  offer();\n})();", 1)
		assert.NotEmpty(t, boxProblems(bad), bad)
	}
	assert.Empty(t, boxProblems(strings.Replace(string(src), "  offer();\n})();",
		"  // answer(cue()); fetch(x);\n  offer();\n})();", 1)), "a comment is no code")
}
