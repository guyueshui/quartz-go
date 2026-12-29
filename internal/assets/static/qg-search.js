/* quartz-go front-end: full-text search overlay.
 *
 * The index (static/contentIndex.json) is fetched on first use. Results are
 * rendered into `.search-layout`; hovering/keyboard-navigating a result card
 * shows a page preview in `.search-preview` using the shared fragment cache.
 */
(function () {
  'use strict';

  var QG = window.__qg || (window.__qg = {});
  var util = QG.util;

  var indexPromise = null;
  var activeCard = -1;
  var renderedQuery = '';
  // Monotonic counters make stale async work (index load, preview fetch) a
  // no-op: only the latest search run / hovered card may touch the DOM.
  var runSeq = 0;
  var previewSeq = 0;

  function loadIndex() {
    if (indexPromise) return indexPromise;
    indexPromise = fetch(util.baseStatic() + 'contentIndex.json')
      .then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      })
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
        return arr;
      })
      .catch(function () {
        indexPromise = null;
        return [];
      });
    return indexPromise;
  }

  // Wraps every occurrence of `tokens` in <span class="highlight">, escaping
  // HTML exactly once. The previous implementation re-highlighted already
  // escaped HTML, so a later token such as "class" or "span" could match the
  // markup injected for an earlier token.
  function highlightText(text, tokens) {
    var words = [];
    for (var i = 0; i < tokens.length; i++) {
      if (tokens[i]) words.push(util.escapeRegExp(tokens[i]));
    }
    if (!words.length) return util.escapeHTML(text);
    // Longest token first so "highlight" wins over "high".
    words.sort(function (a, b) { return b.length - a.length; });
    var re;
    try {
      re = new RegExp('(' + words.join('|') + ')', 'gi');
    } catch (e) {
      return util.escapeHTML(text);
    }
    var parts = String(text).split(re);
    var out = '';
    for (var p = 0; p < parts.length; p++) {
      if (p % 2 === 1) out += '<span class="highlight">' + util.escapeHTML(parts[p]) + '</span>';
      else out += util.escapeHTML(parts[p]);
    }
    return out;
  }

  // Highlights tokens inside an already-rendered DOM fragment (search preview),
  // walking text nodes so existing markup is never interpreted as a token.
  function highlightWithin(root, tokens) {
    if (!tokens || !tokens.length) return;
    var alt = tokens.slice().sort(function (a, b) { return b.length - a.length; }).map(util.escapeRegExp).join('|');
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
      var last = 0;
      var m;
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

  function scoreEntry(e, tokens) {
    var score = 0;
    for (var t = 0; t < tokens.length; t++) {
      var tok = tokens[t];
      var inTitle = e._title.indexOf(tok) >= 0;
      var inTags = e._tags.indexOf(tok) >= 0;
      var idx = e._content.indexOf(tok);
      if (!inTitle && !inTags && idx < 0) return -1;
      if (inTitle) score += 8;
      if (inTags) score += 4;
      if (idx >= 0) score += 1;
    }
    return score;
  }

  function snippetFor(e, tokens) {
    var content = e.content || '';
    if (!content) return '';
    var pos = -1;
    for (var ti = 0; ti < tokens.length; ti++) {
      var p = e._content.indexOf(tokens[ti]);
      if (p >= 0 && (pos < 0 || p < pos)) pos = p;
    }
    if (pos >= 0) {
      var start = Math.max(0, pos - 24);
      var end = Math.min(content.length, pos + 76);
      return (start > 0 ? '…' : '') + content.slice(start, end) + (end < content.length ? '…' : '');
    }
    return content.slice(0, 96) + (content.length > 96 ? '…' : '');
  }

  function run() {
    var container = document.querySelector('.search');
    if (!container) return;
    var input = container.querySelector('.search-bar');
    var space = container.querySelector('.search-space');
    var layout = container.querySelector('.search-layout');
    var preview = container.querySelector('.search-preview');
    if (!input || !layout) return;

    var q = input.value.trim().toLowerCase();
    var seq = ++runSeq;
    // Invalidate any in-flight preview from the previous query.
    previewSeq++;
    activeCard = -1;

    if (!q) {
      layout.classList.remove('display-results');
      if (space) space.classList.remove('display-results');
      layout.innerHTML = '';
      if (preview) preview.innerHTML = '';
      container.__previewCard = null;
      renderedQuery = '';
      return;
    }

    loadIndex().then(function (list) {
      if (seq !== runSeq || !container.isConnected || input.value.trim().toLowerCase() !== q) return;
      var tokens = q.split(/\s+/).filter(Boolean);
      var scored = [];
      for (var i = 0; i < list.length; i++) {
        var score = scoreEntry(list[i], tokens);
        if (score >= 0) scored.push({ entry: list[i], score: score });
      }
      scored.sort(function (a, b) {
        if (b.score !== a.score) return b.score - a.score;
        return (a.entry.title || '').localeCompare(b.entry.title || '');
      });

      var top = scored.slice(0, 30);
      var base = util.baseRoot();
      var html = '';
      if (!top.length) {
        html = '<a class="result-card no-match"><h3>No results.</h3><p>Try another search term?</p></a>';
      }
      for (var j = 0; j < top.length; j++) {
        var e = top[j].entry;
        html += '<a class="result-card" href="' + base + e.url + '" data-for="' + util.escapeHTML(e._key) + '">' +
          '<h3>' + highlightText(e.title || '', tokens) + '</h3>' +
          '<p>' + highlightText(snippetFor(e, tokens), tokens) + '</p></a>';
      }
      layout.innerHTML = '<div class="results-container">' + html + '</div>';
      layout.classList.add('display-results');
      renderedQuery = q;
      // The preview column only appears for real results; "No results." spans
      // the full search width instead of leaving an empty bordered panel.
      if (space) space.classList.toggle('display-results', top.length > 0);
      activeCard = -1;
      container.__previewCard = null;
      if (preview) preview.innerHTML = '';

      var firstCard = layout.querySelector('.result-card:not(.no-match)');
      if (firstCard) {
        firstCard.classList.add('focus');
        activeCard = 0;
        container.__previewCard = firstCard;
        showPreview(firstCard);
      }
    });
  }

  function showPreview(card) {
    var container = document.querySelector('.search');
    if (!container) return;
    var preview = container.querySelector('.search-preview');
    if (!preview) return;
    var href = card.getAttribute('href');
    if (!href) return;
    var url;
    // The 404 page renders result hrefs relative to the deployment root via
    // <base>; resolve them the same way the browser resolves the anchor.
    try { url = new URL(href, document.baseURI); } catch (e) { return; }

    var seq = ++previewSeq;
    var wrap = document.createElement('div');
    wrap.className = 'preview-container';
    wrap.innerHTML = '<div class="preview-inner"></div>';
    var inner = wrap.querySelector('.preview-inner');
    preview.innerHTML = '';
    preview.appendChild(wrap);

    util.fetchHints(url).then(function (html) {
      // Ignore late responses for cards that are no longer hovered/focused.
      if (seq !== previewSeq || container.__previewCard !== card || !wrap.isConnected) return;
      inner.innerHTML = html;
      util.rebaseURLs(inner, url);
      util.prefixIDs(inner, 'search-preview-');
      if (QG.ui) QG.ui.wrapTables(inner);
      var input = container.querySelector('.search-bar');
      var tokens = input ? input.value.trim().toLowerCase().split(/\s+/).filter(Boolean) : [];
      highlightWithin(inner, tokens);
      QG.media.renderMath(inner);
      var marks = inner.querySelectorAll('.highlight');
      var longest = null;
      for (var i = 0; i < marks.length; i++) {
        if (!longest || marks[i].textContent.length > longest.textContent.length) longest = marks[i];
      }
      if (longest) {
        var wr = wrap.getBoundingClientRect();
        var lr = longest.getBoundingClientRect();
        wrap.scrollTop = Math.max(0, wrap.scrollTop + (lr.top - wr.top) - 16);
      }
    }).catch(function () {});
  }

  function open() {
    var container = document.querySelector('.search');
    if (!container) return;
    var overlay = container.querySelector('.search-container');
    var button = container.querySelector('.search-button');
    var input = container.querySelector('.search-bar');
    if (overlay) overlay.classList.add('active');
    if (button) button.setAttribute('aria-expanded', 'true');
    if (input) { input.focus(); input.select(); }
    loadIndex();
  }

  function close() {
    var container = document.querySelector('.search');
    if (!container) return;
    var overlay = container.querySelector('.search-container');
    var button = container.querySelector('.search-button');
    if (overlay) overlay.classList.remove('active');
    if (button) button.setAttribute('aria-expanded', 'false');
  }

  function setup() {
    var container = document.querySelector('.search');
    if (!container || container.dataset.bound === '1') return;
    container.dataset.bound = '1';
    var button = container.querySelector('.search-button');
    var input = container.querySelector('.search-bar');
    var overlay = container.querySelector('.search-container');
    var layout = container.querySelector('.search-layout');

    if (button) button.addEventListener('click', function () {
      if (overlay && overlay.classList.contains('active')) close(); else open();
    });
    if (input) input.addEventListener('input', run);
    if (overlay) overlay.addEventListener('mousedown', function (e) {
      if (e.target === overlay) close();
    });
    // Hovering a card updates the preview. Mouseover bubbles from the cards,
    // so one delegated listener on the (persistent) layout is enough.
    if (layout) layout.addEventListener('mouseover', function (e) {
      var card = e.target.closest ? e.target.closest('.result-card') : null;
      if (!card || card.classList.contains('no-match')) return;
      if (container.__previewCard === card) return;
      container.__previewCard = card;
      showPreview(card);
    });
  }

  function onKeyDown(e) {
    var container = document.querySelector('.search');
    var overlay = container ? container.querySelector('.search-container') : null;
    var isOpen = overlay && overlay.classList.contains('active');
    if (e.key === 'Escape' && isOpen) { close(); return; }
    if ((e.key === 'k' || e.key === 'K') && (e.metaKey || e.ctrlKey)) {
      if (!container) return; // search is disabled on this page
      e.preventDefault();
      if (isOpen) close(); else open();
      return;
    }
    if (e.key === '/' && !isOpen) {
      if (!container) return;
      var el = document.activeElement;
      var tag = (el && el.tagName) || '';
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || (el && el.isContentEditable)) return;
      e.preventDefault();
      open();
      return;
    }
    if (!isOpen) return;
    var input = container.querySelector('.search-bar');
    if (!input || renderedQuery !== input.value.trim().toLowerCase()) return;
    var cards = container.querySelectorAll('.result-card:not(.no-match)');
    if (!cards.length) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      activeCard += e.key === 'ArrowDown' ? 1 : -1;
      if (activeCard < 0) activeCard = cards.length - 1;
      if (activeCard >= cards.length) activeCard = 0;
      for (var i = 0; i < cards.length; i++) cards[i].classList.toggle('focus', i === activeCard);
      var selected = cards[activeCard];
      if (selected && selected.scrollIntoView) selected.scrollIntoView({ block: 'nearest' });
      if (selected) {
        container.__previewCard = selected;
        showPreview(selected);
      }
    } else if (e.key === 'Enter') {
      e.preventDefault();
      var target = activeCard >= 0 ? cards[activeCard] : cards[0];
      if (target && target.click) target.click();
    }
  }

  function init() {
    document.addEventListener('keydown', onKeyDown);
  }

  QG.search = {
    init: init,
    setup: setup,
    open: open,
    close: close,
    run: run
  };
})();
