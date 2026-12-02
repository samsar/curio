//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/samsar/curio/internal/cli"
	"github.com/samsar/curio/internal/client"
	"github.com/samsar/curio/internal/daemonctl"
	"github.com/samsar/curio/internal/store"
)

// TestDaemon_AnswersAQuestion: curio ask, against the built daemon, waits
// for the writer's model to pass its fitness check, then streams an answer
// citing the page saved, its Markdown as written, and lists the page with
// its doc_id; healthz says the model is fit. The same question over the
// API ends on a done event whose blocks are the answer formatted, its
// citations placed in its paragraph and in its list's item.
func TestDaemon_AnswersAQuestion(t *testing.T) {
	ctx := context.Background()
	ollama, ollamaURL := serveOllama(t, digestA, "0.34.4")
	ollama.answers = true
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, articleHTML())
	}))
	t.Cleanup(pages.Close)
	listen := freeLoopbackAddr(t)
	home := newHome(t, listen, ollamaURL)
	cfg, err := os.ReadFile(home.ConfigPath())
	require.NoError(t, err)
	// Ask is off by default for the default model, which isn't measured
	// as the answer writer: the test turns it on, as an owner would.
	answering := strings.Replace(string(cfg), "generation:\n", "generation:\n  base_url: "+strconv.Quote(ollamaURL)+"\n", 1) +
		"ask:\n  enabled: true\n"
	require.NoError(t, os.WriteFile(home.ConfigPath(), []byte(answering), 0o600))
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
	assert.Contains(t, health.GenerationRoles, "answers")

	created, err := c.CreateBookmark(ctx, client.CreateBookmarkRequest{URL: pages.URL + "/zymurgy"})
	require.NoError(t, err)
	docID := *created.Bookmark.DocumentID
	require.Eventually(t, func() bool {
		d, err := c.GetDocument(ctx, docID)
		return err == nil && d.State == string(store.DocStateFetched)
	}, 30*time.Second, 50*time.Millisecond, logTail(home))

	t.Setenv("CURIO_HOME", home.Path)
	t.Setenv("CURIO_DAEMON_BIN", daemonBin)
	var out, stderr strings.Builder
	require.Zero(t, cli.Run(ctx, []string{"ask", "what is the chemistry of zymurgy"}, &out, &stderr),
		"%s\n%s", stderr.String(), logTail(home))
	assert.Contains(t, out.String(), "Your page says **so** [1].\n\n- a `list` item [1]\n", "the terminal's text is raw")
	assert.Contains(t, out.String(), "[1] An Introduction to Zymurgy (cited)\n")
	assert.Contains(t, out.String(), "doc_id: "+docID+"\n")
	assert.Contains(t, stderr.String(), "checking "+health.GenerationModel+" before its first answer")

	var done []byte
	require.NoError(t, c.Ask(ctx, client.AskRequest{Question: "what is the chemistry of zymurgy"},
		func(e client.AskEvent) error {
			if e.Type == "done" {
				done = e.Raw
			}
			return nil
		}))
	var formatted struct {
		Blocks json.RawMessage `json:"blocks"`
	}
	require.NoError(t, json.Unmarshal(done, &formatted), string(done))
	assert.JSONEq(t, `[{"type":"paragraph","runs":[{"type":"text","text":"Your page says "},`+
		`{"type":"bold","text":"so"},{"type":"text","text":" ["},{"type":"citation","text":"1","n":1},`+
		`{"type":"text","text":"]."}]},{"type":"list","items":[{"runs":[{"type":"text","text":"a "},`+
		`{"type":"code","text":"list"},{"type":"text","text":" item ["},{"type":"citation","text":"1","n":1},`+
		`{"type":"text","text":"]"}]}]}]`, string(formatted.Blocks))

	health, err = c.Healthz(ctx)
	require.NoError(t, err)
	require.NotNil(t, health.Asking)
	assert.Equal(t, "fit", health.Asking.Check)
	assert.Equal(t, "answered", health.Asking.LastStatus)
}

// TestDaemon_AnswerEndsWhenThePageLeaves: an answer the page stops, a
// keystroke, a new Enter or the page left aborting its request, ends in
// the daemon: its request to the model ends within seconds, mid-answer,
// so the writer stops generating, and the next question is answered whole
// rather than waiting behind it.
func TestDaemon_AnswerEndsWhenThePageLeaves(t *testing.T) {
	ctx := context.Background()
	ollama, ollamaURL := serveOllama(t, digestA, "0.34.4")
	ollama.answers, ollama.stall, ollama.stalled = true, "stalls", make(chan struct{})
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, articleHTML())
	}))
	t.Cleanup(pages.Close)
	listen := freeLoopbackAddr(t)
	home := newHome(t, listen, ollamaURL)
	cfg, err := os.ReadFile(home.ConfigPath())
	require.NoError(t, err)
	answering := strings.Replace(string(cfg), "generation:\n", "generation:\n  base_url: "+strconv.Quote(ollamaURL)+"\n", 1) +
		"ask:\n  enabled: true\n"
	require.NoError(t, os.WriteFile(home.ConfigPath(), []byte(answering), 0o600))
	baseURL := "http://" + listen
	ctl := daemonctl.New(home, daemonBin, baseURL)
	t.Cleanup(func() {
		if st, err := ctl.Status(context.Background()); err == nil && st.State == daemonctl.Running && st.PID > 0 {
			_ = syscall.Kill(st.PID, syscall.SIGKILL)
		}
	})
	require.NoError(t, ctl.EnsureRunning(ctx), logTail(home))
	c := client.New(baseURL)
	created, err := c.CreateBookmark(ctx, client.CreateBookmarkRequest{URL: pages.URL + "/zymurgy"})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		d, err := c.GetDocument(ctx, *created.Bookmark.DocumentID)
		return err == nil && d.State == string(store.DocStateFetched)
	}, 30*time.Second, 50*time.Millisecond, logTail(home))

	// The page's ask, as ask.js sends it, left once its first words arrive.
	page, leave := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(page, http.MethodPost, baseURL+"/v1/ask",
		strings.NewReader(`{"question":"what is the chemistry of zymurgy that stalls","rerank":false}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err, logTail(home))
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	dec := json.NewDecoder(resp.Body)
	for {
		var e struct {
			Type string `json:"type"`
		}
		require.NoError(t, dec.Decode(&e), logTail(home))
		if e.Type == "delta" {
			break
		}
	}
	leave()
	select {
	case <-ollama.stalled:
	case <-time.After(5 * time.Second):
		t.Fatal("the daemon's request to the model outlived the page by 5 s\n" + logTail(home))
	}

	var status string
	require.NoError(t, c.Ask(ctx, client.AskRequest{Question: "what is the chemistry of zymurgy"},
		func(e client.AskEvent) error {
			if e.Type == "done" {
				var d struct {
					Status string `json:"status"`
				}
				require.NoError(t, json.Unmarshal(e.Raw, &d))
				status = d.Status
			}
			return nil
		}), logTail(home))
	assert.Equal(t, "answered", status, "the next question answered whole")
}
