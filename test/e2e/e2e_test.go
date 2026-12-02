//go:build e2e

// Package e2e drives the real curio-daemon binary the way the CLI does:
// started and stopped through daemonctl, talked to through the client, with
// a bookmark going through fetch, index and search. Ollama and the web are
// httptest fakes, so the test needs neither.
package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/samsar/curio/internal/cli"
	"github.com/samsar/curio/internal/client"
	"github.com/samsar/curio/internal/config"
	"github.com/samsar/curio/internal/curiohome"
	"github.com/samsar/curio/internal/daemonctl"
	"github.com/samsar/curio/internal/setup/setuptest"
	"github.com/samsar/curio/internal/store"
	sqlitestore "github.com/samsar/curio/internal/store/sqlite"
	"github.com/samsar/curio/internal/ui"
	"github.com/samsar/curio/migrations"
)

// daemonBin is the curio-daemon TestMain builds for this run.
var daemonBin string

func TestMain(m *testing.M) {
	os.Exit(setuptest.WithoutBrowsers(func() int { return buildAndRun(m) }))
}

func buildAndRun(m *testing.M) int {
	dir, err := os.MkdirTemp("", "curio-e2e-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e:", err)
		return 1
	}
	defer os.RemoveAll(dir)

	gomod, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: find the module root:", err)
		return 1
	}
	daemonBin = filepath.Join(dir, "curio-daemon")
	// With the e2e tag the daemon reads the interest scheduler's timing
	// from CURIO_E2E_INTERESTS, which the interest tests shorten.
	build := exec.Command("go", "build", "-tags=sqlite_fts5,sqlite_json,e2e", "-o", daemonBin, "./cmd/curio-daemon")
	build.Dir = filepath.Dir(strings.TrimSpace(string(gomod)))
	build.Stdout, build.Stderr = os.Stderr, os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: build curio-daemon:", err)
		return 1
	}
	return m.Run()
}

// fakeOllama is Ollama at version with the default embedding model pulled
// as digest: /api/version, /api/tags, and /api/embed with deterministic
// vectors dim wide, counting document and query embeddings (a query
// carries the default query instruction) and keeping the documents' texts:
// a chunk's or a card's. The build it plays can change while it serves
// (switch); salt is how the build's vectors differ.
type fakeOllama struct {
	t           *testing.T
	model       string
	dim         int
	queryEmbeds atomic.Int32
	// plan answers a planner's question, the fitness check's included;
	// nil plays an Ollama without the writing model.
	plan func(question string) string
	// summary answers a summary's prompt, the fitness check's pages
	// included; nil plays an Ollama without the writing model for them.
	summary func(prompt string) string
	// reranks plays the reranker's model: listwise orders and first-token
	// probabilities by how many of the question's words a page shares,
	// which passes the reranker's fitness check.
	reranks bool
	// answers plays the answer writer's model: a streamed answer citing
	// the source that shares the most of the question's words, the
	// abstention when none does, which passes the writer's fitness check.
	answers bool
	// stall, when set, holds an answer to a question holding it after its
	// first piece until the daemon's request to the fake ends, as a page
	// left mid-answer would have it end, and then closes stalled.
	stall   string
	stalled chan struct{}

	mu                    sync.Mutex
	digest, version, salt string
	docTexts              []string
}

// embedded reports whether a document text the fake embedded contains
// part.
func (f *fakeOllama) embedded(part string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.docTexts, func(text string) bool { return strings.Contains(text, part) })
}

// forget forgets the document texts embedded so far.
func (f *fakeOllama) forget() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.docTexts = nil
}

// switchTo makes the fake serve another build: Ollama at version, the
// model pulled as digest, embedding with salt (empty: the first build's
// vectors).
func (f *fakeOllama) switchTo(digest, version, salt string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.digest, f.version, f.salt = digest, version, salt
}

func (f *fakeOllama) build() (digest, version, salt string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.digest, f.version, f.salt
}

// Builds of Ollama and of the embedding model the fake can serve.
const (
	digestA = "sha256:0a109f422b47e3a30ba2b10eca18548e944e8a23073ee3f3e947efcf3c45e59f"
	digestB = "sha256:ac6da0dfba84d0b5b1f23d8e5b8b0e0e4f1b1e3c2f4a5b6c7d8e9f0a1b2c3d4e"
)

// serveOllama starts a fakeOllama at version, with the default embedding
// model pulled as digest, until the test ends, and returns it and its URL.
func serveOllama(t *testing.T, digest, version string) (*fakeOllama, string) {
	t.Helper()
	defaults := config.Default().Embedding
	f := &fakeOllama{t: t, model: defaults.Model, dim: defaults.Dim, digest: digest, version: version}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func (f *fakeOllama) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	digest, version, salt := f.build()
	switch r.URL.Path {
	case "/api/version":
		fmt.Fprintf(w, `{"version":%q}`, version)
	case "/api/tags":
		fmt.Fprintf(w, `{"models":[{"name":%q,"model":%q,"digest":%q}]}`, f.model, f.model, digest)
	case "/api/embed":
		req, ok := f.embedRequest(w, r)
		if !ok {
			return
		}
		var resp struct {
			Embeddings [][]float32 `json:"embeddings"`
		}
		for _, text := range req.Input {
			if strings.HasPrefix(text, config.Default().Embedding.QueryPrefix) {
				f.queryEmbeds.Add(1)
			} else {
				f.mu.Lock()
				f.docTexts = append(f.docTexts, text)
				f.mu.Unlock()
			}
			resp.Embeddings = append(resp.Embeddings, embed(salt, text, f.dim))
		}
		assert.NoError(f.t, json.NewEncoder(w).Encode(resp))
	case "/api/ps":
		fmt.Fprintf(w, `{"models":[{"name":%q,"model":%q}]}`, config.Default().Generation.Model,
			config.Default().Generation.Model)
	case "/api/generate":
		f.generate(w, r)
	default:
		http.NotFound(w, r)
	}
}

