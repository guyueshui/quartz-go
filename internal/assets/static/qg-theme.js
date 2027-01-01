/* quartz-go front-end: theme and reader-mode controls.
 *
 * The theme itself lives on <html saved-theme="..."> (set by the inline head
 * script before first paint). This module keeps the persisted value, code
 * highlighting classes, graph canvases and Mermaid diagrams in sync.
 */
(function () {
  'use strict';

  var QG = window.__qg || (window.__qg = {});
  var util = QG.util;
  var root = document.documentElement;
  var THEME_KEY = 'theme';
  var each = util.each;
  var isMobileLayout = util.isMobileLayout;

  function sidebarBars() {
    return document.querySelectorAll('.sidebar.left, .sidebar.right');
  }

  function current() {
    return root.getAttribute('saved-theme') || 'light';
  }

  // Toggle button state: aria-pressed reflects the mode, and the accessible
  // name is the action a click performs.
  function syncToggleButtons(selector, pressed, onLabel, offLabel) {
    each(document.querySelectorAll(selector), function (btn) {
      btn.setAttribute('aria-pressed', pressed ? 'true' : 'false');
      btn.setAttribute('aria-label', pressed ? onLabel : offLabel);
    });
  }

  function syncCodeTheme() {
    var dark = current() === 'dark';
    each(document.querySelectorAll('.chroma.light, .chroma.dark'), function (node) {
      node.classList.toggle('dark', dark);
      node.classList.toggle('light', !dark);
    });
  }

  function readerOn() {
    return root.getAttribute('reader-mode') === 'on';
  }

  // Toggle buttons expose their state via aria-pressed and keep an
  // action-oriented accessible name that matches the current state.
  function syncHeaderButtons() {
    syncToggleButtons('.darkmode', current() === 'dark',
      util.pick('Switch to light mode', '切换到浅色模式'),
      util.pick('Switch to dark mode', '切换到深色模式'));
    syncToggleButtons('.readermode', readerOn(),
      util.pick('Exit reader mode', '退出阅读模式'),
      util.pick('Enter reader mode', '进入阅读模式'));
  }

  function set(theme) {
    root.setAttribute('saved-theme', theme);
    util.storageSet(THEME_KEY, theme);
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
    var mobile = isMobileLayout();
    each(sidebarBars(), function (bar) {
      if (!on) bar.classList.remove('qg-reveal');
      var isMobileBar = mobile && bar.classList.contains('left');
      var hidden = on && !isMobileBar && !bar.classList.contains('qg-reveal');
      if (hidden) bar.setAttribute('inert', '');
      else bar.removeAttribute('inert');
    });
  }

  function setupReaderHover() {
    document.addEventListener('mousemove', function (e) {
      if (!readerOn()) return;
      var mobile = isMobileLayout();
      each(sidebarBars(), function (bar) {
        if (mobile && bar.classList.contains('left')) return;
        // The search dialog is open inside this sidebar; keep it revealed.
        if (bar.dataset.searchReveal === '1') return;
        var r = bar.getBoundingClientRect();
        var inside = r.width > 0 && r.height > 0 &&
          e.clientX >= r.left && e.clientX <= r.right &&
          e.clientY >= r.top && e.clientY <= r.bottom;
        if (inside === bar.classList.contains('qg-reveal')) return;
        bar.classList.toggle('qg-reveal', inside);
        applyReaderInert();
      });
    });
    document.addEventListener('mouseleave', function () {
      if (!readerOn()) return;
      each(document.querySelectorAll('.sidebar.qg-reveal'), function (bar) {
        if (bar.dataset.searchReveal === '1') return;
        bar.classList.remove('qg-reveal');
      });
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
      each(sidebarBars(), function (bar) {
        bar.classList.add('qg-reveal');
        bar.removeAttribute('inert');
      });
    });
  }

  // Binds one click handler per matching element. afterNav() may run again on
  // the same DOM (or after a swap replaced it), so the dataset flag guards
  // against double-binding while fresh elements still get bound.
  function bindOnce(selector, handler) {
    each(document.querySelectorAll(selector), function (el) {
      if (el.dataset.qgBound === '1') return;
      el.dataset.qgBound = '1';
      el.addEventListener('click', handler);
    });
  }

  function bindHeaderButtons() {
    if (!bindHeaderButtons.hoverBound) {
      bindHeaderButtons.hoverBound = true;
      setupReaderHover();
      setupReaderKeyboard();
    }
    applyReaderInert();
    bindOnce('.darkmode', function () {
      set(current() === 'dark' ? 'light' : 'dark');
    });
    bindOnce('.readermode', function () {
      setReader(!readerOn());
    });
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
