/* quartz-go front-end entry point.
 *
 * Loaded last. The qg-*.js modules register themselves on window.__qg (see
 * qg-core.js); this file wires up one-time global listeners and defines the
 * afterNav() sequence that runs on first load and after every SPA page swap.
 */
(function () {
  'use strict';

  var QG = window.__qg;
  var root = document.documentElement;

  // Runs after the initial document is ready and after each SPA navigation
  // replaced #quartz-root. Order matters: the theme is applied before graph
  // canvases are created, and search is bound before media/graph work starts
  // (search index loading is the user-visible long pole).
  function afterNav() {
    QG.theme.bindHeaderButtons();
    QG.theme.syncCodeTheme();
    QG.ui.markActiveTree();
    QG.ui.setupExplorer();
    QG.search.setup();
    QG.media.renderMath(document);
    QG.media.renderMermaid(document);
    QG.graph.initGraphs();
    QG.ui.setupTocScrollSpy();
    QG.ui.setupClipboard();
    QG.ui.setupCanvas();
    QG.ui.wrapTables(document);
    QG.ui.syncTopbarHeight();
  }

  function init() {
    if (!root.hasAttribute('reader-mode')) root.setAttribute('reader-mode', 'off');
    // One-time document/window listeners; page-specific behaviour is re-bound
    // by afterNav() on every page.
    QG.preview.init();
    QG.search.init();
    QG.graph.init();
    QG.ui.init();
    QG.spa.init(afterNav);
    afterNav();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