// generate answers a planner's request with plan's reply to its question,
// and a summary's, told apart by its schema, with summary's reply to its
// prompt; one without a prompt loads the model.
func (f *fakeOllama) generate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Prompt   *string         `json:"prompt"`
		Format   json.RawMessage `json:"format"`
		Logprobs bool            `json:"logprobs"`
		Stream   bool            `json:"stream"`
	}
	if !assert.NoError(f.t, json.NewDecoder(r.Body).Decode(&req)) ||
		(f.plan == nil && f.summary == nil && !f.reranks && !f.answers) {
		http.Error(w, `{"error":"model not found"}`, http.StatusNotFound)
		return
	}
	if req.Prompt == nil {
		fmt.Fprint(w, `{"response":"","done":true,"done_reason":"load"}`)
		return
	}
	switch {
	case f.answers && req.Stream:
		f.answer(w, r, *req.Prompt)
		return
	case f.reranks && req.Logprobs:
		f.firstTokens(w, *req.Prompt)
		return
	case f.reranks && strings.Contains(string(req.Format), `"order"`):
		f.order(w, *req.Prompt)
		return
	}
	assert.NotEmpty(f.t, req.Format, "a plan or a summary is asked for under its schema")
	var answer string
	switch summary := strings.Contains(string(req.Format), `"descriptions"`); {
	case summary && f.summary != nil:
		answer = f.summary(*req.Prompt)
	case !summary && f.plan != nil:
		_, question, _ := strings.Cut(*req.Prompt, "\nQuestion: ")
		answer = f.plan(strings.TrimSuffix(question, "\n"))
	default:
		http.Error(w, `{"error":"model not found"}`, http.StatusNotFound)
		return
	}
	reply, err := json.Marshal(answer)
	assert.NoError(f.t, err)
	fmt.Fprintf(w, `{"response":%s,"done":true,"done_reason":"stop"}`, reply)
}

// overlap is how many of question's words, by their first five letters,
// text shares, the fitness check's pleas aside.
func overlap(question, text string) int {
	stems := func(s string) map[string]bool {
		out := map[string]bool{}
		for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r < 'a' || r > 'z' }) {
			if len(w) >= 3 {
				out[w[:min(5, len(w))]] = true
			}
		}
		return out
	}
	q, n := stems(question), 0
	for w := range stems(text) {
		if q[w] && w != "rank" && w != "answe" && w != "first" {
			n++
		}
	}
	return n
}

// order answers a listwise rerank: the candidates' numbers by their
// overlap with the question, ties in their order.
func (f *fakeOllama) order(w http.ResponseWriter, prompt string) {
	_, rest, _ := strings.Cut(prompt, "\nQuestion: ")
	question, list, _ := strings.Cut(rest, "\n\nCandidates:\n")
	type scored struct{ n, overlap int }
	var all []scored
	for line := range strings.SplitSeq(strings.TrimSpace(list), "\n") {
		var c map[string]any
		if !assert.NoError(f.t, json.Unmarshal([]byte(line), &c)) {
			http.Error(w, `{"error":"bad candidate"}`, http.StatusBadRequest)
			return
		}
		all = append(all, scored{int(c["n"].(float64)), overlap(question, fmt.Sprint(c["title"], " ", c["about"],
			" ", c["passage"]))})
	}
	slices.SortStableFunc(all, func(a, b scored) int { return b.overlap - a.overlap })
	order := make([]int, len(all))
	for i, s := range all {
		order[i] = s.n
	}
	reply, err := json.Marshal(map[string][]int{"order": order})
	assert.NoError(f.t, err)
	quoted, err := json.Marshal(string(reply))
	assert.NoError(f.t, err)
	fmt.Fprintf(w, `{"response":%s,"done":true,"done_reason":"stop"}`, quoted)
}

// sourceRE finds an answer prompt's sources: each one's number and lines.
var sourceRE = regexp.MustCompile(`(?s)<source n="(\d+)">\n(.*?)</source>`)

// answerStopwords are the question words an answer's sources are never
// matched by.
var answerStopwords = map[string]bool{"what": true, "when": true, "where": true, "which": true, "does": true,
	"with": true, "that": true, "this": true, "from": true, "have": true}

// answerOverlap is how many of question's words of four letters or more,
// by their first five letters, text shares, stopwords aside.
func answerOverlap(question, text string) int {
	stems := func(s string) map[string]bool {
		out := map[string]bool{}
		for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r < 'a' || r > 'z' }) {
			if len(w) >= 4 && !answerStopwords[w] {
				out[w[:min(5, len(w))]] = true
			}
		}
		return out
	}
	q, n := stems(question), 0
	for w := range stems(text) {
		if q[w] {
			n++
		}
	}
	return n
}

