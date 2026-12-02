package ui

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

// askScriptLines and askScriptColumns bound ask.js, in the repository's
// style. The answer's every event, its stream and its bounds took 450
// lines with the old Search | Ask switch; the one box took the switch, its
// words and its history out of ask.js, and the deciding when to answer,
// the button, the clamp and the example questions into box.js, which has
// a cap of its own: ask.js is 469 lines, the answer's refusal as one line
// and the follow-up held behind the answer, for a bounded time, among
// them. A larger ask.js is a reason to cut code, not to raise the cap:
// the answer's formatting is answer.js's, and when it answers box.js's,
// for that reason.
const (
	askScriptLines   = 500
	askScriptColumns = 120
)

// askBanned is what ask.js's code (its comments aside) never uses, beside
// scriptBanned but its "eval", which askEvalRE bans as a word, so that the
// retrieval event's name passes: nothing that sends anything but its one
// POST, keeps state in the browser, reaches a global through window, logs,
// styles inline, navigates, changes the page's address (the answer keeps
// the plan's), draws a frame on a timer, or holds an address of its own,
// which come from its region's data attributes.
var askBanned = append(slices.DeleteFunc(slices.Clone(scriptBanned), func(s string) bool { return s == "eval" }),
	"WebSocket", "EventSource", "sendBeacon", "indexedDB", "document.cookie", "window.", "globalThis", "console.",
	"debugger", "alert(", "confirm(", "prompt(", ".style", "history.", "pushState", "replaceState", "setHTML",
	"requestAnimationFrame", "'GET'", "'PUT'", "'PATCH'", "'DELETE'", "/ui/", "/v1/", "http:", "https:")

// askEvalRE is eval as a word.
var askEvalRE = regexp.MustCompile(`\beval\b`)

// askDaemonTextRE finds a read of words the daemon or the browser wrote,
// which ask.js never shows: an error event's error, an event's reason, a
// problem's detail or title, an error's message, the degraded search's
// warnings, a response's status text or body as text. An event's detail,
// htmx's or box.js's, is the event's own, and an unreadable page's reason
// is docmeta's words for its state, which every list of the dashboard
// shows.
var askDaemonTextRE = regexp.MustCompile(`(\.(error|detail|title|message|warnings|statusText)|\be\.reason)\b|` +
	`\.text\(\)|String\(err`)

// askRequired is what ask.js's code must hold: its idle bound, through
// AbortSignal.timeout alone, the CLI's line cap and its own total cap, an
// abortable request, text alone, escaped IDs, stored strings in their own
// direction, an ask that ends without its done event named by the
// request's ID and, refused with a 503, told starting by the problem type
// the region holds. The request reuses the page's search: its plan, parsed
// from the cue's JSON, or understanding turned off for a page that asked
// the planner and got none, its type, and no rerank. The done event's
// blocks go to answer.js on the answer, with citationHref for every
// citation's address: no address of the daemon's. An ask shows it is
// asking; a refusal, the abstention citing nothing, ends on its note, and
// an answer that wrote nothing on its status, the one line, either way
// telling box.js it ended. The follow-up waits for an answer at most
// holdMs, and a stopped answer's for the page to settle past the box's
// delay; a page the back/forward cache restores sends the one held.
var askRequired = []string{"answer.dispatchEvent(new CustomEvent('curio:answer', {detail: {blocks: e.blocks,",
	"href: m => citationHref(run, m)}}));", "AbortSignal.timeout(idleMs)", "const idleMs = 30000;", "const maxLineChars = 1048576;",
	"const maxStreamBytes = 4194304;", "new AbortController()", ".abort(", "textContent", "encodeURIComponent(",
	"dir: 'auto'", "resp.headers.get('X-Request-Id')", "shell.dataset.startingType",
	"const body = {question: cue.question, rerank: false};", "if (cue.plan !== '') {",
	"body.plan = JSON.parse(cue.plan);",
	"} else if (cue.understand !== '1') {\n      body.understand = false;", "body.filters = {content_type: [cue.type]};",
	"run.refusal = e.abstained === true && (e.citations || []).length === 0 && (e.markers || []).length === 0;",
	"end(run, [note('abstained')]);", "shell.dataset.state = 'asking';",
	"if (run.refusal || answer.textContent.trim() === '') {",
	"status.textContent = shown.join(' ') || announcement || '';",
	"shell.dispatchEvent(new CustomEvent('curio:ended'));", "const holdMs = 25000;", "const settleMs = 1000;",
	"addEventListener('pageshow', event => event.persisted && current === null && release(held));"}

