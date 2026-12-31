/* quartz-go front-end: page-level interactions that are not SPA/search/graph.
 *
 * Callouts, TOC folding + scroll spy, Explorer (folder state, active item),
 * code-block copy buttons, Canvas pan/zoom and markdown table wrapping.
 */
(function () {
  'use strict';

  var QG = window.__qg || (window.__qg = {});
  var util = QG.util;

  var tocObserver = null;
  var copySVG = '<svg aria-hidden="true" height="16" viewBox="0 0 16 16" width="16"><path fill-rule="evenodd" d="M0 6.75C0 5.784.784 5 1.75 5h1.5a.75.75 0 010 1.5h-1.5a.25.25 0 00-.25.25v7.5c0 .138.112.25.25.25h7.5a.25.25 0 00.25-.25v-1.5a.75.75 0 011.5 0v1.5A1.75 1.75 0 019.25 16h-7.5A1.75 1.75 0 010 14.25v-7.5z"></path><path fill-rule="evenodd" d="M5 1.75C5 .784 5.784 0 6.75 0h7.5C15.216 0 16 .784 16 1.75v7.5A1.75 1.75 0 0114.25 11h-7.5A1.75 1.75 0 015 9.25v-7.5zm1.75-.25a.25.25 0 00-.25.25v7.5c0 .138.112.25.25.25h7.5a.25.25 0 00.25-.25v-7.5a.25.25 0 00-.25-.25h-7.5z"></path></svg>';
  var checkSVG = '<svg aria-hidden="true" height="16" viewBox="0 0 16 16" width="16"><path fill-rule="evenodd" fill="rgb(63, 185, 80)" d="M13.78 4.22a.75.75 0 010 1.06l-7.25 7.25a.75.75 0 01-1.06 0L2.22 9.28a.75.75 0 011.06-1.06L6 10.94l6.72-6.72a.75.75 0 011.06 0z"></path></svg>';

  // ------------------------------------------------------ click delegation
  // Bases multi-view tabs: scoped to the nearest .bases-page so top-level
  // pages and embedded bases (possibly several per page) switch independently.
  // Top-level Base pages mirror the selected view in the URL (`?view=<id>`),
  // which survives a reload or a shared link. Embedded Bases never touch the
  // URL. A query parameter (rather than a hash) keeps SPA hash handling and
  // scrollToHash out of it: the URL changes but no anchor navigation happens.
  function isTopLevelBase(page) {
    return !!page && !page.closest('.bases-embed');
  }

  function syncBasesViewURL(page, id) {
    if (!isTopLevelBase(page) || !window.history || !history.replaceState) return;
    try {
      var url = new URL(window.location.href);
      if (!id || id === '0') url.searchParams.delete('view');
      else url.searchParams.set('view', id);
      history.replaceState(history.state, '', url.pathname + url.search + url.hash);
    } catch (e) {}
  }

  function selectBasesTab(page, tab, skipURL) {
    var id = tab.getAttribute('data-bases-tab');
    if (id === null) return;
    var tabs = page.querySelectorAll('.bases-tab');
    for (var i = 0; i < tabs.length; i++) {
      var active = tabs[i].getAttribute('data-bases-tab') === id;
      tabs[i].classList.toggle('is-active', active);
      tabs[i].setAttribute('aria-selected', active ? 'true' : 'false');
      // Roving tabindex: only the selected tab participates in the Tab order;
      // Left/Right arrows move between tabs.
      tabs[i].setAttribute('tabindex', active ? '0' : '-1');
    }
    var panels = page.querySelectorAll('[data-bases-panel]');
    for (var j = 0; j < panels.length; j++) {
      panels[j].hidden = panels[j].getAttribute('data-bases-panel') !== id;
    }
    if (!skipURL) syncBasesViewURL(page, id);
  }

  // Restores the view named by the page URL after load or SPA navigation and
  // canonicalises the query parameter to match the displayed view: view 0 is
  // represented by no `view` parameter (the same form syncBasesViewURL
  // writes), while values that match no rendered view fall back to view 0.
  // Called from setupCanvas(), which afterNav() runs on every page swap.
  function restoreBasesViewFromURL() {
    var params;
    try { params = new URLSearchParams(window.location.search); } catch (e) { return; }
    var want = params.get('view');
    var pages = document.querySelectorAll('.bases-page');
    var page = null;
    for (var i = 0; i < pages.length; i++) {
      if (isTopLevelBase(pages[i])) { page = pages[i]; break; }
    }
    if (!page) return;
    var selected = '0';
    if (want !== null && /^\d+$/.test(want)) {
      var id = String(parseInt(want, 10));
      var tabs = page.querySelectorAll('.bases-tab');
      for (var j = 0; j < tabs.length; j++) {
        if (tabs[j].getAttribute('data-bases-tab') === id) {
          selectBasesTab(page, tabs[j], true);
          selected = id;
          break;
        }
      }
    }
    var canonical = selected === '0' ? null : selected;
    if (want !== null && want !== canonical) syncBasesViewURL(page, selected);
  }

  function init() {
    document.addEventListener('click', function (e) {
      var t = e.target;
      if (!t || !t.closest) return;

      // Bases view tabs
      var basesTab = t.closest('.bases-tab');
      if (basesTab) {
        var basesPage = basesTab.closest('.bases-page');
        if (basesPage) selectBasesTab(basesPage, basesTab);
        return;
      }

      // callouts: clicking the title or the fold button toggles the body
      var calloutTitle = t.closest('.callout-title');
      if (t.closest('.fold-callout-icon') || calloutTitle) {
        if (calloutTitle && t.closest('a')) return; // links inside titles keep working
        var callout = t.closest('.callout.is-collapsible');
        if (callout) {
          callout.classList.toggle('is-collapsed');
          var calloutContent = callout.querySelector('.callout-content');
          if (calloutContent) {
            calloutContent.style.gridTemplateRows = callout.classList.contains('is-collapsed') ? '0fr' : '1fr';
          }
          var foldBtn = callout.querySelector('.fold-callout-icon');
          if (foldBtn) {
            foldBtn.setAttribute('aria-expanded', callout.classList.contains('is-collapsed') ? 'false' : 'true');
          }
        }
        return;
      }

      // TOC header
      var tocBtn = t.closest('.toc-header');
      if (tocBtn) {
        tocBtn.classList.toggle('collapsed');
        tocBtn.setAttribute('aria-expanded', tocBtn.getAttribute('aria-expanded') === 'true' ? 'false' : 'true');
        var tocContent = tocBtn.nextElementSibling;
        if (tocContent) {
          tocContent.classList.toggle('collapsed');
          // Collapsed TOC links are hidden with visibility:hidden; inert keeps
          // them out of the tab order as well.
          if (tocContent.classList.contains('collapsed')) tocContent.setAttribute('inert', '');
          else tocContent.removeAttribute('inert');
        }
        return;
      }

      // Explorer folder rows
      var folderIcon = t.closest('.folder-icon');
      if (folderIcon) {
        var folder = folderIcon.closest('.folder-container');
        if (folder) {
          folder.classList.toggle('collapsed');
          var outer = folder.nextElementSibling;
          if (outer) {
            outer.classList.toggle('open');
            var expanded = outer.classList.contains('open');
            folderIcon.setAttribute('aria-expanded', String(expanded));
            saveFolderState(folder.dataset.folderpath, !expanded);
          }
        }
        return;
      }

      // Explorer / mobile explorer toggle
      var expBtn = t.closest('.explorer-toggle');
      if (expBtn) {
        var explorer = expBtn.closest('.explorer');
        if (explorer) {
          explorer.classList.toggle('collapsed');
          syncExplorerAria(explorer);
        }
      }
    });

    // On narrow screens the Explorer is a full-screen overlay. Picking a link
    // inside it should dismiss it (and release the scroll lock) even when the
    // click is handled without an SPA swap.
    document.addEventListener('click', function (e) {
      var t = e.target;
      if (!t || !t.closest) return;
      var link = t.closest('.explorer-content a');
      if (!link) return;
      var explorer = link.closest('.explorer');
      if (!explorer || !isMobileLayout()) return;
      explorer.classList.add('collapsed');
      syncExplorerAria(explorer);
    });

    window.addEventListener('resize', function () {
      var explorer = document.querySelector('.explorer');
      if (explorer) syncExplorerAria(explorer);
      else document.body.classList.remove('explorer-open');
      syncTopbarHeight();
    });

    // Left/Right arrows move between tabs and activate them (roving focus).
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && isMobileLayout() && document.body.classList.contains('explorer-open')) {
        var explorer = document.querySelector('.explorer');
        if (explorer) {
          explorer.classList.add('collapsed');
          syncExplorerAria(explorer);
          e.preventDefault();
        }
        return;
      }
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
      var tab = e.target && e.target.closest ? e.target.closest('.bases-tab') : null;
      if (!tab) return;
      var page = tab.closest('.bases-page');
      if (!page) return;
      var tabs = page.querySelectorAll('.bases-tab');
      if (tabs.length < 2) return;
      var idx = Array.prototype.indexOf.call(tabs, tab);
      if (idx < 0) return;
      var next = (idx + (e.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length;
      e.preventDefault();
      tabs[next].focus();
      selectBasesTab(page, tabs[next]);
    });
  }

  // --------------------------------------------------------- explorer
  var MOBILE_QUERY = '(max-width: 800px)';

  function isMobileLayout() {
    return window.matchMedia ? window.matchMedia(MOBILE_QUERY).matches : window.innerWidth <= 800;
  }

  // The mobile toggle and the desktop fold button share `.explorer-toggle`;
  // both carry aria-expanded and must agree with the `.collapsed` state. The
  // mobile overlay also locks page scrolling and behaves like a modal dialog:
  // the rest of the page is inert while it is open.
  function syncExplorerAria(explorer) {
    if (!explorer) return;
    var expanded = !explorer.classList.contains('collapsed');
    var toggles = explorer.querySelectorAll('.explorer-toggle');
    for (var i = 0; i < toggles.length; i++) toggles[i].setAttribute('aria-expanded', String(expanded));
    var mobileToggle = explorer.querySelector('.explorer-toggle[data-mobile="true"]');
    var wasLocked = document.body.classList.contains('explorer-open');
    var locked = !!mobileToggle && isMobileLayout() && expanded;
    document.body.classList.toggle('explorer-open', locked);

    // Modal semantics for the mobile drawer.
    var content = explorer.querySelector('.explorer-content');
    if (content) {
      if (locked) {
        if (!content.hasAttribute('data-qg-role')) {
          content.setAttribute('data-qg-role', content.getAttribute('role') || '');
        }
        content.setAttribute('role', 'dialog');
        content.setAttribute('aria-modal', 'true');
        content.setAttribute('aria-label', util.pick('Explorer', '探索'));
      } else if (content.hasAttribute('data-qg-role')) {
        var saved = content.getAttribute('data-qg-role');
        if (saved) content.setAttribute('role', saved);
        else content.removeAttribute('role');
        content.removeAttribute('aria-modal');
        content.removeAttribute('aria-label');
        content.removeAttribute('data-qg-role');
      }
    }

    var root = document.getElementById('quartz-root');
    if (root) {
      var others = root.querySelectorAll('.center, .sidebar.right, .sidebar.left > *:not(.explorer)');
      for (var j = 0; j < others.length; j++) {
        if (locked) {
          others[j].setAttribute('inert', '');
          others[j].setAttribute('data-explorer-inert', '1');
        } else if (others[j].getAttribute('data-explorer-inert') === '1') {
          others[j].removeAttribute('inert');
          others[j].removeAttribute('data-explorer-inert');
        }
      }
    }

    if (locked && !wasLocked) {
      // Move focus into the drawer so keyboard and screen-reader users land on
      // its content instead of the inert page behind it.
      var target = content ? content.querySelector('a, button') : null;
      if (target) {
        try { target.focus({ preventScroll: true }); } catch (e) { target.focus(); }
      }
    } else if (!locked && wasLocked && mobileToggle) {
      // Return focus to the toggle that opened the drawer.
      try { mobileToggle.focus({ preventScroll: true }); } catch (e) { mobileToggle.focus(); }
    }
  }

  function saveFolderState(path, collapsed) {
    if (!path) return;
    try {
      var state = JSON.parse(util.storageGet('fileTree') || '[]');
      if (!Array.isArray(state)) state = [];
      state = state.filter(function (s) { return s.path !== path; });
      state.push({ path: path, collapsed: !!collapsed });
      util.storageSet('fileTree', JSON.stringify(state));
    } catch (e) {}
  }

  function restoreFolderState() {
    var state = [];
    try { state = JSON.parse(util.storageGet('fileTree') || '[]'); } catch (e) {}
    if (!Array.isArray(state)) return;
    var map = {};
    state.forEach(function (s) { map[s.path] = !!s.collapsed; });
    var containers = document.querySelectorAll('.folder-container[data-folderpath]');
    for (var i = 0; i < containers.length; i++) {
      var p = containers[i].dataset.folderpath;
      if (!Object.prototype.hasOwnProperty.call(map, p)) continue;
      var outer = containers[i].nextElementSibling;
      if (!outer) continue;
      if (map[p]) outer.classList.remove('open'); else outer.classList.add('open');
    }
    syncFolderAria();
  }

  // Folder rows are buttons; their aria-expanded mirrors the visible state of
  // the following .folder-outer list.
  function syncFolderAria() {
    var icons = document.querySelectorAll('.folder-icon');
    for (var i = 0; i < icons.length; i++) {
      var ic = icons[i];
      var folder = ic.closest('.folder-container');
      var outer = folder ? folder.nextElementSibling : null;
      if (outer) ic.setAttribute('aria-expanded', String(outer.classList.contains('open')));
    }
  }

  function normalizePath(p) {
    try { p = decodeURIComponent(p); } catch (e) {}
    if (p.length > 1) p = p.replace(/\/+$/, '');
    if (p.length > 1 && p.slice(-10) === '/index.html') p = p.slice(0, -10);
    if (p === '/index.html') p = '/';
    return p;
  }

  function markActiveTree() {
    var cur = normalizePath(location.pathname);
    var links = document.querySelectorAll('.explorer a[data-for]');
    for (var i = 0; i < links.length; i++) {
      var a = links[i];
      var u;
      try { u = new URL(a.href, location.href); } catch (e) { continue; }
      var active = normalizePath(u.pathname) === cur;
      a.classList.toggle('active', active);
      if (active) {
        var outer = a.closest('.folder-outer');
        while (outer) {
          outer.classList.add('open');
          outer = outer.parentElement ? outer.parentElement.closest('.folder-outer') : null;
        }
      }
    }
    syncFolderAria();
  }

  function setupExplorer() {
    var explorer = document.querySelector('.explorer');
    if (!explorer) return;
    // The template hides the mobile tree behind .hide-until-loaded to avoid a
    // flash before JS runs. Without removing it the mobile toggle can never
    // open the tree (the CSS sibling rule keeps display:none).
    var hidden = explorer.querySelectorAll('.hide-until-loaded');
    for (var i = 0; i < hidden.length; i++) hidden[i].classList.remove('hide-until-loaded');
    if (isMobileLayout()) explorer.classList.add('collapsed');
    restoreFolderState();
    syncFolderAria();
    syncExplorerAria(explorer);
  }

  // --------------------------------------------------------- TOC scroll spy
  function setupTocScrollSpy() {
    if (!('IntersectionObserver' in window)) return;
    if (tocObserver) tocObserver.disconnect();
    // Map heading id -> TOC links once, avoiding selector escaping for ids
    // that contain quotes or other special characters.
    var linksBySlug = Object.create(null);
    var links = document.querySelectorAll('.toc a[data-for]');
    for (var i = 0; i < links.length; i++) {
      var key = links[i].getAttribute('data-for');
      if (!linksBySlug[key]) linksBySlug[key] = [];
      linksBySlug[key].push(links[i]);
    }
    tocObserver = new IntersectionObserver(function (entries) {
      for (var e = 0; e < entries.length; e++) {
        var entry = entries[e];
        var slug = entry.target.id;
        var els = linksBySlug[slug] || [];
        for (var j = 0; j < els.length; j++) {
          if (slug && entry.isIntersecting) els[j].classList.add('in-view');
          else if (slug) els[j].classList.remove('in-view');
        }
      }
    }, { rootMargin: '0px 0px -80% 0px' });
    var headers = document.querySelectorAll('h1[id], h2[id], h3[id], h4[id], h5[id], h6[id]');
    for (var h = 0; h < headers.length; h++) tocObserver.observe(headers[h]);
  }

  // -------------------------------------------------------------- clipboard
  // Copy source built from Chroma's `.line` spans. `innerText` double-spaces
  // lines (each span already ends in \n) and the old `replace(/\n\n/g, '\n')`
  // collapsed intentional blank lines along with that artifact.
  function codeBlockText(code) {
    var lines = code.querySelectorAll('.line');
    if (!lines.length) return code.innerText;
    var parts = [];
    var trailingNewline = false;
    for (var i = 0; i < lines.length; i++) {
      var text = lines[i].textContent;
      trailingNewline = text.charAt(text.length - 1) === '\n';
      if (trailingNewline) text = text.slice(0, -1);
      parts.push(text);
    }
    var out = parts.join('\n');
    return trailingNewline ? out + '\n' : out;
  }

  var toastTimer = null;

  // Visible, non-modal feedback for clipboard failures (for example an http
  // LAN origin where the async Clipboard API is absent).
  function showToast(message) {
    var toast = document.getElementById('qg-toast');
    if (!toast) {
      toast = document.createElement('div');
      toast.id = 'qg-toast';
      toast.className = 'qg-toast';
      toast.setAttribute('role', 'status');
      toast.setAttribute('aria-live', 'polite');
      document.body.appendChild(toast);
    }
    toast.textContent = message;
    toast.classList.add('qg-toast-visible');
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(function () {
      toast.classList.remove('qg-toast-visible');
      toastTimer = null;
    }, 2600);
  }

  // Legacy synchronous copy used when navigator.clipboard is unavailable
  // (insecure context) or rejects (permission / focus loss).
  function legacyCopy(text) {
    var prevFocus = document.activeElement;
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.setAttribute('aria-hidden', 'true');
    ta.style.position = 'fixed';
    ta.style.top = '0';
    ta.style.left = '-9999px';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    var ok = false;
    try {
      ta.focus();
      ta.select();
      ta.setSelectionRange(0, text.length);
      ok = document.execCommand('copy');
    } catch (e) {
      ok = false;
    }
    ta.remove();
    if (prevFocus && prevFocus.focus && prevFocus.isConnected) {
      try { prevFocus.focus({ preventScroll: true }); } catch (e) { try { prevFocus.focus(); } catch (e2) {} }
    }
    return ok;
  }

  // Resolves true on success; falls back to execCommand and reports failure
  // through `onFail`.
  function copyText(text, onSuccess, onFail) {
    function fallback() {
      if (legacyCopy(text)) onSuccess();
      else onFail();
    }
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(onSuccess, fallback);
        return;
      }
    } catch (e) {}
    fallback();
  }

  function setupClipboard() {
    var pres = document.querySelectorAll('pre');
    for (var i = 0; i < pres.length; i++) {
      var pre = pres[i];
      if (pre.querySelector('.clipboard-button')) continue;
      var code = pre.querySelector('code');
      // Mermaid renders an <svg> into its <code> element; there is no source
      // text left to copy, so it gets no copy button.
      if (!code || code.classList.contains('mermaid')) continue;
      var btn = document.createElement('button');
      btn.className = 'clipboard-button';
      btn.type = 'button';
      btn.setAttribute('aria-label', util.pick('Copy source', '复制源码'));
      btn.innerHTML = copySVG;
      btn.addEventListener('click', function (ev) {
        ev.preventDefault();
        ev.stopPropagation();
        var c = this.parentElement ? this.parentElement.querySelector('code') : null;
        var b = this;
        var src = c ? codeBlockText(c) : '';
        copyText(src, function () {
          b.innerHTML = checkSVG;
          b.setAttribute('aria-label', util.pick('Copied', '已复制'));
          setTimeout(function () {
            b.innerHTML = copySVG;
            b.setAttribute('aria-label', util.pick('Copy source', '复制源码'));
          }, 2000);
        }, function () {
          showToast(util.pick('Copy failed — select the text and copy manually.', '复制失败，请手动选择文本复制。'));
        });
      });
      pre.prepend(btn);
    }
  }

  // ----------------------------------------------------------------- canvas
  function setupCanvasContainer(container) {
    if (container.dataset.qgBound === '1') return;
    container.dataset.qgBound = '1';
    var vp = container.querySelector('.canvas-viewport');
    if (!vp) return;
    var w = parseFloat(container.dataset.width) || 800;
    var h = parseFloat(container.dataset.height) || 500;
    var minZ = parseFloat(container.dataset.minZoom) || 0.1;
    var maxZ = parseFloat(container.dataset.maxZoom) || 5;
    var st = { scale: 1, tx: 0, ty: 0 };

    function apply() {
      vp.style.transform = 'translate(' + st.tx + 'px, ' + st.ty + 'px) scale(' + st.scale + ')';
    }

    function fit() {
      var cw = container.clientWidth || 800;
      var ch = container.clientHeight || 500;
      var s = Math.min((cw - 48) / w, (ch - 48) / h);
      if (!isFinite(s) || s <= 0) s = 1;
      s = Math.max(minZ, Math.min(maxZ, s));
      st.scale = s;
      st.tx = (cw - w * s) / 2;
      st.ty = (ch - h * s) / 2;
      apply();
    }

    function zoomAt(px, py, factor) {
      var ns = Math.max(minZ, Math.min(maxZ, st.scale * factor));
      var k = ns / st.scale;
      st.tx = px - (px - st.tx) * k;
      st.ty = py - (py - st.ty) * k;
      st.scale = ns;
      apply();
    }

    fit();
    var pan = null;
    container.addEventListener('pointerdown', function (e) {
      if (e.button !== 0) return;
      if (e.target.closest && e.target.closest('a, button, .canvas-controls')) return;
      pan = { sx: e.clientX, sy: e.clientY, tx: st.tx, ty: st.ty };
      try { container.setPointerCapture(e.pointerId); } catch (err) {}
      container.classList.add('dragging');
    });
    container.addEventListener('pointermove', function (e) {
      if (!pan) return;
      st.tx = pan.tx + (e.clientX - pan.sx);
      st.ty = pan.ty + (e.clientY - pan.sy);
      apply();
    });
    function endPan(e) {
      if (!pan) return;
      pan = null;
      try { container.releasePointerCapture(e.pointerId); } catch (err) {}
      container.classList.remove('dragging');
    }
    container.addEventListener('pointerup', endPan);
    container.addEventListener('pointercancel', endPan);
    container.addEventListener('wheel', function (e) {
      // A long text node scrolls its own content; only zoom when the wheel is
      // not consumed by that inner scroller.
      var content = e.target && e.target.closest ? e.target.closest('.canvas-node-content') : null;
      if (content && content.scrollHeight > content.clientHeight + 1) {
        var canScroll = (e.deltaY < 0 && content.scrollTop > 0) ||
          (e.deltaY > 0 && content.scrollTop + content.clientHeight < content.scrollHeight - 1);
        if (canScroll) return;
      }
      e.preventDefault();
      var rect = container.getBoundingClientRect();
      var px = e.clientX - rect.left;
      var py = e.clientY - rect.top;
      var factor = e.deltaY < 0 ? 1.12 : 1 / 1.12;
      zoomAt(px, py, factor);
    }, { passive: false });
    container.addEventListener('dblclick', function (e) {
      if (e.target.closest && e.target.closest('a, button, .canvas-node-content')) return;
      fit();
    });
    var zin = container.querySelector('.canvas-zoom-in');
    var zout = container.querySelector('.canvas-zoom-out');
    var reset = container.querySelector('.canvas-reset-view');
    if (zin) zin.addEventListener('click', function () {
      zoomAt(container.clientWidth / 2, container.clientHeight / 2, 1.2);
    });
    if (zout) zout.addEventListener('click', function () {
      zoomAt(container.clientWidth / 2, container.clientHeight / 2, 1 / 1.2);
    });
    if (reset) reset.addEventListener('click', fit);
    var fs = container.querySelector('.canvas-fullscreen-toggle');
    if (fs) fs.addEventListener('click', function () {
      if (document.fullscreenElement) {
        try {
          var leaving = document.exitFullscreen();
          if (leaving && typeof leaving.catch === 'function') leaving.catch(function () {});
        } catch (err) {}
      } else if (container.requestFullscreen) {
        container.requestFullscreen().then(function () {
          setTimeout(fit, 50);
        }, function () {});
      }
    });
    container.addEventListener('fullscreenchange', function () {
      setTimeout(fit, 50);
    });
    // Keyboard pan/zoom when the container itself has focus. Inner links,
    // buttons and scrollable node contents keep their native key handling.
    container.addEventListener('keydown', function (e) {
      if (e.target !== container) return;
      if (e.altKey || e.ctrlKey || e.metaKey) return;
      var cw = container.clientWidth || 800;
      var ch = container.clientHeight || 500;
      switch (e.key) {
        case '+':
        case '=':
          zoomAt(cw / 2, ch / 2, 1.2);
          break;
        case '-':
        case '_':
          zoomAt(cw / 2, ch / 2, 1 / 1.2);
          break;
        case '0':
          fit();
          break;
        case 'ArrowLeft':
          st.tx += 40; apply(); break;
        case 'ArrowRight':
          st.tx -= 40; apply(); break;
        case 'ArrowUp':
          st.ty += 40; apply(); break;
        case 'ArrowDown':
          st.ty -= 40; apply(); break;
        default:
          return;
      }
      e.preventDefault();
    });
  }

  function setupCanvas() {
    var containers = document.querySelectorAll('.canvas-container');
    for (var i = 0; i < containers.length; i++) setupCanvasContainer(containers[i]);
    // afterNav() calls setupCanvas() after every page swap, so this is also
    // where a URL-selected top-level Base view is restored.
    restoreBasesViewFromURL();
  }

  // ------------------------------------------------------------ tables
  // Markdown tables are emitted without the `.table-container` wrapper that
  // the stylesheet expects, so wide tables overflow the page. Wrap them here
  // (idempotent; Bases tables already have their own scroll container).
  function wrapTables(scope) {
    if (!scope || !scope.querySelectorAll) return;
    var tables = scope.querySelectorAll('table');
    for (var i = 0; i < tables.length; i++) {
      var table = tables[i];
      if (table.closest('.table-container, .bases-table-container')) continue;
      var parent = table.parentNode;
      if (!parent) continue;
      var wrap = document.createElement('div');
      wrap.className = 'table-container';
      parent.insertBefore(wrap, table);
      wrap.appendChild(table);
    }
  }

  // The mobile sticky bar overlays the top of the viewport; keep
  // scroll-padding-top in sync with its measured height so heading anchors
  // land below it instead of underneath.
  function syncTopbarHeight() {
    var bar = document.querySelector('.sidebar.left');
    if (!bar || !isMobileLayout()) {
      document.documentElement.style.removeProperty('--qg-topbar-h');
      return;
    }
    var h = bar.getBoundingClientRect().height;
    if (h > 0) document.documentElement.style.setProperty('--qg-topbar-h', h + 'px');
  }

  QG.ui = {
    init: init,
    markActiveTree: markActiveTree,
    setupExplorer: setupExplorer,
    syncExplorerAria: syncExplorerAria,
    syncFolderAria: syncFolderAria,
    setupTocScrollSpy: setupTocScrollSpy,
    setupClipboard: setupClipboard,
    setupCanvas: setupCanvas,
    wrapTables: wrapTables,
    syncTopbarHeight: syncTopbarHeight
  };
})();
