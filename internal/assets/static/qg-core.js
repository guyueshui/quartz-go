/* quartz-go front-end: core module.
 *
 * Owns the single global namespace (window.__qg), shared DOM/URL/storage
 * helpers, lazy asset loaders and the shared content-preview cache.
 * Every other qg-*.js module registers itself on this namespace; app.js is
 * the only module that orchestrates them.
 */
(function () {
  'use strict';

  var QG = window.__qg = window.__qg || {};

  // ------------------------------------------------------------ strings
  function escapeHTML(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  function escapeRegExp(s) {
    return String(s).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  }

  // ------------------------------------------------------- page settings
  function baseStatic() {
    return document.body.dataset.static || './static/';
  }

  function baseRoot() {
    return document.body.dataset.root || './';
  }

  function isSPA() {
    return document.body.dataset.spa === 'true';
  }

  // The document language drives the few strings the JS layer renders
  // itself. Templates/localised Go copy remain the primary source; these are
  // only the fallbacks for UI constructed dynamically after page load.
  function lang() {
    return (document.documentElement.lang || 'en').toLowerCase();
  }

  function isZh() {
    return lang().indexOf('zh') === 0;
  }

  function pick(en, zh) {
    return isZh() ? zh : en;
  }

  function cssVar(name, fallback) {
    var v = getComputedStyle(document.documentElement).getPropertyValue(name);
    v = (v || '').trim();
    return v || fallback;
  }

  // Shared Array-like iteration for NodeLists / arrays, and the one breakpoint
  // the mobile drawer, reader-mode sidebar handling and top-bar measurement
  // all agree on.
  var MOBILE_QUERY = '(max-width: 800px)';

  function each(list, fn) {
    for (var i = 0; i < list.length; i++) fn(list[i], i);
  }

  function isMobileLayout() {
    return window.matchMedia ? window.matchMedia(MOBILE_QUERY).matches : window.innerWidth <= 800;
  }

  // ------------------------------------------------------------ storage
  // localStorage throws in some privacy modes; treat failures as "no state".
  function storageGet(key) {
    try { return localStorage.getItem(key); } catch (e) { return null; }
  }

  function storageSet(key, value) {
    try { localStorage.setItem(key, value); } catch (e) {}
  }

  // -------------------------------------------------------- lazy assets
  var scriptLoads = Object.create(null);

  // loadScript resolves once the script executed. Failed loads are not cached
  // so a later page (e.g. after SPA navigation) can retry.
  function loadScript(src) {
    if (scriptLoads[src]) return scriptLoads[src];
    scriptLoads[src] = new Promise(function (resolve, reject) {
      var s = document.createElement('script');
      s.src = src;
      s.async = true;
      s.onload = function () { resolve(); };
      s.onerror = function () {
        delete scriptLoads[src];
        if (s.parentNode) s.parentNode.removeChild(s);
        reject(new Error('failed to load ' + src));
      };
      document.head.appendChild(s);
    });
    return scriptLoads[src];
  }

  // loadStyle appends a stylesheet once; an existing <link> with the same href
  // (for example the one the template emits) is reused.
  function loadStyle(href) {
    var links = document.querySelectorAll('link[rel="stylesheet"]');
    for (var i = 0; i < links.length; i++) {
      if (links[i].getAttribute('href') === href) return;
    }
    var link = document.createElement('link');
    link.rel = 'stylesheet';
    link.href = href;
    document.head.appendChild(link);
  }

  // ------------------------------------------------- embedded content utils
  function prefixIDs(container, prefix) {
    var ids = container.querySelectorAll('[id]');
    for (var i = 0; i < ids.length; i++) ids[i].id = prefix + ids[i].id;
  }

  // Rewrites relative ./ and ../ URLs in embedded note content so they resolve
  // against the note they were taken from (preview panels, popovers).
  function rebaseURLs(container, baseURL) {
    var nodes = container.querySelectorAll('[href^="./"], [href^="../"], [href=""], [src^="./"], [src^="../"], [src=""]');
    for (var i = 0; i < nodes.length; i++) {
      var el = nodes[i];
      ['href', 'src'].forEach(function (attr) {
        var val = el.getAttribute(attr);
        if (val === null) return;
        try {
          var u = new URL(val, baseURL);
          el.setAttribute(attr, u.pathname + u.search + u.hash);
        } catch (e) {}
      });
    }
  }

  // Preview fragments get every id prefixed (see prefixIDs). Hash-only links
  // copied from the source page still point at the unprefixed ids, so rewrite
  // them to the locally prefixed targets. Links whose target is not part of
  // the fragment are left untouched.
  function prefixAnchors(container, prefix) {
    var ids = Object.create(null);
    var withIds = container.querySelectorAll('[id]');
    for (var i = 0; i < withIds.length; i++) ids[withIds[i].id] = true;
    var anchors = container.querySelectorAll('a[href^="#"]');
    for (var j = 0; j < anchors.length; j++) {
      var href = anchors[j].getAttribute('href');
      if (!href || href === '#') continue;
      var raw = href.slice(1);
      var decoded = raw;
      try { decoded = decodeURIComponent(raw); } catch (e) {}
      var prefixed = prefix + decoded;
      if (ids[prefixed]) anchors[j].setAttribute('href', '#' + prefixed);
      else if (ids[decoded]) anchors[j].setAttribute('href', '#' + decoded);
    }
  }

  // Finds the nearest scroll container of `el` without ever touching the page
  // scroller behind a fixed popover / search overlay.
  function scrollParent(el) {
    var p = el && el.parentElement;
    while (p && p !== document.body && p !== document.documentElement) {
      var cs = getComputedStyle(p);
      var oy = cs.overflowY || cs.overflow || '';
      if (/(auto|scroll)/.test(oy)) return p;
      p = p.parentElement;
    }
    return null;
  }

  // Scroll a target inside a preview into view, flash it, and optionally move
  // keyboard focus onto it (tabindex=-1) so Tab resumes after the target.
  function scrollPreviewTarget(target, focus) {
    if (!target) return;
    var scroller = scrollParent(target);
    if (scroller) {
      var r = target.getBoundingClientRect();
      var sr = scroller.getBoundingClientRect();
      var top = scroller.scrollTop + (r.top - sr.top) - Math.max(8, (scroller.clientHeight - r.height) / 2);
      scroller.scrollTop = Math.max(0, top);
    }
    if (focus) {
      if (!target.hasAttribute('tabindex')) target.setAttribute('tabindex', '-1');
      try { target.focus({ preventScroll: true }); } catch (e) {
        try { target.focus(); } catch (e2) {}
      }
    }
    target.classList.remove('qg-anchor-target');
    // Force a reflow so rapid back-and-forth footnote clicks restart the flash.
    void target.offsetWidth;
    target.classList.add('qg-anchor-target');
    if (target.__qgFlashTimer) clearTimeout(target.__qgFlashTimer);
    target.__qgFlashTimer = setTimeout(function () {
      target.classList.remove('qg-anchor-target');
      target.__qgFlashTimer = null;
    }, 1600);
  }

  // Handles clicks on hash-only links inside a preview fragment. Stops the
  // click from bubbling into the SPA/search close handlers and jumps within
  // the preview instead of the host document.
  function handlePreviewAnchorClick(e, root) {
    var t = e.target;
    var a = t && t.closest ? t.closest('a[href^="#"]') : null;
    if (!a || !root || !root.contains(a)) return false;
    var href = a.getAttribute('href') || '';
    if (!href || href === '#') return false;
    var id = href.slice(1);
    try { id = decodeURIComponent(id); } catch (err) {}
    var ids = root.querySelectorAll('[id]');
    var target = null;
    for (var i = 0; i < ids.length; i++) {
      if (ids[i].id === id) { target = ids[i]; break; }
    }
    if (!target) return false;
    e.preventDefault();
    e.stopPropagation();
    scrollPreviewTarget(target, true);
    return true;
  }

  // Shared cache of rendered `.popover-hint` fragments, keyed by path+query.
  // Hover previews and search previews request the same pages, so they share
  // one network request (and one parsed fragment) per URL.
  var hintCache = Object.create(null);

  function fetchHints(url) {
    var key = url.pathname + url.search;
    if (hintCache[key]) return hintCache[key];
    var p = fetch(key, { headers: { 'X-Quartz-Go': 'preview' } })
      .then(function (res) {
        if (!res.ok) throw new Error('HTTP ' + res.status);
        return res.text();
      })
      .then(function (text) {
        var doc = new DOMParser().parseFromString(text, 'text/html');
        var hints = doc.querySelectorAll('.popover-hint');
        var html = '';
        for (var i = 0; i < hints.length; i++) html += hints[i].outerHTML;
        if (!html) throw new Error('no preview content');
        return html;
      });
    // Do not cache failures: hovering the link again should retry.
    p.catch(function () { delete hintCache[key]; });
    hintCache[key] = p;
    return p;
  }

  QG.util = {
    escapeHTML: escapeHTML,
    escapeRegExp: escapeRegExp,
    baseStatic: baseStatic,
    baseRoot: baseRoot,
    isSPA: isSPA,
    lang: lang,
    isZh: isZh,
    pick: pick,
    cssVar: cssVar,
    each: each,
    isMobileLayout: isMobileLayout,
    storageGet: storageGet,
    storageSet: storageSet,
    loadScript: loadScript,
    loadStyle: loadStyle,
    prefixIDs: prefixIDs,
    prefixAnchors: prefixAnchors,
    scrollPreviewTarget: scrollPreviewTarget,
    handlePreviewAnchorClick: handlePreviewAnchorClick,
    rebaseURLs: rebaseURLs,
    fetchHints: fetchHints
  };
})();
