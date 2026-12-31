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

  function readerOn() {
    return root.getAttribute('reader-mode') === 'on';
  }

  // Toggle buttons expose their state via aria-pressed and keep an
  // action-oriented accessible name that matches the current state.
  function syncHeaderButtons() {
    var util = QG.util;
    var dark = current() === 'dark';
    var themes = document.querySelectorAll('.darkmode');
    for (var i = 0; i < themes.length; i++) {
      themes[i].setAttribute('aria-pressed', dark ? 'true' : 'false');
      themes[i].setAttribute('aria-label', dark
        ? util.pick('Switch to light mode', '切换到浅色模式')
        : util.pick('Switch to dark mode', '切换到深色模式'));
    }
    var on = readerOn();
    var readers = document.querySelectorAll('.readermode');
    for (var r = 0; r < readers.length; r++) {
      readers[r].setAttribute('aria-pressed', on ? 'true' : 'false');
      readers[r].setAttribute('aria-label', on
        ? util.pick('Exit reader mode', '退出阅读模式')
        : util.pick('Enter reader mode', '进入阅读模式'));
    }
  }

  function set(theme) {
    root.setAttribute('saved-theme', theme);
    QG.util.storageSet(THEME_KEY, theme);
    syncCodeTheme();
    syncHeaderButtons();
    if (QG.graph) QG.graph.redraw();
    if (QG.media) QG.media.rerenderMermaid();
  }

  function setReader(on) {
    root.setAttribute('reader-mode', on ? 'on' : 'off');
    syncHeaderButtons();
    applyReaderInert();
    if (on) {
      var active = document.activeElement;
      if (active && active.closest && active.closest('.sidebar[inert]')) {
        if (active.blur) active.blur();
      }
    }
  }

  // Opacity alone leaves the sidebars in the accessibility tree and the tab
  // order. Mark them inert while reader mode hides them, and lift that when
  // the pointer enters the sidebar box (an inert element cannot match :hover,
  // so the position is tracked from document-level mousemove events instead).
  function applyReaderInert() {
    var on = readerOn();
    var mobile = window.matchMedia
      ? window.matchMedia('(max-width: 800px)').matches
      : window.innerWidth <= 800;
    var bars = document.querySelectorAll('.sidebar.left, .sidebar.right');
    for (var i = 0; i < bars.length; i++) {
      var bar = bars[i];
      if (!on) bar.classList.remove('qg-reveal');
      var isMobileBar = mobile && bar.classList.contains('left');
      var hidden = on && !isMobileBar && !bar.classList.contains('qg-reveal');
      if (hidden) bar.setAttribute('inert', '');
      else bar.removeAttribute('inert');
    }
  }

  function setupReaderHover() {
    document.addEventListener('mousemove', function (e) {
      if (!readerOn()) return;
      var mobile = window.matchMedia
        ? window.matchMedia('(max-width: 800px)').matches
        : window.innerWidth <= 800;
      var bars = document.querySelectorAll('.sidebar.left, .sidebar.right');
      for (var i = 0; i < bars.length; i++) {
        var bar = bars[i];
        if (mobile && bar.classList.contains('left')) continue;
        // The search dialog is open inside this sidebar; keep it revealed.
        if (bar.dataset.searchReveal === '1') continue;
        var r = bar.getBoundingClientRect();
        var inside = r.width > 0 && r.height > 0 &&
          e.clientX >= r.left && e.clientX <= r.right &&
          e.clientY >= r.top && e.clientY <= r.bottom;
        if (inside === bar.classList.contains('qg-reveal')) continue;
        bar.classList.toggle('qg-reveal', inside);
        applyReaderInert();
      }
    });
    document.addEventListener('mouseleave', function () {
      if (!readerOn()) return;
      var bars = document.querySelectorAll('.sidebar.qg-reveal');
      for (var i = 0; i < bars.length; i++) {
        if (bars[i].dataset.searchReveal === '1') continue;
        bars[i].classList.remove('qg-reveal');
      }
      applyReaderInert();
    });
    window.addEventListener('resize', applyReaderInert);
  }

  // Called after every page swap: buttons are new DOM elements, so each one is
  // bound once (dataset flag) and then left alone; their ARIA state is
  // resynced on every call because the DOM was replaced.
  // Inert hidden sidebars would trap a keyboard user: the reader-mode button
  // itself sits in the sidebar, so once the sidebars are inert there is no
  // keyboard way to toggle the mode back off. A Tab press reveals them (and
  // lifts inert) until the pointer takes over again.
  function setupReaderKeyboard() {
    document.addEventListener('keydown', function (e) {
      if (e.key !== 'Tab' || !readerOn()) return;
      var bars = document.querySelectorAll('.sidebar.left, .sidebar.right');
      for (var i = 0; i < bars.length; i++) {
        bars[i].classList.add('qg-reveal');
        bars[i].removeAttribute('inert');
      }
    });
  }

  function bindHeaderButtons() {
    if (!bindHeaderButtons.hoverBound) {
      bindHeaderButtons.hoverBound = true;
      setupReaderHover();
      setupReaderKeyboard();
    }
    applyReaderInert();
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
        setReader(!readerOn());
      });
    }
    syncHeaderButtons();
  }

  QG.theme = {
    current: current,
    set: set,
    syncCodeTheme: syncCodeTheme,
    syncHeaderButtons: syncHeaderButtons,
    bindHeaderButtons: bindHeaderButtons,
    readerOn: readerOn,
    setReader: setReader,
    applyReaderInert: applyReaderInert
  };
})();
