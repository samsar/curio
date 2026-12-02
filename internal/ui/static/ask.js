/* The answer, on the search page, in its region #ask above the results
   (search.html's "ask" says what the region holds). box.js says when to
   answer: it sends the region curio:ask with what the page's cue says, the
   question and how the page searched it, and curio:stop to end the answer
   in flight. Here the question is asked (POST /v1/ask) with the plan the
   page searched by, its type and no rerank, understanding it only when the
   page searched its words without the planner, so the answer reuses the
   search and nothing plans a question twice; and the answer streams in as
   JSON lines, written here as text alone. One ask at a time: a new one,
   or curio:stop, aborts the last, which ends its answer in the daemon. An
   understood page's rerank follow-up waits for the answer, since both ask
   the one writing model: htmx's confirm of it is refused while an answer
   is in flight, and the follow-up sent (curio:rerank) once the answer
   ends of itself, done, refused or failed, or holdMs after it was held,
   whichever comes first, so an answer that stalls, its stream kept alive,
   holds the results' order for no longer. An answer stopped sends it once
   the page has settled, if the page is still its own: a search the stop
   began replaces the page, or, in flight, drops the follow-up (hx-sync),
   while the same words typed again search nothing and leave the page as
   it was; and a page the back/forward cache restores sends it. An answer
   ends in the box, or, when it says none of the pages answers, or ends
   with nothing written, as one quiet line: the region's data-state, which
   app.css reads. The answer never changes the page's address.

   Every address comes from the region's data attributes, every page's
   name from the daemon (ui.DocRef's), every note from Go (templates by
   key), and the answer formatted, each citation placed in it, from the
   done event, which hands its blocks to answer.js to lay out in the
   streamed text's place, with citationHref for their links. No text of the
   daemon's or the browser's is shown: an ask refused, failed or cut off
   ends on Go's words for the kind, with the request's ID for the daemon's
   log. The script's own words are its chrome: what an ask is busy with,
   its headings, and its own bounds. A stream is bounded as curio ask
   bounds it, half a minute of silence (the daemon writes every 10 s) and
   a line of 1 MiB, and in all to 4 MiB, which the page holds. */
