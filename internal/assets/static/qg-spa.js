/* quartz-go front-end: SPA navigation.
 *
 * Internal links are fetched with the X-Quartz-Go: spa header, the
 * #quartz-root subtree is swapped, body data-* attributes and the title are
 * updated, then the app's afterNav() hook re-binds per-page behaviour.
 * Hash-only history changes (TOC, heading anchors) never refetch the page.
 */
(function () {
  'use strict';

  var QG = window.__qg || (window.__qg = {});
  var util = QG.util;

  var navSeq = 0;
  var afterNav = null;
  // Path+query of the page currently rendered by the SPA.
  var currentPage = window.location.pathname + window.location.search;

  // Keeps <head><base> in sync with the incoming document. The 404 page carries
  // a deployment-root <base> so it works at any URL depth; regular pages have
  // none, and a stale base would mis-resolve their relative links and lazy
  // asset loads after an SPA swap.
  function syncBase(parsed) {
    var incoming = parsed.querySelector('head base[href]');
    var current = document.head.querySelector('base');
    if (incoming) {
      var href = incoming.getAttribute('href');
      if (!current) {
        current = document.createElement('base');
        document.head.insertBefore(current, document.head.firstChild);
      }
      if (current.getAttribute('href') !== href) current.setAttribute('href', href);
    } else if (current) {
      current.parentNode.removeChild(current);
    }
  }

  // The favicon link carries a page-depth-relative href. After an SPA swap the
  // document URL changes but the <head> is not replaced, so the old href would
  // resolve against the new depth (e.g. /notes/static/favicon.svg). Copy the
  // incoming page's link so the browser keeps requesting the real icon.
  function syncIcon(parsed, targetURL) {
    var incoming = parsed.querySelector('head link[rel~="icon"]');
    var current = document.head.querySelector('link[rel~="icon"]');
    if (!incoming || !current) return;
    var href = incoming.getAttribute('href');
    if (href === null) return;
    // Resolve against the incoming document's URL so the icon href stays
    // valid no matter how the document URL later changes (pushState / back).
    try { href = new URL(href, targetURL || window.location.href).href; } catch (e) {}
    if (current.getAttribute('href') !== href) current.setAttribute('href', href);
  }

  // Anchor the initial icon href to an absolute URL: back/forward to a deep
  // path (e.g. a 404 fallback) must not re-resolve the old relative href
  // against the new depth.
  function anchorIcon() {
    var icon = document.head.querySelector('link[rel~="icon"]');
    if (!icon) return;
    var href = icon.getAttribute('href');
    if (!href) return;
    try { icon.setAttribute('href', new URL(href, document.baseURI).href); } catch (e) {}
  }

  function scrollToHash(hash) {
    if (!hash || hash === '#') { window.scrollTo(0, 0); return; }
    var id = hash.replace(/^#/, '');
    try { id = decodeURIComponent(id); } catch (e) {}
    var el = document.getElementById(id);
    if (el) { el.scrollIntoView(); return; }
    var byName = document.getElementsByName(id)[0];
    if (byName) { byName.scrollIntoView(); return; }
    window.scrollTo(0, 0);
  }

  // Page-scoped overlay state must not survive a swap: lift the Explorer
  // scroll lock, stop graph simulations and drop the global graph modal's
  // inert/scroll lock and focus before the old DOM is replaced.
  function teardownPageState(curRoot) {
    QG.preview.hide();
    QG.search.close();
    // The mobile Explorer overlay is page-scoped; never carry its scroll
    // lock onto the next page.
    document.documentElement.classList.remove('explorer-open');
    // The global graph modal is page-scoped too: stop its views, lift the
    // page-level inert/scroll lock and drop focus before its DOM goes away.
    if (QG.graph && QG.graph.stopAll) QG.graph.stopAll();
    var active = document.activeElement;
    if (active && active.closest && active.closest('.global-graph-outer') &&
        typeof active.blur === 'function') active.blur();
    // The global graph overlay is reparented to <body>; remove leftovers.
    var stray = document.querySelectorAll('body > .global-graph-outer');
    for (var so = 0; so < stray.length; so++) stray[so].remove();
    if (curRoot) curRoot.removeAttribute('inert');
    document.documentElement.classList.remove('global-graph-open');
  }

  // Body data-* attributes drive baseStatic/baseRoot/isSPA and the graph and
  // search availability, so copy the incoming page's values.
  var BODY_DATA_KEYS = ['slug', 'static', 'root', 'spa', 'graph', 'search'];

  function syncBodyData(parsed) {
    BODY_DATA_KEYS.forEach(function (key) {
      if (parsed.body.dataset[key] !== undefined) document.body.dataset[key] = parsed.body.dataset[key];
    });
  }

  function swapDocument(parsed, curRoot, newRoot, url) {
    curRoot.replaceWith(document.importNode(newRoot, true));
    document.title = parsed.title;
    syncBase(parsed);
    syncIcon(parsed, url.href);
    syncBodyData(parsed);
  }

  function navigate(href, push) {
    var url;
    // Resolve against the document base: on a deep 404 path the links are
    // written relative to the deployment root, not to the current URL.
    try { url = new URL(href, document.baseURI); } catch (e) { window.location.href = href; return Promise.resolve(); }
    var seq = ++navSeq;
    return fetch(url.href, { headers: { 'X-Quartz-Go': 'spa' } })
      .then(function (res) {
        if (!res.ok) throw new Error('HTTP ' + res.status);
        return res.text();
      })
      .then(function (text) {
        if (seq !== navSeq) return; // a newer navigation superseded this one
        var parsed = new DOMParser().parseFromString(text, 'text/html');
        var newRoot = parsed.querySelector('#quartz-root');
        var curRoot = document.getElementById('quartz-root');
        if (!newRoot || !curRoot) throw new Error('no quartz-root');

        teardownPageState(curRoot);
        swapDocument(parsed, curRoot, newRoot, url);
        currentPage = url.pathname + url.search;
        if (push) history.pushState({}, '', url.pathname + url.search + url.hash);
        if (afterNav) afterNav();
        scrollToHash(url.hash);
      })
      .catch(function () {
        if (seq === navSeq) window.location.href = url.href;
      });
  }

  function isInternalAnchor(a) {
    if (!a || a.target === '_blank' || a.hasAttribute('download')) return false;
    // Content links carry .internal; Explorer and breadcrumb links are
    // generated with other classes but are internal page links all the same.
    if (!a.classList.contains('internal') && !a.closest('.explorer, .breadcrumb-container')) return false;
    if (a.classList.contains('asset') || a.classList.contains('broken') || a.classList.contains('unpublished')) return false;
    var href = a.getAttribute('href');
    if (!href || href.charAt(0) === '#') return false;
    if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(href)) return false;
    return true;
  }

  function onClick(e) {
    var t = e.target;
    var a = t && t.closest ? t.closest('a') : null;

    // Any click on a search-result link closes the overlay. Plain left clicks
    // on a real result become SPA navigations; "No results." has no href and
    // must not navigate.
    if (a && a.closest('.search')) {
      var plain = e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey;
      if (plain && util.isSPA() && a.classList.contains('result-card') &&
          !a.classList.contains('no-match') && a.getAttribute('href')) {
        e.preventDefault();
        QG.preview.hide();
        navigate(a.getAttribute('href'), true);
      }
      QG.search.close();
      return;
    }

    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    if (!isInternalAnchor(a)) return;
    if (!util.isSPA()) return;
    e.preventDefault();
    QG.preview.hide();
    navigate(a.getAttribute('href'), true);
  }

  function onPopState() {
    if (!util.isSPA()) return;
    var loc = window.location;
    // Same page, only the fragment changed (TOC / heading anchors): scroll
    // without refetching and replacing the whole page DOM.
    if (loc.pathname + loc.search === currentPage) {
      scrollToHash(loc.hash);
      return;
    }
    navigate(loc.pathname + loc.search + loc.hash, false);
  }

  function init(hook) {
    anchorIcon();
    afterNav = hook;
    window.__qgNavigate = navigate;
    document.addEventListener('click', onClick);
    window.addEventListener('popstate', onPopState);
  }

  QG.spa = {
    init: init,
    navigate: navigate,
    scrollToHash: scrollToHash,
    isInternalAnchor: isInternalAnchor
  };
})();