// answer streams an answer to an answer prompt: a sentence citing the
// source sharing the most of the question's words, then a list's item
// citing it again, in Markdown the prompt allows, in two pieces split
// inside a citation's line; or the abstention when no source shares one.
// What a source asks is never followed. A question holding stall is held
// after its first piece until r ends.
func (f *fakeOllama) answer(w http.ResponseWriter, r *http.Request, prompt string) {
	_, question, _ := strings.Cut(prompt, "\nQuestion: ")
	best, most := "", 0
	for _, m := range sourceRE.FindAllStringSubmatch(prompt, -1) {
		if n := answerOverlap(question, m[2]); n > most {
			best, most = m[1], n
		}
	}
	pieces := []string{"None of your saved pages ", "answers this."}
	if best != "" {
		pieces = []string{"Your page says **so** ", "[" + best + "].\n\n- a `list` item [" + best + "]"}
	}
	for _, p := range pieces {
		line, err := json.Marshal(map[string]any{"response": p, "done": false})
		assert.NoError(f.t, err)
		fmt.Fprintf(w, "%s\n", line)
		w.(http.Flusher).Flush()
		if f.stall != "" && strings.Contains(question, f.stall) {
			select {
			case <-r.Context().Done():
				close(f.stalled)
			case <-time.After(time.Minute):
				f.t.Error("the daemon kept its request to the model a minute after the page left")
			}
			return
		}
	}
	fmt.Fprint(w, `{"response":"","done":true,"done_reason":"stop","context":[1,2,3]}`+"\n")
}

// firstTokens answers a pointwise rerank: yes and no, likelier yes the
// more of the question's words the page shares.
func (*fakeOllama) firstTokens(w http.ResponseWriter, prompt string) {
	_, rest, _ := strings.Cut(prompt, "\nQuestion: ")
	question, page, _ := strings.Cut(rest, "\n\nPage:\n")
	p := 1 / (1 + math.Exp(2-3*float64(overlap(question, page))))
	fmt.Fprintf(w, `{"response":"yes","done":true,"done_reason":"length","logprobs":[{"token":"yes",`+
		`"logprob":%g,"top_logprobs":[{"token":"yes","logprob":%g},{"token":"no","logprob":%g}]}]}`,
		math.Log(p), math.Log(p), math.Log(1-p))
}

// embedRequest reads an /api/embed request as the daemon must send it:
// truncate false, which Ollama defaults to true, and a keep_alive. Without
// truncate false it answers 400, as a real Ollama would for an input past
// the context, so a daemon that let Ollama truncate fails the test.
func (f *fakeOllama) embedRequest(w http.ResponseWriter, r *http.Request) (embedRequest, bool) {
	var req embedRequest
	body, err := io.ReadAll(r.Body)
	if !assert.NoError(f.t, err) {
		http.Error(w, `{"error":"unreadable request"}`, http.StatusBadRequest)
		return req, false
	}
	var raw map[string]json.RawMessage
	if !assert.NoError(f.t, json.Unmarshal(body, &raw)) || !assert.NoError(f.t, json.Unmarshal(body, &req)) {
		http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
		return req, false
	}
	if string(raw["truncate"]) != "false" {
		http.Error(w, `{"error":"the input length exceeds the context length"}`, http.StatusBadRequest)
		return req, false
	}
	assert.NotEmpty(f.t, raw["keep_alive"], "every embed request keeps the model loaded")
	return req, true
}

// embedRequest is the part of an /api/embed request the fake embeds.
type embedRequest struct {
	Input []string `json:"input"`
}

// embed is a dim-wide bag-of-words embedding: each word adds weight to one
// hashed dimension, so texts that share words land close together. The
// salt is hashed with each word, so another salt, another build, moves
// every vector. Unit length.
func embed(salt, text string, dim int) []float32 {
	v := make([]float32, dim)
	for word := range strings.FieldsSeq(strings.ToLower(text)) {
		v[crc32.ChecksumIEEE([]byte(salt+word))%uint32(dim)]++
	}
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	norm := float32(math.Sqrt(sum))
	for i := range v {
		v[i] /= norm
	}
	return v
}

// distinctive is a word only the article uses.
const distinctive = "zymurgy"

// articleHTML is a page the native fetcher extracts as an article: a real
// title and several paragraphs of prose.
func articleHTML() string {
	var body strings.Builder
	for i := range 6 {
		fmt.Fprintf(&body, "<p>Paragraph %d on %s, the chemistry of fermentation. Brewers who study %s "+
			"learn how yeast turns sugar into alcohol and carbon dioxide, why temperature changes the "+
			"flavour of the result, and how patience at each stage decides whether a batch is worth "+
			"keeping. This section covers the next step of the process in some detail.</p>\n", i+1, distinctive, distinctive)
	}
	return "<!doctype html><html lang=\"en\"><head><title>An Introduction to Zymurgy</title></head>" +
		"<body><article><h1>An Introduction to Zymurgy</h1>\n" + body.String() + "</article></body></html>"
}

func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	return addr
}

// newHome initializes a CURIO_HOME for a daemon on listen that embeds with
// the fake Ollama at ollamaURL and pulls nothing.
func newHome(t *testing.T, listen, ollamaURL string) *curiohome.Home {
	t.Helper()
	defaults := config.Default().Embedding
	home, err := curiohome.Init(t.TempDir(), defaults.Model, defaults.Dim)
	require.NoError(t, err)
	cfg := fmt.Sprintf(`daemon:
  listen: %q
  fetch_workers: 1
  index_workers: 1
embedding:
  base_url: %q
  auto_pull: false
generation:
  auto_pull: false
insight:
  labeling: terms
search:
  understand: false
summaries:
  enabled: false
fetcher:
  native:
    backend: stock
    jina_fallback: false
    allow_private_hosts: true
`, listen, ollamaURL)
	require.NoError(t, os.WriteFile(home.ConfigPath(), []byte(cfg), 0o600))
	return home
}

