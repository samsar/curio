package api_test

import (
	"encoding/base64"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/samsar/curio/internal/api"
	"github.com/samsar/curio/internal/api/apitest"
	"github.com/samsar/curio/internal/ask"
	"github.com/samsar/curio/internal/modelgate"
	"github.com/samsar/curio/internal/rerank"
	"github.com/samsar/curio/internal/store"
	"github.com/samsar/curio/internal/understand"
)

// askServer serves the dashboard over a kafka article with asker, a
// planner and a reranker that record what they are asked, and opts.
func askServer(t *testing.T, asker *apitest.Asker, opts ...func(*api.Deps)) (*apitest.Server, *apitest.Planner,
	*apitest.Reranker) {
	t.Helper()
	planner, reranker := apitest.NewPlanner(plannedSummer()), apitest.NewReranker(rerank.MaxDepth)
	opts = append(opts, apitest.WithPlanner(planner), apitest.WithReranker(reranker))
	if asker != nil {
		opts = append(opts, apitest.WithAsker(asker))
	}
	srv := apitest.Start(t, opts...)
	doc := titled(t, srv, "https://example.com/kafka", "Kafka notes", store.DocStateFetched)
	srv.AddContent(t, doc, "kafka notes about partitions")
	return srv, planner, reranker
}

// cueRE finds the search page's cue of its answer, as box.js reads it.
var cueRE = regexp.MustCompile(`<div class="ask-cue" id="ask-cue" data-question="([^"]*)" data-plan="([^"]*)" ` +
	`data-type="([^"]*)" data-understand="([01])" data-start="(auto|offer)"></div>`)

// answerCue is what a page's cue says, html-unescaped; ok is false for a
// page without one.
type answerCue struct {
	question, plan, typ, understand, start string
}

// cueOf is p's cue, which a page holds one of at most.
func cueOf(t *testing.T, p page) (answerCue, bool) {
	t.Helper()
	m := cueRE.FindAllStringSubmatch(p.body, -1)
	require.LessOrEqual(t, len(m), 1, "one cue at most")
	if len(m) == 0 {
		return answerCue{}, false
	}
	u := html.UnescapeString
	return answerCue{question: u(m[0][1]), plan: u(m[0][2]), typ: u(m[0][3]), understand: m[0][4],
		start: m[0][5]}, true
}

// The searches the answer tests make: one that reads as a question, and a
// lookup of a page, which doesn't.
const (
	askedQuestion = "how does kafka rebalance"
	askedLookup   = "kafka notes video"
)

// TestUI_AnswerStartsOnEnter: the person's own Enter, htmx's request of
// the form's submit that asks the planner, offers its answer with the
// plan it searched by, as JSON POST /v1/ask takes, understanding nothing
// again, and its type; the answer starts by itself for a search that reads
// as a question, and is a button away for a lookup. Nothing is asked of
// the asker: the page decides from the words, and box.js asks.
func TestUI_AnswerStartsOnEnter(t *testing.T) {
	asker := apitest.NewAsker()
	srv, planner, _ := askServer(t, asker)
	for q, start := range map[string]string{askedQuestion: "auto", askedLookup: "offer"} {
		p := getWith(t, srv, "/ui/?q="+url.QueryEscape(q)+"&understand=1&content_type=video", ownHTMX)
		require.Equal(t, http.StatusOK, p.status, p.body)
		cue, ok := cueOf(t, p)
		require.True(t, ok, q)
		assert.Equal(t, answerCue{question: q, plan: cue.plan, typ: "video", understand: "0", start: start}, cue, q)
		var plan api.PlanJSON
		require.NoError(t, json.Unmarshal([]byte(cue.plan), &plan), q)
		assert.Equal(t, "list", plan.Kind, "the plan the page searched by")
		assert.NotEmpty(t, p.header.Get("HX-Push-Url"), "the page keeps its plan's address")
	}
	assert.Len(t, planner.Questions(), 2, "one plan for each Enter, none for the answer")
	assert.Empty(t, asker.Requests())
}

