package ui

import (
	"bytes"
	"io/fs"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/samsar/curio/internal/store"
	"github.com/samsar/curio/internal/ui/uitest"
)

// TestActions pins every Action constructor's request: its method, path and
// body, exactly, and where it reports; one kind each, and every kind made
// by one.
func TestActions(t *testing.T) {
	for _, tc := range []struct {
		action              Action
		method, path, body  string
		field, join, status string
		kind                ActionKind
		done, doneOff       string
	}{
		{refetchAction("d1"), "POST", "/v1/documents/d1/refetch", "", "", "", documentStatus, ActionRefetch,
			"Refetch requested", ""},
		{forcedRefetchAction("d1"), "POST", "/v1/documents/d1/refetch?force=1", "", "", "", documentStatus,
			ActionForcedRefetch, "Refetch requested", ""},
		{reindexAction("d1"), "POST", "/v1/documents/d1/reindex", "", "", "", documentStatus, ActionReindex,
			"Reindex requested", ""},
		{rebuildAction(), "POST", "/v1/interests/rebuild", "", "", "", rebuildStatus, ActionRebuild, "Rebuild requested", ""},
		{pauseAction(), "PUT", "/v1/queue", `{"paused":true}`, "", "", queueStatus, ActionPause, "Queue paused", ""},
		{resumeAction(), "PUT", "/v1/queue", `{"paused":false}`, "", "", queueStatus, ActionResume, "Queue resumed", ""},
		{throttleAction(store.ThrottleGentle), "PUT", "/v1/queue", `{"throttle":"gentle"}`, "", "", queueStatus,
			ActionThrottle, "Throttle set to gentle", ""},
		{keepAwakeAction(), "PUT", "/v1/queue", "", "keep_awake", "", queueStatus, ActionKeepAwake,
			"Keep awake turned on", "Keep awake turned off"},
		{scheduleAction(), "PUT", "/v1/queue", "", "", "-", queueStatus, ActionSchedule, "Schedule saved", ""},
		{scheduleOffAction(), "PUT", "/v1/queue", `{"schedule":"off"}`, "", "", queueStatus, ActionScheduleOff,
			"Schedule turned off", ""},
		{refetchCauseAction("anti_bot", 926), "POST", "/v1/documents/refetch-all?cause=anti_bot", "", "", "",
			failuresStatus, ActionRefetchCause, "Blocked by bot protection: 926 refetches queued", ""},
		{refetchDeadLinksAction(819), "POST", "/v1/documents/refetch-all?cause=dead_link&state=dead", "", "", "",
			failuresStatus, ActionRefetchDeadLinks, "Dead link: 819 refetches queued", ""},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			a := tc.action
			body, err := a.Body()
			require.NoError(t, err)
			assert.Equal(t, []string{tc.method, tc.path, tc.body, tc.field, tc.join, tc.status},
				[]string{a.Method, a.Path, body, a.Field, a.Join, a.Status})
			assert.Equal(t, tc.kind, a.Kind)
			assert.Equal(t, []string{tc.done, tc.doneOff}, []string{a.Done, a.DoneOff})
		})
	}
	normal, err := throttleAction(store.ThrottleNormal).Body()
	require.NoError(t, err)
	assert.Equal(t, `{"throttle":"normal"}`, normal)
	assert.Len(t, ActionKinds, 12, "a kind for each constructor above")
	assert.Equal(t, "Other: 1 refetch queued", refetchCauseAction("other", 1).Done)
	assert.Equal(t, "Dead link: 1,024 refetches queued", refetchDeadLinksAction(1024).Done)
}

// TestActions_EscapeCauses: a cause, however odd, is one escaped value of
// refetch-all's query, and says what the daemon took by its code when this
// build has no words for it.
func TestActions_EscapeCauses(t *testing.T) {
	a := refetchCauseAction("a&b=c #1", 1)
	path, query, found := strings.Cut(a.Path, "?")
	require.True(t, found)
	assert.Equal(t, "/v1/documents/refetch-all", path)
	values, err := url.ParseQuery(query)
	require.NoError(t, err)
	assert.Equal(t, url.Values{"cause": {"a&b=c #1"}}, values)
	assert.Equal(t, "a&b=c #1: 1 refetch queued", a.Done)
}

// TestActions_EscapeIDs: a document's ID, however odd, is one escaped
// segment of an action's path.
func TestActions_EscapeIDs(t *testing.T) {
	for id, want := range map[string]string{
		"a/b?#":   "/v1/documents/a%2Fb%3F%23/refetch",
		evilAttr:  "/v1/documents/%22%20onerror=%22alert%281%29/refetch",
		"../../x": "/v1/documents/..%2F..%2Fx/refetch",
	} {
		assert.Equal(t, want, refetchAction(id).Path, id)
	}
	assert.Equal(t, "/v1/documents/a%2Fb/refetch?force=1", forcedRefetchAction("a/b").Path)
	assert.Equal(t, "/v1/documents/a%2Fb/reindex", reindexAction("a/b").Path)
}