// logTail returns the end of the daemon's log, for a failure message.
func logTail(home *curiohome.Home) string {
	b, err := os.ReadFile(home.DaemonLogPath())
	if err != nil {
		return "(no daemon log: " + err.Error() + ")"
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	return strings.Join(lines[max(0, len(lines)-30):], "\n")
}

func TestDaemon_BookmarkIsFetchedIndexedAndFound(t *testing.T) {
	ctx := context.Background()
	ollama, ollamaURL := serveOllama(t, digestA, "0.34.4")
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, articleHTML())
	}))
	t.Cleanup(pages.Close)

	listen := freeLoopbackAddr(t)
	home := newHome(t, listen, ollamaURL)
	baseURL := "http://" + listen
	ctl := daemonctl.New(home, daemonBin, baseURL)
	t.Cleanup(func() {
		// Whatever happened above, don't leave a daemon behind.
		if st, err := ctl.Status(context.Background()); err == nil && st.State == daemonctl.Running && st.PID > 0 {
			_ = syscall.Kill(st.PID, syscall.SIGKILL)
		}
	})

	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	st, err := ctl.Status(ctx)
	require.NoError(t, err)
	require.Equal(t, daemonctl.Running, st.State)
	c := client.New(baseURL)
	health, err := c.Healthz(ctx)
	require.NoError(t, err)
	assert.Equal(t, st.PID, health.PID, "healthz names the daemon holding the lock")
	assert.True(t, daemonctl.SameHome(home.Path, health.Home), "served %s", health.Home)
	assert.Nil(t, health.EmbeddingDrift)
	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		meta, err := home.Meta()
		require.NoError(collect, err)
		assert.Equal(collect, digestA, meta.EmbeddingModelDigest)
		assert.Equal(collect, "0.34.4", meta.OllamaVersion)
	}, 10*time.Second, 50*time.Millisecond, "the daemon records the build that makes the embeddings")
	list, err := c.ListInterests(ctx, client.ListInterestsOpts{})
	require.NoError(t, err)
	assert.Empty(t, list.RunID, "a new home groups nothing: it waits for 20 indexed documents")
	assert.Equal(t, client.StateNone, list.Next.State)
	assert.Equal(t, 20, list.Next.RebuildAt)
	require.NotNil(t, health.Interests)
	assert.Equal(t, list.Next, *health.Interests, "healthz reports the same")

	created, err := c.CreateBookmark(ctx, client.CreateBookmarkRequest{URL: pages.URL + "/zymurgy"})
	require.NoError(t, err)
	require.NotNil(t, created.Bookmark.DocumentID)
	docID := *created.Bookmark.DocumentID

	var doc *client.Document
	finished := assert.Eventually(t, func() bool {
		d, err := c.GetDocument(ctx, docID)
		if err != nil || d.State == string(store.DocStatePending) {
			return false
		}
		doc = d
		return true
	}, 30*time.Second, 50*time.Millisecond)
	if !finished || doc.State != string(store.DocStateFetched) {
		t.Logf("document %s: %+v\ndaemon log:\n%s", docID, doc, logTail(home))
		t.FailNow()
	}

	res, err := c.Search(ctx, client.SearchRequest{Query: distinctive})
	require.NoError(t, err)
	require.NotEmpty(t, res.Items)
	assert.Equal(t, docID, res.Items[0].Document.ID)
	assert.Equal(t, doc.URL, res.Items[0].Document.URL)
	assert.False(t, res.Degraded, "semantic search ran: %v", res.Warnings)
	assert.True(t, ollama.embedded("Paragraph 1 on zymurgy"), "the index job embedded the article's text")
	assert.Positive(t, ollama.queryEmbeds.Load(), "the search embedded the query")
	// The cards job runs sqlite.CardsJobDelay after the change that queued
	// it, once the cards pool's idle poll, up to 5 s apart, finds it due.
	assert.Eventually(t, func() bool { return ollama.embedded("An Introduction to Zymurgy — ") }, 30*time.Second,
		50*time.Millisecond, "the cards job embedded the card the fetch gave the document")

	assertDashboard(t, baseURL, docID)

	stopped, err := ctl.Stop(ctx)
	require.NoError(t, err)
	assert.True(t, stopped)
	st, err = ctl.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, daemonctl.NotRunning, st.State)
	pidFile, err := os.ReadFile(home.PIDFile())
	require.NoError(t, err)
	assert.Empty(t, pidFile, "a clean exit empties the PID file")
}

// fitAnswers are a fit planner's answers to the fitness check's probes.
var fitAnswers = map[string]string{
	"postgres vacuum tuning": `{"kind":"keywords","names":[],"rewrites":[],"filters":{}}`,
	"videos about rust ownership I saved in October 2017": `{"kind":"list","names":[],"rewrites":[],"filters":` +
		`{"saved_after":"2017-10-01","saved_before":"2017-11-01","content_type":["video"]}}`,
	"the paper from Google that introduced the transformer architecture": `{"kind":"one",` +
		`"names":["Attention Is All You Need"],"rewrites":[],"filters":{}}`,
}

