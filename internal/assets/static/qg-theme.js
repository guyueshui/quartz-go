/* quartz-go front-end: theme and reader-mode controls.
 *
 * The theme itself lives on <html saved-theme="..."> (set by the inline head
 * script before first paint). This module keeps the persisted value, code
 * highlighting classes, graph canvases and Mermaid diagrams in sync.
 */
(function () {
  'use strict';

  var QG = window.__qg || (window.__qg = {});
  var root = document.documentElement;
  var THEME_KEY = 'theme';

  function current() {
    return root.getAttribute('saved-theme') || 'light';
  }

  function syncCodeTheme() {
    var dark = current() === 'dark';
    var nodes = document.querySelectorAll('.chroma.light, .chroma.dark');
    for (var i = 0; i < nodes.length; i++) {
      nodes[i].classList.toggle('dark', dark);
      nodes[i].classList.toggle('light', !dark);
    }
  }

  function set(theme) {
    root.setAttribute('saved-theme', theme);
    QG.util.storageSet(THEME_KEY, theme);
    syncCodeTheme();
    if (QG.graph) QG.graph.redraw();
    if (QG.media) QG.media.rerenderMermaid();
  }

  // Called after every page swap: buttons are new DOM elements, so each one is
  // bound once (dataset flag) and then left alone.
  function bindHeaderButtons() {
    var themes = document.querySelectorAll('.darkmode');
    for (var i = 0; i < themes.length; i++) {
      if (themes[i].dataset.qgBound === '1') continue;
      themes[i].dataset.qgBound = '1';
      themes[i].addEventListener('click', function () {
        set(current() === 'dark' ? 'light' : 'dark');
      });
    }
    var readers = document.querySelectorAll('.readermode');
    for (var r = 0; r < readers.length; r++) {
      if (readers[r].dataset.qgBound === '1') continue;
      readers[r].dataset.qgBound = '1';
      readers[r].addEventListener('click', function () {
        var on = root.getAttribute('reader-mode') === 'on';
        root.setAttribute('reader-mode', on ? 'off' : 'on');
      });
    }
  }

  QG.theme = {
    current: current,
    set: set,
    syncCodeTheme: syncCodeTheme,
    bindHeaderButtons: bindHeaderButtons
  };
})();
