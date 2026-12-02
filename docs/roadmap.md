# Roadmap

A staged plan. Each milestone is shippable on its own — the system does
something useful at every step.

This is the one place that tracks milestone status. Each milestone keeps its
original goal and plan; the **Status** notes under it say what shipped (with
package pointers), where the result deviates from the plan, and what was
deferred. Design reasoning lives in `docs/decisions.md`.

**Where things stand:** M0–M4 are shipped. M6 is under way ahead of M5: its
first PR, the search evaluation and model roles, is merged; metadata
search, real saved dates with search filters, and chunks embedded with
their context are done; understanding the question is done;
summaries written by the LLM are done, stored and off by default;
reranking is done, on by default for gemma4:26b while summaries are
written; Ask is done (`curio ask`, `/v1/ask`); the dashboard asks,
and reranks an understood search after its instant results (PR 7); and
it shows answers formatted, in the Markdown subset the writer's prompt
now names (PR 8), above a search's results, from one box (PR 9). The
M6 design's end-of-milestone target for the operator's own queries is
not met: their nDCG@10 is 0.475 against 0.60 (M6's status, below, has
each target).

## M0 — Walking skeleton

**Goal:** one URL goes in, searchable text comes out.

- Project scaffold: `cmd/curio`, `cmd/curio-daemon`, `internal/...`
- SQLite schema + migrations
- Daemon HTTP server with: `POST /v1/bookmarks`, `POST /v1/search`,
  `GET /v1/healthz`
- CLI with: `curio add <url>`, `curio search <query>`, `curio daemon
  {start|stop|status}`
- One fetcher: `web2md` (shells out to the existing Node tool)
- One embedder: Ollama (`nomic-embed-text` at M1; `qwen3-embedding:0.6b`
  since the models change)
- BM25 (FTS5) + vector (sqlite-vec) + RRF hybrid search
- Single-worker job loop in the daemon

**Done when:** `curio add <url>` → wait → `curio search "topic"` returns the
doc with a relevant snippet.

**Status: shipped.**

- Scaffold and three binaries: `cmd/curio`, `cmd/curio-daemon`,
  `cmd/curio-mcp`. SQLite schema as goose migrations (`migrations/`),
  store interfaces in `internal/store` with the SQLite implementation in
  `internal/store/sqlite`.
- Hybrid search: FTS5 BM25 plus sqlite-vec vectors fused with RRF
  (`internal/search`), chunked and embedded by `internal/indexer` through
  Ollama (`internal/embedder`, `internal/ollama`): `nomic-embed-text` at
  768 dimensions then, `qwen3-embedding:0.6b` at 1024 now, each home's
  width recorded in its marker.
- Daemon lifecycle for the CLI: auto-start, one daemon per home held by a
  lock (`internal/daemonctl`). The daemon answers as starting, with its
  migration progress, from the moment it binds, and clients wait on that
  progress rather than a fixed timeout.
- Deviations: the default fetcher is Go-native (`internal/fetcher/native.go`),
  not the Node `web2md`, which stays as an optional backend. The job loop
  runs per-kind worker pools (`jobs.NewPools`: fetch, index, cluster), not a
  single worker.

## M1 — Bookmark importers

**Goal:** ingest the user's actual bookmark corpus.

- Chrome bookmarks parser (`Bookmarks` JSON)
- Safari bookmarks parser (`Bookmarks.plist`)
- Firefox parser (`places.sqlite`)
- `curio import chrome [path]`, `curio import safari`, etc.
- URL normalization + dedup across sources
- Progress reporting (`curio status` shows queue depth, recent failures)
- Worker pool with concurrency tunable in config

**Done when:** running `curio import chrome` ingests a real Chrome bookmark
file, fetches everything reachable, and `curio status` shows accurate counts.

**Status: shipped.**

- Importers in `internal/importer`: Chrome (profile discovery), Safari
  (skips the Reading List; needs Full Disk Access), Firefox (reads a copy of
  `places.sqlite` and its WAL, so a bookmark added seconds ago counts), and
  a Netscape HTML export parser that works for any browser. `curio import
  {chrome,safari,firefox,html}` sends 500-bookmark batches, with
  `--dry-run`, `--limit` and `--follow`.
- URL normalization (`internal/urlutil`) and dedup in the import endpoint;
  non-web schemes are filtered.
- `curio status` (versions, counts, disk usage), `curio docs` and
  `curio jobs` views, `curio refetch`.
- Fetch and index pools sized by `daemon.fetch_workers` and
  `daemon.index_workers`.

## M2 — Multiple fetchers + rules engine

