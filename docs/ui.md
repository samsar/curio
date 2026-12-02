# The dashboard

curio's dashboard shows your library in a browser: search, your documents
with their text, your interests, and what the daemon is doing. It opens on
search. The daemon serves it on its own address, for this Mac only.

```sh
curio ui            # open it in your browser (starts the daemon if needed)
curio ui --print    # print its address instead: http://127.0.0.1:8765/ui/
```

While the daemon is starting (applying a database migration after an
upgrade, say), the page shows its progress and turns into the dashboard
once the daemon is ready.

`curio status` shows the address too. Besides showing what curio knows,
the dashboard does what these commands do:

| On the page | What it does | The command |
|---|---|---|
| a document's **Refetch** | fetches the page again | `curio refetch <id>` |
| a dead link's **Refetch anyway…**, after you confirm | fetches it though it was found gone | `curio refetch --force <id>` |
| a document's **Reindex** (once it has text) | re-chunks and re-embeds its text | `curio reindex <id>` |
| a group's **Refetch N** on Failures (over 50 documents, after you confirm) | fetches again every document that failed for that cause | `curio refetch --all --cause <cause>` |
| dead links' **Refetch N anyway…** on Failures, after you confirm | fetches every dead link again | `curio refetch --all --state dead --cause dead_link` |
| **Rebuild…** on Interests, after you confirm | rebuilds the interests now, rather than when the daemon would on its own; a second click while one waits queues nothing more | `curio interests rebuild` |
| **Pause** / **Resume** on Status | stops starting jobs, or starts them again | `curio pause`, `curio resume` |
| **Throttle** on Status | runs fewer jobs at once (gentle), or all (normal) | `curio throttle gentle\|normal` |
| **Keep awake** on Status | keeps the Mac from idle sleep while jobs run on AC power | `curio keep-awake on\|off` |
| **Schedule** on Status | starts jobs only between two times, or at any hour (Turn off) | `curio schedule HH:MM-HH:MM\|off` |

Each says what came of it next to it (on Failures, over the groups,
since a group that was refetched goes): done, or the daemon's reason for
refusing it. One change runs at a time. A change that queues a lot of
work asks first, in a small dialog that says what it does: a refetch of
dead links or of a group of more than 50 documents (how long it takes,
that pages a site blocks or keeps behind a login go through Jina Reader,
which reads only a few a minute, and that Status shows how far it has
got), and Rebuild (what a rebuild does, and that the interests you know
keep their names). The controls need JavaScript; without it the pages
show the commands instead, and Status the queue's settings.

Press **/** on any page to jump to its search box (the home's, or the
header's on a wide window), unless you are typing in a field or a
dialog is open; the interest map's own **/** goes to the map's search.

## What refreshes by itself

Status keeps itself current: the library's counts, the queue, its
progress and the jobs every 2 seconds and right after a change you make,
and health (which checks Ollama) every 15 seconds; why documents failed
is read when the page loads. A document's page shows its jobs while one
is queued, waiting or running: why, if the queue holds them, or, for an
index job, if it waits for the embedding model to answer; the attempt
a job is on, once it has used one; and for a job that waits for a time,
when it is due and why on a line of its own, the error a retry follows
or the rate limit a fetch waits out, whole on hover. Then it offers a
reload once there is something new to show: a new text, a failure, or
another change. Interests says where its rebuilds stand: every 2 seconds
while one is queued or running (and right after you click Rebuild),
since when; then "New interests are ready: reload" once a newer rebuild
is done. Otherwise it checks every 30 seconds, so a rebuild the daemon
starts on its own shows up on an open page, and says what the daemon last
found: when the interests were rebuilt and how much has changed since,
that a rebuild is due and what it waits for, or that rebuilds are held
(the embeddings drifted) or failing, with the error and when it is tried
again. Failures refreshes its groups, and the count on its tab, after a
refetch you make there and when you come back to its tab, never on a
timer. Nothing refreshes while the tab is in the background; it catches
up when you come back. If the daemon stops answering, a note says the
page isn't updating, and it goes once the daemon is back.

## The pages

