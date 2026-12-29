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
      for (var i = 0; i < nodes.length; i++) {
        var el = nodes[i];
        if (el.dataset.rendered === '1' || !el.isConnected) continue;
        var tex = el.textContent;
        try {
          window.katex.render(tex, el, {
            displayMode: el.classList.contains('math-display'),
            throwOnError: false
          });
          el.dataset.rendered = '1';
        } catch (e) {}
      }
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
    for (var i = 0; i < list.length; i++) mermaidPending.delete(list[i]);
  }

  // Collects `.mermaid` nodes that are neither rendered nor already scheduled.
  // Mermaid skips nodes that carry data-processed, so that attribute is left
  // entirely to Mermaid itself; an in-flight WeakSet prevents double runs.
  function collect(scope) {
    var nodes = (scope || document).querySelectorAll('.mermaid');
    var list = [];
    for (var i = 0; i < nodes.length; i++) {
      var n = nodes[i];
      if (!n.isConnected) continue;
      // Mermaid puts class="mermaid" on its rendered <svg> too; never treat
      // that output as a diagram source again.
      if (n.ownerSVGElement) continue;
      if (n.hasAttribute('data-processed') || mermaidPending.has(n)) continue;
      mermaidPending.add(n);
      list.push(n);
    }
    return list;
  }

  function execute(list) {
    // Cache the source before Mermaid replaces the node content with an <svg>;
    // theme switches restore this text and render again.
    for (var i = 0; i < list.length; i++) {
      if (list[i].__qgMermaidSource == null) list[i].__qgMermaidSource = list[i].textContent;
    }
    try {
      window.mermaid.initialize({
        startOnLoad: false,
        theme: QG.theme.current() === 'dark' ? 'dark' : 'default'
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

  function renderMermaid(scope) {
    var list = collect(scope);
    if (!list.length) return;
    loadMermaid().then(function () {
      if (!window.mermaid) { release(list); return; }
      var connected = [];
      for (var i = 0; i < list.length; i++) {
        if (list[i].isConnected) connected.push(list[i]);
      }
      release(list.filter(function (n) { return connected.indexOf(n) < 0; }));
      if (connected.length) execute(connected);
    });
  }

  // Restores the Mermaid source and renders every diagram again, e.g. after a
  // light/dark switch.
  function rerenderMermaid() {
    var nodes = document.querySelectorAll('.mermaid');
    var any = false;
    for (var i = 0; i < nodes.length; i++) {
      var n = nodes[i];
      if (n.ownerSVGElement) continue;
      if (mermaidPending.has(n) || n.__qgMermaidSource == null) continue;
      n.textContent = n.__qgMermaidSource;
      n.removeAttribute('data-processed');
      any = true;
    }
    if (any) renderMermaid(document);
  }

  QG.media = {
    renderMath: renderMath,
    renderMermaid: renderMermaid,
    rerenderMermaid: rerenderMermaid
  };
})();
