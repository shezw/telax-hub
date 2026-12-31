/*
    telax-client
    ui/pixel_icons.js    2026-12-31
     ______     __  __     ______     ______     __     __
    /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
    \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
     \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
      \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

    @link    : https://github.com/shezw/telax-client
    @author  : shezw
    @email   : hello@shezw.com
*/
/* TELA.MATRIX // v2.0 — Unified 16x16 Crisp Pixel-Art SVG Icon Engine
 * Every icon is authored strictly with integer <rect> pixel blocks on a 16x16 grid
 * with shape-rendering="crispEdges" for authentic, razor-sharp pixel art at any scale.
 */
(function () {
  "use strict";

  // Helper: compact pixel rect list [[x,y,w,h], ...] -> <rect .../> string
  function R(rects) {
    let s = "";
    for (let i = 0; i < rects.length; i++) {
      const r = rects[i];
      s += `<rect x="${r[0]}" y="${r[1]}" width="${r[2]}" height="${r[3]}"/>`;
    }
    return s;
  }

  const PIXEL_GLYPHS = {
    // Brand [T] pixel monogram
    brand_t: R([
      [1,1,3,1],[1,2,1,2], [12,1,3,1],[14,2,1,2],
      [1,14,3,1],[1,12,1,2], [12,14,3,1],[14,12,1,2],
      [3,3,10,2], [7,5,2,8]
    ]),
    // 01:视频 — Pixel Filmstrip & Play Frame
    video: R([
      [1,1,14,1],[1,14,14,1],[1,2,1,12],[14,2,1,12],
      [3,2,1,12],[12,2,1,12],
      [2,3,1,1],[2,6,1,1],[2,9,1,1],[2,12,1,1],
      [13,3,1,1],[13,6,1,1],[13,9,1,1],[13,12,1,1],
      [6,5,1,6],[7,6,1,4],[8,7,2,2]
    ]),
    // 02:图像 — Pixel Mountain & Sun Picture Frame
    image: R([
      [1,2,14,1],[1,13,14,1],[1,3,1,10],[14,3,1,10],
      [10,4,2,2],
      [5,7,2,1],[4,8,4,1],[3,9,6,1],[9,9,2,1],[3,10,9,1],[2,11,12,2]
    ]),
    // 03:姿态 — Pixel Articulated 3D Mannequin
    pose3d: R([
      [6,1,4,3],
      [7,4,2,1],
      [3,5,10,2],
      [2,6,2,3],[12,3,2,3],
      [6,7,4,3],
      [5,10,2,5],[9,10,2,5]
    ]),
    // 04:低模 — Pixel Isometric 3D Wireframe Cube
    mesh3d: R([
      [7,1,2,1],[5,2,2,1],[9,2,2,1],[3,3,2,1],[11,3,2,1],
      [2,4,1,7],[13,4,1,7],
      [3,5,2,1],[11,5,2,1],[5,6,2,1],[9,6,2,1],[7,7,2,8],
      [3,11,2,1],[11,11,2,1],[5,12,2,1],[9,12,2,1],[7,13,2,2]
    ]),
    // 05:配音 — Pixel Studio Condenser Microphone
    audio: R([
      [6,1,4,1],[5,2,6,5],[6,7,4,1],
      [3,5,1,4],[12,5,1,4],[4,9,8,1],
      [7,10,2,3],[4,13,8,2]
    ]),
    // 06:LLM — Pixel Terminal Chat Bubble (>_)
    llm: R([
      [2,2,12,1],[1,3,1,8],[14,3,1,8],[2,11,3,1],[7,11,7,1],
      [4,12,1,2],[5,13,1,1],[6,12,1,1],
      [4,5,1,1],[5,6,1,1],[6,7,1,1],[5,8,1,1],[4,9,1,1],
      [8,8,4,1]
    ]),
    // 07:资产 — Pixel Archive Folder Cabinet
    assets: R([
      [1,2,5,1],[1,3,6,1],[7,3,7,1],
      [1,4,14,1],[1,5,1,9],[14,5,1,9],[1,14,14,1],
      [4,7,8,1],[4,10,8,1]
    ]),
    // 08:批处理 — Pixel Lightning Bolt
    batch: R([
      [9,1,4,2],[7,3,4,2],[5,5,4,2],[3,7,10,2],
      [7,9,4,2],[5,11,4,2],[4,13,3,2]
    ]),
    // 09:审查 — Pixel QA Clipboard with Checkmark
    qa: R([
      [5,1,6,2],[2,2,3,1],[11,2,3,1],
      [2,3,1,12],[13,3,1,12],[2,14,12,1],
      [10,6,2,1],[9,7,2,1],[8,8,2,1],[5,8,1,2],[6,9,2,2],[7,10,1,1]
    ]),
    // ⌘K — Pixel Command / Search Lens
    cmdk: R([
      [4,2,5,1],[2,4,1,5],[10,4,1,5],[4,10,5,1],
      [3,3,1,1],[9,3,1,1],[3,9,1,1],[9,9,1,1],
      [10,10,2,2],[12,12,2,2]
    ]),
    // Folder — Pixel Open Directory
    folder: R([
      [1,2,5,2],[1,4,13,1],[1,5,1,9],[1,13,13,1],
      [3,7,12,1],[2,8,1,5],[14,8,1,6]
    ]),
    // Refresh — Pixel Stepped Loop Arrows
    refresh: R([
      [4,2,7,2],[11,1,1,4],[12,2,1,2],
      [2,4,2,5],
      [12,7,2,5],[5,12,7,2],[4,11,1,4],[3,12,1,2]
    ]),
    // Purge VRAM — Pixel Chip + Broom Discharge
    purge: R([
      [11,1,2,4],[9,4,2,2],
      [5,6,8,2],[4,8,9,2],[2,10,10,1],
      [2,11,2,3],[5,11,2,3],[8,11,2,3],[11,11,1,2],
      [2,2,2,2],[4,4,1,1]
    ]),
    // Sub-modes
    swap: R([
      [2,3,8,2],[8,1,1,6],[9,2,1,4],[10,3,1,2],
      [6,11,8,2],[7,9,1,6],[6,10,1,4],[5,11,1,2]
    ]),
    i2v: R([
      [1,2,2,12],[13,2,2,12],
      [5,4,2,8],[7,5,2,6],[9,6,2,4]
    ]),
    multiref: R([
      [2,2,5,5],[9,2,5,5],[2,9,5,5],[9,9,5,5]
    ]),
    t2v: R([
      [7,1,2,3],[7,10,2,3],[3,6,3,2],[10,6,3,2],[7,5,2,4],
      [12,11,2,4],[11,12,4,2]
    ]),
    upscale: R([
      [3,2,6,1],[2,3,1,6],[9,3,1,6],[3,9,6,1],
      [5,4,2,4],[4,5,4,2],
      [9,9,2,2],[11,11,3,3]
    ]),
    merge: R([
      [1,3,6,4],[9,3,6,4],
      [4,9,8,4],[7,6,2,4]
    ]),
    edit: R([
      [11,1,2,2],[9,3,2,2],[7,5,2,2],[5,7,2,2],[3,9,2,2],[1,11,2,3],
      [2,2,2,1],[3,1,1,3],[12,7,3,1],[13,6,1,3]
    ]),
    charsheet: R([
      [1,1,14,1],[1,14,14,1],[1,2,1,12],[14,2,1,12],[8,2,1,12],
      [4,4,2,2],[3,7,4,3],[4,10,2,3],
      [10,4,3,2],[11,7,2,6]
    ]),
    // Stars
    star_on: R([
      [7,1,2,3],[6,4,4,2],[1,6,14,2],[3,8,10,2],
      [4,10,8,2],[3,12,3,2],[10,12,3,2],[2,14,2,1],[12,14,2,1]
    ]),
    star_off: R([
      [7,1,2,2],[6,3,1,3],[9,3,1,3],[1,6,5,1],[10,6,5,1],
      [2,7,2,2],[12,7,2,2],[4,9,2,2],[10,9,2,2],
      [3,11,2,3],[11,11,2,3],[5,12,2,1],[9,12,2,1],[7,11,2,1]
    ]),
    // Transport & Actions
    play: R([[4,2,2,12],[6,3,2,10],[8,4,2,8],[10,5,2,6],[12,7,2,2]]),
    play_rev: R([[10,2,2,12],[8,3,2,10],[6,4,2,8],[4,5,2,6],[2,7,2,2]]),
    pause: R([[3,2,3,12],[10,2,3,12]]),
    stop: R([[3,3,10,10]]),
    repeat: R([
      [3,3,9,2],[10,1,2,6],[2,5,2,4],
      [4,11,9,2],[4,9,2,6],[12,7,2,4]
    ]),
    dice: R([
      [2,2,12,1],[2,13,12,1],[2,3,1,10],[13,3,1,10],
      [4,4,2,2],[10,4,2,2],[7,7,2,2],[4,10,2,2],[10,10,2,2]
    ]),
    trash: R([
      [5,1,6,1],[2,2,12,2],[3,4,1,10],[12,4,1,10],[3,14,10,1],
      [6,6,1,6],[9,6,1,6]
    ]),
    download: R([
      [7,1,2,8],[5,7,6,2],[6,9,4,1],[7,10,2,1],
      [2,12,2,3],[12,12,2,3],[2,13,12,2]
    ]),
    upload: R([
      [7,2,2,1],[6,3,4,1],[5,4,6,2],[7,6,2,6],
      [2,12,2,3],[12,12,2,3],[2,13,12,2]
    ]),
    check: R([[12,3,2,2],[10,5,2,2],[8,7,2,2],[6,9,2,3],[4,8,2,2],[2,7,2,2]]),
    close: R([
      [2,2,2,2],[4,4,2,2],[6,6,4,4],[10,4,2,2],[12,2,2,2],
      [4,10,2,2],[2,12,2,2],[10,10,2,2],[12,12,2,2]
    ]),
    plus: R([[7,2,2,12],[2,7,12,2]]),
    brush: R([
      [11,1,3,3],[9,3,3,3],[7,5,3,3],[5,8,3,2],
      [2,10,4,4],[1,13,2,2]
    ]),
    eraser: R([
      [7,2,6,3],[5,5,6,3],[3,8,6,3],[2,11,5,2],[8,13,6,1]
    ]),
    flame: R([
      [7,1,2,2],[6,3,4,2],[5,5,6,2],[4,7,8,3],
      [3,10,3,3],[10,10,3,3],[4,13,8,2]
    ]),
    sliders: R([
      [2,3,12,1],[5,1,2,5],
      [2,8,12,1],[10,6,2,5],
      [2,13,12,1],[6,11,2,5]
    ]),
    gear: R([
      [6,1,4,2],[6,13,4,2],[1,6,2,4],[13,6,2,4],
      [3,3,2,2],[11,3,2,2],[3,11,2,2],[11,11,2,2],
      [4,4,8,2],[4,10,8,2],[4,6,2,4],[10,6,2,4]
    ]),
    box: R([
      [2,2,12,2],[2,4,1,10],[13,4,1,10],[2,13,12,1],
      [6,4,4,3],[2,6,12,1]
    ]),
    person: R([[6,2,4,4],[4,7,8,4],[5,11,2,4],[9,11,2,4]]),
    diamond: R([
      [4,2,8,2],[2,4,12,3],[3,7,10,2],[5,9,6,2],[6,11,4,2],[7,13,2,2]
    ]),
    target: R([
      [6,1,4,1],[6,14,4,1],[1,6,1,4],[14,6,1,4],
      [3,3,10,1],[3,12,10,1],[3,4,1,8],[12,4,1,8],[7,6,2,4],[6,7,4,2]
    ]),
    scale: R([
      [7,1,2,13],[3,3,10,1],[2,4,1,4],[4,4,1,4],[1,8,5,2],
      [11,4,1,4],[13,4,1,4],[10,8,5,2],[4,14,8,1]
    ]),
    brick: R([
      [1,2,14,12],[3,4,4,3],[9,4,4,3],[2,9,5,3],[8,9,6,3]
    ]),
    eye: R([
      [4,4,8,1],[2,5,2,2],[12,5,2,2],[1,7,1,2],[14,7,1,2],
      [2,9,2,2],[12,9,2,2],[4,11,8,1],[6,6,4,4]
    ]),
    pin: R([
      [5,1,6,2],[6,3,4,4],[3,7,10,2],[7,9,2,6]
    ]),
    pencil: R([
      [11,2,3,3],[9,4,3,3],[7,6,3,3],[5,8,3,3],[3,10,3,3],[2,12,2,2]
    ]),
    globe: R([
      [4,1,8,1],[4,14,8,1],[1,4,1,8],[14,4,1,8],
      [2,2,2,2],[12,2,2,2],[2,12,2,2],[12,12,2,2],
      [7,2,2,12],[2,7,12,2]
    ]),
    save: R([
      [2,1,10,1],[12,2,2,2],[2,2,1,13],[13,4,1,11],[2,14,12,1],
      [5,2,5,4],[4,9,8,5]
    ]),
    note: R([
      [2,1,10,1],[12,2,2,2],[2,2,1,13],[13,4,1,11],[2,14,12,1],
      [4,5,6,1],[4,8,8,1],[4,11,7,1]
    ]),
    wrench: R([
      [9,1,4,2],[11,3,3,4],[8,5,3,3],[6,7,3,3],[4,9,3,3],[2,11,3,3]
    ]),
    clock: R([
      [3,1,10,2],[4,3,8,2],[6,5,4,2],[7,7,2,2],
      [6,9,4,2],[4,11,8,2],[3,13,10,2]
    ]),
    warn: R([
      [7,1,2,2],[6,3,4,2],[5,5,6,2],[4,7,8,2],[3,9,10,2],[2,11,12,3],
      [7,5,2,4],[7,11,2,2]
    ]),
    grid: R([[2,2,5,5],[9,2,5,5],[2,9,5,5],[9,9,5,5]]),
    list: R([
      [2,3,2,2],[6,3,8,2],
      [2,7,2,2],[6,7,8,2],
      [2,11,2,2],[6,11,8,2]
    ]),
    copy: R([
      [2,2,8,1],[2,3,1,8],[10,2,1,3],
      [5,5,9,1],[5,6,1,8],[13,6,1,8],[5,13,9,1]
    ]),
    terminal: R([
      [1,2,14,1],[1,13,14,1],[1,3,1,10],[14,3,1,10],
      [3,5,2,1],[5,6,1,1],[6,7,1,2],[5,9,1,1],[3,10,2,1],[8,10,4,1]
    ]),
    gpu: R([
      [2,3,11,10],[13,5,2,2],[13,9,2,2],
      [4,5,3,6],[9,5,2,6]
    ]),
    server: R([
      [2,2,12,3],[2,7,12,3],[2,12,12,3]
    ]),
    disk: R([
      [2,3,12,10],[4,5,3,2],[10,10,2,2]
    ]),
    undo: R([
      [5,3,2,2],[3,5,2,2],[2,6,10,2],[5,8,2,2],[11,8,2,5],[6,12,6,2]
    ]),
    invert: R([
      [2,4,10,2],[9,2,2,2],[11,4,2,2],[9,6,2,2],
      [4,10,10,2],[5,8,2,2],[3,10,2,2],[5,12,2,2]
    ]),
    arrow_up: R([[7,2,2,12],[5,4,6,2],[3,6,2,2],[11,6,2,2]]),
    arrow_down: R([[7,2,2,12],[5,10,6,2],[3,8,2,2],[11,8,2,2]]),
    arrow_left: R([[2,7,12,2],[4,5,2,6],[6,3,2,2],[6,11,2,2]]),
    arrow_right: R([[2,7,12,2],[10,5,2,6],[8,3,2,2],[8,11,2,2]])
  };

  function svg(name, size = 14, extraClass = "") {
    const body = PIXEL_GLYPHS[name] || PIXEL_GLYPHS.grid;
    const cls = extraClass ? `px-ic ${extraClass}` : "px-ic";
    return `<svg class="${cls}" viewBox="0 0 16 16" width="${size}" height="${size}" shape-rendering="crispEdges" fill="currentColor" aria-hidden="true">${body}</svg>`;
  }

  // Comprehensive Emoji / Legacy Unicode Symbol -> Pixel Icon Name mapping
  const EMOJI_MAP = new Map([
    ["🎬", "video"],
    ["🎞️", "merge"],
    ["🎞", "merge"],
    ["🎭", "swap"],
    ["🧩", "multiref"],
    ["✨", "t2v"],
    ["🔍", "upscale"],
    ["🖼️", "image"],
    ["🖼", "image"],
    ["🪄", "edit"],
    ["🕺", "pose3d"],
    ["📐", "charsheet"],
    ["🧊", "mesh3d"],
    ["🎙️", "audio"],
    ["🎙", "audio"],
    ["🎵", "audio"],
    ["💬", "llm"],
    ["💭", "llm"],
    ["🗂️", "assets"],
    ["🗂", "assets"],
    ["📁", "folder"],
    ["📂", "folder"],
    ["⚡", "batch"],
    ["📋", "qa"],
    ["🧹", "purge"],
    ["🗑️", "trash"],
    ["🗑", "trash"],
    ["★", "star_on"],
    ["⭐", "star_on"],
    ["☆", "star_off"],
    ["🖌️", "brush"],
    ["🖌", "brush"],
    ["🖍️", "brush"],
    ["🖍", "brush"],
    ["🧽", "eraser"],
    ["🎲", "dice"],
    ["🔁", "repeat"],
    ["🔄", "refresh"],
    ["↻", "refresh"],
    ["↺", "undo"],
    ["↩", "undo"],
    ["⇄", "invert"],
    ["⬇", "download"],
    ["📥", "download"],
    ["🔥", "flame"],
    ["🎛️", "sliders"],
    ["🎛", "sliders"],
    ["⚙️", "gear"],
    ["⚙", "gear"],
    ["📦", "box"],
    ["🧍", "person"],
    ["💎", "diamond"],
    ["🎯", "target"],
    ["⚖️", "scale"],
    ["⚖", "scale"],
    ["🧱", "brick"],
    ["🎨", "edit"],
    ["👁️", "eye"],
    ["👁", "eye"],
    ["🪟", "grid"],
    ["📌", "pin"],
    ["✎", "pencil"],
    ["📝", "note"],
    ["🔧", "wrench"],
    ["🌐", "globe"],
    ["💾", "save"],
    ["⏳", "clock"],
    ["⏹️", "stop"],
    ["⏹", "stop"],
    ["⚠️", "warn"],
    ["⚠", "warn"],
    ["✅", "check"],
    ["✓", "check"],
    ["✕", "close"],
    ["➕", "plus"],
    ["🎉", "star_on"],
    ["▶", "play"],
    ["◀", "play_rev"],
    ["⌨", "terminal"],
    ["▦", "grid"],
    ["☰", "list"],
    ["📸", "image"],
    ["✍️", "pencil"],
    ["✍", "pencil"]
  ]);

  // Build regex sorted longest-first so variation-selector sequences (e.g. 🖼️) match atomically
  const sortedKeys = Array.from(EMOJI_MAP.keys()).sort((a, b) => b.length - a.length);
  const escRe = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const EMOJI_RE = new RegExp("(" + sortedKeys.map(escRe).join("|") + ")\\uFE0F?", "g");

  const SKIP_TAGS = new Set([
    "SCRIPT", "STYLE", "TEXTAREA", "INPUT", "SELECT", "OPTION",
    "PRE", "CODE", "SVG", "PATH", "RECT", "TITLE", "NOSCRIPT"
  ]);

  function sanitizeOptionEmoji(optEl) {
    const t = optEl.textContent || "";
    if (!EMOJI_RE.test(t)) return;
    EMOJI_RE.lastIndex = 0;
    optEl.textContent = t.replace(EMOJI_RE, "").replace(/^\s+/, "");
  }

  function upgradeTextNode(textNode) {
    const parent = textNode.parentNode;
    if (!parent || parent.nodeType !== 1) return;
    if (parent.tagName === "OPTION") {
      sanitizeOptionEmoji(parent);
      return;
    }
    let cur = parent;
    while (cur && cur.nodeType === 1) {
      if (SKIP_TAGS.has(cur.tagName)) return;
      cur = cur.parentNode;
    }
    const val = textNode.nodeValue;
    if (!val) return;
    EMOJI_RE.lastIndex = 0;
    if (!EMOJI_RE.test(val)) return;

    EMOJI_RE.lastIndex = 0;
    const frag = document.createDocumentFragment();
    let lastIdx = 0;
    let m;
    // Inherit appropriate pixel size from parent context
    const pCls = parent.className && typeof parent.className === "string" ? parent.className : "";
    const pxSize = pCls.includes("empty") ? 22 : (pCls.includes("xs") || pCls.includes("badge") || pCls.includes("pill") ? 11 : 13);

    while ((m = EMOJI_RE.exec(val)) !== null) {
      if (m.index > lastIdx) {
        frag.appendChild(document.createTextNode(val.slice(lastIdx, m.index)));
      }
      const rawKey = m[1];
      const iconName = EMOJI_MAP.get(rawKey) || EMOJI_MAP.get(m[0]);
      if (iconName) {
        const span = document.createElement("span");
        span.className = "px-ic-wrap";
        span.innerHTML = svg(iconName, pxSize);
        frag.appendChild(span.firstChild);
      } else {
        frag.appendChild(document.createTextNode(m[0]));
      }
      lastIdx = m.index + m[0].length;
    }
    if (lastIdx < val.length) {
      frag.appendChild(document.createTextNode(val.slice(lastIdx)));
    }
    parent.replaceChild(frag, textNode);
  }

  function scanSubtree(root) {
    if (!root) return;
    if (root.nodeType === 3) {
      upgradeTextNode(root);
      return;
    }
    if (root.nodeType === 1 && root.tagName === "OPTION") {
      sanitizeOptionEmoji(root);
      return;
    }
    if (root.nodeType !== 1 || SKIP_TAGS.has(root.tagName)) {
      if (root && root.tagName === "SELECT") {
        root.querySelectorAll("option").forEach(sanitizeOptionEmoji);
      }
      return;
    }
    root.querySelectorAll && root.querySelectorAll("option").forEach(sanitizeOptionEmoji);
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
    const nodes = [];
    let n;
    while ((n = walker.nextNode())) nodes.push(n);
    for (let i = 0; i < nodes.length; i++) upgradeTextNode(nodes[i]);
  }

  function bootObserver() {
    if (!document.body) return;
    scanSubtree(document.body);
    const mo = new MutationObserver((mutations) => {
      for (let i = 0; i < mutations.length; i++) {
        const mu = mutations[i];
        if (mu.type === "characterData") {
          upgradeTextNode(mu.target);
        } else if (mu.type === "childList") {
          for (let j = 0; j < mu.addedNodes.length; j++) {
            scanSubtree(mu.addedNodes[j]);
          }
        }
      }
    });
    mo.observe(document.body, { childList: true, subtree: true, characterData: true });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", bootObserver);
  } else {
    bootObserver();
  }

  const GEN_ICON_MAP = {
    brand_t: "spark",
    video: "video",
    swap: "video",
    i2v: "video",
    t2v: "video",
    merge: "batch",
    image: "image",
    edit: "spark",
    charsheet: "pose3d",
    multiref: "image",
    upscale: "spark",
    pose3d: "pose3d",
    mesh3d: "mesh3d",
    audio: "audio",
    llm: "llm",
    terminal: "llm",
    assets: "assets",
    disk: "assets",
    batch: "batch",
    qa: "qa",
    play: "spark",
    plus: "spark",
    gpu: "gpu",
    server: "server"
  };

  function themeSvgOrImg(name, size = 18, explicitTheme = "") {
    const th = explicitTheme || (typeof document !== "undefined" && document.documentElement.dataset.theme) || "e";
    if ((th === "b" || th === "d") && GEN_ICON_MAP[name]) {
      return `<img class="gen-ic" src="./icons/style_${th}/${GEN_ICON_MAP[name]}.png" width="${size}" height="${size}" alt="" style="object-fit:contain;flex-shrink:0;vertical-align:middle;" draggable="false" />`;
    }
    return svg(name, size);
  }

  window.TelaPixelIcons = { svg, themeIcon: themeSvgOrImg, scanSubtree, PIXEL_GLYPHS };
  window.pxIcon = svg;
  window.themeIcon = themeSvgOrImg;
})();