// TestActions_Render: an Action's every value is escaped into its
// control's attributes, and the control is inert. The partial runs inside a
// tag, as the pages call it: html/template escapes an attribute by its
// name there, not as body text.
func TestActions_Render(t *testing.T) {
	set, err := newRenderer(t).pages[PageDocument].Clone()
	require.NoError(t, err)
	_, err = set.New("probe").Parse(`<button id="control"{{template "action" .}}>x</button>`)
	require.NoError(t, err)
	hostile := Action{Kind: evilAttr, Method: evilScript, Path: evilURL, body: map[string]any{evilAttr: evilScript},
		Field: evilQuotes, Join: evilAttr, Status: evilAttr, Done: evilScript, DoneOff: evilQuotes}
	var out bytes.Buffer
	require.NoError(t, set.ExecuteTemplate(&out, "probe", hostile))

	button := byID(parse(t, out.String()), "control")
	require.NotNil(t, button)
	body, err := hostile.Body()
	require.NoError(t, err)
	for attr, want := range map[string]string{"data-kind": evilAttr, "data-method": evilScript,
		"data-path": evilURL, "data-body": body, "data-field": evilQuotes, "data-join": evilAttr,
		"data-status": evilAttr, "data-done": evilScript, "data-done-off": evilQuotes} {
		assert.Equal(t, want, attrValue(button, attr), attr)
	}
	assert.Len(t, button.Attr, 10, "no attribute broke out")
	assert.NotEmpty(t, uitest.Problems(out.String()), "uitest refuses its method and path")

	// A real one is inert.
	out.Reset()
	require.NoError(t, set.ExecuteTemplate(&out, "probe", pauseAction()))
	uitest.AssertInert(t, out.String())
}

// TestActionsScript: actions.js is one strict IIFE with no globals, under
// 200 lines, and, outside its comments, uses nothing that evaluates or
// injects markup, sets a timer, loosens fetch or keeps state in the
// browser.
func TestActionsScript(t *testing.T) {
	src, err := fs.ReadFile(files, "static/actions.js")
	require.NoError(t, err)
	js := string(src)
	assert.LessOrEqual(t, strings.Count(js, "\n"), 200, "lines")

	code := strings.TrimSpace(jsCode(js))
	assertStrictIIFE(t, code)
	for _, banned := range scriptBanned {
		assert.NotContains(t, code, banned)
	}
	assert.Contains(t, code, "AbortSignal.timeout(timeoutMs)", "every change has a deadline")
	assert.Contains(t, code, "const timeoutMs = 15000;")
	assert.Contains(t, code, "textContent", "it writes text")
	// / focuses the search box, but in a field, with a modifier, or once a
	// page took it (the map's own), which the window hears after the page.
	assert.Contains(t, code, "window.addEventListener('keydown'")
	assert.Contains(t, code, "event.key !== '/' || event.defaultPrevented")
	assert.Contains(t, code, "closest('input, textarea, select, [contenteditable]')")
	assert.Contains(t, code, "document.querySelector(':popover-open')", "never over an open confirm")

	for bad, what := range map[string]string{
		"x.innerHTML = y;": "innerHTML",
		"/* ok */ eval(x)": "eval",
	} {
		assert.Contains(t, jsCode(bad), what, "comments aside, code is checked")
	}
	assert.NotContains(t, jsCode("// no innerHTML\n/* nor eval */ x();\n"), "innerHTML")
}