The navigation is Search, Library, Interests and Status; Interests opens
their map (their list, with the map turned off in config.yaml). The pages follow
your Mac's light or dark appearance until you pick one with the sun/moon
button at the right of the header: it switches to the other theme, and
the browser remembers the choice, until you pick the theme your Mac is
in again, which forgets it, so the pages follow the Mac once more
(without JavaScript there is no button, and the pages follow the Mac).
Every page but Search and the starting page has a search box in its
header (on a wide window). Status's footer names the daemon's version
and the address it listens on; no other page has a footer.

- **Search** (`/ui/`, the home): the search box alone, as wide as every
  page's content. With nothing typed, it says how many documents there
  are to search ("Search your 4,498 documents"), and at the foot of the
  window a quiet line names your six largest areas (or interests, in a
  library too small for areas), each linking to its page, with a link to
  all of them, and nothing else: the Library opens on your newest saves.
  Type, and the same hybrid search as `curio search` runs as you type; a
  type filter shows under the box (All, Articles, Repos, Videos, PDFs),
  and limits the search to the type chosen, which the address keeps
  (`/ui/?q=kafka&content_type=pdf`). The results come 10 a page, with
  numbered pages under them, up to the best 100 (`&page=2`); typing or
  choosing another type starts again at page 1, and a page past the last
  says how many pages there are. A small line over them counts what matched
  ("37 documents match"), or, past 100, says "100+ documents match ·
  showing the best 100", and the last page then says to refine the query
  to see others. Each result shows where the page lives, after an icon of
  its type, its title, and the passage that matched best, with the
  matched words highlighted (the others behind **N more passages**); a badge says how it matched only when it is
  the unusual case ("keyword only", "meaning only", "bookmark details"),
  not for the usual one, both. A search whose words nothing in the
  library holds, in a page's text, title, bookmark's title or folder,
  site or author (a typo, nonsense, a word you never saved), still finds
  the pages nearest in meaning, since every page has some distance to
  any query: a quiet note on every page then says "Nothing in your
  library uses these words", the line over the results reads "Nearest by
  meaning" rather than counting matches, no result carries a badge, the
  last page says nothing of the best 100, and the first page shows the
  nearest three with **Show N more nearest in meaning** under them; the
  pages after it list the rest as usual. A page whose results were all found by meaning, of a search
  whose words matched elsewhere, says "these by meaning alone" in that
  line instead of a badge on each. A passage is shown without its
  markdown (a link's text without its address, no heading or bold
  marks), without HTML tags, whole or cut where the passage was cut, and
  without emoji shortcodes such as `:fire:`; the document's page has the whole
  text. **Show scores** adds each passage's bm25 and vector scores
  and each result's fused score, and stays on while you type and page. A
  page with no title of its own is named by its bookmark's title, in
  italics, as the Library names it, and so is a related document on a
  document's page; one whose bookmark has no title, or one that is an
  address, by its short address, in the same italics. A result can also match on what it was saved as
  (its bookmark's title or folder, its site, its author, its card)
  without a passage: it says it matched on "bookmark details", and one
  line in place of the passages says what it was saved as ("Saved as
  “Queues” in Tech / Streams", or the parts it has, or the browser it
  came from). A page that failed or went dead is found that way only,
  since its text is never searched: a second line says a dead page is no
  longer available, or that a failed one couldn't be read (it may still
  be there, behind a sign-in or a bot check), with a link to its original
  address. When semantic
  search is unavailable (Ollama down), the keyword results come under a
  warning. The old address, `/ui/search?q=…`, leads here with its query.
  Typing searches your words alone, and never asks a model. **Enter**, or
  the Search button, understands the question first ("Understanding your
  question…" shows meanwhile; pressing it the moment you stop typing is
  fine, and typing on cancels it): the planner model reads the dates,
  types and browser it states, other wordings, and the things it points
  at by description (`search.understand`, see
  [setup](setup.md)). A line over the results then says what it was
  understood as: each filter a chip ("Saved in April 2019",
  "Videos", "From Safari") whose × searches without it, how many undated
  pages a date left out with a link to include them (or kept, with one to
  leave them out), "Also searched: …" for the other wordings, "Looked for:
  …" for the names, and **Search your words instead**. When the question
  couldn't be understood, a quiet line says why and what helps (the model
  is loading or being checked: press Enter again in a few seconds; it
  didn't pass curio's check: set `generation.roles.planner.model` to one
  that passes, or `search.understand: false`; it took too long, or it
  isn't available: `curio doctor` says more; the question is too long)
  and the results are those of your words. The address then holds the
  plan itself (`&plan=…`), as do the pages, the type links and the chips:
  paging, removing a filter, reloading, back and forward search by that
  plan and never ask the model again. Without JavaScript, the address
  keeps `understand=1`, and a reload asks again. A link to such an address
  from another site searches the words without asking the model, so no
  page elsewhere can load a model of gigabytes on your Mac; one you type,
  open from a bookmark or from another app (mail, chat, a terminal) is
  understood, and so is any in a Safari before 16.4, which doesn't say
  where a request came from.

  **Reordered after the results.** With the reranker on (see
  [setup](setup.md), "Reranking"), an understood search's results show at
  once, in their first order, and a quiet line over them says "Reordering
  with <model>…" while the page asks the reranker to reorder their head
  (the first `search.rerank_depth`; a later page past them stays as it is,
  asking nothing): when it answers, the results are swapped for the
  reordered ones in place, the line says "Reordered by <model>", the time
  over them stays how long they took to show, and the scroll stays where it
  was. Focus stays on the result it was on, wherever it moved, or, when the
  reordering moved that result to a later page, goes to the title of the
  result now in its place. A screen reader hears that one line, not the
  list again. Typing, Enter or another page meanwhile cancels it. When the reranker kept curio's order, nothing moves; when its
  model failed curio's check, or reranks keep timing out and it rests a
  while, the line says so and what helps, at once, and nothing is sent.
  Only Enter (or an address you typed or opened) asks the reranker: a link
  to an understood address from another site asks neither model, and nor
  does a browser's guess at a page you might open (the address bar's
  prerender, a prefetch), which curio declines. The address then holds the
  reordered order itself (`&order=…`), as the pages' links do: paging,
  reloading, back and forward lay that order over the same results and ask
  no model, and a search is one entry in the history, its first order
  replaced by the reordered one. The type links, a chip's ×, the undated
  link and **Search your words instead** each search other results, which
  start in their own first order.

  **The answer, above the results.** One box searches and answers. With
  Ask on (`ask.enabled`, see [setup](setup.md)), **Enter** shows the
  results and, above them, the answer to the search, written from your
  pages as `curio ask` writes it. When the words read as a question (a
  question word or "?", "explain…", "difference between…", a question
  about everything you saved on a topic or how your interests changed),
  the answer starts at once: "Waiting…", then what curio is busy with
  (loading or checking the model, finding pages, writing). Any other
  search, a lookup of a page you remember, shows a compact **Answer this**
  button instead, which starts the same answer. `ask.auto` chooses:
  `questions` (the default), `always`, or `off` (the button alone). The
  decision reads the words alone, asks no model, and is the same every
  time; its word lists are English, so a question in another language
  starts on its "?" alone. The answer reuses the search: it is written
  from the plan the search was understood as, and the type chosen, so the
  question is never understood twice. With the reranker on, the results
  are reordered once the answer has ended, since both use the one model;
  an answer still being written after 25 s no longer holds them back, and
  an answer you stopped (the same words typed again, or a page you left
  and came back to) lets them be reordered then.

  The answer is written as it comes, as plain text, and once it is whole
  it is shown formatted, each citation linked to the page it cites (a
  table row or a group, for questions about the interests over time or
  everything on a topic, to that interest's page), in a list's item, in
  bold or in code alike. The formatting is the Markdown the writer may use
  and nothing else: paragraphs (a line break inside one kept), bullet and
  numbered lists with one level of lists inside an item, **bold**, `code`
  and fenced code, which scrolls in its own box rather than widening the
  page. A heading, a rule, a link, a table, a quote or a single `*` shows
  as its own text, and so does a mark left unclosed; an answer that
  stopped before its end (a timeout, an outage) is formatted as far as it
  went, its citations left as text. A long answer is cut to about eight
  lines, so the first results stay in view on a laptop and on a phone, with
  **Show more** to open the rest (moving focus into it opens it too). In
  the box, under the answer, are its sources, named as the Library names
  them, with their site, the day they were first saved and what they are
  about; the pages the search found that curio couldn't read; for a claim,
  the pages that support and contradict it, with their quotes; for the
  interests over time, the table of your saves by period; for everything
  on a topic, the pages grouped by interest. Notes under the answer say
  when it was cut, cites none of your pages, or names pages it wasn't
  given.

  An answer that doesn't come takes one quiet line, not a box: "None of
  your saved pages answers this.", nothing in the library to answer from,
  or why it didn't come and what helps (the model held, failed or off,
  curio busy with other questions or starting, a question too long, the
  connection lost, or a failure in the daemon, with the request's ID to
  find in its log). A screen reader hears the answer once, when it is
  ready, or that line. Typing, a new Enter, another page of results or
  leaving the page stops an answer still coming, and curio stops writing
  it; the results you type show neither the answer nor the button, even
  when you type as Enter's results arrive.

  Only your own Enter starts an answer by itself. A reload, back and
  forward, another site's link, a later page, a type, a chip, a browser's
  guess at a page and an old Ask address (`/ui/?q=…&mode=ask`, which now
  searches its words) offer the button at most, so no link loads the
  writing model. The answer never changes the address, which stays the
  search's. Without JavaScript the page searches. When Ask can't answer
  here (it is off, off by default for a model not measured as the answer
  writer, its model failed curio's check, its provider can't stream, or
  questions would leave this Mac for a server its role doesn't name),
  there is no answer, and an old Ask address searches the words, saying
  why in a quiet line.

  **Example questions.** With interests grouped, the empty home offers a
  few questions under the box: what you saved about each of your largest
  interests, and how your interests changed this year. A click puts the
  question in the box and searches it as Enter does, so its answer
  starts; without JavaScript each is a link to the search of its words.
- **Library**: your saves, newest saved first (**Recently saved**, the
  order it opens in), or every document, most recently updated first
  (**Last updated**, `/ui/library?order=updated`): the time column's
  head, **Saved ↓** or **Updated ↓**, switches between them (on a phone,
  whose time column folds away, the Document head carries the same
  link), and every link, the tabs, the filters and Load more keep the
  order chosen. The state bar on Status and the Failures tab's links lead
  to Last updated, which lists the documents they count. Tabs choose the
  state (All, Fetched, Pending), each with its count when the state is
  the only filter; with a type, host, folder or cause chosen too, the
  counts are left out, since they count the whole library. Failed and
  dead documents are the Failures tab's; an address that names either
  (`?state=failed`, where Status's legend leads) shows it as a chip.
  **Filters**, at the right of the tabs, opens a panel that narrows the
  list by type, host (`example.com`, exactly) and bookmark folder (the
  folder and the folders under it); its **Apply** keeps the tab and the
  order, and the button counts the filters it holds ("Filters · 2").
  Every filter in effect is a chip under the tabs ("Host: github.com ×"),
  whose link drops it alone and keeps the rest; with two or more,
  **Clear all** drops them all. Each row shows the title, in two lines at most (the whole on
  hover), with where the page lives under it, its type and when it was
  saved (in Last updated, when it was last updated). A row reads as a bookmark: a fetched document, the usual
  case, shows no state, and any other has its state's badge at the head
  of the line under its name. A page with no title of its own (every one that
  failed, and a few others) is named by its bookmark's title, in italics,
  with its address under it; one without a titled bookmark, or whose
  bookmark's title is an address, is named by its short address, in the
  same italics, with its host under it. A failed or dead row adds why it failed, its cause and the start of
  its error, with the whole error on hover and on the document's page;
  the cause is amber when it may pass or you can act on it (a block, a
  host down, a timeout, a rate limit, an index that gave up) and plain
  when it is a verdict a refetch won't change (a dead link, a login, an
  error status, a certificate, a page curio can't read). On
  a phone the type and time move under the title. "Load more" pages
  through the rest, and the line under the table counts the rows shown
  ("Showing 100 of 2,150 documents" in Last updated). A `cause=` in the address
  (`/ui/library?order=updated&cause=anti_bot`, where Failures' links lead) narrows it
  to the documents that failed for one cause: a chip names it ("Why it
  failed: Blocked by bot protection", its code on hover), whose link drops
  the cause and keeps everything else, and paging, the tabs and filtering
  keep it. Above the filters,
  **Documents** and **Failures** switch between the Library's two views;
  Failures shows how many documents failed or are dead, whatever the
  filters.

  In **Recently saved** a row is a save, one per bookmark, so a page
  saved in two browsers is listed twice. The line under a
  title adds the browser it was saved in on a wide window (hover it for
  the folder), and a note under the table says why a page can appear
  twice and that undated saves are marked and listed by the time they
  carry. A save's time says how far it is known: "3 d ago" in the
  Saved column for an exact date; "~3 d ago" for an upper bound (a folder
  copied whole, or a save a later import first found: saved then or
  before); and, quieter, "date unknown" over "imported 2 h ago", when
  curio imported it, where the time is a browser's bulk import stamp or
  the source keeps no date (Safari's bookmarks, an HTML export without
  dates). Hover an inexact time for what it means. On a phone, whose time
  column folds away, a save's time is a line of its own under the page's
  address ("saved 3 d ago", "saved ~3 d ago"), as on the document's page. An untitled page is named by
  that save's own title. The tabs, filters and Load more work in both
  orders, and the tabs count documents in both; the line under the table counts saves,
  "Showing 50 of 7,497 saves" with no filter at all, and "Showing 50
  saves" with any.
- **Failures** (`/ui/failures`), the Library's second tab: the documents
  that couldn't be fetched, grouped by why. A line counts them, failed
  and dead links apart, then a card for each cause, the most first: what
  the cause means, the sites most of its documents are on (each leading
  to the Library of that cause on that site), how many documents and
  their share, **Refetch N**, and **View in Library →**; the dead links'
  refetch, and that of a group of more than 50 documents, asks first.
  Under the cards, the causes no document failed for.
  A refetch queues a fresh fetch for each document of the group, so its
  card goes; while the queue is paused, or outside its schedule, the
  fetches wait there (Status says so), and the documents are pending
  meanwhile.
- **Document**: the page's title (for an untitled page, its bookmark's
  title or its short address, in italics, as the Library names it) and
  address, its state, type, length, author, published date and language; for a failed page,
  a box naming why it failed and what that means, with its **Full
  error** a click away, and for a dead one, that the page is gone. Then
  its text, and beside it related documents, its bookmarks with their
  folders, tags and save times (marked as the Library's Recently saved order
  marks them), and its details: when it was added, updated and
  fetched (Jina Reader called out), its ID, where its markdown is, and
  the `curio` commands that work for it. Under its facts, a line says
  where the last rebuild of the interests put it: "In Area › Interest", a
  loose fit of one, in Unsorted with the interest it is nearest, or "New
  since the last rebuild" with where it was placed; none before the first
  rebuild. Under its head, **Refetch** and
  **Reindex**, and how its text was fetched; for a dead link, **Refetch
  anyway…**, which asks first. The text shown is at most the first 1
  MiB; the page says when it is cut and where the whole file is. A text
  that opens with a heading saying the page's title leaves that heading
  out, so the title isn't said twice (a text of that heading alone keeps
  it). A text whose markdown would take
  too long or too much memory to format (a
  line nesting dozens of quotes, lists nested deep over thousands of
  blank lines, a paragraph thick with unclosed brackets, a table padded
  to thousands of columns: a few shapes a page can hold, by accident or
  on purpose) is shown as it is stored, unformatted, and the page says
  why. Whatever the text holds, formatting stops after two seconds or a
  gigabyte of memory, and the text is shown as stored. Web and email
  addresses written out in the text without link markup show as text,
  not links: a GitHub README's bare URLs, say.
- **Interests**: the topics the last rebuild found, in two views, **Map**
  (where the navigation's Interests opens) and **List**, switched by the
  Map | List control beside the title. The List: the topics, largest
  first, 24 a page. A library of about 1,000 documents or more is grouped
  in two levels: areas, each holding interests; a smaller one in
  interests alone. Two quiet lines under the title say the rest. The
  first counts them and how much of the library they hold ("29 areas
  holding 182 interests · 4,502 of 5,013 documents in an interest"), with
  the way to **Unsorted** ("502 unsorted →"). The second says where
  rebuilds stand: when the interests were last rebuilt (hover for
  whether it regrouped from scratch or updated in place, and after how
  many more changes the next comes); that a rebuild is due, and what it
  waits for (the library to settle, or a re-embedding to finish); queued,
  and why the queue holds it; running, and since when; held, while the
  embeddings may have drifted, with the fix (`curio reindex --all`); or
  failing, with the error (whole on hover) and when it is tried again.
  After it, **What changed →** leads to what the last rebuild split,
  merged, moved, dissolved or created (hover for the counts), when it
  changed interests you knew. At its end, **Rebuild…** groups the library
  again now, after a dialog that says what that does, whatever that line
  says: a rebuild you ask for isn't held, and it retries a failure at
  once; it is disabled only while one is queued or running. An area's
  card counts its documents, its interests and those added since ("4
  new"), gives its description in two lines (the whole on its page), and
  lists its five largest interests, each with its size, then "+ N more
  interests →" to the rest. An
  interest's card counts its documents, its loose fits (close to it
  without being grouped in it; hover for that) and its new ones,
  and shows a few of its documents (an untitled one named by its
  bookmark's title, in italics). After the last page's cards, **Unsorted**
  counts the documents close to no interest and those placed there since.
  Numbered pages under the cards lead through the rest (a phone shows
  "Page 2 of 10" between Previous and Next). A rebuild that finishes while
  you page through leads to the new run's page of that number, which says
  the interests were rebuilt; a page past the last says how many pages
  there are. Until the first rebuild is done the page says why: the
  library is being grouped for the first time, the first grouping is due
  once the library settles, how many documents it waits for, or that it
  is held or failing.
  With insight turned off in config.yaml (`insight.enabled: false`),
  there is no Rebuild, and the page says how to turn it on.
- **Interest map** (`/ui/interests/map`), the Interests' Map and the
  first view the navigation opens: the last rebuild's grouping drawn in
  your browser, in two tabs. **By group** (the default) draws each area
  as a disc holding its interests' circles, sized by their documents,
  each document a dot in its interest, and Unsorted as a dashed disc
  beside them. **By similarity** draws every document as a dot near the
  documents most like it, coloured by its area (by its interest in a
  library too small for areas), and names the areas, then the interests
  as you zoom in, then titles. A grey dot is unsorted, a hollow ring a loose fit, and a dot
  ringed in the accent new since the rebuild. Scroll, pinch or use + and
  − to zoom, drag to pan, and double-click empty space (or the fit
  button, top right) to see the whole map again. A click selects: by
  similarity a document, or an area's or interest's name; by group a
  closed area first, then an interest inside it, then a document once
  its interest is open. A click on empty space goes up a level. The
  other tab shows the same selection. The panel beside the map says what
  is selected: for the library, its counts and its areas; for an area,
  its interests; for an interest, its closest documents and its most
  similar interests; for Unsorted, the interests its documents are
  nearest; for a document, its site, interest, area, fit and similarity,
  **Open document**, and the other documents of its interest (of the
  interest it is nearest, for an unsorted one) closest to that
  interest's centre. Each also links to its own page. The breadcrumb
  over the map (Library › area › interest › document) leads back up, and
  the search box finds areas, interests and documents by name or site
  (arrows, Enter, Escape). Keys: `/` searches, Escape goes up a level,
  `0` shows the whole map, `+` and `-` zoom, and the arrows, Home and
  End move between the tabs. The address keeps the tab and the selection
  (`/ui/interests/map?view=similarity&select=interest:<id>`, `area:<id>`,
  `document:<id>` or `unsorted`), so a reload or Back shows the same; an
  ID no longer on the map shows the whole map and says so, and an area
  or interest's note links to its page, which says what became of it.
  **Show on map** on an area's, an interest's, Unsorted's and a
  document's page opens the map there. On a phone the panel is a sheet
  at the foot of the screen: its head names the selection, and it opens
  when you select something (its arrow and Escape close it). The map
  needs JavaScript, and doesn't refresh itself: reload after a rebuild.
  Without a map the page says why: no rebuild yet, the last rebuild drew
  none (a rebuild to draw it is due; Interests or `curio interests
  rebuild` draws one now), the map failed (with its error), or the map
  is off (`insight.map: false` in config.yaml), and leads to the list,
  which shows the interests without a map.
- **An area's page**: the area's summary (as everywhere the pages show
  a description, without the stock opening the writing model gives most
  of them, "A collection of resources covering…", "This group focuses
  on…"; the stored description is unchanged, and the map shows it as
  stored), its documents, interests,
  loose fits, new documents and how alike they are (a number from 0 to
  1, shown without a bar: they sit between about 0.5 and 0.9), when it
  was rebuilt, and what
  the last rebuild did to it; then its interests as cards, 24 a page.
- **An interest's page**: Interests › its area › the interest above its
  name, each cut on one line; its documents, loose fits, new documents,
  how alike they are and when it was rebuilt. A note says what the last rebuild did to it, dated,
  each name linking to its page: split off from another, another split
  off from it, took in others, moved here from another area, or new; one
  it only kept says nothing. On the first page, "New since the last
  rebuild": the documents indexed since and placed into it by similarity,
  newest first, each tagged new (the next rebuild decides for good); then
  its documents by similarity, 50 a page, ranked across the pages; then,
  under their own heading, its loose fits: documents close to it but not
  grouped with it, which never name it.
- **Unsorted** (`/ui/interests/unsorted`): the documents close to no
  interest, nearest one first, 50 a page, each with the interest it is
  nearest (on a phone, under the document's name) and how close; on the
  first page, those placed there since.
- **What changed** (`/ui/interests/changes`): the last rebuild, when it
  ran, what started it and its counts, then what it split, merged, moved,
  dissolved and created, under a heading each, areas first; a first
  grouping, and a rebuild that changed nothing, say so in a line.
- A page that can't be shown leads with what went wrong in plain words
  ("There's nothing here.", "This map view doesn't exist."), then the
  daemon's reason, the status and the request to find in `curio daemon
  logs`, and a way on: the page to start over from, or the page that
  helps (a map address that isn't one leads to the map).
- An interest keeps its ID, and its page its address, across rebuilds
  while it keeps most of its documents. One that a rebuild split, merged
  into another or dissolved answers 410 in the Interests' frame, saying
  when and what became of it ("It split into these on Oct 9, 2026"), each
  successor linking to its page with the documents it took (one retired
  since is marked, and its page says what became of it). An ID nothing
  knows answers 404: it may be from before an upgrade regrouped the
  interests, or name one retired more than 180 days ago, which curio no
  longer remembers.
- **Status**: what curio is doing, and whether what it needs works. What
  needs your attention comes first: Ollama not ready, the embeddings
  drifted, or may have drifted, since the library was indexed (what
  changed, what a re-embedded sample of the library showed, and the
  command that fixes it), or the Jina Reader fallback failing or
  degraded. Then cards for the library (how many documents,
  fetched and bookmarks, and a bar of the documents by state, each state
  linking to the Library of those; while documents are left to re-embed
  with their titles and headings, as after an upgrade, a line says how
  many passages in how many of the fetched ones, and, once the re-embed's rate
  is measured, about how long it has left at it), the queue (open or
  closed and why,
  with Pause or Resume, its throttle, keep-awake and schedule controls,
  and each kind of work's load and the jobs it finished in the last 10
  minutes: fetch, index, grouping (the interests) and metadata
  embeddings (each document's title, site and folder, which search
  matches), each explained on hover),
  and the jobs by status; beside them, health (the daemon and its build, Ollama, the models (the
  writing model with what it does, which Status doesn't check; `curio
  doctor` does), the interests,
  embedding drift, the Jina Reader fallback and the YouTube fetcher,
  each with a status dot; the interests' row says where their rebuilds
  stand, in the line `curio status` prints, its dot a warning while they
  are held or failing), an estimate of when the queued work will be done,
  at the pace of the last 10 minutes, and why documents failed (the five
  commonest causes as bars, each leading to its group on Failures, and
  **All failures →** to the tab). On a phone the cards are one column:
  the library, health, progress, the queue, why documents failed, the
  jobs. Red is kept for an outage (Ollama not ready); a failure cause,
  like the failed state, is amber when it may pass or you can act on it
  and grey when it is a verdict, and pending is drawn in the accent
  colour. The estimate counts only
  the jobs that can run now: jobs due later (a retry backing off, a fetch
  waiting for a rate limit) are said apart, how many and when the first is
  due, and when they are all that is queued, the card says so instead of
  that the queue stalled; so does the queue's state line.

Lists show times relative to now ("13 min ago"), with the exact time on
hover; a document's page shows its own dates in full. Anything a saved page
brought with it, a long title, address or error, takes one line in a
list, cut short, with the whole of it on hover.

## Images from other sites

A saved page's images are not loaded: each shows as its description,
linking to the image. Loading an image tells the site hosting it that you
read that page, and when. A page with such images offers **Load images**,
which shows them for that visit only. To always show them, set this in
`~/.curio/config.yaml` and restart the daemon (`curio daemon stop`; the
next command starts it):

```yaml
ui:
  load_remote_images: true
```

Only https images are ever shown.

## The star ask

Once per library, the fifth search you submit (Enter, or the Search
button) whose first page finds something by its words ends with one
quiet line under its results asking for a star on GitHub, with a link
to the repository. `curio search` counts too when you read it on a
terminal, and asks on stderr after its results; the two share one
count and one ask. Search as you type, later pages, a search that found
nothing (or only pages nearest in meaning), the reordering of a search's
results, the answer above them, piped output and `curio-mcp`'s
searches never count. The ask is shown once and never
again; curio sends nothing and doesn't learn whether you starred it.
The daemon keeps the count in `~/.curio/star.json`.

To never be asked, set `CURIO_NO_STAR_PROMPT=1`: in your shell, it stops
`curio search` from counting; in the daemon's environment, it stops the
daemon counting at all (a daemon run by its launchd agent doesn't see
your shell's: run `launchctl setenv CURIO_NO_STAR_PROMPT 1`, then
`curio daemon stop`). `CI` set in the shell does the same as the first.

## Turning it off

```yaml
daemon:
  ui: false
```

With that, the daemon serves only its API, and `curio ui` says the
dashboard is off.

## Security

Every saved page is treated as hostile: it came from the web. The
dashboard renders it without any of its scripts, styles or forms, keeps
only its links to web addresses (pointing at the original site) and email
addresses, and sends a strict Content-Security-Policy with every
response, so nothing it shows can run code or load from anywhere but the
daemon. Other websites can't use the dashboard or the API through your
browser: they can't read what the daemon answers, it refuses their
requests to change anything, and their pages can't load a dashboard page
as an image, a frame or a script. A page can still send your tab to a
dashboard page, as a link you follow does; that only shows you the page,
since opening a page changes nothing. A change is sent only by the
dashboard's own script, to the daemon's API as JSON, from the daemon's own
pages, which the daemon checks. The interest map's script only reads the
map from the API, and changes nothing; the d3 modules it draws with are
copies of their published files, served by the daemon and pinned by
their checksums. The rules, and why, are in
[decisions.md](./decisions.md): "Dashboard: server-rendered pages in the
daemon (phase 1)", "Dashboard: formatting budgets for stored markdown",
"Dashboard: a design language under the CSP", "Dashboard: actions through
/v1, sent by a first-party module", "Dashboard: the Failures tab",
"Dashboard: two-level interests", "Dashboard: the interest map",
"Dashboard: the category standard", "Dashboard: progressive disclosure"
and "Local API: loopback only, no token, browsers shut out".