// TestUI_AnswerNeverStartsByItself: no page but Enter's starts its answer
// by itself, though its words read as a question: a reload, back or
// forward (a full load of the plan's address htmx pushed, or of Enter's
// own address without JavaScript), htmx restoring a page from history,
// another site's link, a browser's guess, a keystroke's page, a later
// page, a type, a chip, an order's address, a plan's, and an address of
// the old Ask mode. Each offers the answer a button away, or, a guess
// that would plan, is declined with no page. A keystroke's page offers
// it too, so that it is the page a plain GET gets; box.js shows nothing
// for it. No page asks the asker anything.
func TestUI_AnswerNeverStartsByItself(t *testing.T) {
	asker := apitest.NewAsker()
	srv, _, _ := askServer(t, asker)
	q := url.QueryEscape(askedQuestion)
	token := encodedPlan(t, api.PlanJSON{Kind: "list"})
	order := base64.RawURLEncoding.EncodeToString([]byte(`["d-1","d-2"]`))
	navigate := func(site string) http.Header {
		return http.Header{"Sec-Fetch-Site": {site}, "Sec-Fetch-Mode": {"navigate"}, "Sec-Fetch-Dest": {"document"}}
	}
	boosted := http.Header{"Hx-Request": {"true"}, "Hx-Boosted": {"true"}, "Sec-Fetch-Site": {"same-origin"}}
	restore := http.Header{"Hx-Request": {"true"}, "Hx-History-Restore-Request": {"true"},
		"Sec-Fetch-Site": {"same-origin"}}
	for _, tc := range []struct {
		name, path string
		header     http.Header
		understand string // what the cue says of the ask's understanding
	}{
		{"a reload of the plan's address", "/ui/?q=" + q + "&plan=" + token, navigate("none"), "0"},
		{"back or forward to the plan's address", "/ui/?q=" + q + "&plan=" + token, navigate("same-origin"), "0"},
		{"a reload of Enter's address without JavaScript", "/ui/?q=" + q + "&understand=1", navigate("none"), "0"},
		{"htmx restoring Enter's address from history", "/ui/?q=" + q + "&understand=1", restore, "0"},
		{"another site's link", "/ui/?q=" + q + "&understand=1", navigate("cross-site"), "1"},
		{"another site's link to a plan", "/ui/?q=" + q + "&plan=" + token, navigate("cross-site"), "0"},
		{"a prefetch of a plan's address", "/ui/?q=" + q + "&plan=" + token, http.Header{"Sec-Purpose": {"prefetch"},
			"Sec-Fetch-Site": {"same-origin"}}, "0"},
		{"a keystroke's page", "/ui/?q=" + q, ownHTMX, "1"},
		{"a keystroke's page, a type chosen", "/ui/?q=" + q + "&content_type=video", ownHTMX, "1"},
		{"a later page", "/ui/?q=" + q + "&plan=" + token + "&page=2", boosted, "0"},
		{"a later page asking the planner", "/ui/?q=" + q + "&understand=1&page=2", ownHTMX, "0"},
		{"a type", "/ui/?q=" + q + "&plan=" + token + "&content_type=video", navigate("same-origin"), "0"},
		{"a chip", "/ui/?q=" + q + "&plan=" + token, navigate("same-origin"), "0"},
		{"an order's address", "/ui/?q=" + q + "&plan=" + token + "&order=" + order, navigate("none"), "0"},
		{"a plan's address through htmx", "/ui/?q=" + q + "&plan=" + token, ownHTMX, "0"},
		{"an old Ask address", "/ui/?q=" + q + "&mode=ask", navigate("none"), "1"},
		{"an old Ask address from another site", "/ui/?q=" + q + "&mode=ask", navigate("cross-site"), "1"},
		{"an old Ask address through htmx", "/ui/?q=" + q + "&mode=ask", ownHTMX, "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := getWith(t, srv, tc.path, tc.header)
			require.Equal(t, http.StatusOK, p.status, p.body)
			cue, ok := cueOf(t, p)
			require.True(t, ok, "the answer offered")
			assert.Equal(t, "offer", cue.start, "never started by itself")
			assert.Equal(t, askedQuestion, cue.question)
			assert.Equal(t, tc.understand, cue.understand)
		})
	}
	for _, header := range []http.Header{
		{"Sec-Purpose": {"prefetch;prerender"}, "Sec-Fetch-Site": {"none"}, "Sec-Fetch-Mode": {"navigate"}},
		{"Sec-Purpose": {"prefetch"}, "Sec-Fetch-Site": {"same-origin"}, "Hx-Request": {"true"}},
	} {
		p := getWith(t, srv, "/ui/?q="+q+"&understand=1", header)
		assert.Equal(t, http.StatusServiceUnavailable, p.status, "a guess that would plan is declined")
		_, ok := cueOf(t, p)
		assert.False(t, ok)
	}
	assert.Empty(t, asker.Requests())
}