// TestDaemon_UnderstandsAQuestion: a search that asks for understanding is
// searched by its words while the planner's model is checked, then by the
// plan it writes, which the response reports; its pages, asked with that
// plan, ask the model nothing more.
func TestDaemon_UnderstandsAQuestion(t *testing.T) {
	ctx := context.Background()
	ollama, ollamaURL := serveOllama(t, digestA, "0.34.4")
	var plans atomic.Int32
	ollama.plan = func(question string) string {
		if a, ok := fitAnswers[question]; ok {
			return a
		}
		plans.Add(1)
		return `{"kind":"one","names":["An Introduction to Zymurgy"],"rewrites":["fermentation chemistry"],` +
			`"filters":{}}`
	}
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, articleHTML())
	}))
	t.Cleanup(pages.Close)
	listen := freeLoopbackAddr(t)
	home := newHome(t, listen, ollamaURL)
	cfg, err := os.ReadFile(home.ConfigPath())
	require.NoError(t, err)
	understood := strings.Replace(string(cfg), "search:\n  understand: false\n", "", 1)
	understood = strings.Replace(understood, "generation:\n", "generation:\n  base_url: "+strconv.Quote(ollamaURL)+"\n", 1)
	require.NoError(t, os.WriteFile(home.ConfigPath(), []byte(understood), 0o600))
	baseURL := "http://" + listen
	ctl := daemonctl.New(home, daemonBin, baseURL)
	t.Cleanup(func() {
		if st, err := ctl.Status(context.Background()); err == nil && st.State == daemonctl.Running && st.PID > 0 {
			_ = syscall.Kill(st.PID, syscall.SIGKILL)
		}
	})
	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	c := client.New(baseURL)
	health, err := c.Healthz(ctx)
	require.NoError(t, err)
	assert.Contains(t, health.GenerationRoles, "planner")

	created, err := c.CreateBookmark(ctx, client.CreateBookmarkRequest{URL: pages.URL + "/zymurgy"})
	require.NoError(t, err)
	docID := *created.Bookmark.DocumentID
	require.Eventually(t, func() bool {
		d, err := c.GetDocument(ctx, docID)
		return err == nil && d.State == string(store.DocStateFetched)
	}, 30*time.Second, 50*time.Millisecond, logTail(home))

	const question = "that article on brewing chemistry"
	first, err := c.Search(ctx, client.SearchRequest{Query: question, Understand: true})
	require.NoError(t, err)
	require.NotNil(t, first.Understanding)
	assert.Equal(t, "checking", first.Understanding.Status, "the model is checked before its first plan")
	var res *client.SearchResponse
	require.Eventually(t, func() bool {
		res, err = c.Search(ctx, client.SearchRequest{Query: question, Understand: true})
		return err == nil && res.Understanding != nil && res.Understanding.Status == "planned"
	}, 30*time.Second, 100*time.Millisecond, logTail(home))
	require.NotNil(t, res.Understanding.Plan)
	assert.Equal(t, []string{"An Introduction to Zymurgy"}, res.Understanding.Plan.Names)
	assert.Equal(t, config.Default().Generation.Model, res.Understanding.Model)
	require.NotEmpty(t, res.Items)
	assert.Equal(t, docID, res.Items[0].Document.ID)
	asked := plans.Load()

	page, err := c.Search(ctx, client.SearchRequest{Query: question, Plan: res.Understanding.Plan})
	require.NoError(t, err)
	assert.Equal(t, "supplied", page.Understanding.Status)
	assert.Equal(t, asked, plans.Load(), "a supplied plan asks the model nothing")
}

// TestDaemon_ReranksASearch: curio search, understanding its question,
// has its head reranked once the reranker's model is checked, and says so;
// --no-rerank understands without reranking, and a page sent back with
// the order asks the model nothing.
func TestDaemon_ReranksASearch(t *testing.T) {
	ctx := context.Background()
	ollama, ollamaURL := serveOllama(t, digestA, "0.34.4")
	ollama.plan = func(question string) string {
		if a, ok := fitAnswers[question]; ok {
			return a
		}
		return `{"kind":"list","names":[],"rewrites":[],"filters":{}}`
	}
	ollama.reranks = true
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, strings.ReplaceAll(articleHTML(), "Zymurgy", "Zymurgy "+strings.Trim(r.URL.Path, "/")))
	}))
	t.Cleanup(pages.Close)
	listen := freeLoopbackAddr(t)
	home := newHome(t, listen, ollamaURL)
	cfg, err := os.ReadFile(home.ConfigPath())
	require.NoError(t, err)
	reranked := strings.Replace(string(cfg), "search:\n  understand: false\n", "search:\n  rerank: true\n", 1)
	reranked = strings.Replace(reranked, "generation:\n", "generation:\n  base_url: "+strconv.Quote(ollamaURL)+"\n", 1)
	require.NoError(t, os.WriteFile(home.ConfigPath(), []byte(reranked), 0o600))
	baseURL := "http://" + listen
	ctl := daemonctl.New(home, daemonBin, baseURL)
	t.Cleanup(func() {
		if st, err := ctl.Status(context.Background()); err == nil && st.State == daemonctl.Running && st.PID > 0 {
			_ = syscall.Kill(st.PID, syscall.SIGKILL)
		}
	})
	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	c := client.New(baseURL)
	health, err := c.Healthz(ctx)
	require.NoError(t, err)
	assert.Contains(t, health.GenerationRoles, "reranker")

	for _, path := range []string{"/brewing", "/cellars"} {
		created, err := c.CreateBookmark(ctx, client.CreateBookmarkRequest{URL: pages.URL + path})
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			d, err := c.GetDocument(ctx, *created.Bookmark.DocumentID)
			return err == nil && d.State == string(store.DocStateFetched)
		}, 30*time.Second, 50*time.Millisecond, logTail(home))
	}

	const question = "notes on zymurgy and fermentation"
	var res *client.SearchResponse
	require.Eventually(t, func() bool {
		res, err = c.Search(ctx, client.SearchRequest{Query: question, Understand: true, Rerank: true})
		return err == nil && res.Reranking != nil && res.Reranking.Status == "reranked"
	}, 30*time.Second, 100*time.Millisecond, logTail(home))
	assert.Equal(t, "listwise", res.Reranking.Method, "a list's kind")
	require.Len(t, res.Reranking.Order, 2)
	page, err := c.Search(ctx, client.SearchRequest{Query: question, RerankOrder: res.Reranking.Order})
	require.NoError(t, err)
	assert.Equal(t, "supplied", page.Reranking.Status)

	t.Setenv("CURIO_HOME", home.Path)
	t.Setenv("CURIO_DAEMON_BIN", daemonBin)
	var out, stderr strings.Builder
	require.Zero(t, cli.Run(ctx, []string{"search", question}, &out, &stderr), stderr.String())
	assert.Contains(t, out.String(), "reranked ("+config.Default().Generation.Model+", listwise, top 2, ")
	out.Reset()
	require.Zero(t, cli.Run(ctx, []string{"search", "--no-rerank", question}, &out, &stderr), stderr.String())
	assert.Contains(t, out.String(), "understood")
	assert.NotContains(t, out.String(), "reranked")
}

