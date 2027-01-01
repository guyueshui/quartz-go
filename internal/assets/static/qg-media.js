/* quartz-go front-end: math (KaTeX) and diagrams (Mermaid).
 *
 * Both libraries are optional per page and can also be loaded lazily after an
 * SPA navigation, so rendering goes through ensure* helpers. Mermaid is
 * re-rendered from its stored source when the theme changes.
 */
(function () {
  'use strict';

  var QG = window.__qg || (window.__qg = {});
  var util = QG.util;

  function each(list, fn) {
    for (var i = 0; i < list.length; i++) fn(list[i], i);
  }

  // ------------------------------------------------------------- KaTeX
  var katexPromise = null;

  function ensureKatex() {
    if (window.katex) return Promise.resolve();
    if (katexPromise) return katexPromise;
    katexPromise = new Promise(function (resolve) {
      util.loadStyle(util.baseStatic() + 'katex/katex.min.css');
      util.loadScript(util.baseStatic() + 'katex/katex.min.js').then(resolve, function () {
        katexPromise = null;
        resolve();
      });
    });
    return katexPromise;
  }

  function renderMath(scope) {
    var nodes = (scope || document).querySelectorAll('.math.math-inline, .math.math-display');
    if (!nodes.length) return;
    ensureKatex().then(function () {
      if (!window.katex) return;
      each(nodes, function (el) {
        if (el.dataset.rendered === '1' || !el.isConnected) return;
        var tex = el.textContent;
        try {
          window.katex.render(tex, el, {
            displayMode: el.classList.contains('math-display'),
            throwOnError: false
          });
          el.dataset.rendered = '1';
        } catch (e) {}
      });
    });
  }

  // ------------------------------------------------------------ Mermaid
  var mermaidPromise = null;
  var mermaidPending = new WeakSet();

  // Returns a promise that resolves once the script had its chance to load.
  function loadMermaid() {
    if (window.mermaid) return Promise.resolve();
    if (mermaidPromise) return mermaidPromise;
    mermaidPromise = util.loadScript(util.baseStatic() + 'mermaid/mermaid.min.js').catch(function () {
      mermaidPromise = null;
    });
    return mermaidPromise;
  }

  function release(list) {
    each(list, function (node) { mermaidPending.delete(node); });
  }

  // Mermaid derives several internal element ids from its own counter; giving
  // each container a stable, page-unique id keeps them distinct across the
  // host page, the popover and the search preview (the latter two clone the
  // same source page). Existing ids are preserved.
  var mermaidSeq = 0;

  function ensureMermaidID(node) {
    if (node.id) return;
    mermaidSeq++;
    node.id = 'qg-mermaid-' + mermaidSeq;
  }

  // Collects `.mermaid` nodes that are neither rendered nor already scheduled.
  // Mermaid skips nodes that carry data-processed, so that attribute is left
  // entirely to Mermaid itself; an in-flight WeakSet prevents double runs.
  function isSVGNode(n) {
    return n.ownerSVGElement != null || (n.tagName && n.tagName.toLowerCase() === 'svg');
  }

  function collect(scope) {
    var list = [];
    each((scope || document).querySelectorAll('.mermaid'), function (n) {
      if (!n.isConnected) return;
      // Mermaid puts class="mermaid" on its rendered <svg> too (including
      // the root <svg>, whose ownerSVGElement is null); never treat that
      // output as a diagram source again.
      if (isSVGNode(n)) return;
      if (n.hasAttribute('data-processed') || mermaidPending.has(n)) return;
      ensureMermaidID(n);
      mermaidPending.add(n);
      list.push(n);
    });
    return list;
  }

  function execute(list) {
    // Cache the source before Mermaid replaces the node content with an <svg>;
    // theme switches restore this text and render again.
    each(list, function (node) {
      if (node.__qgMermaidSource == null) node.__qgMermaidSource = node.textContent;
    });
    try {
      // Mermaid restarts its internal `mermaid-N` numbering for every run, so
      // a second run (preview, then main page) would reuse ids already present
      // in the document. deterministicIDs with a seed whose *length* is the
      // next free index keeps each generated svg id unique.
      var next = 0;
      each(document.querySelectorAll('[id^="mermaid-"]'), function (el) {
        var m = /^mermaid-(\d+)$/.exec(el.id);
        if (m) next = Math.max(next, parseInt(m[1], 10) + 1);
      });
      window.mermaid.initialize({
        startOnLoad: false,
        theme: QG.theme.current() === 'dark' ? 'dark' : 'default',
        deterministicIds: true,
        deterministicIDSeed: new Array(next + 1).join('x')
      });
    } catch (e) {
      release(list);
      return;
    }
    var result;
    try {
      if (window.mermaid.runAsync) {
        result = window.mermaid.runAsync({ nodes: list });
      } else {
        result = window.mermaid.run({ nodes: list });
      }
    } catch (e) {
      release(list);
      return;
    }
    // mermaid.run/runAsync report failures through the returned promise.
    Promise.resolve(result).then(function () { release(list); }, function () { release(list); });
  }

  // Mermaid's bundle schedules its own startOnLoad pass as a microtask when it
  // is loaded dynamically, which runs *before* our loadScript().then(). That
  // pass would render our nodes without caching their source text, so a later
  // theme switch would have nothing to re-render (and would restore SVG label
  // text as if it were source). Mark nodes as processed while the script is
  // loading so Mermaid's auto-run skips them; execute() clears the mark right
  // before the explicit run.
  var LOAD_GUARD = 'qg-loading';

  function guard(list) {
    each(list, function (node) { node.setAttribute('data-processed', LOAD_GUARD); });
  }

  function unguard(list) {
    each(list, function (node) {
      if (node.getAttribute('data-processed') === LOAD_GUARD) node.removeAttribute('data-processed');
    });
  }

  function renderMermaid(scope) {
    var list = collect(scope);
    if (!list.length) return;
    // Only a script that still has to be fetched can fire the auto-run pass.
    if (!window.mermaid) guard(list);
    loadMermaid().then(function () {
      if (!window.mermaid) { unguard(list); release(list); return; }
      unguard(list);
      var connected = list.filter(function (node) { return node.isConnected; });
      release(list.filter(function (node) { return connected.indexOf(node) < 0; }));
      if (connected.length) execute(connected);
    });
  }

  // Restores the Mermaid source and renders every diagram again, e.g. after a
  // light/dark switch.
  function rerenderMermaid() {
    var any = false;
    each(document.querySelectorAll('.mermaid'), function (n) {
      if (isSVGNode(n)) return;
      if (mermaidPending.has(n) || n.__qgMermaidSource == null) return;
      n.textContent = n.__qgMermaidSource;
      n.removeAttribute('data-processed');
      any = true;
    });
    if (any) renderMermaid(document);
  }

  QG.media = {
    renderMath: renderMath,
    renderMermaid: renderMermaid,
    rerenderMermaid: rerenderMermaid
  };
})();
