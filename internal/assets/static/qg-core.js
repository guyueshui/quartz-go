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

  function cssVar(name, fallback) {
    var v = getComputedStyle(document.documentElement).getPropertyValue(name);
    v = (v || '').trim();
    return v || fallback;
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
    cssVar: cssVar,
    storageGet: storageGet,
    storageSet: storageSet,
    loadScript: loadScript,
    loadStyle: loadStyle,
    prefixIDs: prefixIDs,
    rebaseURLs: rebaseURLs,
    fetchHints: fetchHints
  };
})();
