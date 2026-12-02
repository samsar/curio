/* The one box: when the search page answers its search (search.html's top
   comment says why). A page with a query holds a cue in #results, which Go
   writes (ui.AnswerOffer): the question, how the page searched it, and
   whether its answer starts by itself, which only the person's own Enter
   may. Here the cue becomes the answer's region: its "Answer this"
   button, whose click asks (curio:ask to ask.js); or, as htmx swaps in the
   answer to the form's own request, Enter's, and the cue says so, the
   answer at once. Nothing else starts one: the page as it loads only
   offers it, so a reload, back, forward, another site's link, a later
   page, a type and a chip ask nothing by themselves, nor a page restored
   from the back/forward cache, which offers it again. A keystroke, every
   request for #results (Enter's, a keystroke's search, a later page's)
   and leaving the page end the answer in flight (curio:stop), which ends
   it in the daemon, and hide the region, so results that aren't Enter's
   show neither the answer nor its button, however late they land. A long
   answer is clamped to a few lines, which Show more opens, as does focus
   going into it. An example question on the empty home puts its words in
   the box and clicks the form's own button, as Enter does (htmx sends the
   button that was clicked, understand=1), the person's own Enter. The
   script sends nothing. */
(function () {
  'use strict';

  const shell = document.getElementById('ask');
  const box = document.getElementById('q');
  if (shell === null || box === null || box.form === null) {
    return;
  }
  const form = box.form;
  const submit = form.querySelector('button[type="submit"]');
  const start = document.getElementById('ask-start');
  const more = document.getElementById('ask-more');
  const body = document.getElementById('ask-body');

  // cue is what the page's cue says of its answer; null for a page without one.
  function cue() {
    const c = document.getElementById('ask-cue');
    if (c === null) {
      return null;
    }
    const d = c.dataset;
    return {question: d.question || '', plan: d.plan || '', type: d.type || '', understand: d.understand || '',
      start: d.start || ''};
  }

  // show puts the region in state, its answer closed.
  function show(state) {
    shell.dataset.state = state;
    shell.dataset.clamped = 'false';
    opened(false);
  }

  function opened(open) {
    shell.dataset.open = String(open);
    more.setAttribute('aria-expanded', String(open));
    more.textContent = open ? more.dataset.less : more.dataset.more;
  }

  // answer asks c, the page's cue, through ask.js.
  function answer(c) {
    show('asking');
    shell.dispatchEvent(new CustomEvent('curio:ask', {detail: c}));
  }

  // stop ends the answer in flight, and hides the region.
  function stop() {
    shell.dispatchEvent(new CustomEvent('curio:stop'));
    show('idle');
  }

  // offer shows the button for the page's cue, or nothing without one.
  const offer = () => show(cue() === null ? 'idle' : 'offer');

  start.addEventListener('click', function () {
    const c = cue();
    if (c !== null) {
      answer(c);
      shell.focus();
    }
  });
  box.addEventListener('input', stop);
  addEventListener('pagehide', stop);
  // A page Back or Forward restores whole, the cache's, offers its answer again: leaving it hid the region.
  addEventListener('pageshow', event => event.persisted && offer());
  // Every request for #results ends the last answer: a keystroke's search that goes as Enter's page lands
  // too, its delay begun before. Enter's answer, swapped in, starts the next or offers it, once: htmx sends
  // afterSwap for every element it swaps in, #search-scope's and #rerank-said's too. The follow-up's is #ranking's.
  document.addEventListener('htmx:beforeRequest', function (event) {
    if (event.detail.requestConfig.target.id === 'results') {
      stop();
    }
  });
  document.addEventListener('htmx:afterSwap', function (event) {
    if (event.detail.requestConfig.elt !== form || event.target.id !== 'results') {
      return;
    }
    const c = cue();
    if (c !== null && c.start === 'auto') {
      answer(c);
    } else {
      offer();
    }
  });
  // An answer that ended past the clamp offers the rest; Show more, or focus going in, opens it.
  shell.addEventListener('curio:ended', function () {
    shell.dataset.clamped = String(body.scrollHeight > body.clientHeight + 1);
  });
  more.addEventListener('click', () => opened(shell.dataset.open !== 'true'));
  body.addEventListener('focusin', () => opened(true));
  document.addEventListener('click', function (event) {
    const example = event.target.closest('a.example');
    if (example === null || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey ||
      event.altKey) {
      return;
    }
    event.preventDefault();
    box.value = example.dataset.question;
    submit.click();
  });
  offer();
})();
