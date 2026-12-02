package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"

	"github.com/samsar/curio/internal/ask"
	"github.com/samsar/curio/internal/modelgate"
	"github.com/samsar/curio/internal/store"
	"github.com/samsar/curio/internal/ui"
	"github.com/samsar/curio/internal/ui/uitest"
)

// TestDashboard_ActionsMatchTheAPI holds every change the pages render to
// the API, so a typo in an Action's method, path, query or body fails here
// rather than when someone clicks: over pages in each state, every control
// with a data-method asks for a route the router serves and the spec
// documents, with a query the route takes and its handler accepts, and
// sends a body, built as actions.js builds it, that the route's request
// decodes strictly and accepts. Its status is on the page, and announces.
// Every kind of Action appears on some page.
func TestDashboard_ActionsMatchTheAPI(t *testing.T) {
	s := newTestServer(t, withSearch)
	router, err := newRouter(s.deps, testOrigin(t), testDashboard(t, pagesOn))
	require.NoError(t, err)
	index, err := methodIndex(router)
	require.NoError(t, err)
	ops := specOperations(loadSpec(t))

	fetched := s.seedDocument(t, "https://example.com/fetched", store.DocStateFetched)
	s.seedContent(t, fetched, "# Fetched")
	failed := s.seedFailedDocument(t, "https://example.com/blocked", store.FailureCauseAntiBot)
	dead := s.seedDocument(t, "https://example.com/gone", store.DocStateDead)
	pending := s.seedDocument(t, "https://example.com/pending", store.DocStatePending)

	var pages []string
	get := func(path string) {
		t.Helper()
		resp := s.do(t, request{method: http.MethodGet, path: path})
		require.Equal(t, http.StatusOK, resp.status, path)
		pages = append(pages, resp.body)
	}
	get("/ui/status")
	get("/ui/interests")
	decodeQueue(t, putQueue(t, s, `{"paused":true,"throttle":"gentle","keep_awake":true,"schedule":"22:00-07:00"}`))
	get("/ui/status")
	for _, doc := range []*store.Document{fetched, failed, dead, pending} {
		get("/ui/documents/" + doc.ID)
	}
	get("/ui/failures")
	s.seedInterest(t, "local", "Kafka", fetched)
	get("/ui/interests")

	seen := map[ui.ActionKind]bool{}
	for _, page := range pages {
		doc, err := html.Parse(strings.NewReader(page))
		require.NoError(t, err)
		for n := range doc.Descendants() {
			if n.Type != html.ElementNode || !hasNodeAttr(n, "data-method") {
				continue
			}
			kind := ui.ActionKind(nodeAttr(n, "data-kind"))
			seen[kind] = true
			t.Run(string(kind), func(t *testing.T) {
				checkAction(t, index, ops, doc, n)
			})
		}
	}
	for _, kind := range ui.ActionKinds {
		assert.True(t, seen[kind], "no page renders a %s action", kind)
	}
}

// actionQueries are the query parameters each route's actions may carry,
// and the values each may take, one at a time.
var actionQueries = map[string]map[string][]string{
	"POST /v1/documents/{id}/refetch": {"force": {"1"}},
	"POST /v1/documents/refetch-all":  {"cause": failureCauseNames(), "state": {string(store.DocStateDead)}},
}

// failureCauseNames are the causes a refetch by cause may name.
func failureCauseNames() []string {
	causes := store.FailureCauses()
	names := make([]string, len(causes))
	for i, c := range causes {
		names[i] = string(c)
	}
	return names
}