// askProblems lists what in ask.js's source breaks its rules.
func askProblems(src string) []string {
	var problems []string
	if n := strings.Count(src, "\n"); n > askScriptLines {
		problems = append(problems, fmt.Sprintf("%d lines", n))
	}
	for i, line := range strings.Split(strings.TrimSuffix(src, "\n"), "\n") {
		if n := len([]rune(line)); n > askScriptColumns {
			problems = append(problems, fmt.Sprintf("line %d: %d columns", i+1, n))
		}
	}
	code := strings.TrimSpace(jsCode(src))
	if !strings.HasPrefix(code, "(function () {\n  'use strict';\n") || !strings.HasSuffix(code, "\n})();") {
		problems = append(problems, "not one IIFE, strict from its first line")
	}
	for _, banned := range askBanned {
		if strings.Contains(code, banned) {
			problems = append(problems, "uses "+banned)
		}
	}
	for _, re := range append([]*regexp.Regexp{askEvalRE}, mapBannedRE...) {
		if m := re.FindString(code); m != "" {
			problems = append(problems, "uses "+m)
		}
	}
	if m := askDaemonTextRE.FindString(strings.ReplaceAll(code, "event.detail", "event.own")); m != "" {
		problems = append(problems, "shows the daemon's or the browser's words: "+m)
	}
	if n := strings.Count(code, "'POST'"); n != 1 {
		problems = append(problems, strconv.Itoa(n)+" 'POST', not one")
	}
	for _, e := range askEntries {
		calls := askCalls(code, e.name)
		if within := askCalls(askBlock(code, e.within), e.name); len(calls) != 1 || len(within) != 1 {
			problems = append(problems, fmt.Sprintf("%d calls of %s(, not one, in %s", len(calls), e.name, e.within))
		}
	}
	for _, required := range askRequired {
		if !strings.Contains(code, required) {
			problems = append(problems, "no "+required)
		}
	}
	return append(problems, askEndProblems(code)...)
}

// The heads of the listeners askEndProblems reads.
const (
	askStopHead    = "shell.addEventListener('curio:stop', function () {"
	askConfirmHead = "document.addEventListener('htmx:confirm', function (event) {"
)

// askEndProblems lists what in ask.js's code breaks the rules that keep
// one ask in flight at a time, end it once, and keep the rerank follow-up
// behind the answer, each read in the block it belongs to:
//   - ask opens by stopping the ask in flight, before anything of its own
//     is shown or made current, or two asks stream into one answer; and it
//     reads the cue before its run is current, so a cue that won't parse
//     leaves no ask in flight forever, holding the follow-up;
//   - end passes over a run no longer in flight, or an ask stopped or
//     replaced is ended again by its own late failure, on a second line
//     or over the next ask's answer;
//   - end lets the ask go as every way an ask ends must, its request
//     aborted and its answer no longer busy, which a screen reader would
//     otherwise wait on, and stop ends the ask through end, or lets it go
//     so itself, marked stopped first;
//   - the follow-up's request is refused as htmx confirms it, and held,
//     exactly while an answer is in flight, unless it was let go: refused
//     with none in flight, it never comes; let through, the reranker and
//     the writer share the one model and the first token waits; refused
//     once let go, it is held again forever; and holdMs after it was held
//     it is let go, so an answer that stalls holds the order no longer;
//   - release sends the follow-up held, once, as let go, and only while it
//     is on the page;
//   - end lets the held follow-up go once the ask is no longer current, so
//     its confirm isn't refused again, unless the ask was stopped;
//   - box.js's stop ends the ask and lets the follow-up go only once the
//     page settles past the box's delay, and only the latest stop's wait,
//     with no answer in flight: a keystroke whose search goes, a new
//     Enter, a later page each replace the page or, in flight, drop it,
//     while the same words typed again leave the page, whose follow-up
//     goes.
func askEndProblems(code string) []string {
	var problems []string
	body := askBody(askBlock(code, "function ask("))
	if len(body) == 0 || body[0] != "stop();" {
		problems = append(problems, "ask doesn't open by stopping the ask in flight")
	}
	if parsed, current := slices.Index(body, "const body = request(cue);"), slices.Index(body,
		"current = run;"); parsed < 0 || current < parsed {
		problems = append(problems, "ask makes its run current before it reads the cue")
	}
	end := askBlock(code, "function end(")
	if body := askBody(end); len(body) < 2 || body[0] != "if (current !== run) {" || body[1] != "return;" {
		problems = append(problems, "end doesn't open by passing over a run no longer in flight")
	}
	if !askLetsGo(end) {
		problems = append(problems, "end doesn't abort the ask's request and leave its answer no longer busy")
	}
	stop := askBlock(code, "function stop(")
	if !askEndRE.MatchString(stop) && !askLetsGo(stop) {
		problems = append(problems, "stop neither ends the ask through end nor lets it go itself")
	}
	if body := askBody(stop); !slices.Equal(body, []string{"if (current !== null) {", "current.stopped = true;",
		"end(current, []);", "}"}) {
		problems = append(problems, "stop doesn't mark the ask stopped before it ends it")
	}
	if body := askBody(askBlock(code, askConfirmHead)); !slices.Equal(body, []string{
		"const elt = event.detail.elt;", "if (elt.id === 'rerank-status' && current !== null && elt !== freed) {",
		"event.preventDefault();", "held = elt;", "after(holdMs, () => release(elt));", "}"}) {
		problems = append(problems, "the follow-up isn't held exactly while an answer is in flight, for holdMs at "+
			"most")
	}
	if body := askBody(askBlock(code, "function release(")); !slices.Equal(body, []string{
		"if (elt !== null && held === elt) {", "held = null;", "freed = elt;", "if (elt.isConnected) {",
		"elt.dispatchEvent(new CustomEvent('curio:rerank'));", "}", "}"}) {
		problems = append(problems, "release doesn't send the held follow-up once, as let go, and only on its page")
	}
	if n := strings.Count(code, "new CustomEvent('curio:rerank')"); n != 1 {
		problems = append(problems, fmt.Sprintf("curio:rerank sent %d times, not once, by release", n))
	}
	body = askBody(end)
	current, sent := slices.Index(body, "current = null;"), slices.Index(body, "release(held);")
	switch {
	case sent < 0 || current < 0 || sent < current:
		problems = append(problems, "end doesn't let the held follow-up go once the ask is no longer current")
	case body[sent-1] != "if (!run.stopped) {":
		problems = append(problems, "end lets the follow-up of an ask that was stopped go at once")
	}
	if body := askBody(askBlock(code, askStopHead)); !slices.Equal(body, []string{"stop();", "const elt = held;",
		"const n = ++settling;", "after(settleMs, () => n === settling && current === null && release(elt));"}) {
		problems = append(problems, "box.js's stop doesn't let the follow-up go once the page settles, and only then")
	}
	return problems
}

