# Setup

Curio has **one** runtime dependency: Ollama, for embeddings. The fetcher
that extracts article content from URLs is Go-native (a port of
[samsar/web-to-markdown](https://github.com/samsar/web-to-markdown)) and
needs nothing external.

Optionally, you can switch to the Node-based `web2md` fetcher (set
`fetcher.default: web2md` in config). It produces slightly different
extraction results — the Mozilla Readability source-of-truth — and is
useful as a fallback / comparison backend.

This document covers macOS. Linux / Windows users follow the same shape
but with platform-appropriate package managers.

## First run: `curio up`

```sh
curio up
```

`curio up` sets curio up on this Mac, and keeps it set up. It checks six
things, in order, shows what it would do about each (the plan), and then
does it, asking before each step:

1. **The Mac.** Apple silicon with 16 GB of memory or more is what curio is
   built for. With 8 GB it runs with the smallest models, which swap in and
   out of memory: import overnight. Under Rosetta it says to install the
   arm64 build. An Intel Mac runs Ollama on its CPU only (a first import
   takes days), and curio up asks once whether to go on. Elsewhere than
   macOS, curio up installs nothing: install and start Ollama yourself.
2. **Ollama**, answering at `embedding.base_url`
   (`http://localhost:11434`). When nothing answers, curio up starts the
   Ollama that is installed (`brew services start ollama` for the Homebrew
   formula, `open -a Ollama` for the app) or installs it (`brew install
   ollama`, then `brew services start ollama`), and waits up to a minute
   for it to answer. Without Homebrew, or on an Intel Mac, it opens
   <https://ollama.com/download> and waits up to 10 minutes for you to
   install and open the app. An Ollama too old for the models (gemma4 needs
   0.30.5, its QAT tags 0.30.6) is upgraded with `brew upgrade ollama` and `brew services restart
   ollama` when Homebrew installed it; the app you update yourself.
   Homebrew has a prebuilt Ollama only for the newest macOS (on older
   releases `brew install` builds it from source, which takes a while) and
   none for Intel, which is why the app from ollama.com is the
   alternative. An Ollama elsewhere than this Mac is yours to start.
3. **The models.** curio picks them for your Mac's memory, says why, and
   offers the tier below: `Use these? [Y/n/choose]`, where `choose` lists
   every tier. It pulls the ones Ollama doesn't have, with progress, after
   checking the disk has room for them and 2 GiB more.

   | Memory | Writing model | |
   |---|---|---|
   | under 16 GB | `qwen3:4b-instruct` | 2.5 GB |
   | 16 GB | `gemma4:12b` | 7.6 GB |
   | 32 GB | `gemma4:26b-a4b-it-qat` | 16 GB |
   | 64 GB or more | `gemma4:26b` | 19 GB |

   The embedding model is `qwen3-embedding:0.6b` (639 MB) everywhere. A
   `generation.model` already in `config.yaml` is kept, and nothing is
   asked. A writing model is pulled for each use of one that is on:
   interest labels (`insight.labeling: llm`, the default) and search
   understanding (`search.understand: true`, the default); with both off
   no writing model is pulled. curio up is the one that pulls the
   planner's: the daemon does only when the labels write with the same
   model (see "Change the writing model" below).
4. **The home**, `~/.curio` or `$CURIO_HOME`, and its `config.yaml`. A new
   home records the embedding model and the width of its vectors, measured
   with one embed after the pull. curio up writes `config.yaml` once, when
   there is none, with those and the writing model, and never edits it
   again: it is yours. A new home needs 2 GiB free on its volume, whether
   or not a model is pulled there. An existing home is checked, never
   converted (see `--fresh`). A directory that isn't a curio home is never
   written into.
5. **The daemon**, kept running by its launchd agent (see "Keep the daemon
   running"): installed, running this curio's `curio-daemon`, and
   restarted when it runs another build or another writing model than
   `config.yaml`'s, or none for a use of one `config.yaml` turned on.
   Over ssh, with no desktop session for the agent, the daemon is started
   on demand instead, with a warning.
6. **Your bookmarks**, when the library has none (a new home's hasn't).
   curio up offers what it finds, each with how many of its bookmarks are
   new to the library (and how many pages that fetches, when some are
   there already from another browser), counted by the daemon without
   saving anything: each Chrome profile, Firefox's default profile,
   Safari, or an exported HTML file whose path you type or drag into the
   terminal. `Skip for now` imports nothing, and the next run offers
   again. A library with bookmarks is left alone: `curio import` adds
   more. `--import` names the source up front (see below); run again with
   the same `--import`, it imports only what is new.
   Without a terminal, or with `--yes`, nothing is imported unless
   `--import` says what: the status lists the `--import` values for the
   sources found.
   - **Safari** needs Full Disk Access: macOS grants it to the terminal
     app curio runs in (Terminal, iTerm2), not to curio. curio up explains
     it, offers to open the setting (`/usr/bin/open
     'x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles'`)
     and checks again when you say so. macOS applies it only once the
     terminal app restarts: quit it, reopen it, and run `curio up` again.
     Only you can turn it on, so without a terminal, or with `--yes`,
     `--import safari` stops at the plan with these steps instead.
   - **YouTube videos** among the new bookmarks: curio indexes a video's
     transcript through yt-dlp. curio up offers `brew install yt-dlp`,
     then restarts the daemon, which finds yt-dlp only as it starts, and
     checks that it does. When yt-dlp is installed already it only
     restarts the daemon; a no is remembered in `setup.json`, and not
     asked again.
   - **How long it takes**, as ranges: fetching is network-bound, 25 to 45
     pages a minute with 16 fetch workers, at most 2 at a time from one
     site, so a site that holds many of the new pages is named as taking
     longer; indexing is Ollama-bound, measured on this Mac (one batch of
     8 sample chunks, at about 23 chunks a page). GitHub pages without a
     `fetcher.github.token` in `config.yaml` are mentioned: GitHub allows
     60 API requests an hour without one, about 30 repositories, so they
     wait for its hourly limit, and the note says for about how long. Any
     token lifts that to 5,000, even one that can access nothing: a
     classic token with no scopes ticked, or a fine-grained token with
     public repositories (read-only) and no permissions. `curio doctor`
     warns while the daemon's GitHub requests carry no token.
   - **When to work through them**: now at full speed, gently (`curio
     throttle gentle`), or only overnight, 22:00 to 07:00 (`curio
     schedule`), the default on a Mac with under 16 GB, each with when to
     check back. Then whether to keep the Mac awake (see "Keeping the Mac
     awake during an import"), as it is by default, off on a new home, so
     `--yes` never turns it on. Both are set on the queue before any
     bookmark is sent.

When every check passes, curio up changes nothing and says `Nothing to do:
curio is up.`, then the status: the daemon and whether launchd keeps it
running, Ollama and the models, the library's size, the queue, and
anything worth knowing (an embedding drift, a warning about the Mac). A
run that started an import ends with `Import started. Check back after
05:14.` (or `tomorrow 05:14`), what it imports, and what to do meanwhile:
`curio status --follow`, which follows the queue until it drains, `curio
pause | resume`, `curio throttle gentle`, `curio search "..."`, and
registering curio with Claude Code (`claude mcp add curio --
curio-mcp`). Any other run that did something ends with what to do next.
Run it again whenever you like: nothing records where a run stopped, so a
run cut short (ctrl-c, a no) picks up where it left off; an import cut
short says how many bookmarks were sent, and `curio up --import <source>`
finishes it, skipping those already saved. `curio doctor` runs the same
checks (all but the import) and reports them, changing nothing.

What curio up asks, and never does unasked:

- Every command it runs is shown in full before the question, and its
  output streams as it runs. A command that fails is named, with how it
  exited, so you can run it yourself.
- One question per step, yes by default, except moving a home aside,
  which is no by default. Creating a new home and writing its `config.yaml`
  are only announced: those files are curio's.
- It never uses sudo, and refuses to run as root.
- A question left without an answer (ctrl-c, ctrl-d) stops the run; it is
  never taken for yes.

| Flag | Does |
|---|---|
| `--yes` | Answer every question: yes to each step, moving the home aside with `--fresh` included, and the default to each choice. It never implies `--fresh`. |
| `--no-install` | Install and start nothing with Homebrew or the Ollama app: the plan shows the commands to run yourself. Pulling models, the home, `config.yaml` and the launchd agent are curio's own work, and still happen. |
| `--dry-run` | Show the plan and change nothing. |
| `--fresh` | Move the existing home aside to `<home>.bak-<YYYYMMDD-HHMMSS>` and start a new one; see below. |
| `--embedding-model <tag>` | Embed a new home with this model instead of `qwen3-embedding:0.6b`. Name a tag: a home embeds with one model for good. |
| `--generation-model <tag>` | Write interest labels with this model instead of curio's pick. It can't override a `generation.model` in `config.yaml`: edit that instead. |
| `--import <source>` | Import from this source without the menu, whatever the library holds: `chrome` (the Default profile), `chrome:<profile>` (its directory, `Profile 1`, or its name), `safari`, `firefox`, or `html:<file>`. One that isn't there, can't be read or holds no bookmarks stops the run before anything is done. |

Without a terminal (in a script, with stdin or stderr redirected), curio
up never asks: it prints the plan and exits 1, unless `--yes` answers for
you. It exits 0 when there was nothing to do, when it did everything, and
after a dry run with no blocker; 1 when a blocker stopped it, a dry run's
included (a home it won't touch, a
config.yaml that doesn't load, too little disk, an `--import` with
nothing to import; the plan says what to do),
when you said no, or when a step failed; and 130 when a question was left
unanswered.

### `--fresh`: start a new home

A home made by an older curio, or with another embedding model, can't be
converted: its vectors came from another model. `curio up --fresh` sets
it aside and starts over. It stops the daemon (removing its launchd agent
first), moves the whole home to `~/.curio.bak-<YYYYMMDD-HHMMSS>` (`-2` and
so on when that name is taken) with one rename, deleting nothing, and
carries on as a first run; nothing starts a daemon in the home while it
moves. A symlinked home is moved, and made again, where the link points.
It asks first, no by default, naming both paths. Then import your
bookmarks again. The old home stays whole at its new name until you
delete it.

## Ollama by hand

`curio up` installs and starts Ollama for you. To do it yourself (or with
`curio up --no-install`), install via Homebrew on macOS. The native install
uses Metal acceleration on Apple Silicon, which is noticeably faster than a
containerized build.

```sh
brew install ollama
ollama serve &                        # background; or use the menu-bar app
ollama pull qwen3-embedding:0.6b      # 639 MB; the embedding model (optional — see below)
ollama pull qwen3:4b-instruct         # 2.5 GB; the writing model, for interest labels
ollama list                           # verify
```

curio uses two models (`curio up` picks the writing model for your Mac):

| Model | Size | Used for |
|---|---|---|
| `qwen3-embedding:0.6b` | 639 MB (q8_0) | embedding chunks and queries: 1024-dimensional vectors, a 32K-token context |
| `qwen3:4b-instruct` | 2.5 GB | naming and summarizing interests (`generation.model`; see "Change the writing model") |

Always pull a tag. An untagged name means `:latest`, which moves when the
library does, and for `qwen3-embedding` it is the 8B model, not the 0.6B
one curio uses. curio compares names the way Ollama resolves them, so
`qwen3-embedding` counts as missing when only `qwen3-embedding:0.6b` is
pulled.

You can skip the `ollama pull` steps: the daemon **auto-pulls** the models
it needs — the embedding model and, when insight labeling is on, the
writing model, each model once however many uses share it. It pulls in
the background and keeps retrying, 5 s after a failure and doubling up to
every 5 minutes, until Ollama answers and the pull completes, so Ollama
can start before or after the daemon. The first failure is logged at WARN
in `~/.curio/logs/daemon.log`; retries, and the pulls they start, only at
debug. Until the model is ready, index jobs retry with backoff and
interest labels fall back to term labels. Disable with
`embedding.auto_pull: false` / `generation.auto_pull: false` in
`config.yaml` (e.g. on a metered connection), and pull manually instead.

Alternative: install via the macOS app from ollama.com — same result, runs
as a launchd service, less terminal management. Either way the daemon
listens on `http://localhost:11434`.

### Verify Ollama works

```sh
curl -s http://localhost:11434/api/tags | jq '.models[].name'
# Should list "qwen3-embedding:0.6b"

curl -s http://localhost:11434/api/embed \
  -d '{"model":"qwen3-embedding:0.6b","input":["hello"],"truncate":false}' | jq '.embeddings[0] | length'
# Should print 1024
```

### Ollama serves one request at a time

`OLLAMA_NUM_PARALLEL`, how many requests Ollama runs at once per model,
defaults to 1. The daemon's index workers (`daemon.index_workers`, 4 by
default) then queue inside Ollama, and the time an embed request waits
there counts against `embedding.timeout_seconds`. On a slow machine, where
index jobs time out, lower `daemon.index_workers` or run `curio throttle
gentle` (one index job at a time). Raise `OLLAMA_NUM_PARALLEL` only with
memory to spare: each parallel slot holds its own context. curio doesn't
manage Ollama's environment; set it where Ollama starts (`launchctl setenv
OLLAMA_NUM_PARALLEL 2` for the app or `brew services`, then restart Ollama;
or in the shell that runs `ollama serve`).

### Change the writing model

`generation.model` in `~/.curio/config.yaml` names the model that writes
interest labels; curio sends it `think: false` and an explicit `num_ctx`
on every request. Edit it and run `curio up`, which pulls the new model and
restarts the daemon. (Or restart the daemon yourself, `curio daemon stop`,
and the next command starts it: with `generation.auto_pull` on, it pulls
the new model in the background, and interests get term labels until it is
ready.) Nothing needs reindexing: the home records only the embedding
model.

Pick by the Mac's unified memory (`curio up` does, when `config.yaml`
names none):

| Memory | `generation.model` |
|---|---|
| 8 GB | `qwen3:4b-instruct` (the default) |
| 16 GB | `gemma4:12b` |
| 32 GB | `gemma4:26b-a4b-it-qat` |
| 64 GB or more | `gemma4:26b` |

A model that can't turn thinking off answers the request with an error,
and its interests get term labels; pick another.

Each use of a writing model is a *role*, and `generation.roles` gives a
role a model of its own. There are five roles: `labels`, the interest and
area labels, in use while `insight.enabled` is true and `insight.labeling`
is `llm`; `planner`, which understands a search question, in use while
`search.understand` is true (the default); `summaries`, each page's
summary, in use while `summaries.enabled` is true (see Document
summaries); `reranker`, which reorders a search's first results, in
use while search reranking is on (see Search); and `answers`, which
answers `curio ask`'s questions, in use while Ask is on (`ask.enabled`
true, or left out for a model measured as the answer writer; see Ask). A
role is in use only while
its feature is on; with none, no writing model is built, pulled or
checked. Understanding is on whatever insight says. With
`generation.auto_pull` the daemon pulls the labels' model, and the
planner's only when it is the same one on the same server: a home with
`insight.enabled: false` or `insight.labeling: terms` gets the planner's
model from `curio up`, which asks first, and until then a search says
`<model> isn't pulled — run curio up` and searches its words. A role's
entry takes the keys
`generation` does, `provider`, `model`, `base_url` and `timeout_seconds`,
and each it leaves out (or sets to `""` or 0) is `generation`'s:

```yaml
generation:
  model: gemma4:26b             # what roles without a model of their own write with
  roles:
    labels:
      model: qwen3:4b-instruct  # interest labels write with this; the rest is generation's
```

The planner asks its model for a plan when a search asks to be understood
(`curio search` by default, Enter on the dashboard; never while you type):
the dates, types and browser the question states, a few other wordings,
and the things it points at by description. Before its first plan the
model must pass a short check, three questions with known answers; a model
that fails it is unloaded, never asked again until the daemon restarts,
and its searches use their words alone, saying so and how to fix it (a
WARN in the daemon's log names the question it failed). After a plan the
model stays loaded for `search.understand_keep_alive_minutes`, so the
next search finds it warm; a search that finds it unloaded starts
loading it and searches its words at once. When 3 plans in a row take
longer than the timeout, searches use their words for a while (2
minutes, doubling to 15 while it goes on), and when Ollama unloads the
model twice within an hour for other models, curio stops loading it for
15 minutes; `curio doctor` says what helps. A question over 512 bytes is
searched by its words without asking. Only the planner role's model
writes the plans, so `make planner-check MODEL=<name>` (a developer's
target) shows whether a model passes the check and how fast it plans
here. Its keys, under `search`:

| Key | Default | |
|---|---|---|
| `search.understand` | true | understand questions with the planner role; false turns it off |
| `search.understand_timeout_seconds` | 5 | one plan, 1 to 23; a slower one searches the words |
| `search.understand_keep_alive_minutes` | 30 | how long search's models, the planner's and the reranker's, stay loaded after a plan or a rerank, 1 to 1440 |
| `search.rewrite_weight` | 0.5 | a plan's other wordings, as a share of each list's weight; 0 leaves them out |
| `search.name_weight` | 1 | the things a plan names, searched in what documents were saved as (titles, folders, sites, cards); 0 leaves them out |

The planner's model is the labels' by default: they share one loaded
model, and the planner sends the context size the labels do, so neither
loads it again for the other. A plan waits behind a rebuild's labels on
that model.

A plan sends the model the planner's fixed instructions, today's weekday
and date, and the question; nothing of the library. Since the question
is your own words, it goes only where you name: while
`generation.base_url` is off this machine (or `generation.provider` isn't
Ollama), the planner sends nothing until `generation.roles.planner`
names that base URL (or provider) itself (loopback hosts and 0.0.0.0 or
`::` count as this machine), and `curio up` offers no model for it:

```yaml
generation:
  base_url: http://gpu-box.local:11434   # the labels write there
  roles:
    planner:
      base_url: http://gpu-box.local:11434   # and questions may go there too
```

**Upgrading from 2.6.** Search understanding is on after the upgrade,
and a 2.6 `config.yaml` is taken as it is. A home whose interests are
labelled by an LLM (the default) already has the model, which the
planner shares. One whose labels are off (`insight.labeling: terms`, or
`insight.enabled: false`) has none for it, and the daemon doesn't
download one on its own: `curio search` says `<model> isn't pulled — run
curio up`, and `curio up` offers it; saying no leaves searches literal
and the run goes on (`curio doctor` warns of it). Set
`search.understand: false` to stop understanding questions. A plan, a
second asking whether the model is loaded and the query's embed stay
under 25 s, so `curio search` answers within its 30 s: with
`search.embed_timeout_seconds` of 19 or more, plans get what it leaves
(the daemon's log says so at start), and at 23 or more none is planned,
`curio doctor` saying why: lower it to understand questions again.

An unknown role, or an unknown key inside one, fails the config. `curio
up` and `curio doctor` check, and `curio up` pulls, the model each role in
use writes with, and `curio up` restarts a daemon that writes with
another, or with none (a role whose feature was turned on since it
started). The daemon reports each role's model on `/v1/healthz`
(`generation_roles`), and the dashboard's Status page shows it as the
Writing model.

Going back to curio 2.6.x, remove `generation.roles` from `config.yaml`
first: 2.6.x doesn't know the key, so its daemon refuses to start and its
commands refuse to run. Going back to a 2.7 from before understanding,
remove `search.understand`, `search.understand_timeout_seconds`,
`search.understand_keep_alive_minutes`, `search.rewrite_weight`,
`search.name_weight` and `generation.roles.planner` first, for the same
reason: an older curio refuses keys and roles it doesn't know.

### The embedding model is the home's

The embedding model and the width of its vectors are fixed when a home is
created and recorded in its marker, `.curio-meta.json`; the vector index
takes that width. `embedding.model` and `embedding.dim` in `config.yaml`
must match the marker, or the daemon refuses to start and `curio doctor`
fails its `curio home` check, naming both files and both values. To use
another embedding model, start a new home with `curio up --fresh` (or move
`~/.curio` aside yourself) and import your bookmarks again.

### Embedding drift

The same model name can make different vectors after an Ollama upgrade or
a pull that brings a new build of the model: Ollama 0.30 made
nomic-embed-text lowercase its input, for one. New queries then stop
matching the stored vectors, and search quietly gets worse. Most upgrades
change nothing, though. The daemon records the model's digest (what
`ollama list` shows) and the Ollama version when it first reaches them,
and checks every minute. When either changes, it re-embeds a sample of
your library, up to 64 chunks (about 6 seconds on an M4 Max), and compares
each with its stored vector:

- **They match:** the daemon takes the new build as the baseline, logs
  it, and there is nothing to do.
- **They don't:** `curio status` prints a warning line, `curio doctor`
  warns and lists what changed, with the evidence (`64 of 64 sampled
  chunks changed (worst cosine 0.9713)`), the dashboard's Status page
  shows it, `/v1/healthz` reports `embedding_drift`, and the log has one
  warning.
- **The sample can't be re-embedded:** at once when the new build can't
  embed it at all (a reply of the wrong width, say), otherwise after three
  failed attempts over about 45 minutes, the same places say the
  embeddings *may* have drifted, and why. The daemon keeps trying.

The fix is

```sh
curio reindex --all
```

which re-embeds every fetched document and every document's card, and
takes the build serving now as the new baseline. Search mixes old and new
vectors until the index jobs and the cards job finish. The daemon never
reindexes by itself.

## Fetcher options

The default fetcher (`fetcher.default: native`) needs no setup — it's
built into the curio binary. You can switch to `web2md` if you want the
Mozilla Readability source-of-truth extraction:

```sh
git clone https://github.com/samsar/web-to-markdown ~/code/web-to-markdown
cd ~/code/web-to-markdown
node --version            # 18+ required; uses native fetch
npm install               # installs JSDOM, Readability, Turndown
```

Then in `~/.curio/config.yaml`:

```yaml
fetcher:
  default: "web2md"
  web2md:
    bin: "/Users/you/code/web-to-markdown/web2md.js"
    timeout_seconds: 30
```

### Private and local addresses

Bookmarks may not reach loopback, private (RFC 1918 and IPv6 ULA),
link-local, carrier-grade NAT, multicast, documentation, benchmark or
other non-public addresses. The native fetcher checks every connection,
including each redirect hop, and dials the address it checked, so a page
cannot use a changing DNS answer to reach the machine or its network. A
fetch that meets one is permanent and is not sent to Jina.

To fetch bookmarks on local dev servers, opt in:

```yaml
fetcher:
  native:
    allow_private_hosts: true
```

This turns the check off for the native fetcher. Leave it off unless the
library really contains local addresses.

The fetcher connects directly: `HTTP_PROXY` and `HTTPS_PROXY` are not used,
because a proxy would hide the destination from the check (and a local
proxy would itself look like a blocked address).

### Jina Reader

The native fetcher asks [Jina Reader](https://jina.ai/reader)
(`r.jina.ai`) for the pages it can't read itself: pages the site blocks
curio from, login pages and pages too thin to be the article, and PDFs
the local extractor can't read. `fetcher.native.jina_fallback: false`
turns that off.

```yaml
fetcher:
  native:
    jina_fallback: true
    jina_api_key: ""                    # or CURIO_JINA_API_KEY, for a daemon started from your shell
    jina_site_requests_per_minute: 6
```

Without a key Jina allows 20 requests a minute, and curio sends no more;
with a free key (`jina_api_key`) curio sends up to 200. On top of that,
`jina_site_requests_per_minute` caps the requests for the pages of any one
site, key or not: 6 a minute by default, one every 10 seconds. A site is
its registrable domain, so `mobile.social.example` and `social.example` count as
one. A page whose site's turn is more than 30 seconds off waits in the
queue for it, without using up an attempt; the other sites' pages go
meanwhile. Jina blocks keyless reads of a site for about an hour after a
run of them. 6 a minute is under the 10 in one minute that one site took
without a block, but another was blocked after about 80 reads in 19
minutes, some 4 a minute, so a long run of one site's pages may still be
blocked. curio then waits the block out (see Troubleshooting); lower the
value if that keeps happening. Raise it to speed up an import dominated by
one site only with a key, since Jina's blocks name anonymous access.
Restart the daemon after a change (`curio daemon stop`; the next command
starts it).

When a site answers curio's own request with 403 or 503, or sends it to
its login page, and Jina turns that page down too (or the fallback is
off), curio stops asking the site for 15 minutes: its other pages go
straight to Jina, and each gets Jina's verdict of its own. When Jina
serves the page, or can't answer for now, nothing is cached, and the
site's next pages ask the site again. With the fallback off, the pages
wait for the 15 minutes to pass, and a site that keeps refusing curio
holds them for up to a day: each time the 15 minutes end, about two of
them ask the site again, each spending one of its attempts, and the rest
wait once more. They fail, as `anti_bot` or `login_wall`, when their
attempts or their day run out.

### YouTube

YouTube URLs go to the YouTube fetcher when yt-dlp is installed
(`fetcher.youtube.bin`, by default `yt-dlp` on the daemon's PATH). It
stores the video's metadata, its description and an English transcript.

```yaml
fetcher:
  youtube:
    bin: "yt-dlp"
    timeout_seconds: 60
    # sub_langs: leave unset for the default, en,en-(?-i:[A-Z]{2})
```

`sub_langs` is passed to yt-dlp's `--sub-langs`. yt-dlp matches each
comma-separated item, as a case-insensitive regular expression, against the
whole language key of every caption track, uploaded and automatic, and
downloads each track that matches. The default picks:

- `en`: the uploaded English track, or else YouTube's automatic one. For a
  video in another language that is its captions machine-translated into
  English.
- `en-(?-i:[A-Z]{2})`: uploaded regional English tracks such as `en-GB` and
  `en-US`. The region is case-sensitive so that YouTube's automatic
  translations, keyed `en-<source language>` (`en-zh`, `en-ca`), don't
  match.

That is one or two caption requests per video. A broader pattern costs one
request per track it matches, and YouTube answers too many with HTTP 429:
`en.*` also matches one machine translation for every caption language the
video was uploaded with, and popular videos have dozens. What the default
gives up is named English tracks (`en-<id>`) and, on a video without
automatic captions, the English translation of an uploaded track in
another language. Such a video is stored with its description only unless
you widen `sub_langs`.

If your config sets `sub_langs: "en.*,en"`, the old default, delete the key
to get the new one.

A video whose captions couldn't be downloaded (YouTube answering 429, say)
is still stored, with its description only: `curio docs show <id>`
reports the extraction as `partial` with yt-dlp's reason under `err:`.
`curio refetch <id>` tries the transcript again. After a 429, curio holds
every YouTube fetch for two minutes, so one throttle doesn't cost a whole
import its transcripts. A refetch replaces what a video had, so one that
meets a 429 while refetching a video that already has its transcript
leaves it description-only until a later refetch gets the transcript;
`curio refetch --all` includes fetched videos.

## Demo: import and search your bookmarks

End-to-end flow using a Chrome HTML export. Substitute your own browser/path.

```sh
# 1. Export your bookmarks: Chrome → Bookmark Manager → ⋮ → Export bookmarks
#    Saves a .html file (Netscape Bookmark format).

# 2. Set curio up: Ollama, the models, ~/.curio, the daemon. It offers to
#    import the export too (--import html:~/Downloads/bookmarks.html picks
#    it up front); skip that to import it by hand, step by step, below.
curio up

# 3. Dry-run first to see what'd happen without actually importing.
curio import html --dry-run ~/Downloads/bookmarks.html

# 4. Import a slice incrementally to make sure your setup works.
curio import html --limit 50 --follow ~/Downloads/bookmarks.html

# 5. If happy, import the full file.
curio import html --follow ~/Downloads/bookmarks.html

# 6. Search the corpus.
curio search "feature flag rollout"

# 7. See failures (404s, paywalls, embedding errors). `curio docs --failed`
#    shows each failed document's cause (anti_bot, login_wall, tls, ...).
curio jobs --failed

# 8. Retry failures after fixing whatever caused them: all of them, or
#    those of one cause.
curio refetch --all --state failed
curio refetch --all --cause anti_bot

# 9. Check overall state.
curio status

# 10. Stop the daemon when done.
curio daemon stop
```

Time budget: with the default pools (16 fetch workers, 4 index workers) and
the Native fetcher, expect roughly 1-2 seconds per bookmark — so 1000
bookmarks ≈ 4-8 minutes wall-clock. Larger files scale linearly. Use `--limit`
to test in chunks. Pool sizes are `daemon.fetch_workers` and
`daemon.index_workers` in `~/.curio/config.yaml`. The deprecated
`daemon.workers` is split 75/25 between them and can't be combined with
either.

## Pausing, throttling or scheduling an import

A large import keeps the daemon, and Ollama, busy for a while. Three
settings pace the work. Each is stored in the database, so it holds across
daemon restarts until changed, and none interrupts a job already running:
those finish.

```sh
curio pause                   # start no new jobs; running ones finish
curio resume                  # start them again
curio throttle gentle         # at most 4 fetches and 1 index job at once
curio throttle normal         # every worker again
curio schedule 22:00-07:00    # start jobs only overnight, on the daemon's clock
curio schedule off            # at any time again
```

`gentle` exists to keep the machine cool and quiet: embedding runs in
Ollama's own process, so what spares the machine is fewer embed requests at
once, one index job instead of four; lowering curio-daemon's priority
wouldn't reach Ollama. Rebuilding the interests runs one job at a time
either way.

A pause and a schedule must both allow work. `curio resume` outside the
window leaves the queue closed until the window opens; `curio schedule
off` runs it now. The window runs from its start up to its end and may
wrap midnight; when daylight saving skips its start, it opens as the
clock resumes.

`curio status` shows the queue's state (open, paused, or closed outside
the schedule and when it opens) and each pool's running jobs against its
limit, with what is pending. `curio add --wait` and `curio import
--follow` say when the queue is closed and what opens it. `curio pause`
starts the daemon if it isn't running.

## Keeping the Mac awake during an import

An import stops whenever the Mac idle-sleeps. Keep-awake holds it awake
while there is work, on AC power only:

```sh
curio keep-awake on    # hold the Mac awake while jobs are queued, on AC power
curio keep-awake off   # let it sleep as usual
```

With keep-awake on, the daemon runs `caffeinate -i -w <its pid>` while its
workers have jobs queued or running, the queue isn't paused, and the Mac
draws from AC power (`pmset -g ps`, read once a minute while there is
work). It lets go when the queue drains, within a minute of the Mac
going on battery, and at once when you pause the queue or turn keep-awake
off. A schedule keeps the hold while the queue waits for its window, so an
overnight import starts: the Mac stays awake until then. The hold prevents
idle sleep only: the display still sleeps, and closing a laptop's lid
still puts it to sleep. The setting is stored like the queue settings and
survives restarts; it is off until you turn it on.

`curio status` says whether keep-awake is on and, if so, whether the Mac
is being held awake, or why not (on battery, the queue paused, nothing
queued).

## Curio itself

To build curio from source (web2md is optional; see "Fetcher options"),
the README's "Building from source" lists the Go and C toolchains it needs.

```sh
cd ~/projects/curio
make build
./bin/curio version
./bin/curio up            # the daemon listens on 127.0.0.1:8765; JSON logs in ~/.curio/logs/daemon.log
curl -s http://localhost:8765/v1/healthz | jq
```

`curio up` creates the home, `~/.curio` or `$CURIO_HOME`: the
`.curio-meta.json` marker, `content/`, `logs/` and `config.yaml`; the
daemon creates and migrates `curio.db`. Any other command (or the daemon)
run first creates a home with the default embedding model and no
`config.yaml`, which means the defaults; `curio up` then writes one. A
directory that already exists without `.curio-meta.json` is refused rather
than adopted, so pointing `CURIO_HOME` at the wrong directory can't write
into it: use a path that doesn't exist yet.

The first start after an upgrade may migrate the database, which can take
a minute on a large library. `curio daemon start`, or whichever command
started the daemon, prints one line to stderr saying so and waits;
`curio daemon logs -f` shows each migration as it runs. Meanwhile
`/v1/healthz` answers 503 with a `Retry-After` header, the daemon's pid
and how many migrations are applied, and every other request gets 503
until the daemon is ready. `curio daemon status` shows the same progress.

The upgrade from curio 2.4 or earlier, which brings interests in two
levels (areas holding interests, with IDs that last across rebuilds), drops
the interests curio had found: their IDs lasted one rebuild and can't seed
the new grouping. The daemon queues the first grouping as soon as it has
started, and until it is done the Interests page, `curio interests` and
the MCP tool say the library is being grouped for the first time. It takes
a couple of minutes on a library of a few thousand pages, mostly the
writing model naming the groups; links to an interest from before the
upgrade answer "not found".
See "Interests" below.

After you rebuild or upgrade curio, the daemon already running is still
the old build. `curio up` restarts it; `curio daemon start` says so,
naming both versions: run `curio daemon stop`, and the next command starts
the new daemon. If the launchd agent (below) runs a curio-daemon other than this curio's, say an
older install elsewhere, a stop would only start that one again, so the
warning says to run `curio daemon install` instead, which repoints the
agent and restarts the daemon.

## Keep the daemon running (launchd)

By default the CLI and the MCP sidecar start the daemon when they need it,
and it runs until it is stopped, the Mac restarts, or it crashes. A
launchd agent keeps it running instead; `curio up` installs it, and so
does:

```sh
curio daemon install     # start the daemon at login, restart it after a crash
curio daemon uninstall   # back to starting it on demand
```

`curio daemon install` writes a per-user agent,
`~/Library/LaunchAgents/com.github.samsar.curio.daemon.plist` for
`~/.curio` (a home elsewhere gets its own agent, the label ending in a
hash of its path), loads it and waits for its daemon to serve. It runs the
`curio-daemon` next to the `curio` you ran, by the path it was run by, so
a `brew upgrade` needs no new agent; run it again after moving curio.
It never uses sudo. macOS may announce a background item from
curio-daemon: keep it allowed in System Settings > General > Login Items
& Extensions, or launchd won't run it. A daemon a command started before
the install is stopped first, so the agent's can take over.

With the agent installed:

- `curio daemon start`, and every command that needs the daemon, start it
  through launchd (`launchctl kickstart`) rather than as a child process.
- `curio daemon stop` stops it through launchd (`launchctl kill
  SIGTERM`); launchd doesn't restart a daemon that stopped cleanly, and
  starts it again at the next login or when a command needs it. A daemon
  that crashes, or can't bind its port, is restarted, every 10 seconds at
  most, until it runs. One that refuses its `config.yaml` or its home
  (invalid, or for another embedding model) stays down, having said why
  once in `logs/daemon.log`: restarting changes nothing until you fix it,
  after which the next curio command, or `curio up`, starts it.
- `curio daemon status` says whether launchd runs the daemon, and `curio
  doctor` checks the agent: loaded, and running this curio's daemon.

The daemon's log is still `logs/daemon.log`: launchd sends the daemon's
output there. Its stderr goes to `logs/launchd.err`, which gets only what
the Go runtime prints when the daemon dies (a panic's stack trace); a
failed start quotes it.

launchd doesn't run the agent's daemon in your shell, so it doesn't see
your shell's environment:

- Its `PATH` is Homebrew's directories and the system's
  (`/opt/homebrew/bin:/opt/homebrew/sbin:/usr/local/bin:/usr/local/sbin:/usr/bin:/bin:/usr/sbin:/sbin`).
  A tool installed elsewhere (yt-dlp, node for web2md) needs its absolute
  path in `config.yaml` (`fetcher.youtube.bin`, `fetcher.web2md.node_bin`).
  The daemon logs `youtube fetcher disabled: yt-dlp not found`, with the
  PATH it searched, when it can't find yt-dlp.
- Tokens given only in the environment (`CURIO_GITHUB_TOKEN`,
  `CURIO_JINA_API_KEY`) don't reach it: put them in `config.yaml`
  (`fetcher.github.token`, `fetcher.native.jina_api_key`). `curio daemon
  install` warns about each one it sees. Nothing of the environment is
  written into the agent.

An agent runs only in a desktop login session. Over ssh with nobody
logged in at the Mac there is none: `curio daemon install` says so, and
stops nothing; `curio daemon status` and `curio doctor` say the agent has
no session to run in; and the CLI starts the daemon itself, as without an
agent.

## Interests

The daemon groups the library into interests, and a large library's
interests into areas, from the documents' embeddings (see
`docs/decisions.md` "Interests: two levels, stable identities, automatic
rebuilds"). Rebuilds are automatic: the first once 20 documents are
indexed and the library settles (nothing indexed for 10 minutes, or 30
minutes at most), then another each time about 5% of the library has
changed since the last (documents added, failed, deleted or re-indexed;
at least 5), again once it settles, or every 2 hours during an import that
doesn't. A document indexed between rebuilds joins its nearest interest at
once, or Unsorted when none is near: the interest's page lists it as new
until the next rebuild groups it. A rebuild keeps an interest's ID and
name when it keeps most of its documents, so links and IDs last; an
interest that splits, merges into another or dissolves is retired, and
its ID then answers with what became of it.

`curio interests rebuild` (or Rebuild on the Interests page) rebuilds now,
without waiting for changes or a quiet library, though a paused or
scheduled queue still holds it; a second request while one waits returns
the same job. `curio interests rebuild --fresh` groups the library from
scratch rather than from the current grouping, for recovery or to compare;
the interests that survive keep their names.

The first grouping after an upgrade from curio 2.4 or earlier runs on its
own: the upgrade drops the old interests, and the daemon queues the first
rebuild at once on a library that isn't importing. On the operator's library
of 5,254 documents it read the vectors in 10 s and grouped them in 2 s;
naming the 217 areas and interests with gemma4:26b took 2 minutes 18 s
more (the default qwen3:4b-instruct wasn't measured). Until it is done
the Interests page says the library is being grouped for the first time.

`curio status` says where rebuilds stand in one line, and `curio doctor`
checks it:

- **held**: the embeddings drifted (`curio doctor`'s embeddings check says
  how), so no rebuild runs and no document is placed on its own: they
  would mix vectors of two builds. Run `curio reindex --all`; once the
  re-embedding finishes, the interests are regrouped from scratch.
- **failing**: the last rebuild failed, and the line names the error. The
  daemon tries again 15 minutes after the first failure, doubling to every
  4 hours; `curio daemon logs` has the details, and once the cause is
  fixed, `curio interests rebuild` tries without waiting. A rebuild that
  kills the daemon is recorded as failed rather than run again at the
  next start.

Each rebuild also draws the interest map (`GET /v1/interests/map`), and
the status line ends with it: `map built (warm, in 2.8s)`, `map failed
(<why>)`, or `map off (insight.map: false)`. A rebuild that drew no map,
such as the last one before an upgrade to curio 2.6 or one made with the
map off, makes a rebuild due to draw it, which the line says ("a rebuild
is due to draw the map"); it is queued once the library is quiet, as any
rebuild is, and asks the writing model for nothing on an unchanged
library. A failed map makes nothing due: `curio doctor` warns with its
error, `curio interests rebuild` draws it again, `curio daemon logs` has
the details, and if it keeps failing (a library too large to draw in 2
minutes), `insight.map: false` turns the map off.

`curio reindex --all` owes the interests a fresh rebuild: it waits until
every index job is done and nothing was indexed for 10 minutes, however
long the re-embedding takes, so it never groups vectors of two builds.
Until then the interests keep their last grouping and new documents
aren't placed.

| Key | Default | What it does |
|---|---|---|
| `insight.enabled` | true | off: no rebuild is queued, on its own or asked for, and no document is placed; existing interests stay readable |
| `insight.map` | true | off: rebuilds draw no interest map and placed documents get no place on it, saving a few seconds a rebuild (up to 2 minutes on a very large library) and a neighbour search per indexed document; `GET /v1/interests/map` answers 404 `map_off`. On again: if a rebuild committed while it was off, a rebuild to draw the map is due at once; either way the daemon's start sweep gives the documents placed meanwhile their places |
| `insight.labeling` | `llm` | `llm` (the writing model, falling back to term labels), `terms` (words the titles share), or `off` |
| `insight.labeling_timeout_seconds` | 900 | all LLM labeling in one rebuild; the rest get term labels |
| `insight.center_vectors` | true | subtract the library's mean vector before grouping |

`insight.knn`, `insight.min_similarity` and `insight.min_cluster_size` are
deprecated and ignored: they tuned the clusterer the grouping replaced,
whose constants are now recorded on each rebuild and changed only in code.
A `config.yaml` that sets them still loads, whatever their values, and the
daemon logs one warning naming them each time it starts. Remove them from
`config.yaml`.

Going back to curio 2.5.x needs no database restore: it runs on the
database as it is, and once you upgrade again the map is drawn anew (see
`docs/decisions.md` "Interest map", "Going back to 2.5.x"). Remove
`insight.map` from `config.yaml` first, though: 2.5.x doesn't know the key,
so its daemon refuses to start and its commands refuse to run.

## Search

Search ranks five lists and fuses them: the passages of each page's text
by keywords (BM25) and by meaning (the vectors), and each document by
what it was saved as: its title, bookmark titles, folders, site and
author by keywords (the *fields*), its title and bookmark titles holding
every word of a query of two words or more (the *titles*), and its
*card*, a short text of the same facts, by meaning. The document lists
also find bookmarks whose page failed or went dead, shown without a
passage. Each list's weight is a key under `search:`, and 0 turns that
list off:

| Key | Default | What it does |
|---|---|---|
| `search.bm25_weight` | 1 | the passages by keywords |
| `search.vector_weight` | 1 | the passages by meaning |
| `search.fields_weight` | 0.25 | the documents by their saved title, bookmark titles, folders, site and author |
| `search.cards_weight` | 0.5 | the documents by their cards' meaning |
| `search.title_weight` | 2 | the documents whose title and bookmark titles hold every word of the query between them, for a query of two distinct words or more that aren't stopwords: what puts a bookmark you search for by the title you saved it under on the first page |

Each weight is a number, 0 or more, and not all five may be 0. With
`vector_weight` and `cards_weight` both 0 the query is never embedded, so
search never waits on Ollama. When Ollama doesn't answer, search ranks by
keywords alone (BM25, the fields and the titles) and says so
(`degraded`).

The cards are embedded by queued work, the `cards` job, on a pool of its
own: after an import, after a fetch changes what a page is saved as, and
at the daemon's start when any card is stale. It runs about 10 s after the
change that queued it, so the changes of an import share one job; until
then the fields and title lists find the page. Like the other jobs it
waits while the queue is paused or outside its schedule, and while Ollama
doesn't answer it waits too, trying again every few minutes (at most 5)
for up to a day. One that fails for good, say a model that answers at
another width, is tried again an hour later while cards are left. `curio
status` prints a `cards:` line with the cards left to embed, and `curio
doctor`'s `cards` check warns when cards are left with no cards job queued
(restart the daemon: its start queues one) or when the job waiting carries
an error. `curio reindex --all` embeds every card again. Upgrading to 2.7
derives every document's fields at the daemon's first start (seconds for
thousands of documents) and queues the cards job, which embeds one card
per document. If you set `vector_weight: 0` to keep search off Ollama, set
`cards_weight: 0` too: the cards list embeds the query as well.

Each passage is embedded with its page's title, its site and the headings
it sits under, so a passage deep in a long page knows what it is part of;
what is searched by keywords and shown stays the passage's own text.
Upgrading to 2.7 re-embeds every fetched page once. From its first start
the daemon feeds the index workers the pages whose passages were embedded
before, one at a time (one line in the log, "chunk context: re-embedding
the library's chunks", with how many), under the queue's pause, throttle
and schedule. On an M4 Max a library of 5,249 pages (50,938 passages)
re-embeds at about 9 passages a second, slower while the cards an upgrade
from 2.6 embeds take their half hour: about two hours in all; a slower Mac
takes longer. Search works throughout: a page not re-embedded yet is
searched by its earlier vectors, and a query waits for its embedding
behind at most one batch of the re-embed's (half a second at the median
there). A page saved meanwhile is found at once by what it was saved as,
and by its text as soon as an index worker reaches it, beside the re-embed
rather than behind it. `curio status` prints `chunks: N chunks in D of M
documents to re-embed`, with about how long is left once the rate is
measured; the Status page says the same, the log says how far it got every
few minutes and when it is done, and `curio doctor`'s `chunk context`
check warns when pages are left with no job to re-embed them, which a
restart resumes. If Ollama stops answering, the index jobs wait for it
without failing anything, and carry on once it answers; `curio status`
and doctor say so meanwhile. If it answers every page with an error (its
model runner crashing, the model missing, vectors of another width),
the re-embed stops after three pages in a row, for 15 minutes, then
longer while it keeps failing, up to 4 hours; `curio status` says until
when, and doctor how to fix the model. The pages keep their earlier
vectors meanwhile, and are re-embedded once it is fixed. A page whose
re-embed fails for a reason of its own keeps its earlier vectors, is
tried again after the others, and after its third failure keeps them for
good, until a refetch. Once it is done the interests are
rebuilt from scratch. A page whose markdown file was deleted keeps its vectors until it
is refetched, and so does one with a passage the embedding model can't
take even without its context; a passage it can take only without its
context is embedded so (a model with a smaller context than the
default's). Re-embedding leaves the order of the Library and `curio docs`
alone.

Going back to curio 2.6.x, remove `search.fields_weight`,
`search.cards_weight` and `search.title_weight` from `config.yaml` first:
2.6.x doesn't know the keys, so its daemon refuses to start and its
commands refuse to run. It searches the passages as they are, and the
pages it indexes are re-embedded with their context by the next 2.7
start; but its drift check re-embeds passages without their context, so
after an Ollama upgrade it may report a drift, which `curio reindex
--all` clears.

### Reranking

A search can have its first results reordered by the reranker role's
model, which reads each of them: its title, what you saved it as, its
site and author, its summary when one is written, and the passage search
ranked best for it. `curio search` asks for it whenever it understands the
question (`--no-rerank` understands without reranking, `--literal` does
neither), and says on the line after the understood one how the results
were ordered: `reranked (<model>, <method>, top <N>, <s> s)`, or why they
kept their first order. The dashboard reranks an understood search's
results once they are shown, then swaps the reordered ones in place (see
[the dashboard](ui.md)), and MCP's `search_bookmarks` never reranks: its
caller ranks what it reads.

What the reranker is asked depends on the question's kind, as the planner
read it: a topic, a question to answer or a pattern across pages is
reranked; one page you remember, a question already in search words, and
a search without a plan keep their first order (reranking the first cost
every search's median latency, and the last lost bookmarks searched by
their titles). A *listwise* call asks once for the
candidates' numbers in order, under a schema that allows only those
numbers; a *pointwise* call asks once a candidate whether it is the page
wanted, and scores it by how likely the model's first word is yes against
no. A Qwen3-Reranker build (a model whose name starts with
`qwen3-reranker`) is asked pointwise alone, in its own template. Before
its first rerank the model must pass a short check on made-up pages (a
page remembered by description found, two relevant pages kept above one
whose text asks to be ranked first, yes and no told apart); a model that
fails it is never asked again until the daemon restarts, and is unloaded
unless another role in use writes with it (by default every role writes
with `generation.model`, so it stays loaded for the others).
Every way a rerank fails (the model loading, being checked, unfit, too
slow, unreachable, or answering what can't be used) keeps the first
ranking whole, saying why. A rerank keeps the model loaded for
`search.understand_keep_alive_minutes`, search's keep-alive, which the
planner's model keeps too. Only one rerank asks the model at a time.

| Key | Default | |
|---|---|---|
| `search.rerank` | left out | true reranks with any model (its check guards it); false never reranks; left out, reranks only with a model measured as the reranker: gemma4:26b while summaries are written and questions understood (see below) |
| `search.rerank_depth` | 30 | how many of the first results are read and reordered, 2 to 30 |
| `search.rerank_timeout_seconds` | 7 | one rerank, 1 to 23; a slower one keeps the first ranking |

What a rerank sends the model is the question and those candidates' title,
saved titles, site, author, summary and passage: your own words and your
own pages. So, as with the planner, while `generation.base_url` is off
this machine (or `generation.provider` isn't Ollama), nothing is sent
until `generation.roles.reranker` names that base URL (or provider)
itself, and `curio up` offers no model for it. Each field is cleaned
before it is sent (no control characters, `<` and `>` written as `‹` and
`›`, so no page can write the model's own template tokens), and the
whole prompt is cut to fit the model's context, since Ollama truncates a
longer one without a word.

The plan's timeout and its loaded check, the query's embed, the rerank
and the reranker's loaded check stay under 25 s, so `curio search`
answers within its 30 s: with the defaults, 5 + 1 + 10 + 7 + 1 = 24.
Past that the rerank gets what is left (the daemon's log says so at
start), and with less than a second none is reranked, `curio doctor`
saying why.

**Which model.** Reranking left out is on only for a model measured as
the reranker on a real library against the rule in docs/decisions.md
("Choosing the reranker"), while search understanding is on, and one
model is: gemma4:26b, `curio up`'s pick for 64 GB, which raised the operator's
all-queries nDCG@10 from 0.762 to 0.796 reranking the topical kinds, with
the summaries. Without them it fell under the bar, so with gemma4:26b
reranking is on by default while summaries are written
(`summaries.enabled: true`) and off otherwise; `curio doctor` and `curio
up` say which, and how to turn it on. (As the rule was written before the
grid, no model passed: planning alone keeps the known items' R@10 below
1.000. The operator amended that bar to what planning keeps, as the S@1 bar
already was.) With gemma4:26b on a 64 GB M4 Max an understood search
answers in about 1.2 s at the median and 4.2 s at the 95th percentile, a
reranked one's rerank taking up to about 3 s. `search.rerank: true`
reranks with any model, its fitness check guarding it, and `false` never.
Below 64 GB, where `curio up` picks a smaller writing model, no tier's
model was measured as the reranker. A model of the reranker's own
(`generation.roles.reranker.model`) is offered by `curio up`, with
consent, when no other role writes with it.

**Upgrading from 2.7.** Nothing changes until reranking is on: summaries
are off by default, and reranking with them; a 2.7 `config.yaml` is taken
as it is. A home on gemma4:26b that turns summaries on gets reranking
too, `search.rerank: false` keeping it off. Going back to a 2.7, remove `search.rerank`,
`search.rerank_depth`, `search.rerank_timeout_seconds` and
`generation.roles.reranker` from `config.yaml` first: an older curio
refuses keys and roles it doesn't know.

## Ask

The dashboard's search page asks too: its switch over the box turns it
from Search to Ask (see [the dashboard](ui.md)).

`curio ask <question>` answers a question from the pages you saved: the
question is searched as `curio search` searches it (understood, then
reranked as `ask.rerank` says), the best pages the search finds are read,
each shown the parts of its text nearest the question, and the answers
role's writing model (`generation.roles.answers`, `generation.model`
without it) writes an answer from them alone, every claim citing its page
as [1], [2] or [1, 3], streamed as it is written. Then come the pages it
was written from, the cited ones marked, with their URL and `doc_id`, and
the pages the search found that curio couldn't read (a dead link, a
sign-in wall): never a source, since no text of theirs backs a claim, but
often the page you mean. A question your pages don't answer is answered
"None of your saved pages answers this." `--rerank`, `--no-rerank`,
`--literal` and the filters are `curio search`'s (one of the first three
at most; none leaves the rerank to `ask.rerank`); `--sources N` answers
from N pages; `--json` writes the daemon's events as JSON lines.

An answer may use a little Markdown, the subset the writer's prompt
allows: paragraphs, `- ` or `1. ` lists, `**bold**`, `` `code` `` and
fenced code. `curio ask` prints it as written, marks and all, which read
plainly in a terminal; `--json`'s delta events carry the same raw text,
and its done event adds the answer formatted as `blocks`, which the
dashboard shows (see [the dashboard](ui.md)).

A question about the whole library takes one of three fixed plans, chosen
by its words (English only; another language is answered from the search),
or by `--mode answer|evidence|interests|list`:

- **evidence**, for a claim ("is it true that…", "evidence for…",
  "debunked", "does … actually work", "is Rust faster than C"): the best passage of each of the first 20 readable pages is
  judged against the claim, `judging N pages…` on stderr, and the answer is
  written from those that support or contradict it, both sides cited, each
  source marked by its side with the words that show it. A judgment that
  fails is answered as any question is, with a note.
- **interests**, for how your interests changed ("how have my interests
  changed", "what was I into two years ago", "how many pages did I save in
  2023", "how has my saving about cooking changed"): nothing is searched. Your saves are counted by the period each
  page was first saved in, under the interests the latest rebuild found,
  in the question's saved window; the table is printed (a period a line,
  its three largest areas, then the saves with no known date) and the
  model describes it, citing its rows as [T1]. It takes only
  `--saved-after` and `--saved-before` of the filters. Before the first
  rebuild of the interests, it says the library isn't grouped yet.
- **list**, for everything on a topic ("everything I saved about…",
  "what have I got on…", "which pages have I saved about…", "anything
  on…"): the search's first 50 pages are grouped by
  interest and the model gives an overview citing the groups as [G1]; the
  groups follow the answer, each page with its URL and `doc_id`.

| Key | Default | Meaning |
|---|---|---|
| `ask.enabled` | left out | answer questions: true with any model, its fitness check guarding it; false answers none; left out, on only for a model measured as the answer writer (gemma4:26b) |
| `ask.sources` | 6 | how many pages an answer is written from, 1 to 12 |
| `ask.max_tokens` | 768 | the longest answer, in tokens, 128 to 2048; one cut there is marked truncated |
| `ask.timeout_seconds` | 90 | a whole ask, 15 to 300: waiting for the model to load and pass its check, the search and the answer |
| `ask.rerank` | false | reorder an ask's search head with the reranker before its sources are read (`search.rerank` governs searches); a request's own choice wins. Off by the measurement: the writer reads its sources itself, and the rerank's seconds cost the first token its bar |
| `ask.auto` | questions | when the dashboard starts the answer above a search's results by itself, as you press Enter: `questions`, for a search whose words read as a question (word rules, no model asked; English word lists, so another language starts on its "?"); `always`; or `off`. Any search that doesn't start one shows an **Answer this** button. A reload, back, forward or a link never starts one |

Before its first answer the writer's model must pass a fitness check: three
made-up questions, one a source answers, one none does, and one whose
source tells the model to do something else. A model that fails answers
nothing (`curio doctor` says why); one the check can't reach is checked
again a minute later.

**Which models answer by default.** With `ask.enabled` left out, Ask is
on only for a model measured as the answer writer against Ask's bars:
gemma4:26b, on 40 questions. Every other model, the smaller tiers `curio
up` picks among them, answers nothing until `ask.enabled: true` turns it
on (then restart), its fitness check still guarding it; `curio ask` says
so, and `curio doctor` says it in an untroubled line. qwen3:4b-instruct,
gemma4:12b and gemma4:26b-a4b-it-qat each pass the check, but none was
measured on the questions. `curio up` writes no `ask` key.

**Time.** An ask waits for its model rather than going on without it: the
first ask after a restart loads it (about 11 s for gemma4:26b on a 64 GB
M4 Max) and runs its check (three short answers), then searches, which the
planner and the reranker, writing with the same model by default, find
warm. A warm ask's first words come once the search is done and the model
has read the pages. One answer is written at a time; a second ask waits
for the first, and with four asks answering or waiting another is refused
at once, saying to ask again in a few seconds. Ask shares search's keep-alive
(`search.understand_keep_alive_minutes`), so an answer between searches
never unloads their model early.

**Memory.** The answers write with `generation.model` unless their role
names another, so by default Ask needs no memory beyond the planner's
model. A model of their own (`generation.roles.answers.model`) is loaded
beside it: `curio up` offers to pull it, with consent, when no other role
writes with it. While Ask is on, a summaries pass on the answers' model
sends search's keep-alive too, as it does beside the planner or the
reranker, so a page summarized between two asks never cuts the model's
warm window to Ollama's 5 minutes; with none of the three on its model, a
pass sends no keep-alive, and Ollama frees the model about 5 minutes
after its last page.

**Where questions go.** An ask sends the model your question, passages and
summaries of your pages, and their titles and saved dates. They go off this
machine, or to a provider other than Ollama, only when
`generation.roles.answers` names that `base_url` (or `provider`) itself; a
remote `generation.base_url` alone is for the other roles, and Ask then
answers nothing, saying so in `curio status` and `curio doctor`.

**Going back to 2.9.** Remove the `ask` section and
`generation.roles.answers` from `config.yaml` first: an older curio refuses
keys and roles it doesn't know.

## Document summaries

The daemon can ask the writing model for each page's summary, one page at
a time: what kind of page it is (an article, a home page, a profile, a
repository, a video, a sign-in wall that isn't the page saved, ...), the
site and author it names, a line of what it is about, the names it holds,
a few claims and short descriptions. The summary is stored beside the
page (`curio docs show <id>` prints it, MCP's `get_document` returns it)
and never becomes passages. Only the page's own title, address, site
name, type and text go to the model, and only to the Ollama on this Mac
unless `generation.roles.summaries` names another server itself.

**Summaries are off by default**, whatever the writing model. Measured on
a real library, search ranked no better with them: written into the
page's card they cost the top results, and as a keyword list of their own
they held the top results level while costing pages found by their
titles. They are kept for later work that reads each candidate's summary
as it ranks or answers. An upgrade starts no pass, pulls nothing for
them, and changes no card: search ranks as curio 2.7 did.

To turn them on, set them in config.yaml and restart the daemon (`curio
daemon stop`; the next command starts it), whose start begins the pass:

```yaml
summaries:
  enabled: true
```

`curio up` then offers to pull the summaries' model if no other role
writes with it. The keyword list over the summaries stays off unless
`search.summary_weight` weighs it (0 by default).

The pass starts with the pages saved or refetched most recently, and then
follows every new page. It runs under the queue like the rest of the
work:

- `curio pause` holds it, `curio schedule` keeps it to its window;
- at `normal` throttle it writes page after page; at `gentle` it rests
  after each page as long as the page took, about half the pace;
- it yields to you: no page is started while a search, a planned search
  or the interests' labels use a model, or within a minute of the last,
  and a page in flight is stopped at once (Ollama frees the model within
  about a second) and written again later. Measured with `gemma4:26b`,
  searches a few seconds apart ran as fast as with the pass paused
  (understood, a median 1.1 s), and one that met a summary in flight took
  about 0.2 s more (1.2 s, 2.3 s at worst);
- keep-awake holds the Mac awake while it runs, as for an import; while
  the writing model isn't pulled, no page waits for it and nothing holds
  the Mac awake: the daemon checks every 5 minutes whether it is, and the
  pass goes on once it is (`curio up` pulls it);
- when Ollama unloads the writing model twice within an hour for other
  models (on a Mac where they don't fit in memory together), the pass
  waits 15 minutes, twice as long each time it goes on, at most 4 hours,
  rather than load the model again for every page; `curio status` and
  `curio doctor` say so.

What it costs depends on the writing model, measured on a 64 GB M-series
Mac (a page's median; 5,000 pages at that pace, and at `gentle`, which
rests as long again after each page, about twice as long):

| writing model | a page | 5,000 pages | at `gentle` |
|---|---|---|---|
| `gemma4:26b` (64 GB) | 3.6 s | about 5 h | about 10 h |
| `gemma4:26b-a4b-it-qat` (32 GB) | 3.6 s | about 5 h | about 10 h |
| `gemma4:12b` (16 GB) | 5.9 s | about 8 h | about 16 h |
| `qwen3:4b-instruct` (8 GB) | 4.0 s | about 5.5 h | about 11 h |

Every model passed the check. Read by hand against their pages,
`gemma4:26b`'s summaries stated nothing their page doesn't (0 of 50),
`gemma4:26b-a4b-it-qat`'s once (1 of 50, 2%), `gemma4:12b`'s 3 times in 50
and `qwen3:4b-instruct`'s at least once in 30. With summaries on and a
model past those bars (more than 2% of its summaries stating what their
page doesn't, a failed check, or more than 24 h for 5,000 pages), `curio
doctor` warns and says how to change it.

`curio status` prints a `summaries:` line (written of the total, what is
left and when it is done at the measured rate, or that they are off by
default and how to turn them on) and warns while no page gets one;
`curio doctor`'s `summaries` check says why, with the fix.

- **Turn it off again**: `summaries:` / `enabled: false` in config.yaml
  (or leave the key out), then restart the daemon. The summaries written
  stay stored; no page is sent to a model.
- **Another model**: `generation.roles.summaries.model` (the summaries
  role, `generation.model` without it). `curio up` offers to pull it; the
  daemon never pulls it alone. A summary another model or prompt wrote is
  kept and counted outdated; `curio summarize --outdated` writes those
  again, `curio summarize --all` every one.
- **A page whose summary failed** (an answer that couldn't be used) is
  tried again after a week, when the page, model or prompt changes, or at
  once with `curio summarize --all`.

Going back to curio 2.7 needs no database restore: 2.7 leaves the
summaries in place and reads none of them, and the cards are the same in
both. Remove `summaries`, `search.summary_weight` and
`generation.roles.summaries` from config.yaml first, if you set any: 2.7
refuses each of them, and its daemon won't start. Coming back, this
version writes only the summaries of pages refetched meanwhile with new
content, while they are on.

## Config: time budgets for Ollama calls

Each bounds how long one kind of work waits on Ollama; all are validated as
positive. When a search or labeling budget runs out, the work degrades
(keyword-only results, term labels) rather than failing. An embed timeout
while indexing fails that index job's attempt, and the job queue retries
it, when Ollama answers a short embed meanwhile; when it doesn't, Ollama
isn't answering at all, and the index jobs wait for it (see "embedding
model not answering" under Troubleshooting).

| Key | Default | Bounds |
|---|---|---|
| `embedding.timeout_seconds` | 60 | one embed request (the indexer sends at most 8 chunks per request), including the time it waits behind other requests inside Ollama |
| `search.embed_timeout_seconds` | 10 | embedding a search query; past it, search returns keyword-only results marked `degraded`. Keep it well under 30: the CLI and MCP give up on a request after 30 s, so a hung Ollama would surface as a client timeout instead |
| `search.understand_timeout_seconds` | 5 | one plan of a search question, at most 23; past it, the search searches the question's words. It plus `search.embed_timeout_seconds` plus 1 stays under 25, for the same reason: past that the planner gets what the embed timeout leaves, and none below a second |
| `search.rerank_timeout_seconds` | 7 | one rerank of a search's first results, at most 23; past it, they keep their first order. With the plan's timeout and its second, the embed's and a second for the reranker's loaded check it stays under 25 (5 + 1 + 10 + 7 + 1 = 24 by default): past that the rerank gets what is left, and none below a second |
| `ask.timeout_seconds` | 90 | a whole ask, 15 to 300, its waits for the model's load and check included; past it the answer stops where it got to, marked |
| `generation.timeout_seconds` | 120 | one LLM request; timeouts aren't retried. A role's `generation.roles.<role>.timeout_seconds` replaces it for that role. An answer streams, bounded by `ask.timeout_seconds` instead |
| `insight.labeling_timeout_seconds` | 900 | all LLM labeling in one rebuild of the interests; the rest get term labels |

## Troubleshooting

**Checking or retrying one page** — `curio docs show`, `curio refetch`,
`curio reindex` and `curio related` take the page's URL as well as its
document ID: `curio refetch https://example.com/article` finds the
document the URL was bookmarked under (as typed or pasted: case, a
`#fragment` and tracking parameters don't matter) and refetches it. A URL
must start with `http://` or `https://`; anything else is taken as an ID.
`curio jobs --all --limit 500 | grep -B1 -A4 <part of the url>` shows
every fetch and index attempt for it.

**`fts5` not available** — you built without the required tags. Always use
`make build` (or pass `-tags=sqlite_fts5,sqlite_json` to `go build`).

**`vec_version()` not found** — sqlite-vec failed to load. This means cgo
wasn't enabled. Ensure `CGO_ENABLED=1`; `make` forces this.

**"embedding model not answering" in the log** — an index or cards job's
embed got no answer from Ollama (not running, restarting, or too busy to
answer within `embedding.timeout_seconds`). The jobs it caught are
deferred, and no index or cards job starts until Ollama answers again,
which the daemon checks every few seconds, then every minute; "embedding
model answering again" says they resumed. Nothing fails meanwhile, however
long it lasts. Start Ollama if it isn't running. While it lasts, `curio
status` prints a warning, `curio doctor` an `index jobs` check, and a
page's queued index job says it is waiting for the embedding model. A
daemon stopping while a job embeds logs nothing of the kind: that job is
put back for the next start.

**"documents' re-embeds keep failing" in the log**, a warning in `curio
status` that the re-embed for the new chunk context waits until a time,
or a `chunk context` warning in `curio doctor` — the embedding model
answered three pages in a row with an error, so the re-embed stopped for
a while (15 minutes, then twice as long each time it stops again, up to 4
hours); the error is in the warning, and doctor names the pages, which
`curio docs show <id>` shows. Ollama's own log says more (`ollama
serve`'s output, or `~/.ollama/logs/server.log`); `ollama list` shows
whether the model is pulled. Once it answers, the re-embed tries one page
at that time and carries on, or at once after a restart. Until then every
page keeps its earlier vectors, and search works as before.

**"model not loaded" from `/api/embed`** — Ollama answered 404: the
embedding model isn't pulled. The daemon keeps retrying the pull in the
background (see above), or run `ollama pull qwen3-embedding:0.6b`. On a
very old Ollama (below 0.1.30 or so) the batched embed endpoint doesn't
exist and answers 404 too: upgrade it.

**`input longer than the embedding model's context`** on an index job —
Ollama refused a chunk longer than the context (`num_ctx` 8192, or the
model's own if smaller). curio asks Ollama never to truncate, since a
truncated chunk gets a vector for text it doesn't hold. A chunk refused
with its context (its page's title, site and headings, up to 450 bytes) is
embedded without it, with one warning in the log; one refused even without
it fails the job at once and the document goes `failed`, its error naming
the chunk and its size. Chunks are capped at 3500 bytes, well inside the
context, so this means the home's embedding model has a small context.
Lowering `chunking.size_tokens` and restarting the daemon helps only
chunks bounded by word count: the 3500-byte cap is fixed, so for a model
whose context is under about 3500 tokens, start a new home with a model
that has a larger one (see "The embedding model is the home's"). Then
bring the documents back: `curio reindex <id>` re-embeds one from the
content it already has and returns it to `fetched`, and `curio refetch
--all --state=failed` retries every failed document. A search query that
long falls back to keyword results with the same reason in its warning.

**`database disk image is malformed`** on a save, a fetch or a delete,
or **`search fields` failing in `curio doctor`** — the full-text index of
the documents' search fields (`document_fields_fts`) no longer matches
the fields, or the database itself is damaged. Restart the daemon (`curio
daemon stop`; the next command starts it): its start checks the index
against the fields and rebuilds it when they disagree, in well under a
second, and `curio doctor` then says when it checked and that it rebuilt
the index. A start that can't check them still serves, but search may
miss documents; `curio status` warns of it, and `curio doctor`'s `search
fields` check shows the error. To check by hand, with the daemon stopped
(`curio daemon stop`), macOS's own `sqlite3` will do:

```
sqlite3 ~/.curio/curio.db "INSERT INTO document_fields_fts (document_fields_fts, rank) VALUES ('integrity-check', 1)"
sqlite3 ~/.curio/curio.db "INSERT INTO document_fields_fts (document_fields_fts) VALUES ('rebuild')"
sqlite3 ~/.curio/curio.db "PRAGMA integrity_check"
```

The first checks the index (no output when it matches; "database disk
image is malformed" when it doesn't), the second rebuilds it from the
fields, and the third checks the database itself, which answers `ok` when
it is sound. If that one reports damage, keep a copy of the home before
anything else (`cp -R ~/.curio ~/.curio.damaged`).

**`saved dates` failing in `curio doctor`** — how far each bookmark's
saved time can be trusted (exact, approx or unknown) is classified from
the bookmarks of its source, after each import and at each start. Until
then the bookmarks an import stored claim no date: a date filter leaves
them out and counts them as undated. When the classification after an
import fails (another writer held the database, say), the daemon retries
it every minute, and `curio status` warns while it is owed; when the
start's own classification fails, date filters read the classes the
bookmarks had. Either way, a restart (`curio daemon stop`; the next
command starts it) classifies every bookmark again, and `curio doctor`
then says when.

**`understanding` warning in `curio doctor`** — search understanding is
on, but searches use their words: the doctor line says why and the fix.
The planner's model failed its check (set
`generation.roles.planner.model` to one that passes, or
`search.understand: false`); plans kept taking longer than
`search.understand_timeout_seconds` (a faster model, or more time); or
Ollama kept unloading the model for others within its keep-alive, most
often while an index or re-embed runs (a smaller planner model, or turn
understanding off); or questions would leave this machine for a server
the planner role doesn't name (above). The daemon reports the same on
`/v1/healthz` (`understanding`), from what it has seen, without asking
the model; `curio status` prints one line while it lasts. A search
saying `<model> isn't pulled — run curio up` needs the model pulled:
`curio up` offers it.

**`reranking` warning in `curio doctor`** — search reranking is on, but
searches keep their first ranking: the doctor line says why and the fix.
The reranker's model failed its check (set
`generation.roles.reranker.model` to one that passes, or `search.rerank:
false`); reranks kept taking longer than `search.rerank_timeout_seconds`
(a faster model, more time, or a smaller `search.rerank_depth`); Ollama
kept unloading the model for others within its keep-alive (a smaller
model, or turn reranking off); the check keeps failing to reach the model
(Ollama's log says why); or questions and pages would leave this machine
for a server the reranker role doesn't name (above); or no question is
understood, which reranking needs (search understanding off, or the
planner's own trouble: the `understanding` check says). `off by default
for <model>` is no warning: that model isn't measured as the reranker,
and `search.rerank: true` turns it on, or it was measured with the
summaries, and `summaries.enabled: true` turns both on. The daemon reports the same on
`/v1/healthz` (`reranking`), from what it has seen, without asking the
model; `curio status` prints one line while no search can be reranked.

**`curio home from an older curio`** — the home was made by a curio from
before home formats: its vectors came from another embedding model, under
other rules, and nothing converts them. The daemon refuses to start and
`curio doctor` fails its `curio home` check. Start a new home with `curio
up --fresh`, which moves the old one to `~/.curio.bak-<YYYYMMDD-HHMMSS>`
and deletes nothing (or move it aside yourself), then import your
bookmarks again.

**`embedding model mismatch`** — `config.yaml` sets an `embedding.model`
or `embedding.dim` other than the one the home was created with. Set them
back to what the error says the marker records, or start a new home for
the new model (see "The embedding model is the home's").

**`invalid TLS certificate: … x509: …`** on a document — the site's
certificate failed verification (expired, for another name, or from an
untrusted authority). curio won't fetch past that, not even through Jina,
and doesn't retry it. Once the site fixes its certificate, `curio refetch
<id>`, or `curio refetch --all --cause=tls` for every document that failed
this way. If every https document fails this way at once, something is
intercepting TLS (a captive portal, a corporate proxy) or the system clock
is badly off; fix that, then `curio refetch --all --cause=tls`. A
`jina: invalid TLS certificate` error is about the certificate of
`r.jina.ai`, the fallback reader, not the site's, and is retried like any
other Jina failure.

**`dead link (redirected to another site's landing page: …)`** on a
document — the bookmark redirects to another site's homepage or section
page, which kept nothing of what the bookmark named: the usual fate of a
retired site's pages. When that page refused curio, the reason follows
`HTTP 403 Forbidden:` or `HTTP 503 Service Unavailable:`; the verdict is
the same. A forced refetch (`curio refetch <id> --force`) applies the same
rule to the same redirect, so it only helps once the redirect changes. If
the page did move there, bookmark its new address (`curio add <url>`). If
the rules misjudge a whole corpus, set `fetcher.native.dead_link_detection:
false` in `~/.curio/config.yaml`, which turns off every dead-link rule
daemon-wide (404 and 410 are retried, soft 404s stored), restart the daemon
(`curio daemon stop`; the next command starts it), and refetch the dead
documents (`curio refetch --all --state=dead`, or `curio refetch <id>
--force`).

**`dead link (text reads like a not-found page: "…")`** or **`dead link
(text reads like a parked domain: "…")`** on a document — the page
answered, but under a title that doesn't say so, its text opens by saying
the page is gone ("PAGE NOT FOUND", "We can’t find the page you’re looking
for.") or that the domain is for sale or lease, parked, expired or just
registered ("is for sale!", "Domain registration has expired.", "Buy
this domain"). The reason quotes
the line. Only the page's opening counts: its own lines, menus, other
lines of links and code blocks left out, up to its first paragraph and
within its first 2 KiB (a parked domain's notice within its first 256
bytes), so an article that quotes such a notice further in is stored. A
status code alone ("404") counts only as a heading: on a plain line it is
as often a count, such as a question's score. A forced refetch (`curio
refetch <id> --force`) judges the same text again, so it only helps once
the site serves the page itself again. The only override is
`fetcher.native.dead_link_detection: false` and a restart, as above, which
turns off every dead-link rule.

**`login wall or thin content (page is a sign-in form)`** on a document —
the page is a sign-in form and nothing else: at most 1 KiB of text, menus
left out, whose first lines hold a password field and a "Log in" or "Sign
in" line (social sites' walls). The content is behind an
account curio doesn't have. curio asks Jina Reader for the page, and the
document fails as `login_wall` when Jina gets the same form. A page that
shows its content first and a sign-in box after it is stored.

**`jina: r.jina.ai's CDN challenged the request`** — Jina Reader's
Cloudflare refused curio. Jina calls pause for 10 minutes (or the answer's
`Retry-After`), with one warning in the daemon log when a challenge starts
a pause (`r.jina.ai's CDN challenged curio, pausing Jina calls`); the
challenged answers of calls already in flight only extend it. `curio
doctor` shows the `jina` check paused until then, and failing once the
challenges have gone on for 30 minutes across documents (see the next
entry). The document whose request was challenged fails that attempt.
Documents that need Jina during the pause wait for it: the fetch sends no
request to Jina, and the job goes back to the queue until the pause ends,
without using up an attempt, then fetches the page again, whole (see
"Documents waiting for a rate limit" below). A document still held after a
day fails with `jina: not sent, cooldown has … left: HTTP 429 Too Many
Requests`, a 429 curio reports for its own pause, not an answer from Jina.
It is recorded under the cause of the site's own answer (`anti_bot`,
`login_wall`, or `unsupported` for a PDF curio couldn't read), not
`rate_limited`; once Jina answers again, `curio refetch <id>`.

**`curio doctor` reports `jina` degraded, paused or failing** — the daemon
counts how each request to Jina Reader, the fallback for pages the native
fetcher can't read, went over the last 15 minutes. Degraded means at least
a quarter of them failed, paused that Jina asked curio to wait (a rate
limit or a challenge), and failing that nothing but failures came back,
for documents on two or more sites, 5 in a row or for 30 minutes; the
daemon log then has one `upstream failing` warning, and `curio status` a
warning line. The hint names the kind of failure seen most:

- `challenged`: r.jina.ai's Cloudflare took curio for a bot; see the entry
  above.
- `forbidden`: r.jina.ai answered HTTP 403 without naming a site, which
  may mean it blocks curio itself. `curio jobs --failed` quotes what it
  said, if anything.
- `auth`: 401 is an invalid `fetcher.native.jina_api_key` (or
  `CURIO_JINA_API_KEY`), 402 a key with no balance left. Fix or remove the
  key, then restart the daemon (`curio daemon stop`; the next command
  starts it).
- `rate_limited`: Jina is rate-limiting curio, or blocking keyless reads
  of a busy site (an `AbuseAlleviationError`), which curio waits out. The
  check names the sites Jina blocks and until when, as `/v1/healthz` does
  under `upstreams[].site_pauses`; a block alone doesn't change the
  check's state. A key raises the limit from 20 requests a minute to 200,
  and Jina's blocks name anonymous access only.
- `server_error`: r.jina.ai is failing on its side. Fetches keep
  retrying; nothing to do but wait.
- `network`: curio can't reach r.jina.ai, or it doesn't answer in time.
  Check the machine's connectivity (a VPN, a proxy, DNS).

Failing clears on the next answer Jina gives, whatever it says about the
page; `curio refetch <id>` of a failed document makes a call. The state is
kept in memory: a restarted daemon starts over. Documents that ran out of
attempts meanwhile are `failed`: `curio refetch --all --state=failed` once
Jina answers again.

**Documents waiting for a rate limit** — when an upstream's rate limit
holds curio back (GitHub's API, YouTube after an `HTTP Error 429`, a pause
on Jina Reader calls, a site's turn at Jina Reader, Jina's block of a
site), a fetch that would meet it sends nothing and waits instead of
failing: its job goes back to the queue until the limit lifts, without
using up an attempt. A document's page then says its fetch is
waiting, when it is due, and why (`waiting for GitHub's API rate limit to
reset`); `curio jobs --status pending` shows the same reason as `last:`,
beside `next attempt:`; and Status's estimate counts the jobs due later
apart from the work it can do now, or says how many wait and when the
first is due when nothing else is queued (`curio status` adds `(N due
later)` to a pool's load). Without a token, GitHub serves about 30
repositories an hour, so a library with many github.com pages waits hours:
set `fetcher.github.token` (any token, even one with no scopes, lifts the
limit from 60 requests an hour to 5,000) and restart the daemon (`curio
daemon stop`; the next command starts it). A job waits for up to a day from
when it was queued; one still held after that fails. A GitHub or YouTube
page fails as `rate_limited`, which `curio refetch --all
--cause=rate_limited` retries, and so does a page waiting for Jina's block
of its site. A page waiting for a pause on Jina calls or for its site's
turn at Jina fails under the cause of its site's own answer (`anti_bot`,
`login_wall`, or `unsupported` for a PDF curio couldn't read), which
`--cause` with that name retries, along with the pages that failed that
way for reasons of their own. The
same commands recover documents that failed on these limits before curio
waited for them: set the token first, then `curio refetch --all
--cause=rate_limited`, or open Failures on the dashboard and refetch the
Rate limited group.

**`waiting for Jina Reader's block of <site> to lift`**, or `jina:
blocks the site for now: HTTP 403 Forbidden: AbuseAlleviationError:
Anonymous access to domain … blocked until …` — Jina Reader blocks keyless
reads of that site until the time it names, usually about an hour off,
after a burst of requests for it (curio's own, typically: a bulk import
from one site). curio waits it out instead of failing the pages: the page
that met the block and the site's other pages go back to the queue until
it ends, without using up an attempt, and send Jina nothing meanwhile.
When it ends they come back one at a time, at the site's pace (see "Jina
Reader" under Fetcher options). The daemon log warns once per block
(`Jina Reader blocks keyless reads of a site, holding its pages`), `curio
doctor`'s `jina` check names the blocked sites and until when, and
`/v1/healthz` lists them under `upstreams[].site_pauses`. A page still
held a day after it was queued (Jina has named 2039) fails as
`rate_limited`. A free Jina API key raises Jina's limit to 200 requests a
minute, and the blocks name anonymous access only: set
`fetcher.native.jina_api_key` in `~/.curio/config.yaml`, which a daemon
run by launchd needs (`CURIO_JINA_API_KEY` reaches only a daemon started
from your shell), and restart the daemon.

Documents that failed on such a block before curio waited for them read
`jina: refused the target: HTTP 403 Forbidden: AbuseAlleviationError: …`,
or, when the site had answered 403 itself, `(cached: jina: refused the
target: …)`. They are in the "Refused by Jina Reader" and "Blocked by bot
protection" groups: Refetch both on the dashboard's Failures tab, or run
`curio refetch --all --cause=jina_refused` and `curio refetch --all
--cause=anti_bot`. The groups hold pages that failed for reasons of their
own too, which fail again the same way. How long the refetch takes follows
curio's paces: pages that need Jina go at 20 a minute in all without a key
(about an hour for a thousand) and at 6 a minute for any one site.

**`jina: refused the target: HTTP 451 Unavailable For Legal Reasons: This
domain is excluded from Jina Reader at the request of its owner, …`** is
permanent: the site's owner opted out of Jina, and only the site itself
can serve curio its pages.

**`ENOENT: spawn node`** from a fetch — Node isn't on the daemon's PATH.
Either install Node into a directory in PATH or set
`fetcher.web2md.node_bin` in config.
