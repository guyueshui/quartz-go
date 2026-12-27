(function () {
  'use strict';

  var root = document.documentElement;
  var THEME_KEY = 'theme';

  function currentTheme() {
    return root.getAttribute('saved-theme') || 'light';
  }

  function syncCodeTheme() {
    var dark = currentTheme() === 'dark';
    var nodes = document.querySelectorAll('.chroma.light, .chroma.dark');
    for (var i = 0; i < nodes.length; i++) {
      nodes[i].classList.toggle('dark', dark);
      nodes[i].classList.toggle('light', !dark);
    }
  }

  function setTheme(theme) {
    root.setAttribute('saved-theme', theme);
    try { localStorage.setItem(THEME_KEY, theme); } catch (e) {}
    syncCodeTheme();
    redrawGraphViews();
    var m = document.querySelectorAll('.mermaid');
    if (m.length) renderMermaid(document);
  }

  // ------------------------------------------------------------ math (KaTeX)
  var katexLoading = null;
  function ensureKatex(cb) {
    if (window.katex) { cb(); return; }
    if (katexLoading) { katexLoading.then(cb); return; }
    var base = document.body.dataset.static || './static/';
    katexLoading = new Promise(function (resolve) {
      var link = document.createElement('link');
      link.rel = 'stylesheet';
      link.href = base + 'katex/katex.min.css';
      document.head.appendChild(link);
      var s = document.createElement('script');
      s.src = base + 'katex/katex.min.js';
      s.onload = function () { resolve(); };
      s.onerror = function () { resolve(); };
      document.head.appendChild(s);
    });
    katexLoading.then(cb);
  }

  function renderMath(scope) {
    var nodes = (scope || document).querySelectorAll('.math.math-inline, .math.math-display');
    if (!nodes.length) return;
    ensureKatex(function () {
      if (!window.katex) return;
      for (var i = 0; i < nodes.length; i++) {
        var el = nodes[i];
        if (el.dataset.rendered === '1') continue;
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

  // ----------------------------------------------------------- mermaid
  var mermaidLoading = null;
  function renderMermaid(scope) {
    var nodes = (scope || document).querySelectorAll('.mermaid');
    if (!nodes.length) return;
    var list = Array.prototype.slice.call(nodes).filter(function (n) { return !n.dataset.processed; });
    if (!list.length) return;
    var base = document.body.dataset.static || './static/';
    var go = function () {
      if (!window.mermaid) return;
      try {
        window.mermaid.initialize({
          startOnLoad: false,
          theme: currentTheme() === 'dark' ? 'dark' : 'default'
        });
        list.forEach(function (n) { n.dataset.processed = '1'; });
        if (window.mermaid.runAsync) {
          window.mermaid.runAsync({ nodes: list });
        } else {
          window.mermaid.run({ nodes: list });
        }
      } catch (e) {}
    };
    if (window.mermaid) { go(); return; }
    if (!mermaidLoading) {
      mermaidLoading = new Promise(function (resolve) {
        var s = document.createElement('script');
        s.src = base + 'mermaid/mermaid.min.js';
        s.onload = function () { resolve(); };
        s.onerror = function () { resolve(); };
        document.head.appendChild(s);
      });
    }
    mermaidLoading.then(go);
  }

  // ------------------------------------------------------- hover previews
  var popoverEl = null;
  var previewCache = Object.create(null);
  var previewTimer = null;
  var previewHideTimer = null;
  var previewLink = null;
  var pointerX = 0, pointerY = 0;

  function ensurePopover() {
    if (popoverEl) return popoverEl;
    popoverEl = document.createElement('div');
    popoverEl.id = 'popover';
    popoverEl.className = 'popover';
    popoverEl.innerHTML = '<div class="popover-inner"></div>';
    document.body.appendChild(popoverEl);
    popoverEl.addEventListener('mouseenter', function () {
      if (previewHideTimer) { clearTimeout(previewHideTimer); previewHideTimer = null; }
    });
    popoverEl.addEventListener('mouseleave', function () {
      var hoveringLink = previewLink && previewLink.matches && previewLink.matches(':hover');
      if (!hoveringLink) hidePopover();
    });
    return popoverEl;
  }

  function hidePopover() {
    if (previewTimer) { clearTimeout(previewTimer); previewTimer = null; }
    if (previewHideTimer) { clearTimeout(previewHideTimer); previewHideTimer = null; }
    previewLink = null;
    if (popoverEl) popoverEl.classList.remove('active-popover');
  }

  function schedulePopoverHide(delay) {
    if (previewHideTimer) clearTimeout(previewHideTimer);
    previewHideTimer = setTimeout(function () {
      previewHideTimer = null;
      if (popoverEl && popoverEl.matches(':hover')) return;
      if (previewLink) return;
      hidePopover();
    }, delay);
  }

  function positionPopover() {
    var el = ensurePopover();
    var rect = el.getBoundingClientRect();
    var pw = el.offsetWidth || rect.width;
    var ph = el.offsetHeight || rect.height;
    var left = pointerX + 12;
    var top = pointerY + 16;
    if (left + pw > window.innerWidth - 8) left = window.innerWidth - pw - 8;
    if (left < 8) left = 8;
    if (top + ph > window.innerHeight - 8) {
      var above = pointerY - ph - 12;
      if (above >= 8) top = above;
      else top = Math.max(8, window.innerHeight - ph - 8);
    }
    el.style.transform = 'translate(' + Math.round(left) + 'px, ' + Math.round(top) + 'px)';
  }

  function isPreviewableLink(a) {
    if (!a || a.dataset.noPopover === 'true') return false;
    if (a.closest && a.closest('.popover, .search-preview')) return false;
    if (!a.classList.contains('internal')) return false;
    if (a.classList.contains('asset') || a.classList.contains('broken') || a.classList.contains('unpublished')) return false;
    if (a.classList.contains('tag-link')) return false;
    var href = a.getAttribute('href') || '';
    if (!href || href.charAt(0) === '#') return false;
    var url;
    try { url = new URL(a.href, location.href); } catch (e) { return false; }
    return url.origin === location.origin;
  }

  function prefixIDs(container, prefix) {
    var ids = container.querySelectorAll('[id]');
    for (var i = 0; i < ids.length; i++) ids[i].id = prefix + ids[i].id;
  }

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

  function extractHints(doc) {
    return doc.querySelectorAll('.popover-hint');
  }

  function showPreview(link) {
    var url;
    try { url = new URL(link.href, location.href); } catch (e) { return; }
    var key = url.origin + url.pathname;
    var el = ensurePopover();
    var inner = el.querySelector('.popover-inner');
    el.classList.add('active-popover');
    positionPopover();

    var render = function () {
      if (previewLink !== link) return;
      inner.innerHTML = previewCache[key];
      prefixIDs(inner, 'popover-internal-');
      rebaseURLs(inner, url);
      positionPopover();
      renderMath(inner);
      if (url.hash) {
        try {
          var targetId = 'popover-internal-' + decodeURIComponent(url.hash.slice(1));
          var target = inner.querySelector('[id="' + targetId.replace(/"/g, '\\"') + '"]');
          if (target) inner.scrollTop = target.offsetTop - 12;
        } catch (e) {}
      }
    };

    if (previewCache[key] !== undefined) { render(); return; }
    fetch(url.pathname + url.search, { headers: { 'X-Quartz-Go': 'popover' } })
      .then(function (res) { if (!res.ok) throw new Error('HTTP ' + res.status); return res.text(); })
      .then(function (text) {
        var doc = new DOMParser().parseFromString(text, 'text/html');
        var hints = extractHints(doc);
        var html = '';
        for (var i = 0; i < hints.length; i++) html += hints[i].outerHTML;
        if (!html) throw new Error('no content');
        previewCache[key] = html;
        render();
      })
      .catch(function () {
        if (previewLink === link) hidePopover();
      });
  }

  document.addEventListener('mousemove', function (e) {
    pointerX = e.clientX;
    pointerY = e.clientY;
  }, { passive: true });

  document.addEventListener('mouseover', function (e) {
    var t = e.target;
    if (!t || !t.closest) return;
    if (popoverEl && t.closest('#popover')) {
      if (previewHideTimer) { clearTimeout(previewHideTimer); previewHideTimer = null; }
      return;
    }
    var a = t.closest('a.internal');
    if (!isPreviewableLink(a)) return;
    if (!a.closest('main.center')) return;
    if (a === previewLink) return;
    if (previewTimer) clearTimeout(previewTimer);
    previewLink = a;
    previewTimer = setTimeout(function () {
      previewTimer = null;
      showPreview(a);
    }, 120);
  });

  document.addEventListener('mouseout', function (e) {
    var t = e.target;
    if (!t || !t.closest) return;
    var a = t.closest('a.internal');
    if (!a || a !== previewLink) return;
    var related = e.relatedTarget;
    if (related && (a.contains(related) || (popoverEl && (related === popoverEl || popoverEl.contains(related))))) return;
    if (previewTimer) { clearTimeout(previewTimer); previewTimer = null; }
    previewLink = null;
    schedulePopoverHide(200);
  });

  // ---------------------------------------------------------------- search
  var searchIndexPromise = null;
  var searchEntries = null;
  var searchActive = -1;

  function loadSearchIndex() {
    if (searchIndexPromise) return searchIndexPromise;
    var base = document.body.dataset.static || './static/';
    searchIndexPromise = fetch(base + 'contentIndex.json')
      .then(function (r) { if (!r.ok) throw new Error('HTTP ' + r.status); return r.json(); })
      .then(function (obj) {
        var arr = [];
        Object.keys(obj).forEach(function (k) {
          var e = obj[k];
          e._key = k;
          e._title = (e.title || '').toLowerCase();
          e._content = (e.content || '').toLowerCase();
          e._tags = (e.tags || []).join(' ').toLowerCase();
          arr.push(e);
        });
        searchEntries = arr;
        return arr;
      })
      .catch(function () { return []; });
    return searchIndexPromise;
  }

  function escapeHTML(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  function highlightWithin(root, tokens) {
    if (!tokens || !tokens.length) return;
    var alt = tokens.map(function (t) { return t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }).join('|');
    var re;
    try { re = new RegExp('(' + alt + ')', 'gi'); } catch (e) { return; }
    var walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
    var nodes = [];
    while (walker.nextNode()) nodes.push(walker.currentNode);
    for (var i = 0; i < nodes.length; i++) {
      var node = nodes[i];
      var text = node.nodeValue || '';
      if (!text) continue;
      re.lastIndex = 0;
      if (!re.test(text)) continue;
      re.lastIndex = 0;
      var frag = document.createDocumentFragment();
      var last = 0, m;
      while ((m = re.exec(text)) !== null) {
        if (m.index > last) frag.appendChild(document.createTextNode(text.slice(last, m.index)));
        var span = document.createElement('span');
        span.className = 'highlight';
        span.textContent = m[0];
        frag.appendChild(span);
        last = m.index + m[0].length;
        if (m[0].length === 0) re.lastIndex++;
      }
      if (last < text.length) frag.appendChild(document.createTextNode(text.slice(last)));
      if (node.parentNode) node.parentNode.replaceChild(frag, node);
    }
  }

  function highlightText(text, tokens) {
    var out = escapeHTML(text);
    for (var i = 0; i < tokens.length; i++) {
      if (!tokens[i]) continue;
      try {
        var re = new RegExp('(' + tokens[i].replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + ')', 'gi');
        out = out.replace(re, '<span class="highlight">$1</span>');
      } catch (e) {}
    }
    return out;
  }

  function searchRun() {
    var container0 = document.querySelector('.search');
    if (!container0) return;
    var container = container0;
    var input = container.querySelector('.search-bar');
    var layout = container.querySelector('.search-layout');
    var space = container.querySelector('.search-space');
    var preview = container.querySelector('.search-preview');
    if (!input || !layout) return;
    var q = input.value.trim().toLowerCase();
    searchActive = -1;
    if (!q) {
      layout.classList.remove('display-results');
      space.classList.remove('display-results');
      layout.innerHTML = '';
      if (preview) preview.innerHTML = '';
      return;
    }
    loadSearchIndex().then(function (entries) {
      if (input.value.trim().toLowerCase() !== q) return;
      var container = document.querySelector('.search') || container0;
      var tokens = q.split(/\s+/).filter(Boolean);
      var scored = [];
      for (var i = 0; i < entries.length; i++) {
        var e = entries[i];
        var ok = true, score = 0;
        for (var t = 0; t < tokens.length; t++) {
          var tok = tokens[t];
          var inTitle = e._title.indexOf(tok) >= 0;
          var inTags = e._tags.indexOf(tok) >= 0;
          var idx = e._content.indexOf(tok);
          if (!inTitle && !inTags && idx < 0) { ok = false; break; }
          if (inTitle) score += 8;
          if (inTags) score += 4;
          if (idx >= 0) score += 1;
        }
        if (!ok) continue;
        scored.push({ entry: e, score: score });
      }
      scored.sort(function (a, b) {
        if (b.score !== a.score) return b.score - a.score;
        return (a.entry.title || '').localeCompare(b.entry.title || '');
      });
      var top = scored.slice(0, 30);
      var base = document.body.dataset.root || './';
      var html = '';
      if (!top.length) {
        html = '<a class="result-card no-match"><h3>No results.</h3><p>Try another search term?</p></a>';
      }
      for (var j = 0; j < top.length; j++) {
        var e = top[j].entry;
        var content = e.content || '';
        var pos = -1;
        for (var ti = 0; ti < tokens.length; ti++) {
          var p = e._content.indexOf(tokens[ti]);
          if (p >= 0 && (pos < 0 || p < pos)) pos = p;
        }
        // Compact context (roughly three lines in the narrow results column);
        // the full text lives in the preview panel on the right.
        var snippet = '';
        if (content) {
          if (pos >= 0) {
            var start = Math.max(0, pos - 24);
            var end = Math.min(content.length, pos + 76);
            snippet = (start > 0 ? '…' : '') + content.slice(start, end) + (end < content.length ? '…' : '');
          } else {
            snippet = content.slice(0, 96) + (content.length > 96 ? '…' : '');
          }
        }
        html += '<a class="result-card" href="' + base + e.url + '" data-for="' + escapeHTML(e._key) + '">' +
          '<h3>' + highlightText(e.title || '', tokens) + '</h3>' +
          '<p>' + highlightText(snippet, tokens) + '</p></a>';
      }
      layout.innerHTML = '<div class="results-container">' + html + '</div>';
      layout.classList.add('display-results');
      space.classList.add('display-results');
      searchActive = -1;
      if (preview) preview.innerHTML = '';
      var firstCard = layout.querySelector('.result-card');
      if (firstCard && !firstCard.classList.contains('no-match')) {
        firstCard.classList.add('focus');
        searchActive = 0;
        container.__previewCard = firstCard;
        showSearchPreview(firstCard);
      }
    });
  }

  function showSearchPreview(card) {
    var container = document.querySelector('.search');
    if (!container) return;
    var preview = container.querySelector('.search-preview');
    if (!preview) return;
    var href = card.getAttribute('href');
    if (!href) return;
    var url;
    try { url = new URL(href, location.href); } catch (e) { return; }
    var wrap = document.createElement('div');
    wrap.className = 'preview-container';
    wrap.innerHTML = '<div class="preview-inner"></div>';
    var inner = wrap.querySelector('.preview-inner');
    preview.innerHTML = '';
    preview.appendChild(wrap);
    fetch(url.pathname + url.search, { headers: { 'X-Quartz-Go': 'search' } })
      .then(function (r) { return r.text(); })
      .then(function (text) {
        var doc = new DOMParser().parseFromString(text, 'text/html');
        var hints = extractHints(doc);
        var html = '';
        for (var i = 0; i < hints.length; i++) html += hints[i].outerHTML;
        inner.innerHTML = html;
        rebaseURLs(inner, url);
        prefixIDs(inner, 'search-preview-');
        var input = container.querySelector('.search-bar');
        var toks = input ? input.value.trim().toLowerCase().split(/\s+/).filter(Boolean) : [];
        highlightWithin(inner, toks);
        renderMath(inner);
        var hs = inner.querySelectorAll('.highlight');
        var longest = null;
        for (var hi = 0; hi < hs.length; hi++) {
          if (!longest || hs[hi].textContent.length > longest.textContent.length) longest = hs[hi];
        }
        if (longest) {
          var wr = wrap.getBoundingClientRect();
          var lr = longest.getBoundingClientRect();
          wrap.scrollTop = Math.max(0, wrap.scrollTop + (lr.top - wr.top) - 16);
        }
      })
      .catch(function () {});
  }

  function openSearch() {
    var container = document.querySelector('.search');
    if (!container) return;
    var overlay = container.querySelector('.search-container');
    var button = container.querySelector('.search-button');
    var input = container.querySelector('.search-bar');
    overlay.classList.add('active');
    if (button) button.setAttribute('aria-expanded', 'true');
    if (input) { input.focus(); input.select(); }
    loadSearchIndex();
  }

  function closeSearch() {
    var container = document.querySelector('.search');
    if (!container) return;
    var overlay = container.querySelector('.search-container');
    var button = container.querySelector('.search-button');
    overlay.classList.remove('active');
    if (button) button.setAttribute('aria-expanded', 'false');
  }

  function setupSearch() {
    var container = document.querySelector('.search');
    if (!container || container.dataset.bound === '1') return;
    container.dataset.bound = '1';
    var button = container.querySelector('.search-button');
    var input = container.querySelector('.search-bar');
    var overlay = container.querySelector('.search-container');
    var layout = container.querySelector('.search-layout');
    if (button) button.addEventListener('click', function () {
      if (overlay.classList.contains('active')) closeSearch(); else openSearch();
    });
    if (input) input.addEventListener('input', searchRun);
    if (overlay) overlay.addEventListener('mousedown', function (e) {
      if (e.target === overlay) closeSearch();
    });
    if (layout) layout.addEventListener('mousemove', function (e) {
      var card = e.target.closest ? e.target.closest('.result-card') : null;
      if (!card || card.classList.contains('no-match')) return;
      if (container.__previewCard === card) return;
      container.__previewCard = card;
      showSearchPreview(card);
    });
  }

  document.addEventListener('keydown', function (e) {
    var container = document.querySelector('.search');
    var overlay = container ? container.querySelector('.search-container') : null;
    var open = overlay && overlay.classList.contains('active');
    if (e.key === 'Escape' && open) { closeSearch(); return; }
    if ((e.key === 'k' || e.key === 'K') && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      if (open) closeSearch(); else openSearch();
      return;
    }
    if (e.key === '/' && !open) {
      var tag = (document.activeElement && document.activeElement.tagName) || '';
      if (tag === 'INPUT' || tag === 'TEXTAREA') return;
      e.preventDefault();
      openSearch();
      return;
    }
    if (!open) return;
    var cards = container.querySelectorAll('.result-card');
    if (!cards.length) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      searchActive += e.key === 'ArrowDown' ? 1 : -1;
      if (searchActive < 0) searchActive = cards.length - 1;
      if (searchActive >= cards.length) searchActive = 0;
      for (var i = 0; i < cards.length; i++) cards[i].classList.toggle('focus', i === searchActive);
      var sel = cards[searchActive];
      if (sel && sel.scrollIntoView) sel.scrollIntoView({ block: 'nearest' });
      if (sel) showSearchPreview(sel);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      var target = searchActive >= 0 ? cards[searchActive] : cards[0];
      if (target && target.click) target.click();
    }
  });

  // ---------------------------------------------------------------- graph
  var graphViews = [];
  var graphDataPromise = null;

  function cssVar(name, fallback) {
    var v = getComputedStyle(document.documentElement).getPropertyValue(name);
    v = (v || '').trim();
    return v || fallback;
  }

  var VISITED_KEY = 'graph-visited';
  function getVisited() {
    try { return new Set(JSON.parse(localStorage.getItem(VISITED_KEY) || '[]')); }
    catch (e) { return new Set(); }
  }
  function addVisited(slug) {
    if (!slug) return;
    try {
      var v = getVisited();
      v.add(slug);
      localStorage.setItem(VISITED_KEY, JSON.stringify(Array.from(v)));
    } catch (e) {}
  }

  function nodeRadius(idx, data) {
    var deg = data.nodes[idx].degree || 0;
    return 2 + Math.sqrt(deg);
  }

  // GraphView runs a live d3-force simulation; dragging pins a node with
  // fx/fy (heating the simulation), releasing lets the springs pull it back.
  function GraphView(canvas, data, subset, current, opts) {
    opts = opts || {};
    this.canvas = canvas;
    this.ctx = canvas.getContext('2d');
    this.data = data;
    this.subset = subset;
    this.current = current;
    this.isGlobal = !!opts.global;
    this.set = {};
    for (var s = 0; s < subset.length; s++) this.set[subset[s]] = true;
    this.links = [];
    for (var i = 0; i < data.links.length; i++) {
      var l = data.links[i];
      if (this.set[l.source] && this.set[l.target]) this.links.push(l);
    }
    this.scale = 1;
    this.tx = 0;
    this.ty = 0;
    this.baseScale = 1;
    this.hover = -1;
    this.drag = null;
    this.pan = null;
    this.userMovedView = false;
    this.autoFit = true;
    this.showAllLabels = !this.isGlobal && subset.length <= 8;

    var self = this;
    var canvasW = canvas.clientWidth || 1150;
    var canvasH = canvas.clientHeight || 720;

    // Global graph: run the simulation directly in canvas pixel space with a
    // radial force (Quartz's enableRadial). The build-time layout is only used
    // as a starting shape, scaled into the canvas, so nodes keep readable
    // spacing at zoom 1 instead of being squeezed by an auto-fit overview.
    var gScale = 1, gCX = 0, gCY = 0;
    if (this.isGlobal) {
      var minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
      for (var gi = 0; gi < subset.length; gi++) {
        var gn = data.nodes[subset[gi]];
        if (gn.x < minX) minX = gn.x;
        if (gn.x > maxX) maxX = gn.x;
        if (gn.y < minY) minY = gn.y;
        if (gn.y > maxY) maxY = gn.y;
      }
      if (isFinite(minX)) {
        gCX = (minX + maxX) / 2;
        gCY = (minY + maxY) / 2;
        gScale = Math.min(
          (canvasW * 0.8) / Math.max(1, maxX - minX),
          (canvasH * 0.8) / Math.max(1, maxY - minY)
        );
        if (!isFinite(gScale) || gScale <= 0) gScale = 1;
      }
    }

    this.simNodes = {};
    var simNodeList = [];
    for (var j = 0; j < subset.length; j++) {
      var idx = subset[j];
      var n = data.nodes[idx];
      var x, y;
      if (this.isGlobal) {
        x = (n.x - gCX) * gScale;
        y = (n.y - gCY) * gScale;
      } else {
        var angle = (2 * Math.PI * j) / Math.max(1, subset.length);
        var radius = 30 + 11 * Math.sqrt(subset.length);
        x = Math.cos(angle) * radius;
        y = Math.sin(angle) * radius;
      }
      var sn = { idx: idx, x: x, y: y, vx: 0, vy: 0 };
      this.simNodes[idx] = sn;
      simNodeList.push(sn);
    }
    this.simNodeList = simNodeList;
    var simLinks = [];
    for (var k = 0; k < this.links.length; k++) {
      simLinks.push({
        source: this.simNodes[this.links[k].source],
        target: this.simNodes[this.links[k].target]
      });
    }

    if (window.d3 && window.d3.forceSimulation) {
      // Quartz Graph parameters: repelForce 0.5 (-50 charge), linkDistance 30,
      // centerForce 0.3 (local) / 0.2 (global) and a radial force for the
      // global graph (enableRadial). Slightly stronger repulsion keeps the
      // 400+ tag nodes from collapsing into dense clusters at overview zoom.
      var charge = this.isGlobal ? -80 : -50;
      var tagNode = function (id) { return (id || '').indexOf('tags/') === 0; };
      var linkDistance = this.isGlobal ? function (l) {
        // hub nodes (tags with many notes) get longer spokes so their
        // neighbours do not pile into one dense flower.
        var a = self.data.nodes[l.source.idx];
        var b = self.data.nodes[l.target.idx];
        var hub = tagNode(a.id) ? a : (tagNode(b.id) ? b : null);
        if (!hub) return 34;
        return 34 + Math.min(30, Math.sqrt(hub.degree || 0) * 3.5);
      } : 30;
      var sim = window.d3.forceSimulation(simNodeList)
        .force('link', window.d3.forceLink(simLinks).distance(linkDistance).strength(1))
        .force('charge', window.d3.forceManyBody().strength(charge))
        .force('collide', window.d3.forceCollide().radius(function (d) { return nodeRadius(d.idx, self.data) + 2; }).iterations(3))
        .force('x', window.d3.forceX(0).strength(this.isGlobal ? 0.15 : 0.3))
        .force('y', window.d3.forceY(0).strength(this.isGlobal ? 0.15 : 0.3))
        .on('tick', function () {
          if (self.autoFit && !self.userMovedView && !self.drag) self.fit();
          self.draw();
        })
        .on('end', function () {
          if (self.autoFit && !self.userMovedView && !self.drag) self.fit();
          self.draw();
        });
      if (this.isGlobal && window.d3.forceRadial) {
        var ringRadius = (Math.min(canvasW, canvasH) / 2) * 0.76;
        sim.force('radial', window.d3.forceRadial(ringRadius, 0, 0).strength(0.2));
      }
      this.sim = sim;
      this.fit();
      sim.alpha(1).restart();
    } else {
      this.sim = null;
      this.fit();
    }
    this._bind();
    this.draw();
  }

  GraphView.prototype.stop = function () {
    if (this.sim) this.sim.stop();
  };

  GraphView.prototype.start = function () {
    if (this.sim) this.sim.alpha(Math.max(this.sim.alpha(), 0.4)).restart();
  };

  GraphView.prototype.fit = function () {
    var minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
    for (var i = 0; i < this.simNodeList.length; i++) {
      var sn = this.simNodeList[i];
      if (sn.x < minX) minX = sn.x;
      if (sn.x > maxX) maxX = sn.x;
      if (sn.y < minY) minY = sn.y;
      if (sn.y > maxY) maxY = sn.y;
    }
    if (!isFinite(minX)) return;
    var w = this.canvas.clientWidth || 240;
    var h = this.canvas.clientHeight || 200;
    var pad = this.isGlobal ? 44 : 20;
    var bw = Math.max(1, maxX - minX);
    var bh = Math.max(1, maxY - minY);
    var s = Math.min((w - 2 * pad) / bw, (h - 2 * pad) / bh);
    if (!isFinite(s) || s <= 0) s = 1;
    s = Math.max(0.02, Math.min(6, s));
    this.scale = s;
    this.baseScale = s;
    this.tx = w / 2 - ((minX + maxX) / 2) * s;
    this.ty = h / 2 - ((minY + maxY) / 2) * s;
  };

  GraphView.prototype.pick = function (x, y) {
    for (var i = 0; i < this.subset.length; i++) {
      var idx = this.subset[i];
      var sn = this.simNodes[idx];
      var px = sn.x * this.scale + this.tx;
      var py = sn.y * this.scale + this.ty;
      var r = nodeRadius(idx, this.data) + 4;
      var dx = x - px;
      var dy = y - py;
      if (dx * dx + dy * dy <= r * r) return idx;
    }
    return -1;
  };

  GraphView.prototype.open = function (idx) {
    var n = this.data.nodes[idx];
    if (!n) return;
    var base = document.body.dataset.root || './';
    var href = base + (n.url || '');
    if (document.body.dataset.spa === 'true' && window.__qgNavigate) {
      window.__qgNavigate(href, true);
    } else {
      window.location.href = href;
    }
  };

  GraphView.prototype._bind = function () {
    var self = this;
    var canvas = this.canvas;

    function local(e) {
      var r = canvas.getBoundingClientRect();
      return [e.clientX - r.left, e.clientY - r.top];
    }

    function toWorld(x, y) {
      return [(x - self.tx) / self.scale, (y - self.ty) / self.scale];
    }

    canvas.addEventListener('pointerdown', function (e) {
      if (e.button !== 0) return;
      var p = local(e);
      var hit = self.pick(p[0], p[1]);
      if (hit >= 0) {
        var sn = self.simNodes[hit];
        self.drag = { idx: hit, moved: false, sx: e.clientX, sy: e.clientY, node: sn };
        if (self.sim) {
          sn.fx = sn.x;
          sn.fy = sn.y;
          self.sim.alphaTarget(0.9).restart();
        }
      } else {
        self.pan = { sx: e.clientX, sy: e.clientY, tx: self.tx, ty: self.ty };
        self.userMovedView = true;
      }
      try { canvas.setPointerCapture(e.pointerId); } catch (err) {}
      e.preventDefault();
    });

    canvas.addEventListener('pointermove', function (e) {
      if (self.drag) {
        var d = self.drag;
        if (Math.abs(e.clientX - d.sx) + Math.abs(e.clientY - d.sy) > 4) d.moved = true;
        var p = local(e);
        var w = toWorld(p[0], p[1]);
        if (self.sim) {
          d.node.fx = w[0];
          d.node.fy = w[1];
        } else {
          d.node.x = w[0];
          d.node.y = w[1];
          self.draw();
        }
        return;
      }
      if (self.pan) {
        self.tx = self.pan.tx + (e.clientX - self.pan.sx);
        self.ty = self.pan.ty + (e.clientY - self.pan.sy);
        self.draw();
        return;
      }
      var q = local(e);
      var hit = self.pick(q[0], q[1]);
      if (hit !== self.hover) {
        self.hover = hit;
        canvas.style.cursor = hit >= 0 ? 'pointer' : 'grab';
        self.draw();
      }
    });

    function releaseNode() {
      if (!self.drag) return;
      var d = self.drag;
      if (self.sim) {
        d.node.fx = null;
        d.node.fy = null;
        self.sim.alphaTarget(0);
      }
      return d;
    }

    canvas.addEventListener('pointerup', function (e) {
      var d = releaseNode();
      if (d) {
        self.drag = null;
        if (!d.moved) self.open(d.idx);
      }
      if (self.pan) self.pan = null;
      try { canvas.releasePointerCapture(e.pointerId); } catch (err) {}
    });
    canvas.addEventListener('pointercancel', function (e) {
      releaseNode();
      self.drag = null;
      self.pan = null;
      try { canvas.releasePointerCapture(e.pointerId); } catch (err) {}
    });

    canvas.addEventListener('pointerleave', function () {
      if (self.drag || self.pan) return;
      if (self.hover >= 0) {
        self.hover = -1;
        canvas.style.cursor = 'grab';
        self.draw();
      }
    });

    canvas.addEventListener('wheel', function (e) {
      e.preventDefault();
      var p = local(e);
      var factor = Math.exp(-e.deltaY * 0.0015);
      factor = Math.max(0.5, Math.min(2, factor));
      var ns = Math.max(0.02, Math.min(20, self.scale * factor));
      var k = ns / self.scale;
      self.tx = p[0] - (p[0] - self.tx) * k;
      self.ty = p[1] - (p[1] - self.ty) * k;
      self.scale = ns;
      self.userMovedView = true;
      self.draw();
    }, { passive: false });

    canvas.addEventListener('dblclick', function () {
      self.userMovedView = false;
      self.fit();
      self.draw();
    });
  };

  GraphView.prototype.draw = function () {
    var canvas = this.canvas;
    var w = canvas.clientWidth;
    var h = canvas.clientHeight;
    if (!w || !h) return;
    var dpr = window.devicePixelRatio || 1;
    var pw = Math.round(w * dpr);
    var ph = Math.round(h * dpr);
    if (canvas.width !== pw || canvas.height !== ph) {
      canvas.width = pw;
      canvas.height = ph;
    }
    var ctx = this.ctx;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);

    var darkgray = cssVar('--darkgray', '#4e4e4e');
    var gray = cssVar('--gray', '#727272');
    var secondary = cssVar('--secondary', '#284b63');
    var lightgray = cssVar('--lightgray', '#e5e5e5');
    var dark = cssVar('--dark', '#2b2b2b');
    var bg = cssVar('--light', '#faf8f8');
    var tertiary = cssVar('--tertiary', '#587971');

    var self = this;
    var data = this.data;
    var subset = this.subset;
    var hover = this.hover;
    // Nodes scale with the view transform (like Quartz's Pixi stage). Local
    // graphs normalise against their fit scale; the global graph's world is
    // already in canvas pixels, so the absolute zoom is used.
    var radiusScale = this.isGlobal ? this.scale : (this.baseScale ? this.scale / this.baseScale : 1);
    var neigh = null;
    if (hover >= 0) {
      neigh = {};
      neigh[hover] = true;
      var adj = data.adj[hover] || [];
      for (var k = 0; k < adj.length; k++) {
        if (this.set[adj[k]]) neigh[adj[k]] = true;
      }
    }

    var pos = function (i) {
      var sn = self.simNodes[i];
      return [sn.x * self.scale + self.tx, sn.y * self.scale + self.ty];
    };

    // links: lightgray by default, gray for edges of the hovered node; the
    // rest drop to 20% alpha (Quartz's renderLinks).
    ctx.lineWidth = 1;
    for (var li = 0; li < this.links.length; li++) {
      var l = this.links[li];
      var a = pos(l.source);
      var b = pos(l.target);
      var highlight = hover >= 0 && (l.source === hover || l.target === hover);
      ctx.strokeStyle = highlight ? gray : lightgray;
      ctx.globalAlpha = hover < 0 ? 1 : (highlight ? 1 : 0.2);
      ctx.beginPath();
      ctx.moveTo(a[0], a[1]);
      ctx.lineTo(b[0], b[1]);
      ctx.stroke();
    }
    ctx.globalAlpha = 1;

    // nodes: current page = secondary, visited or tag nodes = tertiary, else gray
    var visited = getVisited();
    var dimOthers = this.isGlobal; // Quartz's focusOnHover only for global graph
    var screenPos = {};
    var screenRad = {};
    for (var si = 0; si < subset.length; si++) {
      var idx = subset[si];
      var n = data.nodes[idx];
      var p = pos(idx);
      var r = nodeRadius(idx, data) * radiusScale;
      screenPos[idx] = p;
      screenRad[idx] = r;
      ctx.globalAlpha = (hover >= 0 && dimOthers && !neigh[idx]) ? 0.2 : 1;
      ctx.beginPath();
      ctx.arc(p[0], p[1], r, 0, Math.PI * 2);
      var isTag = (n.id || '').indexOf('tags/') === 0;
      var fill;
      if (isTag) fill = bg;
      else if (idx === this.current) fill = secondary;
      else if (visited.has(data.nodes[idx].id)) fill = tertiary;
      else fill = gray;
      ctx.fillStyle = fill;
      ctx.fill();
      if (isTag) {
        ctx.lineWidth = 2;
        ctx.strokeStyle = tertiary;
        ctx.stroke();
      }
    }
    ctx.globalAlpha = 1;

    // labels: hidden by default like Quartz. The hovered node always shows
    // its title (centered above, slightly larger); zooming in fades all labels
    // in: alpha = (zoom - 1) / 3.75, clamped to [0, 1].
    var zoomK = this.baseScale ? this.scale / this.baseScale : 1;
    var zoomAlpha = Math.max(0, Math.min(1, (zoomK - 1) / 3.75));
    if (zoomAlpha > 0 || hover >= 0) {
      var fontFamily = cssVar('--bodyFont', 'sans-serif');
      ctx.textAlign = 'center';
      ctx.textBaseline = 'bottom';
      for (var sj = 0; sj < subset.length; sj++) {
        var j = subset[sj];
        var isHover = j === hover;
        var alpha = isHover ? 1 : zoomAlpha;
        if (alpha <= 0.01) continue;
        var pj = screenPos[j];
        if (!pj) continue;
        var label = data.nodes[j].title || data.nodes[j].id;
        ctx.font = (isHover ? '600 ' : '') + (isHover ? 14 : 12.5) + 'px ' + fontFamily;
        // Anchor the label to the node's world position, exactly like Quartz:
        // no clamping to the canvas edge, so labels pan/zoom off-screen with
        // their node and are only partially visible near the viewport border.
        ctx.globalAlpha = alpha;
        ctx.fillStyle = (j === this.current) ? secondary : dark;
        ctx.fillText(label, pj[0], pj[1] - screenRad[j] - 5);
      }
    }
    ctx.textAlign = 'left';
    ctx.textBaseline = 'alphabetic';
    ctx.globalAlpha = 1;
  };

  function redrawGraphViews() {
    for (var i = 0; i < graphViews.length; i++) graphViews[i].draw();
  }

  function loadGraphData() {
    if (graphDataPromise) return graphDataPromise;
    var base = document.body.dataset.root || './';
    graphDataPromise = fetch(base + 'graph.json')
      .then(function (res) { if (!res.ok) throw new Error('HTTP ' + res.status); return res.json(); })
      .then(function (data) {
        if (!data || !data.nodes) throw new Error('bad graph');
        var n = data.nodes.length;
        var adj = new Array(n);
        for (var i = 0; i < n; i++) adj[i] = [];
        for (var j = 0; j < data.links.length; j++) {
          var l = data.links[j];
          adj[l.source].push(l.target);
          adj[l.target].push(l.source);
        }
        data.adj = adj;
        return data;
      })
      .catch(function () { return null; });
    return graphDataPromise;
  }

  // Pages without a graph panel (folder/tag/canvas/base/404) do not include the
  // d3 script. When SPA navigation then lands on a note, the graph panel exists
  // but window.d3 does not, which would leave the simulation uninitialised
  // (dragging would move only the dragged node). Load d3 lazily in that case.
  var d3Loading = null;
  function ensureD3(cb) {
    if (window.d3 && window.d3.forceSimulation) { cb(); return; }
    if (d3Loading) { d3Loading.then(cb); return; }
    var base = document.body.dataset.static || './static/';
    d3Loading = new Promise(function (resolve) {
      var s = document.createElement('script');
      s.src = base + 'd3.min.js';
      s.onload = function () { resolve(); };
      s.onerror = function () { resolve(); };
      document.head.appendChild(s);
    });
    d3Loading.then(cb);
  }

  function setupGraphPanel(panel, data) {
    var byId = {};
    for (var i = 0; i < data.nodes.length; i++) byId[data.nodes[i].id] = i;
    var slug = document.body.dataset.slug || '';
    addVisited(slug);
    var current = byId.hasOwnProperty(slug) ? byId[slug] : -1;

    var localCanvas = panel.querySelector('.graph-container canvas');
    var localWrap = localCanvas ? localCanvas.parentElement : null;
    if (localCanvas && current >= 0) {
      var subset = [current];
      var seen = {};
      seen[current] = true;
      var adj = data.adj[current] || [];
      for (var k = 0; k < adj.length; k++) {
        if (!seen[adj[k]]) {
          seen[adj[k]] = true;
          subset.push(adj[k]);
        }
      }
      var view = new GraphView(localCanvas, data, subset, current, {});
      graphViews.push(view);
      view.draw();
    } else if (localWrap) {
      localWrap.style.display = 'none';
    }

    var overlay = panel.querySelector('.global-graph-outer');
    var globalBtn = panel.querySelector('.global-graph-icon');
    if (!overlay || !globalBtn) return;
    var allIdx = null;
    var globalView = null;

    function openGlobal() {
      if (!allIdx) {
        allIdx = [];
        for (var n = 0; n < data.nodes.length; n++) allIdx.push(n);
      }
      // A position:sticky sidebar creates a stacking context; reparent the
      // overlay to <body> so it covers the whole page (Quartz layer order).
      if (overlay.parentElement !== document.body) document.body.appendChild(overlay);
      overlay.classList.add('active');
      if (!globalView) {
        var c = overlay.querySelector('.global-graph-container canvas');
        globalView = new GraphView(c, data, allIdx, current, { global: true });
        graphViews.push(globalView);
      } else {
        globalView.start();
      }
    }

    function closeGlobal() {
      overlay.classList.remove('active');
      if (globalView) {
        globalView.stop();
        if (globalView.hover >= 0) {
          globalView.hover = -1;
          globalView.draw();
        }
      }
      panel.__qgCloseGlobal = null;
    }

    globalBtn.addEventListener('click', openGlobal);
    overlay.addEventListener('mousedown', function (e) {
      if (e.target === overlay) closeGlobal();
    });
    panel.__qgCloseGlobal = closeGlobal;
  }

  function initGraphs() {
    for (var i = 0; i < graphViews.length; i++) {
      if (graphViews[i].stop) graphViews[i].stop();
    }
    graphViews = [];
    if (document.body.dataset.graph !== 'true') return;
    var panel = document.querySelector('.graph');
    if (!panel) return;
    loadGraphData().then(function (data) {
      if (!panel.isConnected) return;
      if (!data) {
        panel.style.display = 'none';
        return;
      }
      ensureD3(function () {
        if (!panel.isConnected) return;
        setupGraphPanel(panel, data);
      });
    });
  }

  // -------------------------------------------------------- callouts / toc
  document.addEventListener('click', function (e) {
    var t = e.target;
    if (!t || !t.closest) return;
    if (t.closest('.fold-callout-icon') || t.closest('.callout-title')) {
      var callout = t.closest('.callout.is-collapsible');
      if (callout) {
        callout.classList.toggle('is-collapsed');
        var content = callout.querySelector('.callout-content');
        if (content) content.style.gridTemplateRows = callout.classList.contains('is-collapsed') ? '0fr' : '1fr';
      }
      return;
    }
    var tocBtn = t.closest('.toc-header');
    if (tocBtn) {
      tocBtn.classList.toggle('collapsed');
      tocBtn.setAttribute('aria-expanded', tocBtn.getAttribute('aria-expanded') === 'true' ? 'false' : 'true');
      var content = tocBtn.nextElementSibling;
      if (content) content.classList.toggle('collapsed');
      return;
    }
    var folderIcon = t.closest('.folder-icon');
    if (folderIcon) {
      var container = folderIcon.closest('.folder-container');
      if (container) {
        container.classList.toggle('collapsed');
        var outer = container.nextElementSibling;
        if (outer) {
          outer.classList.toggle('open');
          saveFolderState(container.dataset.folderpath, !outer.classList.contains('open'));
        }
      }
      return;
    }
    var expBtn = t.closest('.explorer-toggle');
    if (expBtn) {
      var explorer = expBtn.closest('.explorer');
      if (explorer) explorer.classList.toggle('collapsed');
    }
  });

  document.addEventListener('mouseover', function (e) {
    var t = e.target;
    if (!t || !t.closest) return;
    var card = t.closest('.search-layout .result-card');
    if (card) {
      var container = card.closest('.search');
      if (container && container.__previewCard !== card) {
        container.__previewCard = card;
        showSearchPreview(card);
      }
    }
  });

  // ------------------------------------------------------------- explorer
  function saveFolderState(path, collapsed) {
    if (!path) return;
    try {
      var state = JSON.parse(localStorage.getItem('fileTree') || '[]');
      if (!Array.isArray(state)) state = [];
      state = state.filter(function (s) { return s.path !== path; });
      state.push({ path: path, collapsed: !!collapsed });
      localStorage.setItem('fileTree', JSON.stringify(state));
    } catch (e) {}
  }

  function restoreFolderState() {
    var state = [];
    try { state = JSON.parse(localStorage.getItem('fileTree') || '[]'); } catch (e) {}
    if (!Array.isArray(state)) return;
    var map = {};
    state.forEach(function (s) { map[s.path] = !!s.collapsed; });
    var containers = document.querySelectorAll('.folder-container[data-folderpath]');
    for (var i = 0; i < containers.length; i++) {
      var p = containers[i].dataset.folderpath;
      if (!map.hasOwnProperty(p)) continue;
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
        var li = a.closest('.tree-item');
        var cur4 = a.closest('.folder-outer');
        while (cur4) {
          cur4.classList.add('open');
          cur4 = cur4.parentElement ? cur4.parentElement.closest('.folder-outer') : null;
        }
        void li;
      }
    }
  }

  // ------------------------------------------------------------------ misc
  function setupTocScrollSpy() {
    if (!('IntersectionObserver' in window)) return;
    if (window.__qgTocObserver) window.__qgTocObserver.disconnect();
    var observer = new IntersectionObserver(function (entries) {
      for (var i = 0; i < entries.length; i++) {
        var entry = entries[i];
        var slug = entry.target.id;
        var els = document.querySelectorAll('a[data-for="' + slug.replace(/"/g, '\\"') + '"]');
        for (var j = 0; j < els.length; j++) {
          if (slug && entry.isIntersecting) els[j].classList.add('in-view');
          else if (slug) els[j].classList.remove('in-view');
        }
      }
    }, { rootMargin: '0px 0px -80% 0px' });
    var headers = document.querySelectorAll('h1[id], h2[id], h3[id], h4[id], h5[id], h6[id]');
    for (var i = 0; i < headers.length; i++) observer.observe(headers[i]);
    window.__qgTocObserver = observer;
  }

  var copySVG = '<svg aria-hidden="true" height="16" viewBox="0 0 16 16" width="16"><path fill-rule="evenodd" d="M0 6.75C0 5.784.784 5 1.75 5h1.5a.75.75 0 010 1.5h-1.5a.25.25 0 00-.25.25v7.5c0 .138.112.25.25.25h7.5a.25.25 0 00.25-.25v-1.5a.75.75 0 011.5 0v1.5A1.75 1.75 0 019.25 16h-7.5A1.75 1.75 0 010 14.25v-7.5z"></path><path fill-rule="evenodd" d="M5 1.75C5 .784 5.784 0 6.75 0h7.5C15.216 0 16 .784 16 1.75v7.5A1.75 1.75 0 0114.25 11h-7.5A1.75 1.75 0 015 9.25v-7.5zm1.75-.25a.25.25 0 00-.25.25v7.5c0 .138.112.25.25.25h7.5a.25.25 0 00.25-.25v-7.5a.25.25 0 00-.25-.25h-7.5z"></path></svg>';
  var checkSVG = '<svg aria-hidden="true" height="16" viewBox="0 0 16 16" width="16"><path fill-rule="evenodd" fill="rgb(63, 185, 80)" d="M13.78 4.22a.75.75 0 010 1.06l-7.25 7.25a.75.75 0 01-1.06 0L2.22 9.28a.75.75 0 011.06-1.06L6 10.94l6.72-6.72a.75.75 0 011.06 0z"></path></svg>';

  function setupClipboard() {
    var pres = document.querySelectorAll('pre');
    for (var i = 0; i < pres.length; i++) {
      var pre = pres[i];
      if (pre.querySelector('.clipboard-button')) continue;
      var code = pre.querySelector('code');
      if (!code) continue;
      var btn = document.createElement('button');
      btn.className = 'clipboard-button';
      btn.type = 'button';
      btn.setAttribute('aria-label', 'Copy source');
      btn.innerHTML = copySVG;
      btn.addEventListener('click', function (ev) {
        ev.preventDefault();
        ev.stopPropagation();
        var c = this.parentElement.querySelector('code');
        var src = c ? c.innerText.replace(/\n\n/g, '\n') : '';
        var b = this;
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(src).then(function () {
            b.innerHTML = checkSVG;
            setTimeout(function () { b.innerHTML = copySVG; }, 2000);
          }, function () {});
        }
      });
      pre.prepend(btn);
    }
  }

  function setupCanvas() {
    var containers = document.querySelectorAll('.canvas-container');
    for (var i = 0; i < containers.length; i++) {
      var container = containers[i];
      if (container.dataset.qgBound === '1') continue;
      container.dataset.qgBound = '1';
      var vp = container.querySelector('.canvas-viewport');
      if (!vp) continue;
      var w = parseFloat(container.dataset.width) || 800;
      var h = parseFloat(container.dataset.height) || 500;
      var minZ = parseFloat(container.dataset.minZoom) || 0.1;
      var maxZ = parseFloat(container.dataset.maxZoom) || 5;
      var st = { scale: 1, tx: 0, ty: 0 };
      container.__canvasState = st;
      (function (container, vp, w, h, minZ, maxZ, st) {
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
        container.__canvasFit = fit;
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
      })(container, vp, w, h, minZ, maxZ, st);
    }
  }

  function setupExplorer() {
    var explorer = document.querySelector('.explorer');
    if (!explorer) return;
    if (window.innerWidth <= 800) explorer.classList.add('collapsed');
    restoreFolderState();
  }

  // ------------------------------------------------------------------ SPA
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

  function navigate(href, push) {
    var url;
    try { url = new URL(href, window.location.href); } catch (e) { window.location.href = href; return; }
    return fetch(url.href, { headers: { 'X-Quartz-Go': 'spa' } })
      .then(function (res) {
        if (!res.ok) throw new Error('HTTP ' + res.status);
        return res.text();
      })
      .then(function (text) {
        var parsed = new DOMParser().parseFromString(text, 'text/html');
        var newRoot = parsed.querySelector('#quartz-root');
        var curRoot = document.getElementById('quartz-root');
        if (!newRoot || !curRoot) throw new Error('no quartz-root');
        hidePopover();
        closeSearch();
        var stray = document.querySelectorAll('body > .global-graph-outer');
        for (var so = 0; so < stray.length; so++) stray[so].remove();
        for (var i = 0; i < graphViews.length; i++) {
          if (graphViews[i].stop) graphViews[i].stop();
        }
        graphViews = [];
        curRoot.replaceWith(document.importNode(newRoot, true));
        document.title = parsed.title;
        if (parsed.body.dataset.slug) document.body.dataset.slug = parsed.body.dataset.slug;
        if (parsed.body.dataset.static) document.body.dataset.static = parsed.body.dataset.static;
        if (parsed.body.dataset.root) document.body.dataset.root = parsed.body.dataset.root;
        if (parsed.body.dataset.graph) document.body.dataset.graph = parsed.body.dataset.graph;
        if (parsed.body.dataset.search) document.body.dataset.search = parsed.body.dataset.search;
        if (push) history.pushState({}, '', url.pathname + url.search + url.hash);
        afterNav();
        scrollToHash(url.hash);
      })
      .catch(function () {
        window.location.href = url.href;
      });
  }

  function isInternalAnchor(a) {
    if (!a || a.target === '_blank' || a.hasAttribute('download')) return false;
    if (!a.classList.contains('internal')) return false;
    if (a.classList.contains('asset') || a.classList.contains('broken') || a.classList.contains('unpublished')) return false;
    var href = a.getAttribute('href');
    if (!href || href.charAt(0) === '#') return false;
    if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(href)) return false;
    return true;
  }

  document.addEventListener('click', function (e) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    var t = e.target;
    var a = t && t.closest ? t.closest('a') : null;
    if (a && a.closest('.search')) {
      closeSearch();
      if (document.body.dataset.spa === 'true' && a.classList.contains('result-card')) {
        e.preventDefault();
        hidePopover();
        navigate(a.getAttribute('href'), true);
      }
      return;
    }
    if (!isInternalAnchor(a)) return;
    if (document.body.dataset.spa !== 'true') return;
    e.preventDefault();
    hidePopover();
    navigate(a.getAttribute('href'), true);
  });

  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape') return;
    var panel = document.querySelector('.graph');
    if (panel && panel.__qgCloseGlobal) panel.__qgCloseGlobal();
    else {
      var overlay = document.querySelector('.global-graph-outer.active');
      if (overlay) overlay.classList.remove('active');
    }
  });

  window.addEventListener('popstate', function () {
    if (document.body.dataset.spa !== 'true') return;
    navigate(window.location.pathname + window.location.search + window.location.hash, false);
  });

  window.addEventListener('resize', function () {
    redrawGraphViews();
  });

  function bindHeaderButtons() {
    var btns = document.querySelectorAll('.darkmode');
    for (var i = 0; i < btns.length; i++) {
      if (btns[i].dataset.qgBound === '1') continue;
      btns[i].dataset.qgBound = '1';
      btns[i].addEventListener('click', function () {
        setTheme(currentTheme() === 'dark' ? 'light' : 'dark');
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

  function afterNav() {
    bindHeaderButtons();
    syncCodeTheme();
    markActiveTree();
    setupExplorer();
    setupSearch();
    renderMath(document);
    renderMermaid(document);
    initGraphs();
    setupTocScrollSpy();
    setupClipboard();
    setupCanvas();
  }

  window.__qgNavigate = navigate;

  function init() {
    if (!root.hasAttribute('reader-mode')) root.setAttribute('reader-mode', 'off');
    afterNav();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
