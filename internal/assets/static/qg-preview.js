/* quartz-go front-end: hover previews for internal links.
 *
 * A single delegated listener set on document drives a lazily-created
 * #popover. Content comes from the target page's `.popover-hint` elements
 * (shared cache in qg-core.js), with IDs prefixed and URLs rebased so the
 * fragment behaves inside the popover.
 */
(function () {
  'use strict';

  var QG = window.__qg || (window.__qg = {});
  var util = QG.util;

  var popoverEl = null;
  var previewTimer = null;
  var previewHideTimer = null;
  var previewLink = null;
  var pointerX = 0;
  var pointerY = 0;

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
      if (!hoveringLink) hide();
    });
    // Hash-only links inside the fragment (footnotes, backrefs, heading
    // anchors) jump inside the popover rather than the host page.
    popoverEl.addEventListener('click', function (e) {
      var inner = popoverEl.querySelector('.popover-inner');
      if (!inner) return;
      if (!util.handlePreviewAnchorClick(e, inner)) return;
      if (previewHideTimer) { clearTimeout(previewHideTimer); previewHideTimer = null; }
    });
    return popoverEl;
  }

  function hide() {
    if (previewTimer) { clearTimeout(previewTimer); previewTimer = null; }
    if (previewHideTimer) { clearTimeout(previewHideTimer); previewHideTimer = null; }
    previewLink = null;
    if (popoverEl) popoverEl.classList.remove('active-popover');
  }

  function scheduleHide(delay) {
    if (previewHideTimer) clearTimeout(previewHideTimer);
    previewHideTimer = setTimeout(function () {
      previewHideTimer = null;
      if (popoverEl && popoverEl.matches(':hover')) return;
      if (previewLink) return;
      hide();
    }, delay);
  }

  function position() {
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

  function scrollToHash(inner, hash) {
    if (!hash) return;
    try {
      var targetId = 'popover-internal-' + decodeURIComponent(hash.slice(1));
      var ids = inner.querySelectorAll('[id]');
      for (var i = 0; i < ids.length; i++) {
        if (ids[i].id === targetId) { util.scrollPreviewTarget(ids[i], false); return; }
      }
    } catch (e) {}
  }

  function show(link) {
    var url;
    try { url = new URL(link.href, location.href); } catch (e) { return; }
    var el = ensurePopover();
    var inner = el.querySelector('.popover-inner');
    el.classList.add('active-popover');
    position();
    util.fetchHints(url).then(function (html) {
      if (previewLink !== link) return;
      renderFragment(inner, html, url);
      position();
      QG.media.renderMath(inner);
      QG.media.renderMermaid(inner);
      scrollToHash(inner, url.hash);
    }).catch(function () {
      if (previewLink === link) hide();
    });
  }

  function onMouseMove(e) {
    pointerX = e.clientX;
    pointerY = e.clientY;
  }

  function onMouseOver(e) {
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
      show(a);
    }, 120);
  }

  function onMouseOut(e) {
    var t = e.target;
    if (!t || !t.closest) return;
    var a = t.closest('a.internal');
    if (!a || a !== previewLink) return;
    var related = e.relatedTarget;
    if (related && (a.contains(related) || (popoverEl && (related === popoverEl || popoverEl.contains(related))))) return;
    if (previewTimer) { clearTimeout(previewTimer); previewTimer = null; }
    previewLink = null;
    scheduleHide(200);
  }

  // Popover fragments reuse the shared preview pipeline: rendered content is
  // self-contained (rebased URLs, prefixed ids/anchors) before math and
  // diagrams are rendered inside it.
  function renderFragment(inner, html, url) {
    inner.innerHTML = html;
    util.prefixIDs(inner, 'popover-internal-');
    util.prefixAnchors(inner, 'popover-internal-');
    util.rebaseURLs(inner, url);
    if (QG.ui) QG.ui.wrapTables(inner);
  }

  function init() {
    document.addEventListener('mousemove', onMouseMove, { passive: true });
    document.addEventListener('mouseover', onMouseOver);
    document.addEventListener('mouseout', onMouseOut);
  }

  QG.preview = {
    init: init,
    hide: hide,
    show: show
  };
})();