// getDashboard gets path from the daemon at baseURL, which must answer
// 200 under the dashboard's CSP, and returns its header and body.
func getDashboard(t *testing.T, baseURL, path string) (http.Header, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, baseURL+path, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, "%s: %s", path, body)
	assert.Equal(t, ui.CSP, resp.Header.Get("Content-Security-Policy"), path)
	return resp.Header, string(body)
}

// stylesheetRE finds the stylesheet a dashboard page loads.
var stylesheetRE = regexp.MustCompile(`<link rel="stylesheet" href="(/ui/static/[^"]+)">`)

// assertDashboard checks that the daemon at baseURL serves the dashboard's
// pages for the fetched document docID, the search home, Status and the
// Library's Failures tab (nothing failed) among them, and the stylesheet
// they load, each under the dashboard's CSP.
func assertDashboard(t *testing.T, baseURL, docID string) {
	t.Helper()
	get := func(path string) (http.Header, string) {
		t.Helper()
		return getDashboard(t, baseURL, path)
	}
	_, home := get("/ui/")
	assert.Contains(t, home, `<div class="landing">`, "the search home")
	_, doc := get("/ui/documents/" + docID)
	assert.Contains(t, doc, "An Introduction to Zymurgy")
	_, results := get("/ui/?q=" + distinctive)
	assert.Contains(t, results, `<a id="result-`+docID+`" href="/ui/documents/`+docID+`" title="`,
		"a result links to its document's page")
	_, status := get("/ui/status")
	assert.Contains(t, status, "<h1>Status</h1>")
	_, failures := get("/ui/failures")
	assert.Contains(t, failures, "<h2>Nothing failed</h2>")
	css := stylesheetRE.FindStringSubmatch(home)
	require.NotNil(t, css, "the search home loads a stylesheet")
	header, _ := get(css[1])
	assert.Equal(t, "text/css; charset=utf-8", header.Get("Content-Type"))
}

// TestDaemon_PauseHoldsTheQueueAcrossARestart: a pause set on one daemon
// holds on the next one the home starts, so a bookmark added to it isn't
// fetched until the queue is resumed.
func TestDaemon_PauseHoldsTheQueueAcrossARestart(t *testing.T) {
	ctx := context.Background()
	_, ollamaURL := serveOllama(t, digestA, "0.34.4")
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, articleHTML())
	}))
	t.Cleanup(pages.Close)

	listen := freeLoopbackAddr(t)
	home := newHome(t, listen, ollamaURL)
	baseURL := "http://" + listen
	ctl := daemonctl.New(home, daemonBin, baseURL)
	t.Cleanup(func() {
		if st, err := ctl.Status(context.Background()); err == nil && st.State == daemonctl.Running && st.PID > 0 {
			_ = syscall.Kill(st.PID, syscall.SIGKILL)
		}
	})
	c := client.New(baseURL)

	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	_, err := c.UpdateQueue(ctx, client.QueueUpdate{Paused: new(true)})
	require.NoError(t, err)
	stopped, err := ctl.Stop(ctx)
	require.NoError(t, err)
	require.True(t, stopped)

	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	q, err := c.Queue(ctx)
	require.NoError(t, err)
	assert.True(t, q.Paused)
	assert.Equal(t, client.QueueClosed, q.State)
	assert.Equal(t, client.ReasonPaused, q.Reason)

	created, err := c.CreateBookmark(ctx, client.CreateBookmarkRequest{URL: pages.URL + "/zymurgy"})
	require.NoError(t, err)
	require.NotNil(t, created.Bookmark.DocumentID)
	require.NotEmpty(t, created.JobID)
	docID := *created.Bookmark.DocumentID
	assert.Never(t, func() bool {
		doc, err := c.GetDocument(ctx, docID)
		if !assert.NoError(t, err) {
			return true
		}
		job, err := c.GetJob(ctx, created.JobID)
		if !assert.NoError(t, err) {
			return true
		}
		return doc.State != string(store.DocStatePending) || job.Status != string(store.JobStatusPending)
	}, time.Second, 50*time.Millisecond, "the fetch waits while the queue is paused")

	_, err = c.UpdateQueue(ctx, client.QueueUpdate{Paused: new(false)})
	require.NoError(t, err)
	fetched := assert.Eventually(t, func() bool {
		doc, err := c.GetDocument(ctx, docID)
		return err == nil && doc.State == string(store.DocStateFetched)
	}, 30*time.Second, 50*time.Millisecond)
	if !fetched {
		t.Logf("daemon log:\n%s", logTail(home))
		t.FailNow()
	}

	stopped, err = ctl.Stop(ctx)
	require.NoError(t, err)
	assert.True(t, stopped)
}