var (
	// askAbortRE and askUnbusyRE are an ask's request aborted and its
	// answer made no longer busy, the two things every way an ask ends
	// must do.
	askAbortRE  = regexp.MustCompile(`\.controller\.abort\(\)`)
	askUnbusyRE = regexp.MustCompile(`\banswer\.removeAttribute\('aria-busy'\)`)
	// askEndRE is stop ending the ask in flight through end.
	askEndRE = regexp.MustCompile(`(^|[^\w.$])end\(current\b`)
)

// askLetsGo reports whether block aborts an ask's request and leaves its
// answer no longer busy.
func askLetsGo(block string) bool {
	return askAbortRE.MatchString(block) && askUnbusyRE.MatchString(block)
}

// askBody is the statements of block, a function's, between its head and
// its closing line, trimmed, its blank lines (a comment's, once jsCode has
// taken it out) left out.
func askBody(block string) []string {
	lines := strings.Split(block, "\n")
	if len(lines) < 2 {
		return nil
	}
	var body []string
	for _, line := range lines[1 : len(lines)-1] {
		if line = strings.TrimSpace(line); line != "" {
			body = append(body, line)
		}
	}
	return body
}

// askEntries hold ask.js to one way to the model: box.js's curio:ask,
// heard on the region, alone calls ask, which alone calls read, which
// alone fetches. So nothing asks as the page loads, which would let
// another site's link, a reload or back load the writer's model, nor on
// any event but the one box.js sends for the person's Enter or click
// (TestBoxScript holds it to those).
var askEntries = []struct{ name, within string }{
	{"ask", "shell.addEventListener('curio:ask', function (event) {"},
	{"read", "function ask("},
	{"fetch", "async function read("},
}

// askCalls are the calls of the function name in code: name( where no
// identifier or member access precedes it (reader.read() is the stream's),
// nor the function keyword, which defines it.
func askCalls(code, name string) []string {
	var calls []string
	for _, m := range regexp.MustCompile(`(?:^|[^\w.$])(function\s+)?`+name+`\(`).FindAllStringSubmatch(code, -1) {
		if m[1] == "" {
			calls = append(calls, m[0])
		}
	}
	return calls
}

// askBlock is the top-level statement of a script's IIFE that opens with
// head, through the line that closes it (askStatement, at the IIFE's
// indent). "" when no statement opens so.
func askBlock(code, head string) string {
	lines := strings.Split(code, "\n")
	if from, to, ok := askStatement(lines, "  ", head); ok {
		return strings.Join(lines[from:to+1], "\n")
	}
	return ""
}

// askStatement is where the statement of lines that opens with indent and
// head begins and ends: the line that closes it is the first after it
// that opens with indent and a "}". ok is false when no statement opens
// so.
func askStatement(lines []string, indent, head string) (from, to int, ok bool) {
	for i, line := range lines {
		if !strings.HasPrefix(line, indent+head) {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], indent+"}") {
				return i, j, true
			}
		}
	}
	return 0, 0, false
}