(function () {
  'use strict';

  const shell = document.getElementById('ask');
  if (shell === null) {
    return;
  }
  const status = document.getElementById('ask-status');
  const part = name => shell.querySelector('.ask-' + name);
  const progress = part('progress');
  const answer = part('answer');
  const parts = ['answer', 'notes', 'evidence', 'table', 'sources', 'unreadable', 'groups'];
  const notes = new Map(Array.from(shell.querySelectorAll('template[data-note]'),
    t => [t.dataset.note, t.content.textContent]));
  const note = key => notes.get(key) || '';

  const idleMs = 30000;
  const maxLineChars = 1048576;
  const maxStreamBytes = 4194304;
  const holdMs = 25000; // over three times an answer's measured p95, from Enter to its end
  const settleMs = 1000; // past the box's 400 ms, when a keystroke's search would have gone

  let current = null; // the ask in flight
  let held = null; // the follow-up whose request waits for the answer to end
  let freed = null; // the follow-up let go, whose confirm isn't refused again
  let settling = 0; // the stops so far: a stop's wait for the page to settle is the latest's alone

  // el is an element of class cls holding kids, strings as text.
  function el(tag, cls, ...kids) {
    const node = document.createElement(tag);
    if (cls !== '') {
      node.className = cls;
    }
    node.append(...kids);
    return node;
  }
  // text holds a string, stored, a model's or the script's own, as text, in a direction of its own.
  const text = (tag, cls, s) => Object.assign(el(tag, cls), {dir: 'auto', textContent: s});
  const link = (href, s, cls) => Object.assign(text('a', cls || '', s), {href: href});
  const heading = s => text('h2', '', s);
  const plural = (n, one, many) => n + ' ' + (n === 1 ? one : many);
  const documentHref = id => shell.dataset.documentPage + encodeURIComponent(id);
  const interestHref = id => shell.dataset.interestPage + encodeURIComponent(id);

  // docLink is a page named as the dashboard's lists name it, whole on hover.
  const docLink = doc => Object.assign(link(documentHref(doc.doc_id), doc.name || doc.url || '',
    doc.untitled ? 'doc-title untitled' : 'doc-title'), {title: doc.full_name || ''});

  // stop ends the ask in flight, if there is one, as end does, but the follow-up it held stays held.
  function stop() {
    if (current !== null) {
      current.stopped = true;
      end(current, []);
    }
  }

  // release sends elt, the follow-up held, unless it was sent or another took its place; a page gone, never.
  function release(elt) {
    if (elt !== null && held === elt) {
      held = null;
      freed = elt;
      if (elt.isConnected) {
        elt.dispatchEvent(new CustomEvent('curio:rerank'));
      }
    }
  }

  // after calls f once ms have passed.
  const after = (ms, f) => AbortSignal.timeout(ms).addEventListener('abort', f, {once: true});

  // within is p's outcome, unless idleMs pass first: then silence.
  const silence = new Error('silence');
  function within(p) {
    const idle = AbortSignal.timeout(idleMs);
    return new Promise(function (resolve, reject) {
      const expire = () => reject(silence);
      idle.addEventListener('abort', expire, {once: true});
      p.then(resolve, reject).finally(() => idle.removeEventListener('abort', expire));
    });
  }

  // refused is the note of an ask answered without its stream, by status:
  // the question (400, or 413 past the body's cap), curio starting or busy
  // with other asks (503, told apart by the problem's type), or any other.
  async function refused(resp) {
    if (resp.status === 400 || resp.status === 413) {
      return 'question';
    }
    if (resp.status !== 503) {
      return 'refused';
    }
    const problem = await resp.json().catch(() => null);
    return problem !== null && problem.type === shell.dataset.startingType ? 'starting' : 'busy';
  }

  // fail ends run on the note key, naming its request for the daemon's log.
  const fail = (run, key) => end(run, [note(key), run.id ? note('request') + ' ' + run.id : '']);

  // request is what an ask of cue sends: its question, the plan the page
  // searched by, or understanding turned off for a page that asked the
  // planner and got none; the page's type; and no rerank.
  function request(cue) {
    const body = {question: cue.question, rerank: false};
    if (cue.plan !== '') {
      body.plan = JSON.parse(cue.plan);
    } else if (cue.understand !== '1') {
      body.understand = false;
    }
    if (cue.type !== '') {
      body.filters = {content_type: [cue.type]};
    }
    return body;
  }

  function ask(cue) {
    stop();
    parts.forEach(name => part(name).replaceChildren());
    status.textContent = '';
    shell.dataset.state = 'asking';
    progress.textContent = 'Waiting…';
    const run = {controller: new AbortController(), id: '', sources: new Map(), marks: new Map(), unsided: false,
      refusal: false, ended: false, stopped: false};
    // The cue is read before the run is current: one that won't parse leaves no ask holding the follow-up.
    const body = request(cue);
    current = run;
    read(run, body).catch(function (err) {
      if (err === silence) {
        end(run, ['curio sent nothing for ' + idleMs / 1000 + ' s, so the answer stops here.']);
      } else {
        fail(run, 'lost');
      }
    });
  }

  async function read(run, body) {
    const resp = await within(fetch(shell.dataset.src, {method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(body), signal: run.controller.signal}));
    run.id = resp.headers.get('X-Request-Id') || '';
    if (!resp.ok || !(resp.headers.get('Content-Type') || '').startsWith('application/x-ndjson')) {
      fail(run, await within(refused(resp)));
      return;
    }
    const reader = resp.body.getReader();
    const decoder = new TextDecoder();
    let pending = '';
    let bytes = 0;
    for (;;) {
      const chunk = await within(reader.read());
      if (current !== run) {
        return;
      }
      if (chunk.done) {
        break;
      }
      bytes += chunk.value.byteLength;
      if (bytes > maxStreamBytes) {
        end(run, ['The answer ran past the ' + maxStreamBytes / 1048576 + ' MiB this page holds; it stops here.']);
        return;
      }
      pending += decoder.decode(chunk.value, {stream: true});
      for (let at = pending.indexOf('\n'); at >= 0; at = pending.indexOf('\n')) {
        const line = pending.slice(0, at);
        pending = pending.slice(at + 1);
        if (!take(run, line) || run.ended) {
          return;
        }
      }
      if (pending.length > maxLineChars) {
        end(run, ['curio sent a line past ' + maxLineChars / 1048576 + ' MiB; the answer stops here.']);
        return;
      }
    }
    if (take(run, pending + decoder.decode()) && !run.ended) {
      fail(run, 'lost'); // the connection closed before the done event
    }
  }

  // take handles one line of the stream: false, having ended the ask, for
  // a line that isn't an event. A type it doesn't know is passed over.
  function take(run, line) {
    if (line.trim() === '') {
      return true;
    }
    let event = null;
    try {
      event = JSON.parse(line);
    } catch (err) {
      // Not JSON, refused below.
    }
    if (event === null || typeof event !== 'object' || line.length > maxLineChars) {
      end(run, ['curio sent something that isn\'t part of an answer; the answer stops here.']);
      return false;
    }
    const handle = handlers.get(event.type);
    if (handle !== undefined) {
      handle(run, event);
    }
    return true;
  }

  // end shows how run ended, once. An answer with words, but one saying
  // none of the pages answers, stays in the box, an announcement said once,
  // its first line when there is none, and its other lines as its notes;
  // anything else is one line, said once, the box emptied. Then the
  // follow-up held for the answer is sent, unless the answer was stopped,
  // when what comes next says (curio:stop).
  function end(run, lines, announcement) {
    if (current !== run) {
      return;
    }
    run.ended = true;
    current = null;
    run.controller.abort();
    progress.textContent = '';
    answer.removeAttribute('aria-busy');
    const shown = lines.filter(Boolean);
    if (run.refusal || answer.textContent.trim() === '') {
      parts.forEach(name => part(name).replaceChildren());
      shell.dataset.state = 'line';
      status.textContent = shown.join(' ') || announcement || '';
    } else {
      shell.dataset.state = 'answered';
      status.textContent = announcement || shown.shift() || '';
      part('notes').replaceChildren(...shown.map(s => text('p', '', s)));
    }
    shell.dispatchEvent(new CustomEvent('curio:ended'));
    if (!run.stopped) {
      release(held);
    }
  }

  const stages = new Map([
    ['retrieving', () => 'Finding pages…'],
    ['loading', e => 'Loading ' + (e.model || 'the model') + '…'],
    ['checking', e => 'Checking ' + (e.model || 'the model') + ' before its first answer…'],
    ['waiting', () => 'Waiting for another answer to finish…'],
    ['judging', e => 'Judging ' + plural(e.pages || 0, 'page', 'pages') + ' for and against the claim…'],
    ['writing', () => 'Writing…'],
  ]);

  function showSources(run, sources) {
    const list = el('ol', '');
    for (const s of sources) {
      run.sources.set(s.n, s);
      const item = Object.assign(el('li', '', docLink(s)), {value: s.n});
      const meta = [s.site, s.saved_on ? 'saved ' + s.saved_on : ''].filter(Boolean).join(' · ');
      if (meta !== '') {
        item.append(text('div', 'ask-meta', meta));
      }
      if (s.about) {
        item.append(text('p', 'ask-meta', s.about));
      }
      list.append(item);
    }
    if (sources.length > 0) {
      part('sources').append(heading('Sources'), list);
    }
  }

  function showUnreadable(pages) {
    const list = el('ul', '', ...pages.map(p => el('li', '', docLink(p), text('span', 'ask-meta', ' — ' +
      p.reason))));
    if (pages.length > 0) {
      part('unreadable').append(heading('Found, but curio couldn\'t read them'), list);
    }
  }

  // showEvidence shows the pages for and against the claim, or why there
  // are none: judged with none either way, which the done note says.
  function showEvidence(run, e) {
    const into = part('evidence');
    if (e.status === 'none') {
      run.unsided = e.judged > 0;
      return;
    }
    if (e.status !== 'judged') {
      into.append(text('p', 'ask-meta', note('unjudged')));
      return;
    }
    for (const [title, ns] of [['Support the claim', e.supports || []], ['Contradict it', e.contradicts || []]]) {
      const list = el('ul', '');
      for (const s of ns.map(n => run.sources.get(n)).filter(s => s !== undefined)) {
        const item = el('li', '', '[' + s.n + '] ', docLink(s));
        if (s.quote) {
          item.append(text('p', 'ask-quote', '“' + s.quote + '”'));
        }
        list.append(item);
      }
      if (list.childElementCount > 0) {
        into.append(heading(title), list);
      }
    }
  }

  const rowNames = new Map([['area', 'Unlabeled area'], ['interest', 'Unlabeled interest'],
    ['other_areas', 'Other areas'], ['other_interests', 'Other interests'], ['unsorted', 'Unsorted']]);

  // rowHref is where a table row's marker leads: its area's or interest's
  // page, Unsorted's, or nowhere for a row of several.
  function rowHref(row) {
    if ((row.kind === 'area' || row.kind === 'interest') && row.id) {
      return interestHref(row.id);
    }
    return row.kind === 'unsorted' ? shell.dataset.unsortedPage : '';
  }

  function showTable(run, e) {
    const periods = e.periods || [];
    const cols = el('colgroup', '', ...['c-marker', 'c-label'].concat(periods.map(() => 'c-period'), ['c-total'])
      .map(name => el('col', name)));
    const head = el('tr', '', ...['', 'Interest'].concat(periods, ['Total'])
      .map(name => Object.assign(text('th', '', name), {scope: 'col'})));
    const body = el('tbody', '');
    const addRow = function (marker, href, label, counts, total) {
      const tr = el('tr', '', el('td', 'num', href === '' ? marker : link(href, marker)), el('td', '', text('span', '',
        label)));
      for (let i = 0; i < periods.length; i++) {
        tr.append(el('td', 'num', counts[i] === undefined ? '' : String(counts[i])));
      }
      tr.append(el('td', 'num', String(total)));
      body.append(tr);
    };
    for (const row of (e.rows || []).filter(r => r.marker)) {
      const href = rowHref(row);
      if (href !== '') {
        run.marks.set(row.marker, href);
      }
      const name = row.label || rowNames.get(row.kind) || '';
      addRow(row.marker, href, row.merged ? name + ' (' + row.merged + ')' : name, row.counts || [], row.total);
    }
    addRow(e.undated_marker, '', 'Undated', [], e.undated);
    part('table').append(heading('Your saves over time'),
      el('div', 'table-scroll', el('table', 'data', cols, el('thead', '', head), body)));
  }

  function showGroups(run, e) {
    const into = part('groups');
    for (const g of e.groups || []) {
      const label = g.label || (g.interest_id ? 'Unlabeled interest' : 'In no interest');
      const line = el('p', '', text('span', 'ask-meta', g.marker + ' '));
      if (g.interest_id) {
        run.marks.set(g.marker, interestHref(g.interest_id));
        line.append(link(interestHref(g.interest_id), label));
      } else {
        line.append(text('span', '', label));
      }
      if (g.area_label) {
        line.append(' in ', text('span', '', g.area_label));
      }
      line.append(text('span', 'ask-meta', ' · ' + plural(g.count, 'page', 'pages')));
      into.append(line, el('ul', '', ...(g.documents || []).map(doc => el('li', '', docLink(doc)))));
    }
    if (into.childElementCount > 0) {
      into.prepend(heading('Grouped by interest'));
    }
  }

  // citationHref is where a citation leads: a source's page, or a row's or
  // a group's; "" for one that leads nowhere.
  function citationHref(run, mark) {
    if (mark.marker) {
      return run.marks.get(mark.marker) || '';
    }
    const s = run.sources.get(mark.n);
    return s === undefined ? '' : documentHref(s.doc_id);
  }

  const handlers = new Map([
    ['progress', function (run, e) {
      const words = stages.get(e.stage);
      if (words !== undefined) {
        progress.textContent = words(e);
      }
    }],
    ['retrieval', function (run, e) {
      showSources(run, e.sources || []);
      showUnreadable(e.unreadable || []);
    }],
    ['evidence', showEvidence],
    ['table', showTable],
    ['groups', showGroups],
    ['delta', function (run, e) {
      if (typeof e.text === 'string') {
        answer.setAttribute('aria-busy', 'true');
        answer.append(e.text);
      }
    }],
    ['done', function (run, e) {
      // Saying none of the pages answers, citing none, is a refusal: the one line it says.
      run.refusal = e.abstained === true && (e.citations || []).length === 0 && (e.markers || []).length === 0;
      if (run.refusal) {
        end(run, [note('abstained')]);
        return;
      }
      // answer.js lays the answer out formatted, in the streamed text's place.
      answer.dispatchEvent(new CustomEvent('curio:answer', {detail: {blocks: e.blocks,
        href: m => citationHref(run, m)}}));
      const key = e.status === 'no_sources' && run.unsided ? 'unsided' : e.status;
      const lines = [e.status === 'answered' ? '' : note(key) || 'The ask ended without an answer.'];
      if (e.partial) {
        lines.push(note('partial'));
      }
      if (e.uncited) {
        lines.push(note('uncited'));
      }
      if ((e.invalid_citations || []).length > 0) {
        lines.push(note('invalid'));
      }
      end(run, lines, e.status === 'answered' ? note('answered') : '');
    }],
    ['error', run => fail(run, 'failed')],
  ]);

  // box.js's cue asks; its stop ends the answer, whose follow-up goes once the page settles, if still there.
  shell.addEventListener('curio:ask', function (event) {
    ask(event.detail);
  });
  shell.addEventListener('curio:stop', function () {
    stop();
    const elt = held;
    const n = ++settling;
    after(settleMs, () => n === settling && current === null && release(elt));
  });
  addEventListener('pageshow', event => event.persisted && current === null && release(held));
  // The follow-up's rerank waits while an answer is written: refused now, sent by end, or once holdMs pass.
  document.addEventListener('htmx:confirm', function (event) {
    const elt = event.detail.elt;
    if (elt.id === 'rerank-status' && current !== null && elt !== freed) {
      event.preventDefault();
      held = elt;
      after(holdMs, () => release(elt));
    }
  });
})();