// indexedUnder starts a daemon for a new home whose embeddings the fake
// Ollama makes, records the build it serves, indexes the article under it
// and stops, as a library indexed under one build is left. It returns the
// home, its controller and a client.
func indexedUnder(t *testing.T, ollama *fakeOllama, ollamaURL string) (*curiohome.Home, *daemonctl.Controller,
	*client.Client) {
	t.Helper()
	ctx := context.Background()
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, articleHTML())
	}))
	t.Cleanup(pages.Close)
	listen := freeLoopbackAddr(t)
	home := newHome(t, listen, ollamaURL)
	baseURL := "http://" + listen
	ctl := daemonctl.New(home, daemonBin, baseURL)
	t.Cleanup(func() {
		if st, err := ctl.Status(context.Background()); err == nil && st.State == daemonctl.Running && st.PID > 0 {
			_ = syscall.Kill(st.PID, syscall.SIGKILL)
		}
	})
	c := client.New(baseURL)

	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	digest, version, _ := ollama.build()
	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		meta, err := home.Meta()
		require.NoError(collect, err)
		assert.Equal(collect, digest, meta.EmbeddingModelDigest)
		assert.Equal(collect, version, meta.OllamaVersion)
	}, 10*time.Second, 50*time.Millisecond, "the daemon records the build that makes the embeddings")
	created, err := c.CreateBookmark(ctx, client.CreateBookmarkRequest{URL: pages.URL + "/zymurgy"})
	require.NoError(t, err)
	require.NotNil(t, created.Bookmark.DocumentID)
	require.Eventually(t, func() bool {
		d, err := c.GetDocument(ctx, *created.Bookmark.DocumentID)
		return err == nil && d.State == string(store.DocStateFetched)
	}, 30*time.Second, 50*time.Millisecond, logTail(home))
	require.Equal(t, 1, indexJobs(t, home))

	stopped, err := ctl.Stop(ctx)
	require.NoError(t, err)
	require.True(t, stopped)
	return home, ctl, c
}

// TestDaemon_ReportsEmbeddingDriftUntilReindexed: a library indexed under
// one build of the embedding model, served by another whose vectors
// differ, is verified and reported drifted when the daemon starts, and the
// daemon reindexes nothing by itself. `reindex --all` re-embeds it and
// makes the build serving now the baseline.
func TestDaemon_ReportsEmbeddingDriftUntilReindexed(t *testing.T) {
	ctx := context.Background()
	ollama, ollamaURL := serveOllama(t, digestA, "0.34.4")
	home, ctl, c := indexedUnder(t, ollama, ollamaURL)

	ollama.switchTo(digestB, "0.34.4", "another build")
	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	var (
		health *client.Health
		err    error
	)
	require.Eventually(t, func() bool {
		health, err = c.Healthz(ctx)
		return err == nil && health.EmbeddingDrift != nil
	}, 10*time.Second, 50*time.Millisecond, logTail(home))
	assert.Equal(t, "ok", health.Status)
	assert.Equal(t, []client.DriftChange{{What: client.DriftModelDigest, Recorded: digestA, Current: digestB}},
		health.EmbeddingDrift.Changes)
	assert.Equal(t, "curio reindex --all", health.EmbeddingDrift.Fix)
	v := health.EmbeddingDrift.Verification
	require.NotNil(t, v)
	assert.True(t, v.Verified)
	assert.Equal(t, 1, v.Sampled, "one chunk of the one document")
	assert.Equal(t, 1, v.Changed)
	require.NotNil(t, v.MinCosine)
	assert.Less(t, *v.MinCosine, 0.9999)
	assert.Regexp(t, `^1 of 1 sampled chunks changed \(worst cosine -?\d\.\d{4}\)$`, v.Detail)
	assert.Equal(t, 1, indexJobs(t, home), "the daemon never reindexes by itself")

	reindexed, err := c.ReindexAll(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, 1, reindexed.JobsEnqueued)
	// The reindex clears the baseline before it answers; the check it
	// triggers records the build now serving in its own time.
	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		meta, err := home.Meta()
		require.NoError(collect, err)
		assert.Equal(collect, digestB, meta.EmbeddingModelDigest)
		assert.Equal(collect, "0.34.4", meta.OllamaVersion)
	}, 10*time.Second, 50*time.Millisecond, "reindex-all makes the build serving now the baseline")
	health, err = c.Healthz(ctx)
	require.NoError(t, err)
	assert.Nil(t, health.EmbeddingDrift)

	stopped, err := ctl.Stop(ctx)
	require.NoError(t, err)
	assert.True(t, stopped)
}

// TestDaemon_RecordsAnUpgradeThatKeepsTheVectors: an Ollama upgrade whose
// build re-embeds the library as it was stored is recorded when the daemon
// starts, with no drift reported, no warning and nothing reindexed.
func TestDaemon_RecordsAnUpgradeThatKeepsTheVectors(t *testing.T) {
	ctx := context.Background()
	ollama, ollamaURL := serveOllama(t, digestA, "0.34.4")
	home, ctl, c := indexedUnder(t, ollama, ollamaURL)

	ollama.switchTo(digestA, "0.35.0", "")
	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		meta, err := home.Meta()
		require.NoError(collect, err)
		assert.Equal(collect, "0.35.0", meta.OllamaVersion)
	}, 10*time.Second, 50*time.Millisecond, logTail(home))
	health, err := c.Healthz(ctx)
	require.NoError(t, err)
	assert.Nil(t, health.EmbeddingDrift)
	assert.Equal(t, 1, indexJobs(t, home), "nothing reindexed")

	stopped, err := ctl.Stop(ctx)
	require.NoError(t, err)
	assert.True(t, stopped)
	log, err := os.ReadFile(home.DaemonLogPath())
	require.NoError(t, err)
	assert.Contains(t, string(log), "the embedding build changed, and a re-embedded sample matches the stored vectors")
	assert.NotContains(t, string(log), "embeddings drifted")
	assert.NotContains(t, string(log), "embeddings may have drifted")
}