// TestUI_AskAuto: ask.auto chooses when Enter starts the answer: off
// never, always for a lookup too, questions (the default, "" included)
// by the words; each a page that asks nothing of the asker.
func TestUI_AskAuto(t *testing.T) {
	for _, tc := range []struct {
		auto             ask.Auto
		question, lookup string
	}{
		{"", "auto", "offer"},
		{ask.AutoQuestions, "auto", "offer"},
		{ask.AutoAlways, "auto", "auto"},
		{ask.AutoOff, "offer", "offer"},
	} {
		asker := apitest.NewAsker()
		srv, _, _ := askServer(t, asker, func(d *api.Deps) { d.AskAuto = tc.auto })
		for q, want := range map[string]string{askedQuestion: tc.question, askedLookup: tc.lookup} {
			p := getWith(t, srv, "/ui/?q="+url.QueryEscape(q)+"&understand=1", ownHTMX)
			require.Equal(t, http.StatusOK, p.status, p.body)
			cue, ok := cueOf(t, p)
			require.True(t, ok)
			assert.Equal(t, want, cue.start, "%q: %q", tc.auto, q)
		}
		assert.Empty(t, asker.Requests())
	}
}

// TestUI_OldAskAddress: an address of the old Ask mode, ?mode=ask with
// its question, opens the search page for the question's words: it asks
// no model as it loads, the planner, the reranker and the asker alike,
// from the dashboard or from another site's link, and offers the answer a
// button away, the answer's region and its scripts on the page, the box
// as Search's, with no switch.
func TestUI_OldAskAddress(t *testing.T) {
	for name, header := range map[string]http.Header{
		"the user's own":      nil,
		"another site's link": {"Sec-Fetch-Site": {"cross-site"}, "Sec-Fetch-Mode": {"navigate"}, "Sec-Fetch-Dest": {"document"}},
	} {
		t.Run(name, func(t *testing.T) {
			asker := apitest.NewAsker()
			srv, planner, reranker := askServer(t, asker)
			p := getWith(t, srv, "/ui/?q=kafka&mode=ask", header)
			require.Equal(t, http.StatusOK, p.status, p.body)
			assert.Contains(t, p.body, `<div class="search-page">`)
			assert.NotContains(t, p.body, `id="mode-ask"`)
			assert.Contains(t, p.body, `name="q" value="kafka" placeholder="Search your library"`)
			assert.Contains(t, p.body, `<section class="ask js-only" id="ask"`)
			assert.Contains(t, p.body, `/ui/static/ask.`)
			assert.Contains(t, p.body, `/ui/static/answer.`)
			assert.Contains(t, p.body, `/ui/static/box.`)
			assert.Contains(t, p.body, "Kafka notes", "the words searched")
			cue, ok := cueOf(t, p)
			require.True(t, ok)
			assert.Equal(t, answerCue{question: "kafka", understand: "1", start: "offer"}, cue)
			assert.Empty(t, planner.Questions())
			assert.Empty(t, reranker.Questions())
			assert.Empty(t, asker.Requests())
		})
	}
}

// TestUI_AskModeTakesTheQuestionAlone: a mode that isn't one, and the old
// Ask mode's address with any of a search's parameters, which it never
// had, are 400 pages before anything is read or asked; ?mode=search and
// ?mode=ask with the question alone search its words.
func TestUI_AskModeTakesTheQuestionAlone(t *testing.T) {
	asker := apitest.NewAsker()
	srv, planner, reranker := askServer(t, asker)
	token := encodedPlan(t, api.PlanJSON{Kind: "list"})
	for _, path := range []string{
		"/ui/?mode=bogus", "/ui/?q=x&mode=Ask",
		"/ui/?q=x&mode=ask&plan=" + token, "/ui/?q=x&mode=ask&understand=1", "/ui/?q=x&mode=ask&rerank=1",
		"/ui/?q=x&mode=ask&order=WyJhIl0", "/ui/?q=x&mode=ask&page=2", "/ui/?q=x&mode=ask&content_type=pdf",
	} {
		getPage(t, srv, path, http.StatusBadRequest)
	}
	assert.Empty(t, planner.Questions())
	assert.Empty(t, reranker.Questions())
	assert.Empty(t, asker.Requests())
	assert.Zero(t, asker.States(), "refused before Ask is read")
	for _, path := range []string{"/ui/?q=kafka&mode=search", "/ui/?q=kafka&mode=ask", "/ui/?q=kafka"} {
		body := getPage(t, srv, path, http.StatusOK)
		assert.Contains(t, body, "Kafka notes", "%s: searched as ever", path)
	}
}