// TestSearchScript: search.js, which only the search page loads, is one
// strict IIFE of a few lines that sends nothing: it listens for typing;
// for htmx confirming a request, and drops a field's request while its
// form was submitted since the field changed (search.html says why), but
// never ask.js's curio:search, its search of the box's words on leaving
// Ask, which has no understanding on its way to replace; and for htmx
// about to swap, and swaps no error answer to the follow-up of an
// understood page in, and the rest of its answers with #results' live
// region off, every other swap with it on; and, once the follow-up's
// answer is swapped in, gives focus that fell to the body, from a result
// the reorder moved off the page or an element htmx kept by moving it, back
// to that element, else to the title of the result now in its place, else
// the first result's, never taking it from outside #ranking or from where
// it went since. It uses nothing actions.js may not, nor fetch: 40 lines,
// 5 for the silent swap, 1 for letting curio:search through, and 23 for
// focus kept across the reorder, 7 of them the header saying what it does.
func TestSearchScript(t *testing.T) {
	src, err := fs.ReadFile(files, "static/search.js")
	require.NoError(t, err)
	js := string(src)
	assert.LessOrEqual(t, strings.Count(js, "\n"), 69, "lines")

	code := strings.TrimSpace(jsCode(js))
	assertStrictIIFE(t, code)
	for _, banned := range append(slices.Clone(scriptBanned), "fetch(", "sendBeacon", "WebSocket", "EventSource",
		"history.") {
		assert.NotContains(t, code, banned)
	}
	listened := regexp.MustCompile(`addEventListener\('([^']+)'`).FindAllStringSubmatch(code, -1)
	require.Len(t, listened, 4)
	assert.Equal(t, []string{"input", "htmx:confirm", "htmx:beforeSwap", "htmx:afterSwap"},
		[]string{listened[0][1], listened[1][1], listened[2][1], listened[3][1]})
	assert.Contains(t, code, "const leavingAsk = event.detail.triggeringEvent?.type === 'curio:search';")
	assert.Contains(t, code, "} else if (submitted !== null && elt.form === submitted && !leavingAsk) {\n"+
		"      event.preventDefault();", "a field's request dropped after a submit, but ask.js's on leaving Ask")
	assert.Contains(t, code, "const followUp = event.detail.requestConfig.elt.id === 'rerank-status';")
	assert.Contains(t, code, "if (followUp && event.detail.isError) {\n      event.detail.shouldSwap = false;")
	assert.Contains(t, code, "results?.setAttribute('aria-live', followUp ? 'off' : 'polite');",
		"the follow-up swapped in silently, every other swap read out")
	assert.Contains(t, code, "    held = followUp && ranking?.contains(focused) ?\n"+
		"      {focused, place: Array.from(ranking.querySelectorAll('.result')).indexOf(focused.closest('.result'))} : null;",
		"what had focus is held only for the follow-up's answer, and only from inside #ranking")
	assert.Contains(t, code, "const candidates = held === null ? [] : [held.focused.isConnected ? held.focused : null,\n"+
		"      held.place < 0 ? null : titles[held.place], titles[0]];\n    held = null;",
		"the element htmx kept, else the title now in its result's place, else the first result's, each held once")
	assert.Contains(t, code, "      if (document.activeElement === document.body) {\n        candidate?.focus();",
		"focus given only while it is nowhere: never taken from where htmx or the person put it")
}

// TestThemeScript: theme.js, which every page loads first, is one strict
// IIFE of a few lines that sends nothing and uses nothing the other
// scripts may not, but localStorage, its one key, every access inside a
// try. It forces a theme only through data-theme, follows the system
// (matchMedia) for a choice that matches it, and names the button by
// what it will do.
func TestThemeScript(t *testing.T) {
	src, err := fs.ReadFile(files, "static/theme.js")
	require.NoError(t, err)
	js := string(src)
	assert.LessOrEqual(t, strings.Count(js, "\n"), 80, "lines")

	code := strings.TrimSpace(jsCode(js))
	assertStrictIIFE(t, code)
	banned := slices.DeleteFunc(slices.Clone(scriptBanned), func(s string) bool { return s == "localStorage" })
	for _, b := range append(banned, "fetch(", "sendBeacon", "WebSocket", "EventSource", "history.", "cookie") {
		assert.NotContains(t, code, b)
	}
	assert.Contains(t, code, "const key = 'curio-theme';")
	storage := regexp.MustCompile(`localStorage\.[a-zA-Z]+\(`).FindAllStringIndex(code, -1)
	require.Len(t, storage, 3, "read, write, forget")
	for _, at := range storage {
		before := code[:at[0]]
		assert.Greater(t, strings.LastIndex(before, "try {"), strings.LastIndex(before, "} catch"),
			"every storage access is inside a try")
	}
	assert.Contains(t, code, "matchMedia('(prefers-color-scheme: dark)')")
	assert.Contains(t, code, "root.setAttribute('data-theme', theme)")
	assert.Contains(t, code, "root.removeAttribute('data-theme')")
	assert.Contains(t, code, "closest('#theme-toggle')")
	assert.Contains(t, code, "'Switch to light theme' : 'Switch to dark theme'")
}

// scriptBanned is what the dashboard's own scripts' code (their comments
// aside) never uses: nothing that evaluates code or injects or parses
// markup (parseHTML is Document's static parsers, parseHTMLUnsafe's
// too), sets a timer, loosens fetch or keeps state in the browser.
var scriptBanned = []string{"eval", "Function(", "innerHTML", "outerHTML", "insertAdjacentHTML", "document.write",
	"DOMParser", "parseHTML", "createContextualFragment", "setTimeout", "setInterval", "mode:", "credentials:",
	"javascript:", "localStorage", "sessionStorage", "XMLHttpRequest", "import("}

// assertStrictIIFE checks that code, a script's without its comments, is
// one IIFE, strict from its first line, with nothing after it.
func assertStrictIIFE(t *testing.T, code string) {
	t.Helper()
	assert.True(t, strings.HasPrefix(code, "(function () {\n  'use strict';\n"), "an IIFE, strict from its first line")
	assert.True(t, strings.HasSuffix(code, "\n})();"), "nothing after the IIFE")
}

// jsCommentRE matches a JavaScript comment, block or line. actions.js has
// no string or regexp holding one's opening.
var jsCommentRE = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)

// jsCode is src without its comments, whose text may name what the code
// must not use.
func jsCode(src string) string {
	return jsCommentRE.ReplaceAllString(src, "")
}