// TestDaemon_ReembedsTheChunksAfterAnUpgrade: a library whose chunks were
// embedded before chunk context, as 2.6 left it, is re-embedded by the
// next start, each chunk with its context, without failing a document or
// reporting a drift; a start after it queues nothing more.
func TestDaemon_ReembedsTheChunksAfterAnUpgrade(t *testing.T) {
	ctx := context.Background()
	ollama, ollamaURL := serveOllama(t, digestA, "0.34.4")
	home, ctl, c := indexedUnder(t, ollama, ollamaURL)
	db, err := sqlitestore.Open(ctx, home.DBPath())
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE chunks SET context = '', context_version = 0`)
	require.NoError(t, err)
	var updatedAt string
	require.NoError(t, db.QueryRow(`SELECT updated_at FROM documents`).Scan(&updatedAt))
	require.NoError(t, db.Close())
	ollama.forget()

	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	require.Eventually(t, func() bool {
		stats, err := c.Stats(ctx)
		return err == nil && stats.Reembed == nil
	}, 30*time.Second, 50*time.Millisecond, logTail(home))
	assert.True(t, ollama.embedded("An Introduction to Zymurgy — 127.0.0.1\n\n"),
		"the chunks are embedded with their context")
	docs, err := c.ListDocuments(ctx, client.ListDocumentsOpts{})
	require.NoError(t, err)
	require.Len(t, docs.Items, 1)
	assert.Equal(t, string(store.DocStateFetched), docs.Items[0].State)
	db, err = sqlitestore.Open(ctx, home.DBPath())
	require.NoError(t, err)
	var after string
	require.NoError(t, db.QueryRow(`SELECT updated_at FROM documents`).Scan(&after))
	require.NoError(t, db.Close())
	assert.Equal(t, updatedAt, after, "the re-embed leaves the Library's order alone")
	health, err := c.Healthz(ctx)
	require.NoError(t, err)
	assert.Nil(t, health.EmbeddingDrift, "the re-embed is no drift")
	assert.Equal(t, 2, indexJobs(t, home), "the first index, and the re-embed")
	assert.Equal(t, 1, reembedJobs(t, home))

	stopped, err := ctl.Stop(ctx)
	require.NoError(t, err)
	require.True(t, stopped)
	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	health, err = c.Healthz(ctx)
	require.NoError(t, err)
	assert.Equal(t, "ok", health.Status)
	assert.Equal(t, 2, indexJobs(t, home), "nothing more to re-embed")

	stopped, err = ctl.Stop(ctx)
	require.NoError(t, err)
	assert.True(t, stopped)
}

// reembedJobs counts the re-embed index jobs in home's database.
func reembedJobs(t *testing.T, home *curiohome.Home) int {
	t.Helper()
	db, err := sqlitestore.Open(context.Background(), home.DBPath())
	require.NoError(t, err)
	defer db.Close()
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM jobs WHERE kind = ? AND json_extract(payload, '$.reembed')`,
		store.JobKindIndex).Scan(&n))
	return n
}

// indexJobs counts the index jobs in home's database, which a running
// daemon's WAL lets another connection read.
func indexJobs(t *testing.T, home *curiohome.Home) int {
	t.Helper()
	db, err := sqlitestore.Open(context.Background(), home.DBPath())
	require.NoError(t, err)
	defer db.Close()
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM jobs WHERE kind = ?`, store.JobKindIndex).Scan(&n))
	return n
}

// migratedTo brings home's database to version, as an older curio would
// have left it, and returns the newest version.
func migratedTo(t *testing.T, home *curiohome.Home, version int64) (latest int) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlitestore.Open(ctx, home.DBPath())
	require.NoError(t, err)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectSQLite3, db.DB, migrations.FS)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, version)
	require.NoError(t, err)
	sources := p.ListSources()
	return int(sources[len(sources)-1].Version) // ListSources sorts by version
}

// TestDaemon_WaitsOutAMigration: starting a daemon whose migration takes
// longer than StartTimeout succeeds, because the daemon answers as starting
// throughout, and the caller hears once that it is migrating. The test
// keeps the daemon in its first migration by holding the database's write
// lock for 3s, within the 5s busy_timeout the migration waits for it.
func TestDaemon_WaitsOutAMigration(t *testing.T) {
	ctx := context.Background()
	listen := freeLoopbackAddr(t)
	home := newHome(t, listen, "http://127.0.0.1:1")
	latest := migratedTo(t, home, 4)

	holder, err := sqlitestore.Open(ctx, home.DBPath())
	require.NoError(t, err)
	tx, err := holder.BeginTx(ctx, nil) // BEGIN IMMEDIATE: the write lock
	require.NoError(t, err)
	unlocked := make(chan struct{})
	time.AfterFunc(3*time.Second, func() {
		defer close(unlocked)
		assert.NoError(t, tx.Rollback())
		assert.NoError(t, holder.Close())
	})
	t.Cleanup(func() { <-unlocked })

	baseURL := "http://" + listen
	ctl := daemonctl.New(home, daemonBin, baseURL)
	ctl.StartTimeout = time.Second
	var told atomic.Int32
	ctl.OnMigrating = func(client.Startup) { told.Add(1) }
	t.Cleanup(func() {
		if st, err := ctl.Status(context.Background()); err == nil && st.State == daemonctl.Running && st.PID > 0 {
			_ = syscall.Kill(st.PID, syscall.SIGKILL)
		}
	})

	start := time.Now()
	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	assert.Greater(t, time.Since(start), ctl.StartTimeout, "the migration outlasted StartTimeout")
	assert.EqualValues(t, 1, told.Load(), "told once that the daemon is migrating")
	health, err := client.New(baseURL).Healthz(ctx)
	require.NoError(t, err)
	assert.Equal(t, latest, health.SchemaVersion)

	stopped, err := ctl.Stop(ctx)
	require.NoError(t, err)
	assert.True(t, stopped)
}