**Goal:** handle the long tail of content types.

- `fetcher_rules.yaml` config, hot-reloadable
- Fetchers: `github` (API), `youtube` (yt-dlp + transcript), `pdf`,
  `jina` (HTTP to self-hosted Jina Reader)
- Retry policy with exponential backoff
- Dead-link detection + archive.org fallback
- Per-fetcher rate limiting

**Done when:** mixed corpus (articles, repos, videos, PDFs) all index
correctly and search returns useful results across content types.

**Status: shipped, with deviations.**

- `$CURIO_HOME/fetcher_rules.yaml` routes URLs to fetchers, hot-reloaded
  and keeping the last good rules (`internal/fetcher/rules.go`).
- GitHub through its REST API: repos, files, issues, pull requests and
  wikis (`github.go`). YouTube through yt-dlp, captions preferred over
  descriptions (`youtube.go`). PDFs extracted locally in pure Go
  (`pdf.go`).
- Retries with exponential backoff in the job queue; dead-link detection
  (hard 404/410 and soft 404s) moves a document to `dead`.
- Rate limiting per fetcher, a shared Jina pace and cooldown, and at most
  two origin requests in flight per host (`throttle.go`). Jina requests
  are also paced per site (6 a minute by default), and Jina's block of a
  site holds the site's pages until it ends instead of failing them
  (`sitepace.go`). A host cached for a 403, 503 or login redirect sends its
  other pages to Jina without asking the origin. The native fetcher sends
  a Chrome TLS fingerprint (`transport.go`).
- Deviations: Jina Reader is not a self-hosted fetcher but the native
  fetcher's fallback through `r.jina.ai` (`fetcher.native.jina_base_url`),
  used only for anti-bot and login-wall pages and PDFs the local extractor
  can't read. There is no archive.org fallback: dead links are marked
  `dead` (decisions.md "Dead-link detection"). web2md is optional, not a
  default.

## M3 — MCP sidecar

**Goal:** Claude (and other LLM clients) can query the corpus.

- `cmd/curio-mcp` binary, stdin/stdout MCP protocol
- Tools: `search_bookmarks`, `get_document`, `find_related`
- Documentation: how to register the MCP server with Claude Code
- Auto-start daemon if MCP sidecar is invoked and daemon isn't running

**Done when:** Claude Code can search the corpus and pull context into its
responses without any manual paste.

**Status: shipped.**

- `cmd/curio-mcp` speaks MCP over stdio (the official Go SDK) and forwards
  to the daemon's HTTP API: `search_bookmarks` (with content type, source
  and host filters), `get_document`, `find_related`, and `list_interests`
  since M4. It starts the daemon when needed, restarts an unreachable one
  once per call, and waits up to 30s for one still starting. Registration
  is in `docs/mcp.md`.
- Deviation: `find_related` ranks by the document's stored chunk vectors,
  mean-pooled into one query (`GET /v1/documents/{id}/related`,
  `curio related`), not by title similarity.

## M4 — Insight layer

**Goal:** surface patterns, not just search.

- Clustering job over document embeddings — a kNN-graph + label-propagation
  clusterer with a noise/unclustered bucket, behind a pluggable
  `insight.Clusterer` interface (`KNNGraphClusterer`; HDBSCAN can drop in
  later behind the same interface)
- Cluster labels: LLM labels by default (`LLMLabeler`) via the
  provider-agnostic `generator.Generator` interface (local Ollama impl, model
  auto-pulled on startup), falling back to deterministic term labels
  (`TermLabeler`) when no generation model is available
- Corpus-wide recompute as an async `cluster` job; each run is a snapshot,
  only the latest run is kept
- API: `GET /v1/interests`, `GET /v1/interests/{id}`,
  `POST /v1/interests/rebuild`
- `curio interests` (and `curio interests rebuild`) CLI subcommands
- MCP tool: `list_interests`
- Eval harness: `curio eval --queries <qrels.yaml>` scores recall@k /
  precision@k / NDCG@k / MRR over a labeled query set — the measurement rig
  that de-risks M6

**Done when:** running `curio interests` returns a labeled, browsable list of
topic clusters that feel like an accurate picture of what the user reads.

**Status: shipped.**

- `internal/insight`: `KNNGraphClusterer` behind `insight.Clusterer`, LLM
  labels through `generator.Generator` with term labels as the fallback,
  and the `Engine` that clusters, labels and persists (`cluster_runs`,
  `clusters`, `cluster_documents`, migration 004). Document vectors come
  from `ChunkStore.DocumentVectors`, mean-centered by default.