// TestUI_AskReadOncePerPage: what the asker knows is read once for a
// whole page, from its memory, and never for htmx's requests, a
// keystroke's, Enter's or a page's, whose answer is swapped into the
// results alone.
func TestUI_AskReadOncePerPage(t *testing.T) {
	asker := apitest.NewAsker()
	srv, _, _ := askServer(t, asker)
	htmx := http.Header{"Hx-Request": {"true"}, "Sec-Fetch-Site": {"same-origin"}}
	for _, tc := range []struct {
		path   string
		header http.Header
		reads  int
	}{
		{"/ui/?q=kafka", htmx, 0},
		{"/ui/?q=kafka&understand=1", htmx, 0},
		{"/ui/?q=kafka&page=2", htmx, 0},
		{"/ui/?q=", htmx, 0},
		{"/ui/?q=kafka", nil, 1},
		{"/ui/", nil, 1},
		{"/ui/?q=kafka&mode=ask", nil, 1},
	} {
		before := asker.States()
		p := getWith(t, srv, tc.path, tc.header)
		require.Equal(t, http.StatusOK, p.status, tc.path)
		assert.Equal(t, tc.reads, asker.States()-before, tc.path)
	}
}

// TestUI_AskOff: a page that can't ask has no answer region and none of
// its scripts; an address of the old Ask mode searches the words, saying
// why in the kind's own words, told by the state's facts, never the
// asker's reason, its check's or its failure's. A hold, a model not
// checked yet, or a reason no fact names, still asks: its answer says
// why it didn't come.
func TestUI_AskOff(t *testing.T) {
	const secret = "SECRET-REASON"
	failure := modelgate.Failure{Cause: "unavailable:generate", At: time.Now(), Err: secret}
	for _, tc := range []struct {
		name  string
		state *ask.State // nil for no asker
		words string
	}{
		{"no asker", nil, "Ask is off (ask.enabled: false)."},
		{"off", &ask.State{Model: "m:1", Reason: secret, Failure: failure}, "Ask is off (ask.enabled: false)."},
		{"off by default", &ask.State{OffByDefault: true, Model: "m:1", Reason: secret},
			"Ask is off by default for m:1, which isn&#39;t measured for writing answers; ask.enabled: true turns " +
				"it on (then restart)."},
		{"withheld", &ask.State{On: true, Withheld: true, Model: "m:1", Reason: secret},
			"Ask would send your question and pages off this machine"},
		{"can't stream", &ask.State{On: true, NoStream: true, Model: "m:1", Reason: secret},
			"Ask is off: the answers role&#39;s provider can&#39;t stream answers."},
		{"unfit", &ask.State{On: true, Model: "m:1", Check: modelgate.CheckUnfit, Unfit: secret, Failure: failure},
			"m:1 didn&#39;t pass curio&#39;s check for writing answers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asker *apitest.Asker
			if tc.state != nil {
				asker = apitest.NewAsker()
				asker.SetState(*tc.state)
			}
			srv, _, _ := askServer(t, asker)
			for _, path := range []string{"/ui/", "/ui/?q=kafka"} {
				body := getPage(t, srv, path, http.StatusOK)
				assert.NotContains(t, body, `id="ask"`, path)
				assert.NotContains(t, body, `/ui/static/ask.`, path)
				assert.NotContains(t, body, `/ui/static/answer.`, path)
				assert.NotContains(t, body, `/ui/static/box.`, path)
				assert.NotContains(t, body, "Searched your words: Ask", "%s: no off line unless asked", path)
			}
			body := getPage(t, srv, "/ui/?q=kafka&mode=ask", http.StatusOK)
			assert.Contains(t, body, `<p class="understood-note">Searched your words: `+tc.words)
			assert.Less(t, strings.Index(body, "Searched your words: Ask"), strings.Index(body, "Kafka notes"),
				"above the words' results")
			assert.NotContains(t, body, secret)
			assert.NotContains(t, body, `id="ask"`)
		})
	}
	for name, st := range map[string]ask.State{
		"unchecked":    {On: true, Model: "m:1", Check: modelgate.CheckUnchecked},
		"timeout held": {On: true, Model: "m:1", Check: modelgate.CheckFit, TimeoutHoldUntil: time.Now().Add(time.Hour)},
		"eviction held": {On: true, Model: "m:1", Check: modelgate.CheckFit,
			EvictionHoldUntil: time.Now().Add(time.Hour)},
		"a failure, a model not pulled": {On: true, Model: "m:1", Check: modelgate.CheckUnchecked,
			Failure: modelgate.Failure{Cause: "unavailable:missing", At: time.Now(), Err: secret}},
		// Not worded as any kind: its ask ends off, in words that name no cause.
		"a reason no fact names": {On: true, Model: "m:1", Check: modelgate.CheckFit, Reason: secret},
	} {
		t.Run(name, func(t *testing.T) {
			asker := apitest.NewAsker()
			asker.SetState(st)
			srv, _, _ := askServer(t, asker)
			body := getPage(t, srv, "/ui/?q=kafka", http.StatusOK)
			assert.Contains(t, body, `id="ask"`)
			assert.Contains(t, body, `/ui/static/box.`)
			assert.NotContains(t, body, secret)
		})
	}
}