// askMutate is code with from replaced by to in the top-level statement
// that opens with head (askBlock), "" when that statement doesn't hold
// from.
func askMutate(code, head, from, to string) string {
	block := askBlock(code, head)
	if block == "" || !strings.Contains(block, from) {
		return ""
	}
	return strings.Replace(code, block, strings.Replace(block, from, to, 1), 1)
}

// askEndMutations break one rule of askEndProblems each, by a change in
// the block that opens with head.
var askEndMutations = []struct{ name, head, from, to string }{
	{"a new ask that doesn't stop the last", "function ask(", "    stop();\n", ""},
	{"a cue read after its run is current, a throw holding the follow-up", "function ask(",
		"    const body = request(cue);\n    current = run;\n", "    current = run;\n    const body = request(cue);\n"},
	{"an ask ended twice", "function end(", "    if (current !== run) {\n      return;\n    }\n", ""},
	{"an ended ask left busy", "function end(", "answer.removeAttribute('aria-busy');", ""},
	{"an ended ask's request left going", "function end(", "run.controller.abort();", ""},
	{"a stopped ask forgotten, still going and busy", "function stop(", "end(current, []);",
		"current = null;"},
	{"a stopped ask aborted but left busy", "function stop(", "end(current, []);",
		"current.controller.abort();"},
	{"the follow-up sent beside the answer", askConfirmHead, "      event.preventDefault();\n", ""},
	{"the follow-up held with no answer in flight", askConfirmHead, " && current !== null", ""},
	{"every request of the page's held", askConfirmHead, "elt.id === 'rerank-status' && ", ""},
	{"the follow-up held for as long as an answer stalls", askConfirmHead,
		"      after(holdMs, () => release(elt));\n", ""},
	{"the follow-up let go, then held again", askConfirmHead, " && elt !== freed", ""},
	{"the follow-up let go, but not as let go", "function release(", "      freed = elt;\n", ""},
	{"the held follow-up never sent", "function release(", "elt.dispatchEvent(new CustomEvent('curio:rerank'));",
		""},
	{"the follow-up sent for a page gone", "function release(", "if (elt.isConnected) {", "if (true) {"},
	{"the follow-up sent again for the next answer", "function release(", "      held = null;\n", ""},
	{"the follow-up of the next answer sent", "function release(", "elt !== null && held === elt",
		"elt !== null"},
	{"the follow-up sent while the answer is current", "function end(", "    current = null;\n", ""},
	{"the held follow-up never sent at an answer's end", "function end(", "      release(held);\n", ""},
	{"the follow-up sent as a keystroke stops the answer, before its search goes", "function stop(",
		"      current.stopped = true;\n", ""},
	{"the follow-up of the same words typed again never sent", askStopHead,
		"    after(settleMs, () => n === settling && current === null && release(elt));\n", ""},
	{"the follow-up sent while typing goes on, its search still to go", askStopHead, "n === settling && ", ""},
	{"the follow-up sent beside the next answer", askStopHead, " && current === null", ""},
}