// checkAction checks control, an element of page with a data-method,
// against the router's routes (index) and the spec's operations.
func checkAction(t *testing.T, index chi.Routes, ops map[string]*openapi3.Operation, page, control *html.Node) {
	t.Helper()
	method := nodeAttr(control, "data-method")
	require.Contains(t, []string{http.MethodPost, http.MethodPut}, method)
	target, err := url.Parse(nodeAttr(control, "data-path"))
	require.NoError(t, err)
	assert.Empty(t, target.Scheme+target.Host, "a path of the daemon's")
	pattern := index.Find(chi.NewRouteContext(), method, target.Path)
	require.NotEmpty(t, pattern, "%s %s isn't routed", method, target.Path)
	op := method + " " + pattern
	assert.Contains(t, ops, op, "the spec documents it")
	for key, values := range target.Query() {
		allowed, ok := actionQueries[op][key]
		require.True(t, ok, "%s takes no %s", op, key)
		require.Len(t, values, 1, "%s: one %s", op, key)
		assert.Contains(t, allowed, values[0], "%s: %s", op, key)
	}
	if op == "POST /v1/documents/refetch-all" {
		_, _, err := refetchAllFilter(httptest.NewRequest(method, target.String(), nil))
		assert.NoError(t, err, "%s: the handler takes %s", op, target)
	}

	for _, body := range controlBodies(t, control) {
		if op != "PUT /v1/queue" {
			assert.Empty(t, body, "%s takes no body", op)
			continue
		}
		var req QueueUpdateRequest
		dec := json.NewDecoder(strings.NewReader(body))
		dec.DisallowUnknownFields()
		require.NoError(t, dec.Decode(&req), body)
		_, err := req.update()
		assert.NoError(t, err, body)
	}

	var status *html.Node
	for n := range page.Descendants() {
		if n.Type == html.ElementNode && nodeAttr(n, "id") == nodeAttr(control, "data-status") {
			status = n
		}
	}
	require.NotNil(t, status, "its status is on the page")
	assert.Equal(t, "action-status", nodeAttr(status, "class"))
	assert.Equal(t, "polite", nodeAttr(status, "aria-live"))
}

// sampleTimes are the values the walk types into a form's time fields.
var sampleTimes = []string{"22:00", "07:00"}

// controlBodies are the bodies control sends, built as actions.js builds
// them: a button's data-body, or none; a checkbox's checked state under
// its data-field, checked and not; a form's fields, the values of those
// sharing a name joined by its data-join, a time field's value a sample
// time.
func controlBodies(t *testing.T, control *html.Node) []string {
	t.Helper()
	encode := func(v any) string {
		b, err := json.Marshal(v)
		require.NoError(t, err)
		return string(b)
	}
	switch {
	case control.Data == "input" && nodeAttr(control, "type") == "checkbox":
		field := nodeAttr(control, "data-field")
		return []string{encode(map[string]bool{field: true}), encode(map[string]bool{field: false})}
	case control.Data == "form":
		values := map[string][]string{}
		times := slices.Clone(sampleTimes)
		for n := range control.Descendants() {
			if n.Type != html.ElementNode || n.Data != "input" || nodeAttr(n, "name") == "" {
				continue
			}
			value := nodeAttr(n, "value")
			if nodeAttr(n, "type") == "time" {
				require.NotEmpty(t, times, "more time fields than sample times")
				value, times = times[0], times[1:]
			}
			values[nodeAttr(n, "name")] = append(values[nodeAttr(n, "name")], value)
		}
		fields := map[string]string{}
		for name, vs := range values {
			fields[name] = strings.Join(vs, nodeAttr(control, "data-join"))
		}
		return []string{encode(fields)}
	}
	return []string{nodeAttr(control, "data-body")}
}

func nodeAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasNodeAttr(n *html.Node, key string) bool {
	return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key })
}

// TestInterestMap_ReadsOnly holds the interest map's page to reading: the
// one /v1 path it names, which static/map.js GETs, is routed as GET
// /v1/interests/map and documented; it carries no change and no htmx
// request; and the pages it addresses and links to are the dashboard's
// own, as links.go builds them.
func TestInterestMap_ReadsOnly(t *testing.T) {
	s := newTestServer(t)
	router, err := newRouter(s.deps, testOrigin(t), testDashboard(t, pagesOn))
	require.NoError(t, err)
	index, err := methodIndex(router)
	require.NoError(t, err)
	ops := specOperations(loadSpec(t))

	d := s.docs(t, "reads-only", 2)
	f := s.newRun(t, store.InterestShapeAreas)
	f.interest("Kafka", f.area("Engineering"), 0, d, nil)
	f.mapped()
	f.commit(t)
	resp := s.do(t, request{method: http.MethodGet, path: "/ui/interests/map"})
	require.Equal(t, http.StatusOK, resp.status)
	page, err := html.Parse(strings.NewReader(resp.body))
	require.NoError(t, err)

	var root *html.Node
	for n := range page.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		for _, attr := range []string{"data-method", "hx-get", "hx-post", "hx-put", "hx-patch", "hx-delete"} {
			assert.False(t, hasNodeAttr(n, attr), "<%s %s>", n.Data, attr)
		}
		if nodeAttr(n, "id") == "interest-map" {
			root = n
		}
	}
	require.NotNil(t, root, "the map's shell")
	src, err := url.Parse(nodeAttr(root, "data-src"))
	require.NoError(t, err)
	assert.Empty(t, src.Scheme+src.Host+src.RawQuery, "a path of the daemon's")
	pattern := index.Find(chi.NewRouteContext(), http.MethodGet, src.Path)
	require.Equal(t, "/v1/interests/map", pattern)
	assert.Contains(t, ops, "GET "+pattern, "the spec documents it")
	for attr, want := range map[string]string{"data-page": "/ui/interests/map", "data-document-page": "/ui/documents/",
		"data-interest-page": "/ui/interests/", "data-unsorted-page": "/ui/interests/unsorted",
		"data-interests-page": "/ui/interests"} {
		assert.Equal(t, want, nodeAttr(root, attr), attr)
	}
}

