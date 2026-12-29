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
  function selectBasesTab(page, tab) {
    var id = tab.getAttribute('data-bases-tab');
    if (id === null) return;
    var tabs = page.querySelectorAll('.bases-tab');
    for (var i = 0; i < tabs.length; i++) {
      var active = tabs[i].getAttribute('data-bases-tab') === id;
      tabs[i].classList.toggle('is-active', active);
      tabs[i].setAttribute('aria-selected', active ? 'true' : 'false');
    }
    var panels = page.querySelectorAll('[data-bases-panel]');
    for (var j = 0; j < panels.length; j++) {
      panels[j].hidden = panels[j].getAttribute('data-bases-panel') !== id;
    }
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

      // callouts: clicking the title or the fold icon toggles the body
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
        }
        return;
      }

      // TOC header
      var tocBtn = t.closest('.toc-header');
      if (tocBtn) {
        tocBtn.classList.toggle('collapsed');
        tocBtn.setAttribute('aria-expanded', tocBtn.getAttribute('aria-expanded') === 'true' ? 'false' : 'true');
        var tocContent = tocBtn.nextElementSibling;
        if (tocContent) tocContent.classList.toggle('collapsed');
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
            saveFolderState(folder.dataset.folderpath, !outer.classList.contains('open'));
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
          var expanded = String(!explorer.classList.contains('collapsed'));
          var toggles = explorer.querySelectorAll('.explorer-toggle[aria-expanded]');
          for (var i = 0; i < toggles.length; i++) toggles[i].setAttribute('aria-expanded', expanded);
        }
      }
    });

    // Left/Right arrows move between tabs and activate them (roving focus).
    document.addEventListener('keydown', function (e) {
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
  }

  function setupExplorer() {
    var explorer = document.querySelector('.explorer');
    if (!explorer) return;
    // The template hides the mobile tree behind .hide-until-loaded to avoid a
    // flash before JS runs. Without removing it the mobile toggle can never
    // open the tree (the CSS sibling rule keeps display:none).
    var hidden = explorer.querySelectorAll('.hide-until-loaded');
    for (var i = 0; i < hidden.length; i++) hidden[i].classList.remove('hide-until-loaded');
    if (window.innerWidth <= 800) explorer.classList.add('collapsed');
    restoreFolderState();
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
      btn.setAttribute('aria-label', 'Copy source');
      btn.innerHTML = copySVG;
      btn.addEventListener('click', function (ev) {
        ev.preventDefault();
        ev.stopPropagation();
        var c = this.parentElement.querySelector('code');
        var src = c ? codeBlockText(c) : '';
        var b = this;
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(src).then(function () {
            b.innerHTML = checkSVG;
            b.setAttribute('aria-label', 'Copied');
            setTimeout(function () {
              b.innerHTML = copySVG;
              b.setAttribute('aria-label', 'Copy source');
            }, 2000);
          }, function () {});
        }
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
        document.exitFullscreen();
      } else if (container.requestFullscreen) {
        container.requestFullscreen().then(function () {
          setTimeout(fit, 50);
        }, function () {});
      }
    });
    container.addEventListener('fullscreenchange', function () {
      setTimeout(fit, 50);
    });
  }

  function setupCanvas() {
    var containers = document.querySelectorAll('.canvas-container');
    for (var i = 0; i < containers.length; i++) setupCanvasContainer(containers[i]);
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

  QG.ui = {
    init: init,
    markActiveTree: markActiveTree,
    setupExplorer: setupExplorer,
    setupTocScrollSpy: setupTocScrollSpy,
    setupClipboard: setupClipboard,
    setupCanvas: setupCanvas,
    wrapTables: wrapTables
  };
})();