- The `cluster` job runs on its own single-worker pool; `POST
  /v1/interests/rebuild` (or `curio interests rebuild`) enqueues it.
- The daemon keeps the embedding and generation models pulled, retrying
  until Ollama serves them (`ollama.Client.KeepPulled`).
- `curio eval` (`internal/eval`) scores recall@k, precision@k, NDCG@k and
  MRR over a labeled query set.
- Deferred: trajectory analysis ("new this month") and `/v1/suggestions`
  (M5). A standalone interests table and the merging of near-duplicate
  interests came with the rework (below).
- Known limitations: one large "general-reading" cluster takes about 60%
  of a real corpus next to good niche interests. It comes from mean-pooled
  document vectors, not a tunable knob (decisions.md "Insight clustering
  quality"). Label quality is bounded by the local generation model
  (`qwen3:4b-instruct` by default, `generation.model`). By the interests
  rework the mega-cluster had become fragmentation (325 interests, 30% of
  the documents in none), which two levels resolved (see that entry's
  Revised note).
- Since revised: the interests rework replaced the clusterer with a
  two-level grouping (areas holding interests) whose identities last
  across rebuilds, and the clusterer's knobs (`insight.knn`,
  `min_similarity`, `min_cluster_size`) are ignored (decisions.md
  "Interests: two levels, stable identities, automatic rebuilds").
  Storage, the engine and the read surfaces have landed, and so have
  automatic rebuilds (a scheduler that queues one once about 5% of the
  library changed and it settled, held while the embeddings drifted,
  backing off after a failure) and placement of each document indexed
  between rebuilds into its nearest interest. So have the dashboard's
  two-level pages (areas, interests with their lineage and new documents,
  Unsorted, what a rebuild changed, a retired ID's page, a document's
  place, the rebuilds' state on Interests and Status; decisions.md
  "Dashboard: two-level interests"). Measured on a copy of the operator's
  library with `make cluster-report` (`cmd/clusterreport`, a developer's
  tool on the production pieces): 30 areas holding 187 interests, 92% of
  the documents in an interest, and a warm rebuild after 5% added keeping
  96% of interest names and 98% of area names (decisions.md, the rework
  entry's "Acceptance on a copy of the operator's library (PR 5)").

## M5 — Suggestions and the digest

**Goal:** proactive value, not just queries.

- Per-cluster suggestion generation (papers, repos, people, follow-up reads)
- Weekly digest job — writes a markdown file the user can open
- Dismissal mechanism (suggestions the user said "not interested" to)

**Done when:** the user opens `~/.curio/digest/<week>.md` and finds it worth
reading.

**Status: not started.** M6 went first: better retrieval is what
suggestions build on.

## M6 — RAG / Q&A synthesis + SOTA search

**Goal:** answer questions over saved content and make natural-language
search state-of-the-art.

- True RAG / Q&A synthesis: retrieve → LLM → cited answer, reusing the
  `generator.Generator` interface from M4
- Upgrade NL search beyond the current OR+stopword BM25 — options logged in
  `docs/decisions.md` (stemming + `minimum_should_match`, LLM query-rewriting
  via Ollama, SPLADE/ColBERT) — measured with the M4 eval harness
- **Decide: build vs. adopt (e.g. [tobi/qmd](https://github.com/tobi/qmd))
  before implementing RAG.**

**Done when:** `curio ask "..."` returns a synthesized, cited answer and the
eval harness shows measurably better retrieval than the v1 baseline.

**Status: in progress.** The approved design settles build vs. adopt:
curio builds its own, measured against the operator's graded test set
(decisions.md "M6 (planned)", Revised 2026-10-13). It ships in two
releases, each PR shown to help with `make search-eval` against the run
before it:

1. **2.7, better search.** The foundations (below); metadata search
   (bookmark titles, folders, site names and authors as searchable fields,
   and an embedded card per document, which also reach failed and dead
   bookmarks); real saved dates and the date, site and folder filters;
   chunks embedded with their title, site and heading (one re-embedding);
   and understanding the question (one LLM call for its intent, filters,
   rewrites and the names it points at).
2. **2.8, cards and answers.** LLM-written card fields, reranking by kind
   of question, and the cited answer loop (`curio ask`, `/v1/ask`, the
   dashboard's Ask mode, better MCP search).

- PR 1, merged: `cmd/searcheval` (`make search-eval`), the developer's
  search evaluation: the production engine on a copy of a home's database,
  every query ranked 100 deep, scored per kind and tag, per variant
  (`hybrid`, `bm25`, `vector`) and per stage, compared with a baseline
  report query by query. `internal/eval` reads the graded query format
  (`docs/search-eval.example.yaml`; `curio eval`'s output is unchanged) and
  scores it. Model roles: `generation.roles` gives each use of a writing
  model its own provider and model (`labels` today), built through
  `generator.New`. A zero RRF weight now switches its retriever off. On a
  copy of the operator's library the tool reproduces the recorded baseline
  exactly (decisions.md "Search evaluation: graded, per kind, on a copy,
  never in the repo" and "Model roles: a provider and model per use,
  inheriting generation's").
- PR 2a, done: metadata search. Each document's title, bookmark titles,
  folders, site and author are searchable fields (`document_fields`, BM25)
  and make its card, a short text embedded once by a `cards` job on a pool
  of its own (`document_cards`); site names come from the page, else the
  name its host's pages agree on, else a short table of public sites.
  Both lists are fused into the ranking after the chunks, weighted by
  `search.fields_weight` and `search.cards_weight` (0.25 and 0.5, chosen
  on the operator's copy), with a third, the title list
  (`search.title_weight` 2: the documents whose title and bookmark titles
  hold every word of a query of two words or more), and all three reach
  failed and dead bookmarks, which every client shows without a passage,
  saying what they were saved as. The cards job runs 10 s after the
  change that queued it, so an import's changes share one.
  `documents.word_count` is written at last. `searcheval` gains the
  `fields`, `cards` and `titles` variants, reachability per variant and
  the card fill. On the operator's copy, all queries' nDCG@10 went from 0.590
  to 0.655 and the operator-tagged ones' from 0.288 to 0.342, with search's
  p50 no slower than PR 1's; and a failed or dead bookmark searched by the
  title it was saved under, which before ranked 45th at the median and
  never on the first page, is first for 97.7% of such queries and on the
  first page for all (decisions.md "Metadata search: a fields index and a
  card per document").
- PR 2b, done: chunks embedded with their context. Each chunk is embedded
  as `<title> — <site> — <heading path>`, a blank line and its text, by one
  rule under `indexer.ContextVersion` (a golden per version); the chunker
  gives each chunk the headings open where the words it adds begin,
  reading fences, ATX and setext headings beside its boundaries, which
  stay byte for byte what they were (5,249 of 5,249 of the operator's
  documents cut identically). The context and its version are stored
  with the chunk (migration 021) and re-sent by the drift check. A home's
  first start re-embeds its library, one index job per document fed to
  the index workers one at a time, so a page saved meanwhile is indexed
  beside it and a search waits behind at most one batch of 8; it never
  fails a document, resumes across restarts, leaves the Library's order
  alone, and reports its progress in chunks, with the time left, in
  `curio status`, doctor, the Status page and the log. An Ollama that
  stops answering holds the index and cards jobs until it answers, failing
  none, and healthz, status and doctor say so; one that answers every
  document with an error stops the re-embed for a while, three documents
  in, rather than queueing or giving up the library; an index write a
  refetch overtook writes nothing; a chunk too long
  for a small model with its context is embedded without it. A re-index
  rewrites chunks and vectors in place, so `chunks_vec` no longer grows
  with every re-index. `searcheval -reindex` re-embeds a copy through the
  daemon's index path. On the operator's copy, all
  queries' nDCG@10 went from 0.655 to 0.671 and the operator-tagged ones'
  from 0.342 to 0.347, every kind within 0.02 of PR 2a or better, search
  as fast; the re-embed runs at about 9 chunks a second there, an hour and
  a half to two hours, with searches at half a second at the median
  meanwhile (decisions.md "Chunks embedded with their context").
- PR 2c, done: real saved dates and filters. Every bookmark's `saved_at`
  is classified exact, approx or unknown from its source's bookmarks
  (migration 020; at each start and after each import), so a browser's
  bulk stamp or an import's own time is no save date: on the operator's
  library 4,416 exact, 131 approx and 3,042 unknown of 7,589. Search takes
  saved and published windows (`include_undated` keeps what they can't
  judge, and the response counts it as `undated`), sites and folders,
  besides content type, host and source, through the API, `curio search`
  and MCP, and a narrow filter's KNN lists rank exactly the rows it leaves
  (sqlite-vec's key-IN constraint, at most 15,000 IDs). The dashboard
  marks an approximate or unknown save. Query files take per-query
  filters, and searcheval says which rankings match its baseline. On the
  operator's copy unfiltered rankings are unchanged, the temporal queries'
  nDCG@10 under the filters an ideal reading of their words sets rose
  from 0.406 to 0.932, and a narrow or site filter costs a search no more
  than 20 ms (decisions.md "Saved dates and search filters").
- PR 3, done: understanding the question. A writing role, `planner`
  (`generation.roles.planner`; `search.understand`, on by default),
  turns a question into a plan in one structured Ollama call
  (`internal/understand`): its kind, the filters it states, up to 3
  rewrites and up to 4 names it points at by description. Code decides
  what to trust: a strict decoding, filters kept only when the question's
  own English words state them, never a site, folder or
  `include_undated`, saved days as local midnights, and a three-question
  fitness check before the model's first plan. The engine searches the
  rewrites in every list at `search.rewrite_weight` (0.5) and the names
  in the document lists at `search.name_weight` (1), in the one ranking
  every page is cut from, its store reads bounded at 6 a search. `POST
  /v1/search` takes `understand` or a `plan` sent back, and answers with
  what it understood or why it searched the words (a cold or unchecked
  model is never waited for); `curio search` understands by default
  (`--literal`), the dashboard on Enter and never while you type,
  carrying the plan in its address, and MCP stays literal. searcheval
  gains the planned variants, `-today`, `-plans` replay and filter
  agreement with a query file's oracle. On the operator's copy all
  questions' nDCG@10 rose from 0.655 to 0.771, the operator-tagged ones'
  from 0.342 to 0.388 and the temporal ones' from 0.406 to 0.946, above
  the oracle filters' 0.932, no kind falling more than 0.001; a warm
  understood search took p50 1.3 s and p95 1.7 s with Ollama otherwise
  idle. A model that wasn't measured degrades cheaply and visibly: an
  unfit one is unloaded, plans that keep timing out and a model Ollama
  keeps evicting are held for a while, a question over 512 bytes isn't
  sent, and healthz (`understanding`), `curio doctor` and `curio status`
  say so with the fix. The daemon never pulls the planner's model on its
  own (`curio up` does, with consent), and questions leave the machine
  only for a server the planner role names. Open for the release:
  measuring `curio up`'s three tiers below 64 GB as planners
  (`make planner-check`, then searcheval's planned variant) (decisions.md
  "Understanding the question: a planner role, one structured call,
  grounded filters, a fitness check").
- PR 4, done: summaries written by the LLM, stored, off by default. A
  writing role, `summaries` (`generation.roles.summaries`), writes one
  structured summary per fetched page (`internal/summarize`) while
  `summaries.enabled` is true: its kind, site, author, what it is about,
  the names it holds (grounded in the page), claims and descriptions,
  after a fitness check. It is stored in `document_summaries` (migration
  022), with a keyword list of its own (`document_summaries_fts`,
  `search.summary_weight`, 0 by default), never the chunks and never the
  card. A fed pass of `summarize` jobs on a pool of one writes it under
  the queue's gate, most recently indexed first, resting under `gentle`,
  and yields to searches, plans and labels, pre-empting its own call in
  flight (`jobs.Foreground`). Surfaces: healthz and `/v1/stats`
  `summaries`, the document's `summary`, `curio status`/`doctor`/`docs
  show`, MCP's `get_document`, `curio summarize --outdated|--all`;
  searcheval writes (`-summarize`, resumable, `-documents`), keeps
  (`-summaries-out`) and replays (`-summaries`) them. On a 100-page sample
  of the operator's library `gemma4:26b` wrote every summary, p50 3.6 s a
  page; the operator's full pass is about 5 h. The grid over that pass, by
  the rule written before it ran, found no fused ranking that gained: the
  summary in the card lost the top 10, and the list held it level while
  losing known-item close calls, though it found pages deeper (R@100 up).
  So the defaults keep 2.7's ranking (decisions.md "Summaries: one
  structured call per document, stored for the reranker"), and PR 5
  measures the summaries as the reranker's input.
- PR 5, done: reranking, on by default for gemma4:26b while summaries are
  written. A writing role, `reranker`
  (`generation.roles.reranker`), reorders a search's head
  (`internal/rerank`): each candidate read as its title, what it was saved
  as, its site, its summary and its best passage, neutralized and fitted
  to the model's context by construction; listwise (one call, an order of
  the candidates' numbers under a schema) or pointwise (a call a candidate,
  yes against no from the first token's probabilities, raw for a
  Qwen3-Reranker build), routed by the plan's kind, with blends, a fitness
  check and holds on a gate shared with the planner (`internal/modelgate`).
  Every failure keeps the first ranking with a status; later pages send
  the head's order back (`rerank_order`) and ask no model. Surfaces:
  `POST /v1/search` `rerank`/`rerank_order` and `reranking`, healthz
  `reranking`, `curio search` (`--no-rerank`), `curio status`/`doctor`;
  MCP and `curio eval` stay literal; the dashboard reranks since PR 7.
  searcheval gained reranked variants, `-rerank-with`, and recorded,
  replayable answers. The grid, by the rule written before it ran: listwise
  gemma4:26b at 30 raised the operator's planned all-queries nDCG@10 from
  0.762 to 0.796 reranking the topical kinds alone (0.819 with remembered
  pages too), every kind within its bar, and known-item S@1 from 0.898 to
  0.925, live at 1.2 s p50 and 4.2 s p95; but every planned point misses
  the known items' R@10 of 1.000, which planning alone lowers to 0.984, so
  as written no point passed. The operator amended that bar after the grid
  to what planning keeps, as the S@1 bar already was; by the rule's order
  the topical-only route is the pick, needing the summaries (0.787
  without), so gemma4:26b is listed as measured and `search.rerank` left
  out reranks with it while summaries are written (decisions.md
  "Reranking: a reranker role over the ranking's head, routed by the
  plan's kind").
- PR 6, done: Ask. A fifth writing role, `answers` (`ask.enabled`: left
  out, on only for a model measured as the answer writer, gemma4:26b; true
  with any model, its fitness check guarding it), answers a
  question from the pages its search finds: retrieved exactly as a search
  is (`internal/retrieve`, now shared by `POST /v1/search`), the first
  readable pages read as numbered sources (failed and dead ones listed
  apart, never sources), and an answer streamed citing them as [n], its
  citations checked once written; every ending is a status. Surfaces:
  `POST /v1/ask` (NDJSON events), `curio ask` (terminal-safe, `--json`),
  healthz `asking`, `curio status`/`doctor`. The generator streams
  (`StreamGenerator`), the gate waits out a load and a check
  (`Gate.Await`), model answers decode strictly (`internal/jsonstrict`).
  MCP search takes the caller's own rewrites and names as a plan, asking
  no model, and hits carry their summary's about line. `cmd/askeval`
  records and replays every ask and judges each answer with a model
  other than the writer, and a second judge of another family. On the
  operator's library, by bars written first: citation validity 1.000,
  support 0.990 (0.907 by the second judge), claims cited 0.961, source
  recall 0.800 and abstention 1.000 pass, totals 7.6 s p50 and 9.9 s p95;
  false abstention 0.257 (0.133 outside the library questions), routing
  0.625 and the first token's 6.9 s p50 miss (attempt 2). A second loop
  landed the fixed plans the first had cut: evidence for a claim (passages
  judged, quotes grounded, both sides cited), how the interests changed (a
  table of the saves over time, `GET /v1/interests/timeline`, the model
  describing it), everything about a topic (the hits grouped by interest),
  routed by English word rules and `mode`, and MCP's `saves_over_time`;
  passages chosen by the question's own vector inside each source, the
  budget weighted toward the first two sources, an answer prompt asking
  for the facts, per-stage timings, `ask.rerank`, and a prompt past the
  context refused rather than cut. Attempt 3, pre-registered: every bar
  met by the variant picked (Ask's own rerank off, six sources): validity
  1.000, support 0.989 (0.915 by the second judge), claims cited 0.957,
  recall 0.867, abstention 1.000, false abstention 0.143, routing 0.900,
  first token 3.9 s p50, total 4.8 / 7.7 s; fact coverage 0.305, the two
  judges' mean, from variant A's 0.211 (attempt 2's answers, the fixed
  plans asked live); so `ask.rerank` defaults off and `ask.sources` to 6.
  A fix round after two review loops and an SRE review: an ask that
  panics no longer takes the daemon down with its heartbeat; a plan or
  rerank that timed out behind an answer is held against nothing
  (`modelgate.Traffic`); Ask is on by default only for the measured model
  (the smaller tiers pass the writer's check, unmeasured); at most 4 asks
  in flight; the evidence judgment refuses a prompt past the context, and
  a refused answer prompt is asked again without its last source;
  routing generalized from a blind synthetic dev set (answer 34/34,
  evidence 11 to 20/20, interests 11 to 29/30, list 12 to 23/23); the
  interests answer gives the main shifts briefly, its table's and the
  groups' rendering in `PromptVersion`. Attempt 4, pre-registered, one
  confirmation run: every bar met, validity 1.000, support 0.985 (0.869
  by the second judge), claims cited 0.957, recall 0.867, abstention
  1.000, false abstention 0.057, routing 0.975, first token 4.1 s p50,
  total 5.1 / 8.1 s, fact coverage 0.321. Search ranks as before (50 of
  50, 372 of 372). After it, the routing rules' second half was held to
  the library's saving (made-up everyday questions about money, health,
  children, the home and work had gone to the interests, which answer from
  no page): the fix changed 1 question's route, asked again live, and the
  other 39 were replayed from attempt 4's books: every bar still met,
  false abstention 0.086, routing 0.950, support 0.985 (0.888), claims
  cited 0.963, first token 4.1 s p50, total 5.0 / 8.1 s, fact coverage
  0.317. Still open: "old ideas worth revisiting",
  conversation, and the tiers as answer writers on the questions
  (decisions.md "Ask: a cited, streamed answer over the search path").
- PR 7, done: the dashboard asks and reranks. The search page's switch
  turns the box from Search to Ask, which streams `POST /v1/ask` through
  a first-party script (`static/ask.js`) into a shell beside the results,
  outside their live region: only Enter asks (`?mode=ask` never asks as it
  loads); the pages are named and the citations linked from what the
  events now carry, computed in Go (`name`, `full_name`, `untitled`,
  `cited_at`); and why Ask is off is said in Go's words for the kind. An
  understood search shows its first ranking at once, then a follow-up of
  the page's own swaps the reordered head in, its address replacing the
  page's with the order's IDs (`?order=`), which its pages keep and ask no
  model; the follow-up is rendered only after the page's own request asked
  the planner. The Enter page's time is unchanged (1.08 s p50, 1.38 s p95
  before; 1.08 s and 1.39 s after, the planner dominating), and the
  reordered head arrives 2.86 s p50, 3.04 s p95 after it, for the
  topical questions the reranker reorders (decisions.md "Dashboard: Ask
  mode", "Dashboard: reranking after the instant results"). The
  dashboard's wording of a due rebuild of the interests now says what it
  waits for, as `curio status` does. Three fix rounds after a review
  loop, an SRE review and two fresh verifications: entering Ask aborts
  the search in flight, so a rerank never outlives it or takes the Ask
  address; an unfit or resting reranker is said on Enter's page with no
  follow-up; the reordered head is swapped in without being read out
  again, one status saying it; a browser's prefetch or prerender never
  asks a model; Ask's every failure is worded in Go with the request's
  ID; the follow-up logs how it ended; leaving Ask follows the searches
  that land and puts the results' address back; an answer left for
  Search ends on a note saying so; a page past the reranker's head sends
  no follow-up; and the reordered head keeps the instant page's time,
  focus on a result it moved off the page going to the one now in its
  place.
- PR 8, done: formatted answers. The answer, evidence and interests
  routes' prompts name a Markdown subset in place of "plain sentences"
  (paragraphs, bullet and numbered lists, bold, inline and fenced code;
  no headings, italics, tables, block quotes or links), which the writers
  half used already (14 of 89 writer calls in attempts 4 and 5's books).
  `ask.Format` reads every route's answer in that subset and nothing else
  into blocks, the done event carries them (`blocks`), and the
  dashboard's `answer.js` lays them out once the answer is done, every
  citation linked wherever it stands; `curio ask` keeps the raw text.
  Attempt 6, with the subset in all four prompts, missed claims cited
  (0.837, second judge 0.826, against 0.90), all of it the list route's,
  whose overview listed each group's pages as uncited bullets, so the
  owner kept that route in plain sentences, since the groups beside its
  answer list those pages already. Run so, attempt 7 met every one of
  attempt 5's bars: claims cited 0.932 (0.910), support 0.990 (0.917),
  recall 0.900, false abstention 0.086, routing 0.950, first token 3.2 s
  p50, total 4.3 / 5.8 s (decisions.md "Ask: formatted answers, a
  Markdown subset").
- PR 9, done: one box that searches and answers. The Search | Ask switch
  is gone: Enter shows the results, and above them the answer, which
  starts by itself when the search's words read as a question (R, word
  rules over the text, `ask.AutoScore`, at score 1 or more; `ask.auto`
  chooses `questions`, `always` or `off`) and is a button away otherwise.
  Only the person's own Enter starts one; a reload, back, forward, another
  site's link or a browser's guess offers it at most. The answer reuses the
  search's plan and type, and the rerank follow-up waits for it to end.
  A refusal is one line, a long answer is clamped with Show more, and the
  empty home offers example questions. R agrees with the measurement's
  script on all 1,413 of its inputs; on the operator's library the first
  token came 3.59 s (p50) after Enter for the searches that started by
  themselves, and Enter's page took 1.27 s (decisions.md "Dashboard: one
  box that searches and answers").

  **Where M6 stands.** It delivered the search evaluation and model roles,
  metadata search, real saved dates and filters, chunks embedded with
  their context, understanding the question, summaries, reranking, and
  Ask, on the CLI, the API, MCP and the dashboard. The operator's planned
  all-queries nDCG@10 rose from 0.762 to 0.796 with reranking (2.7's
  planned baseline to the topical-only rerank), and Ask met every bar
  written before its last confirmation run.

  **Against the M6 design's targets.** The design ("Design: curio M6,
  search and ask") set end-of-milestone targets for search on the graded
  queries; beside each, the number decisions.md records for the shipped
  ranking (the reranking grid's pick, the topical kinds listwise with the
  summaries, "Reranking: a reranker role over the ranking's head"):

  - the operator's queries' nDCG@10 ≥ 0.60: 0.475, not met;
  - keyword R@10 ≥ 0.84: 0.864, met;
  - Enter to results within 7 s: 1.18 s p50 and 4.73 s p95 on the grid,
    1.16 to 1.28 s p50 and 4.17 to 4.19 s p95 live, met;
  - the operator's queries' R@10 ≥ 0.70 and all queries' R@10 ≥ 0.80:
    decisions.md records no R@10 of the shipped ranking, whose grid
    scored nDCG@10; the last it records for a planned search, before
    reranking ("Understanding the question", measured on the
    implementation), is 0.266 and 0.664, neither met.

## M7 — Hosted mode

**Goal:** make curio runnable as a service.

- Postgres + pgvector implementations behind existing interfaces
- Authentication (scheme still open) for deployments beyond loopback; the
  local daemon deliberately has none (see decisions.md "Local API: loopback
  only, no token, browsers shut out")
- Multi-tenant deployment configs
- Public API documentation

**Not on the v1 critical path. Listed for completeness.**

**Status: not started.**

## Stretch / later

- Browser history importer (data model already supports it)
- Read-later importers (Pocket, Instapaper, Raindrop)
- Highlight importers (Readwise)
- Web UI: phase 1, the read-only dashboard (Overview, Search, Library,
  Document, Interests; `curio ui`), has shipped, and its pages were
  reorganised since: search is the home and the Overview is Status (see
  decisions.md "Dashboard: search is home, the Overview becomes Status"),
  and the Library lists saves, newest saved first, in its Date saved
  order (decisions.md "Library: a Date saved order lists saves").
  Phase 2, actions, has shipped: a document's refetch (a dead link's
  behind a confirm) and reindex with its jobs' progress, the interests'
  rebuild, the queue's controls, and live refresh of Status, a document's
  jobs and a rebuild (decisions.md "Dashboard: actions through /v1, sent
  by a first-party module"); and the Library's Failures tab, the failed
  and dead documents grouped by cause with a refetch of each group
  (decisions.md "Dashboard: the Failures tab"). The Interests and an
  interest's documents page by number, 24 interests and 50 documents a
  page (decisions.md "Interests page by offset within a run"), and so do
  search results, 10 a page over one ranking of the best 100, their
  passages without markdown and their scores behind Show scores
  (decisions.md "Search pages by offset within a fixed-depth pool").
  Phase 3's interest map has shipped: the Interests' Map, the latest
  rebuild's grouping drawn in the browser in two views, drawn by each
  rebuild (decisions.md "Interest map: two views of each regrouping,
  drawn when it is built" and "Dashboard: the interest map"). Suspect
  pages and HTML export upload remain. See
  `docs/ui.md` and decisions.md "Dashboard: server-rendered pages in the
  daemon (phase 1)".
- Snapshot to WARC for dead-link insurance
- Cross-source signal weighting ("read this thing, bookmarked this thing,
  highlighted this thing → strong interest")
- Interest corrections: move a document to another interest, mark it as
  not belonging, rename an interest, and have later rebuilds keep the
  corrections and learn from them. Not built yet; its prerequisites are
  in place since the clustering rework: IDs that survive a rebuild, their
  lineage, a `user` label source, and `make cluster-report` to measure
  what corrections cost (decisions.md "Interests: corrections that teach
  the grouping (deferred)").
- Insight clustering quality, the ~60% "general-reading" mega-cluster:
  done by the interests rework, two levels of areas holding interests (see
  M4's status and `docs/decisions.md` → "Insight clustering quality").
- Embedding model swap in place: today a home's embedding model and width
  are fixed when it is created, and another model means a new home (`curio
  up --fresh`) and a re-import (see `docs/decisions.md` → "Embedding model
  swap" and "Embedding model and per-home width").