// TestAskShell holds the search page's Ask to the API: the one /v1 path
// its shell names, which static/ask.js POSTs to, is routed as POST /v1/ask
// and documented; the request ask.js sends, the question alone, is one the
// route decodes strictly and answers with its stream; and the pages the
// shell addresses and links to are the dashboard's own, as links.go
// builds them. The page is inert.
func TestAskShell(t *testing.T) {
	asker := contractAsker()
	asker.state = ask.State{On: true, Model: "gemma4:26b", Check: modelgate.CheckFit}
	s := newTestServer(t, func(d *Deps) { d.Asker = asker })
	router, err := newRouter(s.deps, testOrigin(t), testDashboard(t, pagesOn))
	require.NoError(t, err)
	index, err := methodIndex(router)
	require.NoError(t, err)
	ops := specOperations(loadSpec(t))

	resp := s.do(t, request{method: http.MethodGet, path: "/ui/"})
	require.Equal(t, http.StatusOK, resp.status, resp.body)
	uitest.AssertInert(t, resp.body)
	page, err := html.Parse(strings.NewReader(resp.body))
	require.NoError(t, err)
	var shell *html.Node
	for n := range page.Descendants() {
		if n.Type == html.ElementNode && nodeAttr(n, "id") == "ask" {
			shell = n
		}
	}
	require.NotNil(t, shell, "the answer's shell")
	src, err := url.Parse(nodeAttr(shell, "data-src"))
	require.NoError(t, err)
	assert.Empty(t, src.Scheme+src.Host+src.RawQuery, "a path of the daemon's")
	pattern := index.Find(chi.NewRouteContext(), http.MethodPost, src.Path)
	require.Equal(t, "/v1/ask", pattern)
	assert.Contains(t, ops, "POST "+pattern, "the spec documents it")
	for attr, want := range map[string]string{"data-document-page": "/ui/documents/",
		"data-interest-page": "/ui/interests/", "data-unsorted-page": "/ui/interests/unsorted"} {
		assert.Equal(t, want, nodeAttr(shell, attr), attr)
	}

	// The three bodies ask.js sends: the page's plan, as its cue carries it,
	// with its type; understanding off, for a page that asked the planner
	// and got no plan; and understanding left to the ask, for a page that
	// searched its words. None reranks.
	plan, err := json.Marshal(PlanJSON{Kind: "list"})
	require.NoError(t, err)
	for _, body := range []string{
		`{"question":"kafka","rerank":false,"plan":` + string(plan) + `,"filters":{"content_type":["pdf"]}}`,
		`{"question":"kafka","rerank":false,"understand":false}`,
		`{"question":"kafka","rerank":false}`,
	} {
		asked := s.do(t, request{method: http.MethodPost, path: src.Path, contentType: "application/json", body: body})
		require.Equal(t, http.StatusOK, asked.status, asked.body)
		assert.Equal(t, "application/x-ndjson", asked.contentType)
	}
	reqs := asker.requests()
	require.Len(t, reqs, 3)
	for i, r := range reqs {
		assert.Equal(t, "kafka", r.Question)
		require.NotNil(t, r.Rerank, i)
		assert.False(t, *r.Rerank, "no rerank: %d", i)
	}
	require.NotNil(t, reqs[0].Plan)
	assert.Equal(t, "list", string(reqs[0].Plan.Kind))
	assert.False(t, reqs[0].Understand, "a plan supplied is understood already")
	assert.Equal(t, []string{"pdf"}, reqs[0].Filters.ContentType)
	assert.False(t, reqs[1].Understand)
	assert.Nil(t, reqs[1].Plan)
	assert.True(t, reqs[2].Understand)
}
