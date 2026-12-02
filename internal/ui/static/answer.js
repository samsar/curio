/* The answer formatted, on the search page (search.html's "ask"). ask.js
   streams an answer in as text; at its done event it hands this script
   the event's blocks, in a curio:answer event on the answer, with the
   function that says where a citation leads (ask.js's, from the shell's
   data attributes). The blocks take the streamed text's place:
   paragraphs, lists, an item holding lists of its own but no deeper, and
   code, of runs of text, bold, code and citations. Every element is one
   of a fixed few, every text is set as text, and the one address a link
   takes is that function's: nothing the daemon sends is read as HTML, or
   names an element, a property or an attribute. A citation that leads
   nowhere stays its text, and an event without blocks leaves the
   streamed text as it is. The script sends nothing and keeps nothing. */
(function () {
  'use strict';

  const answer = document.querySelector('#ask .ask-answer');
  if (answer === null) {
    return;
  }
  // tags are the runs' elements; a text run and a citation have none of their own.
  const tags = new Map([['bold', 'strong'], ['code', 'code']]);
  const listOf = v => Array.isArray(v) ? v : [];

  // el is an element holding kids, strings as text.
  function el(tag, ...kids) {
    const node = document.createElement(tag);
    node.append(...kids);
    return node;
  }

  // own is node in a direction of its own, as every text the page shows is.
  function own(node) {
    node.dir = 'auto';
    return node;
  }

  // runs are a block's or an item's runs as nodes, each citation linked
  // where href says it leads.
  function runs(list, href) {
    return listOf(list).map(function (r) {
      const s = typeof r.text === 'string' ? r.text : '';
      const to = r.type === 'citation' ? href(r) : '';
      if (to !== '') {
        const a = own(el('a', s));
        a.href = to;
        return a;
      }
      const tag = tags.get(r.type);
      return tag === undefined ? s : own(el(tag, s));
    });
  }

  // list is a list, numbered from its start or not, and each item's own
  // lists unless it is one nested already. A list reads in one direction,
  // its first letter's, so its markers stay on its side.
  function list(l, href, nested) {
    const items = listOf(l.items).map(item => el('li', ...runs(item.runs, href),
      ...(nested ? [] : listOf(item.lists).map(sub => list(sub, href, true)))));
    const node = own(el(l.ordered === true ? 'ol' : 'ul', ...items));
    if (l.ordered === true && Number.isInteger(l.start)) {
      node.start = l.start;
    }
    return node;
  }

  // block is one of the answer's blocks: a list, code, which reads left to
  // right whatever the answer's direction, or a paragraph.
  function block(b, href) {
    if (b.type === 'list') {
      return list(b, href, false);
    }
    if (b.type !== 'code') {
      return own(el('p', ...runs(b.runs, href)));
    }
    const pre = el('pre', ...runs(b.runs, href));
    pre.dir = 'ltr';
    return pre;
  }

  answer.addEventListener('curio:answer', function (event) {
    const blocks = event.detail.blocks;
    const href = event.detail.href;
    if (Array.isArray(blocks) && typeof href === 'function') {
      answer.replaceChildren(...blocks.map(b => block(b, href)));
    }
  });
})();
