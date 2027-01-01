/* quartz-go front-end: full-text search overlay.
 *
 * The index (static/contentIndex.json) is fetched on first use. Results are
 * rendered into `.search-layout`; hovering/keyboard-navigating a result card
 * shows a page preview in `.search-preview` using the shared fragment cache.
 *
 * Sections: index + scoring → highlighting → result rendering → preview →
 * dialog semantics / focus trap → open/close → keyboard handling → binding.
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
  var MAX_RESULTS = 30;
  var CARD_SELECTOR = '.result-card:not(.no-match)';

  // ------------------------------------------------------------ index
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

  function tokenize(query) {
    return query.trim().toLowerCase().split(/\s+/).filter(Boolean);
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

  function rankEntries(list, tokens) {
    var scored = [];
    for (var i = 0; i < list.length; i++) {
      var score = scoreEntry(list[i], tokens);
      if (score >= 0) scored.push({ entry: list[i], score: score });
    }
    scored.sort(function (a, b) {
      if (b.score !== a.score) return b.score - a.score;
      return (a.entry.title || '').localeCompare(b.entry.title || '');
    });
    return scored.slice(0, MAX_RESULTS);
  }

  // --------------------------------------------------------- highlighting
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

  function highlightPattern(tokens) {
    var alt = tokens.slice().sort(function (a, b) { return b.length - a.length; })
      .map(util.escapeRegExp).join('|');
    try { return new RegExp('(' + alt + ')', 'gi'); } catch (e) { return null; }
  }

  // Highlights tokens inside an already-rendered DOM fragment (search preview),
  // walking text nodes so existing markup is never interpreted as a token.
  function highlightWithin(root, tokens) {
    if (!tokens || !tokens.length) return;
    var re = highlightPattern(tokens);
    if (!re) return;
    var walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
    var nodes = [];
    while (walker.nextNode()) nodes.push(walker.currentNode);
    for (var i = 0; i < nodes.length; i++) {
      var node = nodes[i];
      // Wrapping tokens inside Mermaid source or rendered SVG would corrupt
      // the diagram (and SVG text is not really searchable prose anyway).
      var host = node.parentElement;
      if (host && host.closest && host.closest('.mermaid, svg')) continue;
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

  // --------------------------------------------------------- result rendering
  function renderNoResults() {
    // No results: the container is a status region, not a listbox, so
    // the status node is not an illegal child of role=listbox.
    return '<div class="results-container" role="status" id="search-status">' +
      '<div class="result-card no-match">' +
      '<h3>' + util.pick('No results.', '没有找到结果。') + '</h3>' +
      '<p>' + util.pick('Try another search term?', '换个关键词试试？') + '</p></div></div>';
  }

  function renderResults(entries, tokens) {
    var base = util.baseRoot();
    var html = '';
    for (var j = 0; j < entries.length; j++) {
      var e = entries[j].entry;
      html += '<a class="result-card" id="search-option-' + j + '" role="option" aria-selected="false" href="' + base + e.url + '" data-for="' + util.escapeHTML(e._key) + '">' +
        '<h3>' + highlightText(e.title || '', tokens) + '</h3>' +
        '<p>' + highlightText(snippetFor(e, tokens), tokens) + '</p></a>';
    }
    return '<div class="results-container" role="listbox" id="search-results" aria-label="' + util.pick('Search results', '搜索结果') + '">' + html + '</div>';
  }

  // Marks one card as the active combobox option. `cards` is the live
  // NodeList/array being tracked; `idx` may be -1 to clear the selection.
  function applyActiveCard(cards, idx, input) {
    for (var i = 0; i < cards.length; i++) {
      cards[i].classList.toggle('focus', i === idx);
      cards[i].setAttribute('aria-selected', i === idx ? 'true' : 'false');
    }
    var selected = idx >= 0 ? cards[idx] : null;
    if (input) {
      if (selected && selected.id) input.setAttribute('aria-activedescendant', selected.id);
      else input.removeAttribute('aria-activedescendant');
    }
    return selected;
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
      input.setAttribute('aria-expanded', 'false');
      input.removeAttribute('aria-activedescendant');
      input.removeAttribute('aria-controls');
      if (preview) preview.innerHTML = '';
      container.__previewCard = null;
      renderedQuery = '';
      return;
    }

    loadIndex().then(function (list) {
      if (seq !== runSeq || !container.isConnected || input.value.trim().toLowerCase() !== q) return;
      var tokens = q.split(/\s+/).filter(Boolean);
      var top = rankEntries(list, tokens);
      layout.innerHTML = top.length ? renderResults(top, tokens) : renderNoResults();
      input.setAttribute('aria-expanded', String(top.length > 0));
      input.removeAttribute('aria-activedescendant');
      if (top.length > 0) input.setAttribute('aria-controls', 'search-results');
      else input.removeAttribute('aria-controls');
      layout.classList.add('display-results');
      renderedQuery = q;
      // The preview column only appears for real results; "No results." spans
      // the full search width instead of leaving an empty bordered panel.
      if (space) space.classList.toggle('display-results', top.length > 0);
      activeCard = -1;
      container.__previewCard = null;
      if (preview) preview.innerHTML = '';

      var firstCard = layout.querySelector(CARD_SELECTOR);
      if (firstCard) {
        firstCard.classList.add('focus');
        firstCard.setAttribute('aria-selected', 'true');
        activeCard = 0;
        container.__previewCard = firstCard;
        showPreview(firstCard);
        if (firstCard.id) input.setAttribute('aria-activedescendant', firstCard.id);
      }
    });
  }

  // --------------------------------------------------------------- preview
  function scrollLongestHighlight(wrap, inner) {
    var marks = inner.querySelectorAll('.highlight');
    var longest = null;
    for (var i = 0; i < marks.length; i++) {
      if (!longest || marks[i].textContent.length > longest.textContent.length) longest = marks[i];
    }
    if (!longest) return;
    var wr = wrap.getBoundingClientRect();
    var lr = longest.getBoundingClientRect();
    wrap.scrollTop = Math.max(0, wrap.scrollTop + (lr.top - wr.top) - 16);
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
      util.prefixAnchors(inner, 'search-preview-');
      if (QG.ui) QG.ui.wrapTables(inner);
      var input = container.querySelector('.search-bar');
      var tokens = input ? tokenize(input.value) : [];
      highlightWithin(inner, tokens);
      QG.media.renderMath(inner);
      QG.media.renderMermaid(inner);
      scrollLongestHighlight(wrap, inner);
    }).catch(function () {});
  }

  // ------------------------------------------------ dialog semantics / focus
  // Original attributes are remembered the first time the overlay opens and
  // restored on close, so an overlay that is hidden again does not leave
  // dialog semantics behind in the accessibility tree.
  var DIALOG_ATTRS = ['role', 'aria-modal', 'aria-label'];

  function applyDialogAttrs(overlay) {
    if (!overlay.__qgDialogSaved) {
      var saved = {};
      for (var i = 0; i < DIALOG_ATTRS.length; i++) {
        saved[DIALOG_ATTRS[i]] = overlay.hasAttribute(DIALOG_ATTRS[i])
          ? overlay.getAttribute(DIALOG_ATTRS[i]) : null;
      }
      overlay.__qgDialogSaved = saved;
    }
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-label', util.pick('Search site', '站内搜索'));
  }

  function restoreDialogAttrs(overlay) {
    var saved = overlay.__qgDialogSaved;
    if (!saved) return;
    for (var i = 0; i < DIALOG_ATTRS.length; i++) {
      var name = DIALOG_ATTRS[i];
      if (saved[name] === null) overlay.removeAttribute(name);
      else overlay.setAttribute(name, saved[name]);
    }
  }

  // Focusable descendants that are actually rendered. Hidden preview columns
  // (display: none) must not participate in the Tab cycle.
  function focusableIn(root) {
    var sel = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';
    var all = root.querySelectorAll(sel);
    var list = [];
    for (var i = 0; i < all.length; i++) {
      var el = all[i];
      if (el.disabled || el.getAttribute('aria-hidden') === 'true') continue;
      if (!el.getClientRects().length) continue;
      list.push(el);
    }
    return list;
  }

  function trapTab(e, overlay) {
    var list = focusableIn(overlay);
    var input = overlay.querySelector('.search-bar');
    if (!list.length) {
      e.preventDefault();
      if (input) input.focus();
      return;
    }
    var active = document.activeElement;
    var idx = list.indexOf(active);
    if (e.shiftKey) {
      if (idx <= 0) {
        e.preventDefault();
        list[list.length - 1].focus();
      }
    } else if (idx < 0 || idx === list.length - 1) {
      e.preventDefault();
      list[0].focus();
    }
  }

  function close(restoreFocus) {
    var container = document.querySelector('.search');
    if (!container) return;
    var overlay = container.querySelector('.search-container');
    var button = container.querySelector('.search-button');
    var wasOpen = !!(overlay && overlay.classList.contains('active'));
    if (overlay) {
      overlay.classList.remove('active');
      restoreDialogAttrs(overlay);
    }
    document.documentElement.classList.remove('search-open');
    if (button) button.setAttribute('aria-expanded', 'false');
    var input = container.querySelector('.search-bar');
    if (input) {
      input.setAttribute('aria-expanded', 'false');
      input.removeAttribute('aria-activedescendant');
    }
    activeCard = -1;
    // Restore the reader-mode sidebar state that open() temporarily lifted.
    var revealed = document.querySelectorAll('.sidebar[data-search-reveal]');
    for (var r = 0; r < revealed.length; r++) {
      delete revealed[r].dataset.searchReveal;
      revealed[r].classList.remove('qg-reveal');
    }
    if (wasOpen && restoreFocus && button) {
      try { button.focus({ preventScroll: true }); } catch (e) { button.focus(); }
    }
    if (QG.theme && QG.theme.applyReaderInert) QG.theme.applyReaderInert();
  }

  function open() {
    var container = document.querySelector('.search');
    if (!container) return;
    var overlay = container.querySelector('.search-container');
    var button = container.querySelector('.search-button');
    var input = container.querySelector('.search-bar');
    if (overlay) {
      applyDialogAttrs(overlay);
      overlay.classList.add('active');
    }
    document.documentElement.classList.add('search-open');
    // In reader mode the sidebar holding the search overlay is inert and
    // transparent; lift both while the dialog is open so it is visible and
    // focusable. close() restores the reader-mode state.
    var host = container.closest ? container.closest('.sidebar') : null;
    if (host) {
      host.dataset.searchReveal = '1';
      host.classList.add('qg-reveal');
      host.removeAttribute('inert');
    }
    if (button) button.setAttribute('aria-expanded', 'true');
    if (input) {
      input.focus();
      input.select();
      // Re-sync combobox state with the results that survived the close.
      if (input.value.trim()) run();
    }
    loadIndex();
  }

  // --------------------------------------------------------- binding
  function onCardHover(container, e) {
    var card = e.target.closest ? e.target.closest('.result-card') : null;
    if (!card || card.classList.contains('no-match')) return;
    if (container.__previewCard === card) return;
    container.__previewCard = card;
    var layout = container.querySelector('.search-layout');
    if (!layout) return;
    // Keep keyboard state in sync with the pointer: Enter activates the
    // selected card, so hovering a result must move the selection too.
    var cards = layout.querySelectorAll(CARD_SELECTOR);
    var idx = -1;
    for (var i = 0; i < cards.length; i++) {
      if (cards[i] === card) { idx = i; break; }
    }
    if (idx >= 0) {
      activeCard = idx;
      applyActiveCard(cards, idx, container.querySelector('.search-bar'));
    }
    showPreview(card);
  }

  function setup() {
    var container = document.querySelector('.search');
    if (!container || container.dataset.bound === '1') return;
    container.dataset.bound = '1';
    var button = container.querySelector('.search-button');
    var input = container.querySelector('.search-bar');
    var overlay = container.querySelector('.search-container');
    var layout = container.querySelector('.search-layout');

    // Dialog semantics are established during initialisation so the overlay
    // is already described correctly the first time it is shown; close()
    // restores whatever the template originally had.
    if (overlay) applyDialogAttrs(overlay);

    if (button) button.addEventListener('click', function () {
      if (overlay && overlay.classList.contains('active')) close(true); else open();
    });
    if (input) input.addEventListener('input', run);
    if (overlay) overlay.addEventListener('mousedown', function (e) {
      if (e.target === overlay) close(true);
    });
    // Hash-only links inside the search preview (footnotes, backrefs) stay
    // inside the preview instead of navigating or closing the overlay.
    var preview = container.querySelector('.search-preview');
    if (preview) preview.addEventListener('click', function (e) {
      var inner = e.target && e.target.closest ? e.target.closest('.preview-inner') : null;
      if (inner) util.handlePreviewAnchorClick(e, inner);
    });
    // Hovering a card updates the preview. Mouseover bubbles from the cards,
    // so one delegated listener on the (persistent) layout is enough.
    if (layout) layout.addEventListener('mouseover', function (e) {
      onCardHover(container, e);
    });
  }

  // --------------------------------------------------------- keyboard nav
  function isOpenOverlay(overlay) {
    return !!(overlay && overlay.classList.contains('active'));
  }

  function isTypingTarget(el) {
    var tag = (el && el.tagName) || '';
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || !!(el && el.isContentEditable);
  }

  function moveSelection(e, container, input, cards) {
    e.preventDefault();
    activeCard += e.key === 'ArrowDown' ? 1 : -1;
    if (activeCard < 0) activeCard = cards.length - 1;
    if (activeCard >= cards.length) activeCard = 0;
    var selected = applyActiveCard(cards, activeCard, input);
    if (selected && selected.scrollIntoView) selected.scrollIntoView({ block: 'nearest' });
    if (selected) {
      container.__previewCard = selected;
      showPreview(selected);
    }
  }

  function onKeyDown(e) {
    var container = document.querySelector('.search');
    var overlay = container ? container.querySelector('.search-container') : null;
    var isOpen = isOpenOverlay(overlay);
    // Another modal dialog (the global graph) owns the keyboard while it is
    // open; do not let search shortcuts open a hidden overlay behind it.
    if (!isOpen && document.querySelector('.global-graph-outer.active')) return;
    if (e.key === 'Escape' && isOpen) { e.preventDefault(); close(true); return; }
    if (e.key === 'Tab' && isOpen) { trapTab(e, overlay); return; }
    var accel = (e.metaKey || e.ctrlKey) && (e.key === 'k' || e.key === 'K');
    if (accel) {
      if (!container) return; // search is disabled on this page
      e.preventDefault();
      if (isOpen) close(true); else open();
      return;
    }
    if (e.key === '/' && !isOpen) {
      if (!container) return;
      if (isTypingTarget(document.activeElement)) return;
      e.preventDefault();
      open();
      return;
    }
    if (!isOpen) return;
    var input = container.querySelector('.search-bar');
    if (!input || renderedQuery !== input.value.trim().toLowerCase()) return;
    var cards = container.querySelectorAll(CARD_SELECTOR);
    if (!cards.length) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      moveSelection(e, container, input, cards);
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