// TestUI_AskNotes: the page words each status an ask can end with, each
// flag of its answer, the evidence route's, and each way an ask ends
// without its done event, in a template ask.js shows by key, and holds
// the problem type that tells a starting daemon's 503 from a busy one's;
// a status added to ask without its words fails here.
func TestUI_AskNotes(t *testing.T) {
	asker := apitest.NewAsker()
	asker.SetState(ask.State{On: true, Model: "m:1", Check: modelgate.CheckFit})
	srv, _, _ := askServer(t, asker)
	body := getPage(t, srv, "/ui/?q=kafka", http.StatusOK)
	keys := make([]string, 0, len(ask.Statuses())+3)
	for _, s := range ask.Statuses() {
		keys = append(keys, string(s))
	}
	keys = append(keys, "partial", "uncited", "invalid", "unsided", "unjudged", "failed", "question", "busy", "starting",
		"refused", "lost", "request")
	for _, key := range keys {
		open := `<template data-note="` + key + `">`
		at := strings.Index(body, open)
		require.GreaterOrEqual(t, at, 0, key)
		text, _, _ := strings.Cut(body[at+len(open):], "</template>")
		assert.NotEmpty(t, strings.TrimSpace(text), key)
	}
	assert.Contains(t, body, `<template data-note="timeout">The answer took longer than 90 s (ask.timeout_seconds)`)
	assert.Contains(t, body, `<template data-note="question">curio couldn&#39;t take the question as written: a `+
		`question is at most `+strconv.Itoa(ask.MaxQuestionBytes)+` bytes.</template>`)
	assert.Contains(t, body, `data-starting-type="`+api.StartingProblemType+`"`)
	assert.Contains(t, body, `<template data-note="unavailable">m:1 isn&#39;t available: it isn&#39;t pulled, or `+
		`Ollama isn&#39;t running; curio doctor says why.</template>`)
}

// TestUI_PlannerAndRerankerUnaskedByAskMode: understanding stays Enter's:
// an old Ask address's page sends nothing to the planner or the reranker,
// its htmx request included, and pushes no address.
func TestUI_PlannerAndRerankerUnaskedByAskMode(t *testing.T) {
	asker := apitest.NewAsker()
	srv, planner, reranker := askServer(t, asker)
	planner.Set(understand.Outcome{Status: understand.StatusPlanned, Plan: &understand.Plan{Kind: understand.KindOne}},
		nil)
	p := getWith(t, srv, "/ui/?q=kafka&mode=ask", http.Header{"Hx-Request": {"true"}})
	require.Equal(t, http.StatusOK, p.status)
	assert.Empty(t, planner.Questions())
	assert.Empty(t, reranker.Questions())
	assert.Empty(t, p.header.Get("HX-Push-Url"))
}