// TestAskScript: ask.js is one strict IIFE, at most askScriptLines lines
// of at most askScriptColumns columns, that makes one kind of request, a
// POST with a deadline between its lines, sent only from box.js's
// curio:ask (askEntries), reusing the page's search, writes text, and
// never changes the address; keeps one ask in flight at a time and the
// rerank follow-up behind it as askEndProblems says, which each of
// askEndMutations, made in ask.js and in a sample, fails; and, outside its
// comments, uses nothing askBanned names. Like actions.js, it has no
// string or regexp holding a comment's opening, which jsCode would strip.
func TestAskScript(t *testing.T) {
	src, err := fs.ReadFile(files, "static/ask.js")
	require.NoError(t, err)
	assert.Empty(t, askProblems(string(src)))

	const entry = "  shell.addEventListener('curio:ask', function (event) {\n    ask(event.detail);\n  });\n"
	const ends = "  function stop() {\n    if (current !== null) {\n      current.stopped = true;\n" +
		"      end(current, []);\n    }\n  }\n" +
		"  function release(elt) {\n    if (elt !== null && held === elt) {\n      held = null;\n      freed = elt;\n" +
		"      if (elt.isConnected) {\n        elt.dispatchEvent(new CustomEvent('curio:rerank'));\n      }\n    }\n  }\n" +
		"  function end(run, lines) {\n    if (current !== run) {\n      return;\n    }\n" +
		"    current = null;\n    run.controller.abort();\n    answer.removeAttribute('aria-busy');\n" +
		"    if (!run.stopped) {\n      release(held);\n    }\n  }\n" +
		"  " + askStopHead + "\n    stop();\n    const elt = held;\n    const n = ++settling;\n" +
		"    after(settleMs, () => n === settling && current === null && release(elt));\n  });\n" +
		"  " + askConfirmHead + "\n    const elt = event.detail.elt;\n" +
		"    if (elt.id === 'rerank-status' && current !== null && elt !== freed) {\n" +
		"      event.preventDefault();\n      held = elt;\n      after(holdMs, () => release(elt));\n    }\n  });\n"
	ok := "(function () {\n  'use strict';\n" + strings.Join(askRequired, "\n") + "\n" + ends +
		"  function ask(cue) {\n    stop();\n    const body = request(cue);\n    current = run;\n    read(body);\n" +
		"  }\n" +
		"  async function read(cue) {\n    await reader.read();\n    fetch(src, {method: 'POST'});\n  }\n" +
		entry + "  const events = ['retrieval'];\n})();\n"
	require.Empty(t, askProblems(ok))
	inject := func(code string) string { return strings.Replace(ok, "  const events", code+"\n  const events", 1) }
	for _, bad := range []string{"x.innerHTML = y;", "setTimeout(f, 1);", "fetch(other);", "history.pushState(s, '', a);",
		"fetch('/v1/ask');", "location.href = x;", "el.style.x = 1;", "eval(x);", "x.onclick = f;",
		"el.setAttribute('onclick', x);", "window.open(x);",
		// The answer changing the page's address, which keeps the plan's.
		"history.replaceState(history.state, '', a);", "replaceState(null, '', a);",
		// An ask as the page loads, which another site's link, a reload or
		// back could make, or on any other event.
		"ask({question: box.value});", "document.addEventListener('DOMContentLoaded', () => ask(cue()));",
		"read({question: q});", "Promise.resolve().then(() => read(cue()));",
		"shell.addEventListener('curio:ended', event => ask(event.detail));",
		// The daemon's or the browser's words.
		"end(run, [e.error]);", "end(run, [e.reason]);", "end(run, [problem.detail || problem.title]);",
		"end(run, [err.message]);", "end(run, [String(err)]);", "end(run, ['HTTP ' + resp.statusText]);",
		"end(run, [await resp.text()]);", "end(run, e.warnings);"} {
		assert.NotEmpty(t, askProblems(inject("  "+bad)), "caught in code: %s", bad)
		assert.Empty(t, askProblems(inject("  // "+bad)), "allowed in a comment: %s", bad)
	}
	for _, bad := range []string{"var x = 1;\n" + ok, ok + "x();\n",
		strings.Replace(ok, "AbortSignal.timeout(idleMs)", "deadline", 1),
		strings.Replace(ok, "'POST'", "'GET'", 1), inject("  // " + strings.Repeat("x", askScriptColumns)),
		inject(strings.Repeat("\n", askScriptLines)),
		// The entry's ask moved out of its listener, and the fetch out of read.
		strings.Replace(ok, entry, "", 1) + "  ask(cue);\n",
		strings.Replace(strings.Replace(ok, "    fetch(src, {method: 'POST'});\n", "", 1), "  const events",
			"  fetch(src, {method: 'POST'});\n  const events", 1)} {
		assert.NotEmpty(t, askProblems(bad), bad)
	}
	// The answer handed to answer.js without blocks, or with an address
	// for a citation that isn't citationHref's, or built here as HTML, or
	// its streamed text parsed as HTML by Document's static parsers; the
	// request planning again, reranking, or without the page's type; a
	// refusal shown as an answer.
	for name, change := range map[string][2]string{
		"no hand-off":           {"answer.dispatchEvent(new CustomEvent('curio:answer'", "answer.append(new CustomEvent('x'"},
		"the event's addresses": {"href: m => citationHref(run, m)}}));", "href: m => m.href}}));"},
		"the blocks as HTML": {"      // answer.js lays the answer out formatted, in the streamed text's place.\n",
			"      answer.innerHTML = e.blocks.map(b => b.html).join('');\n"},
		"the delta parsed by Document.parseHTMLUnsafe": {"        answer.append(e.text);",
			"        answer.append(...Document.parseHTMLUnsafe(e.text).body.childNodes);"},
		"the delta parsed by Document.parseHTML": {"        answer.append(e.text);",
			"        answer.append(...Document.parseHTML(e.text).body.childNodes);"},
		"planned again":       {"      body.understand = false;", "      body.understand = true;"},
		"the plan left out":   {"      body.plan = JSON.parse(cue.plan);", "      body.question = cue.question;"},
		"reranked":            {"const body = {question: cue.question, rerank: false};", "const body = {question: cue.question};"},
		"the type left out":   {"      body.filters = {content_type: [cue.type]};", "      body.filters = {};"},
		"a refusal as answer": {"        end(run, [note('abstained')]);\n        return;\n", ""},
		"a refusal that cites": {"run.refusal = e.abstained === true && (e.citations || []).length === 0",
			"run.refusal = e.abstained === true"},
		// The survivors of the first round's mutants: an ask that never says
		// it is asking, an empty answer left a box, a line left empty, an
		// end box.js never hears of (no clamp, no Show more), a page with no
		// plan parsing one, a hold with no bound, and a restored page whose
		// follow-up never goes.
		"an ask that never says it is asking": {"    shell.dataset.state = 'asking';\n    progress", "    progress"},
		"an empty answer left a box": {"if (run.refusal || answer.textContent.trim() === '') {",
			"if (run.refusal) {"},
		"the line left empty": {"status.textContent = shown.join(' ') || announcement || '';",
			"status.textContent = '';"},
		"an end box.js never hears of":          {"    shell.dispatchEvent(new CustomEvent('curio:ended'));\n", ""},
		"a plan parsed from a page without one": {"if (cue.plan !== '') {", "if (cue.plan === '') {"},
		"a hold past any answer's time":         {"const holdMs = 25000;", "const holdMs = 300000;"},
		"a restored page's follow-up never sent": {
			"  addEventListener('pageshow', event => event.persisted && current === null && release(held));\n", ""},
	} {
		require.Equal(t, 1, strings.Count(string(src), change[0]), name)
		assert.NotEmpty(t, askProblems(strings.Replace(string(src), change[0], change[1], 1)), name)
	}
	for _, m := range askEndMutations {
		for name, code := range map[string]string{"ask.js": string(src), "the sample": ok} {
			bad := askMutate(code, m.head, m.from, m.to)
			require.NotEmpty(t, bad, "%s: %s's %s holds %q", m.name, name, m.head, m.from)
			assert.NotEmpty(t, askEndProblems(jsCode(bad)), "%s, in %s", m.name, name)
		}
	}
}

