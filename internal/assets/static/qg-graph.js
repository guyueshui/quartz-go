/* quartz-go front-end: interactive node graph (local sidebar + global overlay).
 *
 * GraphView owns one canvas: a d3-force simulation (when d3 is available)
 * drawn manually so that colors follow the CSS theme variables. The module
 * loads static/graph.json lazily, lazily loads d3 for pages that arrive via
 * SPA navigation, and tears old views down before a page swap.
 *
 * Sections: page-level modal state → shared geometry/theme helpers → GraphView
 * (layout, zoom/fit, pointer + wheel interaction, controls, drawing) → data
 * loading → panel wiring (local graph + global dialog) → module API.
 */
(function () {
  'use strict';

  var QG = window.__qg || (window.__qg = {});
  var util = QG.util;

  var views = [];
  var graphDataPromise = null;
  var d3Promise = null;
  var VISITED_KEY = 'graph-visited';
  var MIN_SCALE = 0.02;
  var MAX_SCALE = 20;
  var HOVER_BREAK = 4;

  // clearGlobalGraphState removes every piece of page-level state the modal
  // global graph sets, regardless of which path (Escape, close button, SPA
  // navigation) ended it. It is safe to call when no overlay is open.
  function clearGlobalGraphState() {
    var rootEl = document.getElementById('quartz-root');
    if (rootEl) rootEl.removeAttribute('inert');
    document.documentElement.classList.remove('global-graph-open');
    var overlays = document.querySelectorAll('.global-graph-outer.active');
    for (var i = 0; i < overlays.length; i++) overlays[i].classList.remove('active');
  }

  // ------------------------------------------------------- shared helpers
  function cssVar(name, fallback) {
    return util.cssVar(name, fallback);
  }

  function getVisited() {
    var raw = util.storageGet(VISITED_KEY);
    if (!raw) return new Set();
    try { return new Set(JSON.parse(raw)); } catch (e) { return new Set(); }
  }

  function addVisited(slug) {
    if (!slug) return;
    try {
      var v = getVisited();
      v.add(slug);
      util.storageSet(VISITED_KEY, JSON.stringify(Array.from(v)));
    } catch (e) {}
  }

  function isTagNode(id) {
    return (id || '').indexOf('tags/') === 0;
  }

  function nodeRadius(idx, data) {
    var deg = data.nodes[idx].degree || 0;
    return 2 + Math.sqrt(deg);
  }

  // The canvas carries a live d3-force simulation; dragging pins a node with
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
    this.touches = {};
    this.pinch = null;
    this.userMovedView = false;
    this.autoFit = true;

    var canvasW = canvas.clientWidth || 1150;
    var canvasH = canvas.clientHeight || 720;
    var initial = initialSimNodes(data, subset, this.isGlobal, canvasW, canvasH);
    this.simNodes = initial.simNodes;
    this.simNodeList = initial.simNodeList;
    var simLinks = initialSimLinks(this.links, this.simNodes);

    if (window.d3 && window.d3.forceSimulation) {
      this.sim = createSimulation(this, simLinks, canvasW, canvasH);
      this.fit();
      this.sim.alpha(1).restart();
    } else {
      this.sim = null;
      this.fit();
    }
    this._bind();
    this.draw();
  }

  // Initial coordinates: the global graph starts from the build-time layout
  // scaled into the canvas so nodes keep readable spacing at zoom 1; a local
  // graph arranges its (current + neighbour) subset on a ring.
  function initialSimNodes(data, subset, isGlobal, canvasW, canvasH) {
    var gScale = 1, gCX = 0, gCY = 0;
    if (isGlobal) {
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

    var simNodes = {};
    var simNodeList = [];
    for (var j = 0; j < subset.length; j++) {
      var idx = subset[j];
      var n = data.nodes[idx];
      var x, y;
      if (isGlobal) {
        x = (n.x - gCX) * gScale;
        y = (n.y - gCY) * gScale;
      } else {
        var angle = (2 * Math.PI * j) / Math.max(1, subset.length);
        var radius = 30 + 11 * Math.sqrt(subset.length);
        x = Math.cos(angle) * radius;
        y = Math.sin(angle) * radius;
      }
      var sn = { idx: idx, x: x, y: y, vx: 0, vy: 0 };
      simNodes[idx] = sn;
      simNodeList.push(sn);
    }
    return { simNodes: simNodes, simNodeList: simNodeList };
  }

  function initialSimLinks(links, simNodes) {
    var simLinks = [];
    for (var k = 0; k < links.length; k++) {
      simLinks.push({
        source: simNodes[links[k].source],
        target: simNodes[links[k].target]
      });
    }
    return simLinks;
  }

  // Quartz Graph parameters: repelForce 0.5 (-50 charge), linkDistance 30,
  // centerForce 0.3 (local) / 0.15 (global) and a radial force for the global
  // graph (enableRadial). Slightly stronger repulsion keeps the 400+ tag
  // nodes from collapsing into dense clusters at overview zoom.
  function linkDistanceFor(view) {
    if (!view.isGlobal) return 30;
    return function (l) {
      // hub nodes (tags with many notes) get longer spokes so their
      // neighbours do not pile into one dense flower.
      var a = view.data.nodes[l.source.idx];
      var b = view.data.nodes[l.target.idx];
      var hub = isTagNode(a.id) ? a : (isTagNode(b.id) ? b : null);
      if (!hub) return 34;
      return 34 + Math.min(30, Math.sqrt(hub.degree || 0) * 3.5);
    };
  }

  function createSimulation(view, simLinks, canvasW, canvasH) {
    var charge = view.isGlobal ? -80 : -50;
    var linkDistance = linkDistanceFor(view);
    var sim = window.d3.forceSimulation(view.simNodeList)
      .force('link', window.d3.forceLink(simLinks).distance(linkDistance).strength(1))
      .force('charge', window.d3.forceManyBody().strength(charge))
      .force('collide', window.d3.forceCollide().radius(function (d) { return nodeRadius(d.idx, view.data) + 2; }).iterations(3))
      .force('x', window.d3.forceX(0).strength(view.isGlobal ? 0.15 : 0.3))
      .force('y', window.d3.forceY(0).strength(view.isGlobal ? 0.15 : 0.3))
      .on('tick', function () {
        if (view.autoFit && !view.userMovedView && !view.drag) view.fit();
        view.draw();
      })
      .on('end', function () {
        if (view.autoFit && !view.userMovedView && !view.drag) view.fit();
        view.draw();
      });
    if (view.isGlobal && window.d3.forceRadial) {
      var ringRadius = (Math.min(canvasW, canvasH) / 2) * 0.76;
      sim.force('radial', window.d3.forceRadial(ringRadius, 0, 0).strength(0.2));
    }
    return sim;
  }

  GraphView.prototype.stop = function () {
    if (this.sim) this.sim.stop();
    var canvas = this.canvas;
    if (canvas && canvas.releasePointerCapture) {
      for (var id in this.touches) {
        if (Object.prototype.hasOwnProperty.call(this.touches, id)) {
          try { canvas.releasePointerCapture(id); } catch (e) {}
        }
      }
    }
    this.touches = {};
    this.pinch = null;
    this.drag = null;
    this.pan = null;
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
    s = Math.max(MIN_SCALE, Math.min(6, s));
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
    var href = util.baseRoot() + (n.url || '');
    if (util.isSPA() && window.__qgNavigate) {
      window.__qgNavigate(href, true);
    } else {
      window.location.href = href;
    }
  };

  // Zoom around a canvas-local point, keeping the world point under it fixed.
  GraphView.prototype.zoomAt = function (px, py, factor) {
    var ns = Math.max(MIN_SCALE, Math.min(MAX_SCALE, this.scale * factor));
    var k = ns / this.scale;
    this.tx = px - (px - this.tx) * k;
    this.ty = py - (py - this.ty) * k;
    this.scale = ns;
    this.userMovedView = true;
    this.draw();
  };

  GraphView.prototype.zoomBy = function (factor) {
    var w = this.canvas.clientWidth || 240;
    var h = this.canvas.clientHeight || 200;
    this.zoomAt(w / 2, h / 2, factor);
  };

  GraphView.prototype.reset = function () {
    this.userMovedView = false;
    this.fit();
    this.draw();
  };

  // Wires the +/−/reset buttons rendered by the template next to one graph.
  // `scope` also owns the button listeners, so bind them only once and resolve
  // the current view through __qgGraphView (page swaps replace the DOM, not
  // this scope).
  GraphView.prototype.bindControls = function (scope) {
    if (!scope) return;
    scope.__qgGraphView = this;
    if (scope.__qgGraphControlsBound) return;
    scope.__qgGraphControlsBound = true;
    var view = function () { return scope.__qgGraphView; };
    function bind(selector, action) {
      var btn = scope.querySelector('.graph-controls ' + selector);
      if (!btn) return;
      btn.addEventListener('click', function (e) {
        e.preventDefault();
        if (view()) action(view());
      });
    }
    bind('.graph-zoom-in', function (v) { v.zoomBy(1.25); });
    bind('.graph-zoom-out', function (v) { v.zoomBy(1 / 1.25); });
    bind('.graph-reset', function (v) { v.reset(); });
  };

  GraphView.prototype._bind = function () {
    bindPointerEvents(this);
    bindWheelEvents(this);
  };

  // ------------------------------------------------- interaction helpers
  function localPoint(canvas, e) {
    var r = canvas.getBoundingClientRect();
    return [e.clientX - r.left, e.clientY - r.top];
  }

  function toWorld(view, x, y) {
    return [(x - view.tx) / view.scale, (y - view.ty) / view.scale];
  }

  function touchCount(view) {
    return Object.keys(view.touches).length;
  }

  function pinchGeometry(view) {
    var ids = Object.keys(view.touches);
    var a = view.touches[ids[0]];
    var b = view.touches[ids[1]];
    var r = view.canvas.getBoundingClientRect();
    var ax = a.x - r.left, ay = a.y - r.top;
    var bx = b.x - r.left, by = b.y - r.top;
    return {
      dist: Math.max(1, Math.sqrt((ax - bx) * (ax - bx) + (ay - by) * (ay - by))),
      cx: (ax + bx) / 2,
      cy: (ay + by) / 2
    };
  }

  function startPinch(view) {
    if (touchCount(view) < 2) {
      view.pinch = null;
      return;
    }
    var g = pinchGeometry(view);
    view.pinch = {
      dist: g.dist,
      scale: view.scale,
      wx: (g.cx - view.tx) / view.scale,
      wy: (g.cy - view.ty) / view.scale
    };
  }

  function movePinch(view) {
    if (!view.pinch || touchCount(view) < 2) return;
    var g = pinchGeometry(view);
    var ns = view.pinch.scale * (g.dist / view.pinch.dist);
    ns = Math.max(MIN_SCALE, Math.min(MAX_SCALE, ns));
    view.tx = g.cx - view.pinch.wx * ns;
    view.ty = g.cy - view.pinch.wy * ns;
    view.scale = ns;
    view.userMovedView = true;
    view.draw();
  }

  // After one finger leaves a pinch, panning resumes from the remaining
  // finger's current position instead of jumping by the old pan delta.
  function rebaseRemainingTouch(view) {
    for (var id in view.touches) {
      if (!Object.prototype.hasOwnProperty.call(view.touches, id)) continue;
      var t = view.touches[id];
      view.pan = { sx: t.x, sy: t.y, tx: view.tx, ty: view.ty };
      return;
    }
    view.pan = null;
  }

  // Unpins the dragged node (letting the simulation pull it back) and returns
  // the drag record so pointerup can decide whether it was a click.
  function releaseNode(view) {
    if (!view.drag) return;
    var d = view.drag;
    if (view.sim) {
      d.node.fx = null;
      d.node.fy = null;
      view.sim.alphaTarget(0);
    }
    return d;
  }

  function onPointerDown(view, e) {
    var canvas = view.canvas;
    if (e.pointerType === 'touch') {
      view.touches[e.pointerId] = { x: e.clientX, y: e.clientY };
      try { canvas.setPointerCapture(e.pointerId); } catch (err) {}
      if (touchCount(view) >= 2) {
        // Second finger: stop node drag / single-finger pan and pinch.
        if (view.drag) {
          releaseNode(view);
          view.drag = null;
        }
        view.pan = null;
        // A third finger joining an active pinch must not reset its base.
        if (!view.pinch) startPinch(view);
        e.preventDefault();
        return;
      }
    }
    if (e.button !== 0) return;
    var p = localPoint(canvas, e);
    var hit = view.pick(p[0], p[1]);
    if (hit >= 0) {
      var sn = view.simNodes[hit];
      view.drag = { idx: hit, moved: false, sx: e.clientX, sy: e.clientY, node: sn };
      if (view.sim) {
        sn.fx = sn.x;
        sn.fy = sn.y;
        view.sim.alphaTarget(0.9).restart();
      }
    } else {
      view.pan = { sx: e.clientX, sy: e.clientY, tx: view.tx, ty: view.ty };
      view.userMovedView = true;
    }
    try { canvas.setPointerCapture(e.pointerId); } catch (err) {}
    e.preventDefault();
  }

  function onPointerMove(view, e) {
    var canvas = view.canvas;
    if (e.pointerType === 'touch') {
      var touch = view.touches[e.pointerId];
      if (!touch) return;
      touch.x = e.clientX;
      touch.y = e.clientY;
      if (view.pinch) {
        if (touchCount(view) < 2) {
          view.pinch = null;
          if (touchCount(view) === 1) rebaseRemainingTouch(view);
        } else {
          movePinch(view);
        }
        return;
      }
      if (touchCount(view) >= 2) {
        startPinch(view);
        return;
      }
    }
    if (view.drag) {
      var d = view.drag;
      if (Math.abs(e.clientX - d.sx) + Math.abs(e.clientY - d.sy) > HOVER_BREAK) d.moved = true;
      var p = localPoint(canvas, e);
      var w = toWorld(view, p[0], p[1]);
      if (view.sim) {
        d.node.fx = w[0];
        d.node.fy = w[1];
      } else {
        d.node.x = w[0];
        d.node.y = w[1];
        view.draw();
      }
      return;
    }
    if (view.pan) {
      view.tx = view.pan.tx + (e.clientX - view.pan.sx);
      view.ty = view.pan.ty + (e.clientY - view.pan.sy);
      view.draw();
      return;
    }
    var q = localPoint(canvas, e);
    var hit = view.pick(q[0], q[1]);
    if (hit !== view.hover) {
      view.hover = hit;
      canvas.style.cursor = hit >= 0 ? 'pointer' : 'grab';
      view.draw();
    }
  }

  function onPointerUp(view, e) {
    var canvas = view.canvas;
    if (e.pointerType === 'touch') {
      delete view.touches[e.pointerId];
      try { canvas.releasePointerCapture(e.pointerId); } catch (err) {}
      if (view.pinch) {
        if (touchCount(view) < 2) view.pinch = null;
        view.drag = null;
        if (touchCount(view) === 1) rebaseRemainingTouch(view);
        else view.pan = null;
        return;
      }
    }
    var d = releaseNode(view);
    if (d) {
      view.drag = null;
      if (!d.moved) view.open(d.idx);
    }
    if (view.pan) view.pan = null;
    try { canvas.releasePointerCapture(e.pointerId); } catch (err) {}
  }

  function onPointerCancel(view, e) {
    var canvas = view.canvas;
    if (e.pointerType === 'touch') {
      delete view.touches[e.pointerId];
      if (touchCount(view) < 2) view.pinch = null;
      releaseNode(view);
      view.drag = null;
      if (touchCount(view) === 1) {
        rebaseRemainingTouch(view);
      } else {
        view.pan = null;
      }
      try { canvas.releasePointerCapture(e.pointerId); } catch (err) {}
      return;
    }
    releaseNode(view);
    view.drag = null;
    view.pan = null;
    try { canvas.releasePointerCapture(e.pointerId); } catch (err) {}
  }

  function bindPointerEvents(view) {
    var canvas = view.canvas;
    canvas.addEventListener('pointerdown', function (e) { onPointerDown(view, e); });
    canvas.addEventListener('pointermove', function (e) { onPointerMove(view, e); });
    canvas.addEventListener('pointerup', function (e) { onPointerUp(view, e); });
    canvas.addEventListener('pointercancel', function (e) { onPointerCancel(view, e); });
    canvas.addEventListener('pointerleave', function () {
      if (view.drag || view.pan || touchCount(view) > 0) return;
      if (view.hover >= 0) {
        view.hover = -1;
        canvas.style.cursor = 'grab';
        view.draw();
      }
    });
    canvas.addEventListener('dblclick', function () {
      view.reset();
    });
  }

  function bindWheelEvents(view) {
    view.canvas.addEventListener('wheel', function (e) {
      e.preventDefault();
      var p = localPoint(view.canvas, e);
      var factor = Math.exp(-e.deltaY * 0.0015);
      factor = Math.max(0.5, Math.min(2, factor));
      view.zoomAt(p[0], p[1], factor);
    }, { passive: false });
  }

  // ------------------------------------------------------------- drawing
  function readThemeColors() {
    return {
      gray: cssVar('--gray', '#727272'),
      secondary: cssVar('--secondary', '#284b63'),
      lightgray: cssVar('--lightgray', '#e5e5e5'),
      dark: cssVar('--dark', '#2b2b2b'),
      bg: cssVar('--light', '#faf8f8'),
      tertiary: cssVar('--tertiary', '#587971')
    };
  }

  function hoveredNeighbours(view, hover) {
    var neigh = {};
    neigh[hover] = true;
    var adj = view.data.adj[hover] || [];
    for (var k = 0; k < adj.length; k++) {
      if (view.set[adj[k]]) neigh[adj[k]] = true;
    }
    return neigh;
  }

  function screenPosition(view, idx) {
    var sn = view.simNodes[idx];
    return [sn.x * view.scale + view.tx, sn.y * view.scale + view.ty];
  }

  // links: lightgray by default, gray for edges of the hovered node; the
  // rest drop to 20% alpha (Quartz's renderLinks).
  function drawLinks(view, ctx, colors, hover, neigh) {
    ctx.lineWidth = 1;
    for (var li = 0; li < view.links.length; li++) {
      var l = view.links[li];
      var a = screenPosition(view, l.source);
      var b = screenPosition(view, l.target);
      var highlight = hover >= 0 && (l.source === hover || l.target === hover);
      ctx.strokeStyle = highlight ? colors.gray : colors.lightgray;
      ctx.globalAlpha = hover < 0 ? 1 : (highlight ? 1 : 0.2);
      ctx.beginPath();
      ctx.moveTo(a[0], a[1]);
      ctx.lineTo(b[0], b[1]);
      ctx.stroke();
    }
    ctx.globalAlpha = 1;
  }

  // nodes: current page = secondary, visited or tag nodes = tertiary, else gray
  function drawNodes(view, ctx, colors, hover, neigh, radiusScale, visited) {
    var dimOthers = view.isGlobal; // Quartz's focusOnHover only for global graph
    var screenPos = {};
    var screenRad = {};
    for (var si = 0; si < view.subset.length; si++) {
      var idx = view.subset[si];
      var n = view.data.nodes[idx];
      var p = screenPosition(view, idx);
      var r = nodeRadius(idx, view.data) * radiusScale;
      screenPos[idx] = p;
      screenRad[idx] = r;
      ctx.globalAlpha = (hover >= 0 && dimOthers && !neigh[idx]) ? 0.2 : 1;
      ctx.beginPath();
      ctx.arc(p[0], p[1], r, 0, Math.PI * 2);
      var isTag = isTagNode(n.id);
      var fill;
      if (isTag) fill = colors.bg;
      else if (idx === view.current) fill = colors.secondary;
      else if (visited.has(n.id)) fill = colors.tertiary;
      else fill = colors.gray;
      ctx.fillStyle = fill;
      ctx.fill();
      if (isTag) {
        ctx.lineWidth = 2;
        ctx.strokeStyle = colors.tertiary;
        ctx.stroke();
      }
    }
    ctx.globalAlpha = 1;
    return { pos: screenPos, rad: screenRad };
  }

  // labels: hidden by default like Quartz. The hovered node always shows its
  // title (centered above, slightly larger); zooming in fades all labels in:
  // alpha = (zoom - 1) / 3.75, clamped to [0, 1]. Labels anchor to the node's
  // world position (no clamping to the canvas edge), so they pan/zoom
  // off-screen with their node.
  function drawLabels(view, ctx, colors, hover, screenPos, screenRad) {
    var zoomK = view.baseScale ? view.scale / view.baseScale : 1;
    var zoomAlpha = Math.max(0, Math.min(1, (zoomK - 1) / 3.75));
    if (zoomAlpha <= 0 && hover < 0) return;
    var fontFamily = cssVar('--bodyFont', 'sans-serif');
    ctx.textAlign = 'center';
    ctx.textBaseline = 'bottom';
    for (var sj = 0; sj < view.subset.length; sj++) {
      var j = view.subset[sj];
      var isHover = j === hover;
      var alpha = isHover ? 1 : zoomAlpha;
      if (alpha <= 0.01) continue;
      var pj = screenPos[j];
      if (!pj) continue;
      var label = view.data.nodes[j].title || view.data.nodes[j].id;
      ctx.font = (isHover ? '600 ' : '') + (isHover ? 14 : 12.5) + 'px ' + fontFamily;
      ctx.globalAlpha = alpha;
      ctx.fillStyle = (j === view.current) ? colors.secondary : colors.dark;
      ctx.fillText(label, pj[0], pj[1] - screenRad[j] - 5);
    }
  }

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

    var colors = readThemeColors();
    var hover = this.hover;
    var neigh = hover >= 0 ? hoveredNeighbours(this, hover) : null;
    // Nodes scale with the view transform (like Quartz's Pixi stage). Local
    // graphs normalise against their fit scale; the global graph's world is
    // already in canvas pixels, so the absolute zoom is used.
    var radiusScale = this.isGlobal ? this.scale : (this.baseScale ? this.scale / this.baseScale : 1);

    drawLinks(this, ctx, colors, hover, neigh);
    var visited = getVisited();
    var screen = drawNodes(this, ctx, colors, hover, neigh, radiusScale, visited);
    drawLabels(this, ctx, colors, hover, screen.pos, screen.rad);
    ctx.textAlign = 'left';
    ctx.textBaseline = 'alphabetic';
    ctx.globalAlpha = 1;
  };

  // ------------------------------------------------------------- data
  function loadGraphData() {
    if (graphDataPromise) return graphDataPromise;
    graphDataPromise = fetch(util.baseRoot() + 'graph.json')
      .then(function (res) {
        if (!res.ok) throw new Error('HTTP ' + res.status);
        return res.json();
      })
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
      .catch(function () {
        graphDataPromise = null;
        return null;
      });
    return graphDataPromise;
  }

  // Pages without a graph panel (folder/tag/canvas/base/404) do not include the
  // d3 script. When SPA navigation then lands on a note, the graph panel exists
  // but window.d3 does not, which would leave the simulation uninitialised
  // (dragging would move only the dragged node). Load d3 lazily in that case.
  function ensureD3() {
    if (window.d3 && window.d3.forceSimulation) return Promise.resolve();
    if (d3Promise) return d3Promise;
    d3Promise = util.loadScript(util.baseStatic() + 'd3.min.js').catch(function () {
      d3Promise = null;
    });
    return d3Promise;
  }

  // ---------------------------------------------------------- panel wiring
  function localSubset(data, current) {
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
    return subset;
  }

  function setupLocalGraph(panel, data, current) {
    var localCanvas = panel.querySelector('.graph-container canvas');
    var localWrap = localCanvas ? localCanvas.parentElement : null;
    if (localCanvas && current >= 0) {
      var subset = localSubset(data, current);
      var view = new GraphView(localCanvas, data, subset, current, {});
      view.bindControls(localWrap);
      views.push(view);
      view.draw();
    } else if (localWrap) {
      localWrap.style.display = 'none';
    }
  }

  function setupGlobalDialog(panel, data, current) {
    var overlay = panel.querySelector('.global-graph-outer');
    var globalBtn = panel.querySelector('.global-graph-icon');
    if (!overlay || !globalBtn) return;
    var allIdx = null;
    var globalView = null;
    var closeBtn = overlay.querySelector('.global-graph-close');
    var opener = null;

    function openGlobal() {
      if (!allIdx) {
        allIdx = [];
        for (var n = 0; n < data.nodes.length; n++) allIdx.push(n);
      }
      // A position:sticky sidebar creates a stacking context; reparent the
      // overlay to <body> so it covers the whole page (Quartz layer order).
      if (overlay.parentElement !== document.body) document.body.appendChild(overlay);
      opener = document.activeElement;
      overlay.classList.add('active');
      // The dialog is modal: keep the page behind it out of the tab order and
      // accessibility tree while it is open.
      var rootEl = document.getElementById('quartz-root');
      if (rootEl) rootEl.setAttribute('inert', '');
      document.documentElement.classList.add('global-graph-open');
      if (closeBtn) closeBtn.focus();
      if (!globalView) {
        var c = overlay.querySelector('.global-graph-container canvas');
        globalView = new GraphView(c, data, allIdx, current, { global: true });
        views.push(globalView);
      } else {
        globalView.start();
      }
      globalView.bindControls(overlay.querySelector('.global-graph-container'));
    }

    function closeGlobal() {
      var wasActive = overlay.classList.contains('active');
      overlay.classList.remove('active');
      clearGlobalGraphState();
      if (globalView) {
        globalView.stop();
        if (globalView.hover >= 0) {
          globalView.hover = -1;
          globalView.draw();
        }
      }
      if (wasActive && opener && typeof opener.focus === 'function') {
        try { opener.focus({ preventScroll: true }); } catch (e) { opener.focus(); }
      }
      opener = null;
      // Keep panel.__qgCloseGlobal registered: the Escape handler calls it on
      // every subsequent open too (clearing it broke Esc on the second open).
    }

    globalBtn.addEventListener('click', openGlobal);
    if (closeBtn) closeBtn.addEventListener('click', closeGlobal);
    overlay.addEventListener('mousedown', function (e) {
      if (e.target === overlay) closeGlobal();
    });
    panel.__qgCloseGlobal = closeGlobal;
  }

  function setupPanel(panel, data) {
    var byId = {};
    for (var i = 0; i < data.nodes.length; i++) byId[data.nodes[i].id] = i;
    var slug = document.body.dataset.slug || '';
    addVisited(slug);
    var current = byId.hasOwnProperty(slug) ? byId[slug] : -1;

    setupLocalGraph(panel, data, current);
    setupGlobalDialog(panel, data, current);
  }

  function stopAll() {
    // stopAll is also called by SPA navigation: drop the modal state and the
    // detached overlay's close hook so nothing points at the old page DOM.
    clearGlobalGraphState();
    for (var i = 0; i < views.length; i++) {
      if (views[i].stop) views[i].stop();
    }
    views = [];
  }

  // Re-initialised after every page swap.
  function initGraphs() {
    stopAll();
    if (document.body.dataset.graph !== 'true') return;
    var panel = document.querySelector('.graph');
    if (!panel) return;
    loadGraphData().then(function (data) {
      if (!panel.isConnected) return;
      if (!data) {
        panel.style.display = 'none';
        return;
      }
      return ensureD3().then(function () {
        if (!panel.isConnected) return;
        setupPanel(panel, data);
      });
    });
  }

  function redraw() {
    for (var i = 0; i < views.length; i++) views[i].draw();
  }

  // Escape closes the global graph overlay; Tab is trapped inside it while it
  // is open (only the close button is focusable in the overlay).
  function onKeyDown(e) {
    var panel = document.querySelector('.graph');
    var overlay = document.querySelector('.global-graph-outer.active');
    if (!overlay) return;
    if (e.key === 'Escape') {
      if (panel && panel.__qgCloseGlobal) panel.__qgCloseGlobal();
      else {
        clearGlobalGraphState();
        for (var vi = 0; vi < views.length; vi++) views[vi].stop();
      }
      return;
    }
    if (e.key !== 'Tab') return;
    var focusables = overlay.querySelectorAll('button:not([disabled]), [href], [tabindex]:not([tabindex="-1"])');
    if (!focusables.length) { e.preventDefault(); return; }
    var first = focusables[0], last = focusables[focusables.length - 1];
    var active = document.activeElement;
    if (e.shiftKey && (active === first || !overlay.contains(active))) {
      e.preventDefault();
      last.focus();
    } else if (!e.shiftKey && (active === last || !overlay.contains(active))) {
      e.preventDefault();
      first.focus();
    }
  }

  // One-time document/window listeners.
  function init() {
    window.addEventListener('resize', redraw);
    document.addEventListener('keydown', onKeyDown);
  }

  QG.graph = {
    init: init,
    initGraphs: initGraphs,
    redraw: redraw,
    stopAll: stopAll
  };
})();