// askNoteKeyRE finds a note ask.js names by its key: note('key'), or
// fail(run, 'key'), which shows it.
var askNoteKeyRE = regexp.MustCompile(`(?:\bnote\(|\bfail\(run, )'([a-z_]+)'\)`)

// TestAskScript_NotesWorded: every note ask.js names by its key is one
// the region words, an ask's status or one of askNotes, so none it shows
// is empty.
func TestAskScript_NotesWorded(t *testing.T) {
	src, err := fs.ReadFile(files, "static/ask.js")
	require.NoError(t, err)
	code := jsCode(string(src))
	worded := append(slices.Clone(sampleStatuses), askNotes...)
	named := askNoteKeyRE.FindAllStringSubmatch(code, -1)
	require.NotEmpty(t, named)
	for _, m := range named {
		assert.Contains(t, worded, m[1], "the region words %s", m[1])
	}
	assert.True(t, strings.Contains(code, "note('abstained')"), "a refusal ends on its note")
}

// TestAskShell_OneAnnouncement: wherever the search page holds the answer's
// shell, it is outside #results, whose live region would read an answer
// out piece by piece, and the only element in it that announces is
// #ask-status, the end of an answer; each note ask.js may show is a
// template of words, keyed.
func TestAskShell_OneAnnouncement(t *testing.T) {
	r := newRenderer(t)
	shells := 0
	for _, data := range allSamples(t, r)[PageSearch] {
		s := data.(Search)
		doc := parse(t, render(t, r, PageSearch, s))
		shell := byID(doc, "ask")
		assert.Empty(t, withClass(doc, "search-modes"), "no switch")
		if s.Shell() == nil {
			assert.Nil(t, shell, "a page that can't ask has no region")
			continue
		}
		shells++
		require.NotNil(t, shell)
		for p := shell.Parent; p != nil; p = p.Parent {
			assert.NotEqual(t, "results", attrValue(p, "id"), "the region is outside #results")
		}
		assert.Equal(t, "results", attrValue(nextElement(shell), "id"), "the region is right above the results")
		var live []string
		for n := range shell.Descendants() {
			if n.Type == html.ElementNode && (hasAttr(n, "aria-live") || attrValue(n, "role") == "status" ||
				attrValue(n, "role") == "alert") {
				live = append(live, attrValue(n, "id"))
			}
		}
		assert.Equal(t, []string{"ask-status"}, live)
		status := byID(doc, "ask-status")
		assert.Equal(t, "polite", attrValue(status, "aria-live"))
		assert.Equal(t, "action-status", attrValue(status, "class"))
		keys := map[string]string{}
		for _, n := range withAttr(doc, "data-note") {
			assert.Equal(t, "template", n.Data)
			keys[attrValue(n, "data-note")] = textOf(n)
		}
		for _, key := range append(slices.Clone(sampleStatuses), askNotes...) {
			assert.NotEmpty(t, keys[key], "a note for %s", key)
		}
		assert.Equal(t, startingProblem, attrValue(shell, "data-starting-type"))
	}
	assert.Equal(t, 3, shells, "the samples that can ask")
}

// TestSearch_AnswerRegion: a page that can ask holds the answer's region,
// idle until box.js gives it its state, with the button that offers the
// answer and Show more, which names the body it opens and its two labels;
// the box searches as it is typed in, and nothing else triggers it. A page
// with an offer carries its cue, the question, the plan's JSON, the type,
// and the two words box.js and ask.js read, each as Go wrote it; one
// without carries none.
func TestSearch_AnswerRegion(t *testing.T) {
	r := newRenderer(t)
	for _, o := range []*AnswerOffer{nil,
		{Question: "how does kafka rebalance", Plan: `{"kind":"one"}`, Type: "pdf", Start: true},
		{Question: "kafka video", Understand: true}} {
		s := Search{Layout: Layout{Nav: NavSearch}, Query: "q", Results: &SearchResults{}, Offer: o,
			Asking: sampleAsking(AskCan)}
		doc := parse(t, render(t, r, PageSearch, s))
		shell := byID(doc, "ask")
		require.NotNil(t, shell)
		assert.Equal(t, "idle", attrValue(shell, "data-state"))
		assert.Equal(t, "-1", attrValue(shell, "tabindex"), "focus can be put on the answer")
		start := byID(doc, "ask-start")
		require.NotNil(t, start)
		assert.Equal(t, "button", attrValue(start, "type"))
		assert.Equal(t, "Answer this", textOf(start))
		more := byID(doc, "ask-more")
		require.NotNil(t, more)
		assert.Equal(t, "ask-body", attrValue(more, "aria-controls"))
		assert.Equal(t, "false", attrValue(more, "aria-expanded"))
		assert.Equal(t, [2]string{"Show more", "Show less"}, [2]string{attrValue(more, "data-more"),
			attrValue(more, "data-less")})
		require.NotNil(t, byID(doc, "ask-body"))
		assert.Equal(t, "input changed delay:400ms", attrValue(byID(doc, "q"), "hx-trigger"))
		assert.Nil(t, byID(doc, "mode-ask"))
		cue := byID(doc, "ask-cue")
		if o == nil {
			assert.Nil(t, cue)
			continue
		}
		require.NotNil(t, cue)
		assert.Equal(t, []string{o.Question, o.Plan, o.Type, o.UnderstandWord(), o.StartWord()},
			[]string{attrValue(cue, "data-question"), attrValue(cue, "data-plan"), attrValue(cue, "data-type"),
				attrValue(cue, "data-understand"), attrValue(cue, "data-start")})
		assert.Empty(t, textOf(cue), "the cue says nothing to #results' live region")
	}
	assert.Equal(t, [2]string{"auto", "1"}, [2]string{AnswerOffer{Start: true}.StartWord(),
		AnswerOffer{Understand: true}.UnderstandWord()})
	assert.Equal(t, [2]string{"offer", "0"}, [2]string{AnswerOffer{}.StartWord(), AnswerOffer{}.UnderstandWord()})
}

// TestSearch_ExampleQuestions: the empty home offers what the person
// saved about each of their three largest labelled interests, as the home
// names them, and how their interests changed this year, each a link to
// the search of its words carrying them for box.js; none without a
// labelled interest.
func TestSearch_ExampleQuestions(t *testing.T) {
	interests := []Interest{{ID: "a", Label: "Bread baking and sourdough starters"}, {ID: "b"},
		{ID: "c", Label: "Cycling"}, {ID: "d", Label: " "}, {ID: "e", Label: "Kafka"}, {ID: "f", Label: "Chess"}}
	got := exampleQuestions(interests)
	want := []string{"What did I save about Bread baking?", "What did I save about Cycling?",
		"What did I save about Kafka?", "How did my interests change this year?"}
	require.Len(t, got, len(want))
	for i, q := range got {
		assert.Equal(t, want[i], q.Text)
		assert.Equal(t, searchHref(want[i], "", 1, "", ""), q.Href)
	}
	assert.Nil(t, exampleQuestions(nil))
	assert.Nil(t, exampleQuestions([]Interest{{ID: "b"}, {ID: "d", Label: " "}}), "none labelled")
	assert.Len(t, exampleQuestions(interests[:1]), 2)

	r := newRenderer(t)
	doc := parse(t, render(t, r, PageSearch, Search{Layout: Layout{Nav: NavSearch},
		Home: &SearchHome{Interests: interests}, Asking: sampleAsking(AskCan)}))
	links := withClass(doc, "example")
	require.Len(t, links, len(want))
	for i, a := range links {
		assert.Equal(t, want[i], textOf(a))
		assert.Equal(t, want[i], attrValue(a, "data-question"))
		assert.Equal(t, want[i], attrValue(a, "title"))
		assert.Equal(t, got[i].Href, attrValue(a, "href"))
	}
	nav := withClass(doc, "examples")
	require.Len(t, nav, 1)
	assert.Equal(t, "Example questions", attrValue(nav[0], "aria-label"))
	doc = parse(t, render(t, r, PageSearch, Search{Layout: Layout{Nav: NavSearch}, Home: &SearchHome{}}))
	assert.Empty(t, withClass(doc, "examples"))
}

// TestSearch_AskShellAddresses: the region's addresses are the
// dashboard's own, built in Go: where it asks, and the prefixes of the
// pages it links.
func TestSearch_AskShellAddresses(t *testing.T) {
	shell := Search{Asking: sampleAsking(AskCan)}.Shell()
	require.NotNil(t, shell)
	assert.Equal(t, "/v1/ask", shell.Src())
	assert.Equal(t, documentHref(""), shell.DocumentPrefix())
	assert.Equal(t, interestHref(""), shell.InterestPrefix())
	assert.Equal(t, unsortedHref(1, ""), shell.UnsortedPage())
}

// TestSearch_AskOffNote: a page whose address asked for the old Ask mode
// but that can't ask says why in its kind's words, and none of the daemon's; one
// that can, or whose address didn't ask, says nothing.
func TestSearch_AskOffNote(t *testing.T) {
	for off, want := range map[AskOff]string{
		AskOffSet: "Searched your words: Ask is off (ask.enabled: false).",
		AskOffByDefault: "Searched your words: Ask is off by default for m:1, which isn't measured for writing " +
			"answers; ask.enabled: true turns it on (then restart).",
		AskWithheld: "Searched your words: Ask would send your question and pages off this machine, or to another " +
			"provider, which generation.roles.answers doesn't name; name it there, or ask.enabled: false.",
		AskNoStream: "Searched your words: Ask is off: the answers role's provider can't stream answers.",
		AskUnfit: "Searched your words: m:1 didn't pass curio's check for writing answers; set " +
			"generation.roles.answers.model to a model that passes, or ask.enabled: false.",
	} {
		s := Search{Asked: true, Asking: &Asking{Off: off, Model: "m:1"}}
		assert.Equal(t, want, s.AskOffNote(), off)
		s.Asked = false
		assert.Empty(t, s.AskOffNote(), "%s: an address that didn't ask", off)
	}
	assert.Empty(t, Search{Asked: true, Asking: &Asking{Model: "m:1"}}.AskOffNote(), "it can ask")
	assert.Empty(t, Search{Asked: true}.AskOffNote(), "an htmx request, which reads nothing of Ask")
}

// TestAsking_Notes: the words of what an ask ends on beside its status
// are Go's alone. No saved page to answer from is said so it holds on
// every route, the evidence route's pages judged with none for or
// against the claim included, which has words of its own; a refusal of
// the question names the longest one curio takes, when the page knows it;
// an answer left for Search says what stopped it, and how to have it
// whole.
func TestAsking_Notes(t *testing.T) {
	a := Asking{Model: "m:1", MaxQuestion: 512}
	for key, want := range map[string]string{
		"no_sources": "curio found nothing in your library to answer this from.",
		askNoteUnsided: "None of the pages curio judged supports or contradicts the claim, so there is nothing to " +
			"answer from.",
		askNoteUnjudged: "The pages couldn't be judged for and against the claim, so it is answered from the pages " +
			"found.",
		askNoteFailed:   "curio failed while answering; the daemon's log says what went wrong.",
		askNoteQuestion: "curio couldn't take the question as written: a question is at most 512 bytes.",
		askNoteBusy:     "curio is answering as many questions as it takes at once; ask again once one of them ends.",
		askNoteStarting: "curio is starting; ask again in a moment.",
		askNoteRefused:  "curio didn't take the question.",
		askNoteLost: "The connection to curio was lost before the answer ended; curio status says whether the " +
			"daemon runs.",
		askNoteAbstain: "None of your saved pages answers this.",
		askNoteRequest: "Its request ID in the daemon's log:",
	} {
		assert.Equal(t, want, a.note(key), key)
	}
	assert.Equal(t, "curio couldn't take the question as written.", Asking{}.note(askNoteQuestion))
	assert.Empty(t, a.note("no-such-note"))
}

// nextElement is the element after n among its siblings, nil when none.
func nextElement(n *html.Node) *html.Node {
	for s := n.NextSibling; s != nil; s = s.NextSibling {
		if s.Type == html.ElementNode {
			return s
		}
	}
	return nil
}
