/*
    telax-client
    ui/app.js    2026-12-31
     ______     __  __     ______     ______     __     __
    /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
    \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
     \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
      \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

    @link    : https://github.com/shezw/telax-client
    @author  : shezw
    @email   : hello@shezw.com
*/

(() => {
  "use strict";

  const DOMAINS = [
    { idx: "01", key: "video", label: "视频", bLabel: "视频", dLabel: "视频", icon: "video", defaultScene: "video_swap" },
    { idx: "02", key: "image", label: "图像", bLabel: "图像", dLabel: "图像", icon: "image", defaultScene: "image_t2i" },
    { idx: "03", key: "pose3d", label: "姿态", bLabel: "3D导演", dLabel: "3D导演", icon: "pose3d", defaultScene: "image_pose_director" },
    { idx: "04", key: "mesh3d", label: "低模", bLabel: "低模", dLabel: "低模", icon: "mesh3d", defaultScene: "mesh_3d" },
    { idx: "05", key: "audio", label: "配音", bLabel: "配音", dLabel: "配音", icon: "audio", defaultScene: "audio_tts" },
    { idx: "06", key: "llm", label: "LLM", bLabel: "对话", dLabel: "对话", icon: "llm", full: "wsLlm" },
    { idx: "07", key: "assets", label: "资产", bLabel: "资产库", dLabel: "资产", icon: "assets", full: "wsAssets" },
    { idx: "08", key: "batch", label: "批处理", bLabel: "批处理", dLabel: "批处理", icon: "batch", full: "wsBatch" },
    { idx: "09", key: "review", label: "审查", bLabel: "审查台", dLabel: "审查", icon: "qa", full: "wsReview" }
  ];

  const SUB_SCENES = {
    video: [
      { scene: "video_swap", code: "SWAP", label: "动作换人", shortLabel: "动作换人", icon: "swap", cap: "tela_h3_video" },
      { scene: "video_i2v", code: "I2V", label: "首尾帧", shortLabel: "首尾帧", icon: "i2v", cap: "tela_h3_video" },
      { scene: "video_multiref", code: "MREF", label: "多图参考", shortLabel: "多图", icon: "multiref", cap: "tela_h3_video" },
      { scene: "video_t2v", code: "T2V", label: "文生视频", shortLabel: "文生", icon: "t2v", cap: "tela_h3_video" },
      { scene: "video_upscale", code: "VSR", label: "超分修复", shortLabel: "超分", icon: "upscale", cap: "tela_h3_video" },
      { scene: "video_merge", code: "MERGE", label: "无损拼合", shortLabel: "拼合", icon: "merge", cap: "video_merge" }
    ],
    image: [
      { scene: "image_t2i", code: "T2I", label: "文生图", shortLabel: "文生图", icon: "image", cap: "tela_h3_image" },
      { scene: "image_edit", code: "EDIT", label: "局部重绘", shortLabel: "修图", icon: "edit", cap: "tela_h3_image" },
      { scene: "image_charsheet", code: "SHEET", label: "多视图设定表", shortLabel: "三视图", icon: "charsheet", cap: "tela_h3_image" }
    ],
    pose3d: [
      { scene: "image_pose_director", code: "POSE3D", label: "3D 骨骼机位导演", shortLabel: "3D骨骼机位", icon: "pose3d", cap: "tela_h3_image" }
    ],
    mesh3d: [
      { scene: "mesh_3d", code: "LOWPOLY", label: "游戏低模与贴图烘焙", shortLabel: "6K低模拓扑", icon: "mesh3d", cap: "mesh3d_hy3d" }
    ],
    audio: [
      { scene: "audio_tts", code: "TTS", label: "MOSS 语音克隆", shortLabel: "MOSS配音", icon: "audio", cap: "moss_tts" }
    ]
  };

  const urlParams = new URLSearchParams(window.location.search);
  const savedTheme = (urlParams.get("theme") || localStorage.getItem("telax_theme") || "e").toLowerCase();
  const initTheme = ["e", "b", "d"].includes(savedTheme) ? savedTheme : "e";
  document.documentElement.dataset.theme = initTheme;

  const storedHub = (localStorage.getItem("telax_hub_base") || "").trim();
  const migratedHub = (!storedHub || storedHub === "http://127.0.0.1:8788")
    ? "http://127.0.0.1:8798"
    : storedHub;
  const defaultOrigin = window.location.protocol.startsWith("http")
    ? window.location.origin
    : migratedHub;

  const state = {
    theme: initTheme,
    hubBase: defaultOrigin.replace(/\/+$/, ""),
    hubOnline: false,
    autostart: null,
    health: null,
    role: "owner",
    projectId: "proj_default",
    domain: "video",
    scene: "video_swap",
    meshPreset: "char_6k",
    bKindFilter: "",
    portrait1Url: "",
    portrait2Url: "",
    nodes: [],
    packs: [],
    assets: [],
    jobs: [],
    batches: [],
    pipelines: [],
    reviewItems: [],
    selectedPipelineId: "",
    selectedReviewItemId: "",
    selectedAssetId: "",
    bench10k: false,
    inviteRole: "node",
    vramHistory: [18, 20, 22, 21, 23, 22],
    progHistory: [0, 0, 0, 0, 0, 0],
    viewport3d: null,
    wsSock: null
  };

  const $ = (id) => document.getElementById(id);
  const px = (name, sz = 14) => (window.pxIcon ? window.pxIcon(name, sz) : "");
  const tic = (name, sz = 18, th = "") => (window.themeIcon ? window.themeIcon(name, sz, th) : px(name, sz));

  function toast(msg) {
    ["toastBanner", "bToastBanner", "dToastInline"].forEach((id) => {
      const el = $(id);
      if (el) el.textContent = msg;
    });
    clearTimeout(toast._t);
    toast._t = setTimeout(() => {
      ["toastBanner", "bToastBanner"].forEach((id) => {
        const el = $(id);
        if (el) el.textContent = "";
      });
      if ($("dToastInline")) $("dToastInline").textContent = "W1 | W2 | W3";
    }, 3600);
  }

  async function api(path, opts = {}) {
    const headers = Object.assign({
      "Content-Type": "application/json",
      "X-Studio-Role": state.role
    }, opts.headers || {});
    const res = await fetch(`${state.hubBase}${path}`, Object.assign({}, opts, { headers }));
    const env = await res.json();
    if (env.code !== "OK") {
      throw new Error(`[${env.code}] ${env.msg}`);
    }
    return env.data;
  }

  function synthesizeSubjectPortrait(isFemale, isLight) {
    const c = document.createElement("canvas");
    c.width = 96; c.height = 96;
    const ctx = c.getContext("2d");
    const g = ctx.createLinearGradient(0, 0, 0, 96);
    if (isLight) {
      g.addColorStop(0, "#f5f8fc");
      g.addColorStop(1, "#dde6f2");
    } else {
      g.addColorStop(0, "#10212e");
      g.addColorStop(1, "#081018");
    }
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, 96, 96);
    ctx.fillStyle = isFemale ? "#273447" : "#1e293b";
    ctx.beginPath();
    ctx.moveTo(16, 96);
    ctx.quadraticCurveTo(48, 56, 80, 96);
    ctx.closePath();
    ctx.fill();
    ctx.strokeStyle = isLight ? "#ff5520" : (isFemale ? "#10b981" : "#38bdf8");
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(38, 66); ctx.lineTo(48, 78); ctx.lineTo(58, 66);
    ctx.stroke();
    ctx.fillStyle = isLight ? "#cbd5e1" : "#94a3b8";
    ctx.beginPath();
    ctx.arc(48, 39, 15, 0, Math.PI * 2);
    ctx.fill();
    ctx.fillStyle = "#111827";
    ctx.beginPath();
    if (isFemale) {
      ctx.arc(48, 37, 16, Math.PI * 0.92, Math.PI * 2.08);
      ctx.lineTo(64, 55); ctx.lineTo(59, 55); ctx.lineTo(58, 38);
      ctx.lineTo(38, 38); ctx.lineTo(37, 55); ctx.lineTo(32, 55);
    } else {
      ctx.arc(48, 34, 15.5, Math.PI * 1.05, Math.PI * 1.95);
    }
    ctx.closePath();
    ctx.fill();
    return c.toDataURL();
  }

  function mountStaticIcons() {
    state.portrait1Url = synthesizeSubjectPortrait(true, state.theme === "b");
    state.portrait2Url = synthesizeSubjectPortrait(false, state.theme === "b");

    $("brandEmblem").innerHTML = px("brand_t", 20);
    $("icCmdK").innerHTML = px("cmdk", 18);
    $("icServiceCfg").innerHTML = px("server", 18);
    $("icPairNode").innerHTML = px("plus", 18);
    $("icRefresh").innerHTML = px("refresh", 18);
    $("icPurgeVram").innerHTML = px("purge", 18);
    $("icTelGpu").innerHTML = px("gpu", 11);
    $("icTelP2P").innerHTML = px("server", 11);
    $("icTelQueue").innerHTML = px("batch", 11);
    $("icTelCas").innerHTML = px("disk", 11);
    $("icDryRun").innerHTML = px("terminal", 12);
    $("icPlay").innerHTML = state.theme === "b" ? tic("spark", 15, "b") : px("play", 12);
    $("icGrid").innerHTML = px("grid", 11);
    $("icCopy").innerHTML = px("copy", 11);

    $("bGpuIconSlot").innerHTML = tic("gpu", 16, "b");
    $("dBrandIconSlot").innerHTML = tic("spark", 19, "d");
    $("dSparkIconSlot").innerHTML = tic("spark", 16, "d");

    const rt = window.TelaHost ? window.TelaHost.runtimeKind().toUpperCase() : "WEB";
    $("hostRuntimeLabel").textContent = `HOST:${rt} // v1.1`;
    $("bHostTag").textContent = `HOST:${rt} // DAYLIGHT v1.1`;

    let ticks = `<div style="position:absolute;inset:0 auto 0 0;width:36%;background:rgba(255,85,32,0.14);pointer-events:none;"></div>`;
    ticks += `<div style="position:absolute;top:0;bottom:0;left:36%;width:2px;background:#ff5520;pointer-events:none;"></div>`;
    for (let i = 0; i <= 20; i++) {
      const h = i % 5 === 0 ? 8 : 4;
      ticks += `<span style="width:1px;height:${h}px;background:rgba(15,23,42,0.32);"></span>`;
    }
    $("bRulerTicks").innerHTML = ticks;
    updateStyleBLedBars(0, 0);
    renderSkinSwitchers();
  }

  function updateStyleBLedBars(usedMB, totalMB) {
    const lit = totalMB > 0 ? Math.max(1, Math.min(16, Math.round((usedMB / totalMB) * 16))) : 0;
    let leds = "";
    for (let i = 0; i < 16; i++) {
      const cls = i < lit ? (i < 11 ? "on-ok" : "on-warn") : "";
      leds += `<span class="b-led-seg ${cls}"></span>`;
    }
    if ($("bLedBars")) $("bLedBars").innerHTML = leds;
  }

  function renderSkinSwitchers() {
    const skins = [
      { key: "e", label: "E 矩阵", color: "#c4f82a" },
      { key: "b", label: "B 清透", color: "#ff5520" },
      { key: "d", label: "D 玻璃", color: "#10b981" }
    ];
    const html = skins.map((s) => `
      <button class="skin-btn ${state.theme === s.key ? "active" : ""}" type="button" data-skin="${s.key}">
        <span class="skin-dot" style="background:${state.theme === s.key ? "currentColor" : s.color};"></span>
        <span>${s.label}</span>
      </button>
    `).join("");

    ["skinSwitchBoxE", "skinSwitchBoxB", "skinSwitchBoxD"].forEach((id) => {
      const box = $(id);
      if (!box) return;
      box.innerHTML = html;
      box.querySelectorAll("[data-skin]").forEach((b) => {
        b.onclick = () => setTheme(b.dataset.skin);
      });
    });
  }

  function setTheme(themeKey) {
    if (!["e", "b", "d"].includes(themeKey)) return;
    state.theme = themeKey;
    document.documentElement.dataset.theme = themeKey;
    try { localStorage.setItem("telax_theme", themeKey); } catch (_) {}

    $("consoleStrip").classList.remove("b-drawer-open", "d-popover-open");
    mountStaticIcons();
    syncDomainLayoutVisibility();
    renderTopDomains();
    renderSubNav();
    renderStyleBArchitecture();
    renderStyleDArchitecture();
    renderTelemetryAndNodes();
    if (state.viewport3d && (state.domain === "pose3d" || state.domain === "mesh3d")) {
      requestAnimationFrame(() => state.viewport3d.draw());
    }
  }

  function syncDomainLayoutVisibility() {
    const spec = DOMAINS.find((d) => d.key === state.domain) || DOMAINS[0];
    const isCreation = !spec.full;
    if (state.theme === "d") {
      $("creationShell").style.display = "block";
      ["dActionPill", "dTimelinePill", "dSpotlightDock"].forEach((id) => {
        $(id).style.visibility = isCreation ? "visible" : "hidden";
      });
      document.querySelector("#creationShell .col-left").style.visibility = isCreation ? "visible" : "hidden";
    } else {
      $("creationShell").style.display = isCreation ? "grid" : "none";
      ["dActionPill", "dTimelinePill", "dSpotlightDock"].forEach((id) => {
        $(id).style.visibility = "";
      });
      document.querySelector("#creationShell .col-left").style.visibility = "visible";
    }
    ["wsLlm", "wsAssets", "wsBatch", "wsReview"].forEach((id) => {
      $(id).classList.toggle("active", spec.full === id);
    });
  }

  function renderTopDomains() {
    const pendingReview = state.reviewItems.filter((x) => x.grade !== "A").length;
    $("domainBar").innerHTML = DOMAINS.map((d) => {
      let badge = "";
      if (d.key === "batch" && state.batches.length > 0) {
        badge = `<span class="k-badge">${state.batches.length}</span>`;
      } else if (d.key === "review" && pendingReview > 0) {
        badge = `<span class="k-badge">${pendingReview}</span>`;
      }
      return `
        <button class="keycap ${state.domain === d.key ? "active" : ""}" type="button" data-domain="${d.key}">
          <span class="k-idx">${d.idx}</span>
          ${badge}
          ${px(d.icon, 19)}
          <span>${d.label}</span>
        </button>
      `;
    }).join("");

    $("domainBar").querySelectorAll(".keycap").forEach((btn) => {
      btn.onclick = () => switchDomain(btn.dataset.domain);
    });
  }

  function renderStyleBArchitecture() {
    const top6 = DOMAINS.slice(0, 6);
    const bot3 = DOMAINS.slice(6, 9);
    const railBtn = (d, sz) => `
      <button class="b-rail-btn ${state.domain === d.key ? "active" : ""}" type="button" data-b-dom="${d.key}">
        ${tic(d.icon, sz, "b")}
        <span>${d.bLabel}</span>
      </button>
    `;
    $("bRailTop6").innerHTML = top6.map((d) => railBtn(d, 23)).join("");
    $("bRailBot3").innerHTML = bot3.map((d) => railBtn(d, 21)).join("");
    document.querySelectorAll("[data-b-dom]").forEach((btn) => {
      btn.onclick = () => switchDomain(btn.dataset.bDom);
    });

    const subs = SUB_SCENES[state.domain] || [];
    $("bSubmodeWell").innerHTML = subs.map((s) => `
      <button class="b-sub-pill ${state.scene === s.scene ? "active" : ""}" type="button" data-b-scene="${s.scene}">
        ${s.shortLabel}
      </button>
    `).join("");
    $("bSubmodeWell").querySelectorAll("[data-b-scene]").forEach((b) => {
      b.onclick = () => {
        state.scene = b.dataset.bScene;
        renderSubNav();
        renderStyleBArchitecture();
        renderStyleDArchitecture();
        syncCreationPanels();
      };
    });

    $("bSubjectCards").innerHTML = `
      <div class="field-box">
        <div class="field-lbl">
          <span>01 // 多主体参考与 LORA 配方</span>
          <span style="padding:0 5px;border-radius:3px;background:var(--bg-console);border:1px solid var(--border);">[2/6]</span>
        </div>
        <div class="grid-2">
          <div style="padding:4px;border:1px solid var(--border);border-radius:4px;background:var(--bg-console);">
            <img src="${state.portrait1Url}" alt="" style="width:100%;height:54px;object-fit:cover;border-radius:3px;display:block;" />
            <div style="font-family:var(--font-mono);font-size:9px;margin-top:3px;"><strong style="color:var(--accent);">&lt;Pic 1&gt;</strong> 主角 A</div>
          </div>
          <div style="padding:4px;border:1px solid var(--border);border-radius:4px;background:var(--bg-console);">
            <img src="${state.portrait2Url}" alt="" style="width:100%;height:54px;object-fit:cover;border-radius:3px;display:block;" />
            <div style="font-family:var(--font-mono);font-size:9px;margin-top:3px;"><strong style="color:var(--accent);">&lt;Pic 2&gt;</strong> 主角 B</div>
          </div>
        </div>
        <div class="chip-row" style="margin-top:2px;">
          <span class="chip active">● daubrez [0.80]</span>
          <span class="chip">● kodak-2383 [0.55]</span>
        </div>
      </div>
    `;

    renderStyleBContactSheet();
  }

  function renderStyleBContactSheet() {
    let filtered = state.assets;
    if (state.bKindFilter) {
      filtered = filtered.filter((a) => (a.meta && a.meta.kind) === state.bKindFilter);
    }
    $("bArchiveCountLabel").textContent = `ARCHIVE // ${filtered.length} ITEMS · HOVER 16F SCRUB`;

    if (!filtered.length) {
      const slots = ["01", "02", "03", "04", "05", "06"];
      $("bContactGrid").innerHTML = slots.map((num, idx) => `
        <div class="b-polaroid placeholder" data-b-slot="${idx}">
          <div class="b-polaroid-thumb">
            <div style="text-align:center;color:var(--text-muted);font-family:var(--font-mono);font-size:9.5px;">
              <div>${tic(idx === 0 ? "server" : "video", 20, "b")}</div>
              <div style="margin-top:2px;">${idx === 0 && !state.hubOnline ? "连接/启动服务端" : `SLOT ${num}`}</div>
            </div>
          </div>
          <div style="display:flex;justify-content:space-between;font-family:var(--font-mono);font-size:8.5px;color:var(--text-muted);margin-top:3px;">
            <span>${idx === 0 && !state.hubOnline ? "点击配置主机" : "READY · 16F"}</span>
            <span>○</span>
          </div>
        </div>
      `).join("");
      $("bContactGrid").querySelectorAll("[data-b-slot]").forEach((el, idx) => {
        el.onclick = () => {
          if (idx === 0 && !state.hubOnline) openServiceModal();
          else toast("派发渲染任务或连接主机后，作品将自动出现在印相归档带");
        };
      });
      return;
    }

    const six = filtered.slice(0, 6);
    $("bContactGrid").innerHTML = six.map((a) => {
      const thumbUrl = a.thumb_url ? `${state.hubBase}${a.thumb_url}` : "";
      const bgStyle = thumbUrl ? `background-image:url('${thumbUrl}');` : "";
      return `
        <div class="b-polaroid ${state.selectedAssetId === a.id ? "active" : ""}" data-b-aid="${a.id}">
          <div class="b-polaroid-thumb" style="${bgStyle}">
            ${!thumbUrl ? tic(a.meta && a.meta.kind === "mesh" ? "mesh3d" : "video", 22, "b") : ""}
            <div class="scrub-bar"></div>
          </div>
          <div style="display:flex;justify-content:space-between;align-items:center;font-family:var(--font-mono);font-size:8.5px;font-weight:700;margin-top:3px;">
            <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${a.name}</span>
            ${state.selectedAssetId === a.id ? `<span style="color:var(--accent);">●</span>` : ""}
          </div>
        </div>
      `;
    }).join("");

    $("bContactGrid").querySelectorAll(".b-polaroid").forEach((card, idx) => {
      const a = six[idx];
      if (!a) return;
      bindLiveHoverScrub(card.querySelector(".b-polaroid-thumb"), a);
      card.onclick = () => {
        state.selectedAssetId = a.id;
        renderStageMedia();
        renderStyleBContactSheet();
      };
    });
  }

  function renderStyleDArchitecture() {
    $("dIslandNav").innerHTML = DOMAINS.map((d) => `
      <button class="d-island-tab ${state.domain === d.key ? "active" : ""}" type="button" data-d-dom="${d.key}">
        ${tic(d.icon, 16, "d")}
        <span>${d.dLabel}</span>
      </button>
    `).join("");
    $("dIslandNav").querySelectorAll("[data-d-dom]").forEach((b) => {
      b.onclick = () => switchDomain(b.dataset.dDom);
    });

    const subs = (SUB_SCENES[state.domain] || []).slice(0, 4);
    $("dPodSubModes").innerHTML = subs.map((s) => `
      <button type="button" data-d-scene="${s.scene}" style="flex:1;height:24px;padding:0 3px;white-space:nowrap;border:none;border-radius:6px;font-size:9.5px;font-weight:700;cursor:pointer;background:${state.scene === s.scene ? "#10b981" : "transparent"};color:${state.scene === s.scene ? "#021c13" : "#cbd5e1"};">
        ${s.shortLabel}
      </button>
    `).join("");
    $("dPodSubModes").querySelectorAll("[data-d-scene]").forEach((b) => {
      b.onclick = () => {
        state.scene = b.dataset.dScene;
        renderSubNav();
        renderStyleBArchitecture();
        renderStyleDArchitecture();
        syncCreationPanels();
      };
    });

    $("dPodSubjects").innerHTML = `
      <div style="display:flex;justify-content:space-between;font-size:10.5px;color:#e2e8f0;font-weight:600;">
        <span>参考角色与动作源</span>
        <span style="color:#94a3b8;font-size:9.5px;">2 · 1</span>
      </div>
      <div class="grid-2">
        <div style="padding:5px;border-radius:9px;background:rgba(255,255,255,0.06);border:1px solid rgba(255,255,255,0.10);display:flex;align-items:center;gap:6px;">
          <img src="${state.portrait1Url}" alt="" style="width:28px;height:28px;border-radius:6px;object-fit:cover;" />
          <div style="min-width:0;"><div style="font-size:9px;color:#34d399;font-weight:700;">&lt;Pic 1&gt;</div><div style="font-size:10px;color:#f1f5f9;">主角 A</div></div>
        </div>
        <div style="padding:5px;border-radius:9px;background:rgba(255,255,255,0.06);border:1px solid rgba(255,255,255,0.10);display:flex;align-items:center;gap:6px;">
          <img src="${state.portrait2Url}" alt="" style="width:28px;height:28px;border-radius:6px;object-fit:cover;" />
          <div style="min-width:0;"><div style="font-size:9px;color:#38bdf8;font-weight:700;">&lt;Pic 2&gt;</div><div style="font-size:10px;color:#f1f5f9;">主角 B</div></div>
        </div>
      </div>
    `;

    const five = state.assets.slice(0, 5);
    if (!five.length) {
      $("dFilmstripList").innerHTML = `<div style="font-size:10px;color:#cbd5e1;font-weight:700;">≡ 历史</div>` +
        [1, 2, 3, 4].map((i) => `
          <div class="d-film-item" data-d-empty="${i}">
            ${tic(i === 1 ? "server" : "video", 18, "d")}
            <span class="d-film-tag">S0${i}</span>
          </div>
        `).join("");
      $("dFilmstripList").querySelectorAll("[data-d-empty]").forEach((el, idx) => {
        el.onclick = () => { if (idx === 0 && !state.hubOnline) openServiceModal(); };
      });
    } else {
      $("dFilmstripList").innerHTML = `<div style="font-size:10px;color:#cbd5e1;font-weight:700;">≡ 历史</div>` +
        five.map((a) => {
          const thumbUrl = a.thumb_url ? `${state.hubBase}${a.thumb_url}` : "";
          return `
            <div class="d-film-item ${state.selectedAssetId === a.id ? "active" : ""}" style="${thumbUrl ? `background-image:url('${thumbUrl}');` : ""}" data-d-aid="${a.id}">
              ${!thumbUrl ? tic("video", 18, "d") : ""}
              <span class="d-film-tag">${((a.meta && a.meta.kind) || "MP4").toUpperCase()}</span>
            </div>
          `;
        }).join("");
      $("dFilmstripList").querySelectorAll("[data-d-aid]").forEach((el, idx) => {
        const a = five[idx];
        if (!a) return;
        bindLiveHoverScrub(el, a);
        el.onclick = () => {
          state.selectedAssetId = a.id;
          renderStageMedia();
          renderStyleDArchitecture();
        };
      });
    }

    if ($("dSpotlightPrompt") && $("promptInput")) {
      $("dSpotlightPrompt").value = $("promptInput").value;
    }
  }

  function bindLiveHoverScrub(thumbEl, asset) {
    if (!thumbEl || !asset) return;
    const scrubUrl = asset.scrub_url ? `${state.hubBase}${asset.scrub_url}` : "";
    const origThumb = asset.thumb_url ? `${state.hubBase}${asset.thumb_url}` : "";
    const frames = (asset.meta && asset.meta.scrub_frames) || 0;
    const bar = thumbEl.querySelector(".scrub-bar");
    if (!scrubUrl || frames <= 1) return;

    thumbEl.addEventListener("mousemove", (e) => {
      const r = thumbEl.getBoundingClientRect();
      const ratio = Math.max(0, Math.min(0.999, (e.clientX - r.left) / Math.max(1, r.width)));
      const fIdx = Math.floor(ratio * frames);
      const pct = (fIdx / (frames - 1)) * 100;
      thumbEl.style.backgroundImage = `url('${scrubUrl}')`;
      thumbEl.style.backgroundSize = `${frames * 100}% 100%`;
      thumbEl.style.backgroundPosition = `${pct}% 0`;
      if (bar) bar.style.width = `${Math.round(ratio * 100)}%`;
    });
    thumbEl.addEventListener("mouseleave", () => {
      if (bar) bar.style.width = "0%";
      thumbEl.style.backgroundSize = "cover";
      thumbEl.style.backgroundPosition = "center";
      thumbEl.style.backgroundImage = origThumb ? `url('${origThumb}')` : "";
    });
  }

  function switchDomain(domKey) {
    const spec = DOMAINS.find((d) => d.key === domKey) || DOMAINS[0];
    state.domain = spec.key;
    if (spec.defaultScene) {
      state.scene = spec.defaultScene;
    }
    syncDomainLayoutVisibility();
    renderTopDomains();
    renderSubNav();
    renderStyleBArchitecture();
    renderStyleDArchitecture();

    if (!spec.full) {
      syncCreationPanels();
    } else if (spec.key === "assets") {
      renderFleetAdmin();
      renderVirtualizedList($("catVirtualViewport"), $("catVirtualSpacer"), $("catVirtualLayer"));
    } else if (spec.key === "batch") {
      renderBatchRuns();
    } else if (spec.key === "review") {
      renderReviewWorkspace();
    }
  }

  function renderSubNav() {
    const subs = SUB_SCENES[state.domain] || [];
    const box = $("subNavTabs");
    if (!subs.length) {
      box.innerHTML = `<span style="font-family:var(--font-mono);font-size:10.5px;color:var(--accent);">WORKSPACE // ${state.domain.toUpperCase()}</span>`;
      return;
    }
    box.innerHTML = subs.map((s) => `
      <button class="sub-btn ${state.scene === s.scene ? "active" : ""}" type="button" data-scene="${s.scene}">
        ${px(s.icon, 13)}
        <span>${s.code}</span>
        <span>${s.label}</span>
      </button>
    `).join("");
    box.querySelectorAll(".sub-btn").forEach((b) => {
      b.onclick = () => {
        state.scene = b.dataset.scene;
        renderSubNav();
        renderStyleBArchitecture();
        renderStyleDArchitecture();
        syncCreationPanels();
      };
    });
  }

  function currentCapTag() {
    const subs = SUB_SCENES[state.domain] || [];
    const found = subs.find((s) => s.scene === state.scene);
    return found ? found.cap : "tela_h3_video";
  }

  function syncCreationPanels() {
    $("activeSceneTag").textContent = `SCENE: ${state.scene.toUpperCase()}`;
    $("composerCapBadge").textContent = `CAP: ${currentCapTag().toUpperCase()}`;
    $("boxMeshPresets").style.display = state.domain === "mesh3d" ? "flex" : "none";
    $("boxPoseControls").style.display = state.domain === "pose3d" ? "flex" : "none";

    const show3D = state.domain === "pose3d" || state.domain === "mesh3d";
    $("stage3dCanvas").style.display = show3D ? "block" : "none";
    $("stageMediaBox").style.display = show3D ? "none" : "grid";
    $("btnToggle3DWire").style.display = state.domain === "mesh3d" ? "inline-flex" : "none";
    if (show3D && state.viewport3d) {
      requestAnimationFrame(() => state.viewport3d.draw());
    } else {
      renderStageMedia();
    }
    updateCompiledCli();
  }

  function updateCompiledCli() {
    const ratio = $("ratioSelect").value;
    const res = $("resSelect").value;
    const quant = $("quantSelect").value;
    const prompt = ($("promptInput").value || "").trim().slice(0, 58);
    const target = $("targetNodeSelect").value || "auto-fleet";
    let cmd = "";
    if (state.scene === "mesh_3d") {
      cmd = `$ telax-cli mesh3d --node ${target} --preset ${state.meshPreset} --tex 2048:webp --birefnet`;
    } else if (state.scene === "video_merge") {
      cmd = `$ telax-cli merge --node ${target} --codec copy --faststart`;
    } else if (state.scene === "audio_tts") {
      cmd = `$ telax-cli tts --node ${target} --nvq 24 --text "${prompt}"`;
    } else {
      cmd = `$ telax-cli render --node ${target} --scene ${state.scene} --ratio ${ratio} --res ${res} --quant ${quant} --prompt "${prompt}"`;
    }
    $("liveCliPre").textContent = cmd;
  }

  function renderStageMedia() {
    const box = $("stageMediaBox");
    const sel = state.assets.find((a) => a.id === state.selectedAssetId);
    if (!sel) {
      box.innerHTML = `
        <div style="text-align:center;max-width:400px;">
          <div style="color:var(--accent);margin-bottom:8px;">${state.theme === "e" ? px("target", 32) : tic("video", 36)}</div>
          <div style="font-family:var(--font-mono);font-weight:800;color:var(--accent);margin-bottom:6px;">
            ${state.hubOnline ? "[VIEWPORT.READY · HUB CONNECTED]" : "[VIEWPORT.READY · 待连接或启动本地服务端]"}
          </div>
          <div style="color:var(--text-dim);font-size:12px;line-height:1.55;margin-bottom:10px;">
            ${state.hubOnline
              ? "服务端已就绪：资产支持 16 帧零解码悬停刮擦预览，点击任意作品通过 HTTP 206 Range 秒播，或在左侧派发多机渲染任务。"
              : "无需打开终端命令行：双击运行 TelaX Hub 应用程序即可在后台启动服务端，点击下方按钮可一键连接或配置开机自动启动。"}
          </div>
          <div style="display:inline-flex;gap:8px;">
            <button class="btn" type="button" id="btnEmptyServiceCfg">主机连接 / 开机自启设置</button>
            <button class="btn btn-primary" type="button" id="btnEmptyPair">扫码配对算力节点</button>
          </div>
        </div>
      `;
      if ($("btnEmptyServiceCfg")) $("btnEmptyServiceCfg").onclick = openServiceModal;
      if ($("btnEmptyPair")) $("btnEmptyPair").onclick = () => openPairingModal("node");
      return;
    }
    const streamUrl = `${state.hubBase}${sel.stream_url}`;
    if (sel.meta && sel.meta.kind === "video") {
      box.innerHTML = `<video src="${streamUrl}" controls autoplay loop style="max-width:100%;max-height:100%;border:1px solid var(--border);background:#000;"></video>`;
    } else if (sel.meta && sel.meta.kind === "audio") {
      box.innerHTML = `<div style="text-align:center;"><div style="color:var(--accent);margin-bottom:10px;">${tic("audio", 32)}</div><audio src="${streamUrl}" controls autoplay></audio></div>`;
    } else if (sel.meta && sel.meta.kind === "mesh") {
      $("stage3dCanvas").style.display = "block";
      box.style.display = "none";
      if (state.viewport3d) state.viewport3d.draw();
    } else {
      box.innerHTML = `<img src="${streamUrl}" alt="${sel.name}" style="max-width:100%;max-height:100%;object-fit:contain;border:1px solid var(--border);" />`;
    }
  }

  function activeAssetSource() {
    const q = (($("railSearchInput") && $("railSearchInput").value) || "").trim().toLowerCase();
    let base = state.assets;
    if (q) {
      base = base.filter((a) => (a.name || "").toLowerCase().includes(q) || (a.scene || "").toLowerCase().includes(q));
    }
    if (!state.bench10k) return base;
    const synth = base.slice();
    for (let i = synth.length; i < 10000; i++) {
      synth.push({
        id: `virt_${i}`,
        name: `shot_${String(i + 1).padStart(5, "0")}_faststart.mp4`,
        scene: "video_swap",
        executed_node_id: "fleet_virtual",
        meta: { kind: "video", width: 1280, height: 720, duration_s: 5.0, scrub_frames: 16 }
      });
    }
    return synth;
  }

  function renderVirtualizedList(viewport, spacer, layer) {
    if (!viewport || !spacer || !layer) return;
    const items = activeAssetSource();
    const ROW_H = 66;
    spacer.style.height = `${items.length * ROW_H}px`;
    $("railAssetCount").textContent = `${items.length} ITEMS`;

    const scrollTop = viewport.scrollTop;
    const viewH = viewport.clientHeight || 680;
    const first = Math.max(0, Math.floor(scrollTop / ROW_H) - 2);
    const last = Math.min(items.length - 1, Math.ceil((scrollTop + viewH) / ROW_H) + 2);

    const html = [];
    for (let i = first; i <= last; i++) {
      const a = items[i];
      if (!a) continue;
      const thumbStyle = a.thumb_url ? `background-image:url('${state.hubBase}${a.thumb_url}');` : "";
      const metaLine = a.meta && a.meta.kind === "mesh"
        ? `${a.meta.vertex_count || 8}v · ${a.meta.face_count || 12}f`
        : `${(a.meta && a.meta.kind || "media").toUpperCase()} · ${a.executed_node_id || "node"}`;

      html.push(`
        <div class="asset-row ${state.selectedAssetId === a.id ? "active" : ""}" style="top:${i * ROW_H + 4}px;" data-aid="${a.id}">
          <div class="scrub-thumb" style="${thumbStyle}">
            ${!a.thumb_url ? `<div style="display:grid;place-items:center;height:100%;color:var(--accent);">${px(a.meta && a.meta.kind === "mesh" ? "mesh3d" : "video", 16)}</div>` : ""}
            <div class="scrub-bar"></div>
          </div>
          <div style="flex:1;min-width:0;font-family:var(--font-mono);">
            <div style="font-size:11px;color:var(--text);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">${a.name}</div>
            <div style="font-size:9.5px;color:var(--text-muted);margin-top:2px;">${metaLine}</div>
          </div>
        </div>
      `);
    }
    layer.innerHTML = html.join("");

    layer.querySelectorAll(".asset-row").forEach((row) => {
      const a = items.find((x) => x.id === row.dataset.aid);
      if (a) bindLiveHoverScrub(row.querySelector(".scrub-thumb"), a);
      row.onclick = () => {
        if (String(row.dataset.aid).startsWith("virt_")) return;
        state.selectedAssetId = row.dataset.aid;
        if (state.domain === "assets") {
          switchDomain("video");
        } else {
          renderStageMedia();
          renderVirtualizedList(viewport, spacer, layer);
        }
      };
    });
  }

  function renderTelemetryAndNodes() {
    const onlineNodes = state.nodes.filter((n) => n.online);
    let totalFree = 0, totalCap = 0;
    onlineNodes.forEach((n) => {
      (n.gpus || []).forEach((g) => {
        totalFree += Number(g.vram_free_mb || 0);
        totalCap += Number(g.vram_total_mb || 0);
      });
    });
    const seeders = onlineNodes.filter((n) => n.seeding_enabled).length;
    const runningJobs = state.jobs.filter((j) => j.status === "running" || j.status === "queued").length;

    $("txtFleet").textContent = `FLEET: ${onlineNodes.length} NODE`;
    $("txtP2P").textContent = `P2P: ${seeders} SEED`;
    $("txtQueue").textContent = runningJobs > 0 ? `JOBS: ${runningJobs} RUN` : "JOBS: IDLE";
    $("ledFleet").className = onlineNodes.length > 0 ? "led" : "led warn";

    const usedMB = Math.max(0, totalCap - totalFree);
    const usedGB = (usedMB / 1024).toFixed(1);
    const capGB = (totalCap / 1024).toFixed(1);
    $("sparkVramLabel").textContent = `VRAM ${usedGB} / ${capGB} GB`;

    // Style B & Style D live telemetry updates
    $("bFleetShortTxt").textContent = `${onlineNodes.length} GPU`;
    $("bVramShortTxt").textContent = `${usedGB}/${capGB}G`;
    $("bP2pShortTxt").textContent = state.hubOnline ? `P2P: ${seeders}` : "HUB OFFLINE";
    $("bP2pDot").style.background = state.hubOnline ? "#16a34a" : "#d97706";
    $("dFleetShortTxt").textContent = state.hubOnline ? `${onlineNodes.length} GPU · ${seeders} SEED` : "待连主机";
    updateStyleBLedBars(usedMB, totalCap);

    const usedPct = totalCap > 0 ? Math.round((usedMB / totalCap) * 100) : 15;
    state.vramHistory.push(Math.max(6, Math.min(95, usedPct)));
    if (state.vramHistory.length > 16) state.vramHistory.shift();
    state.progHistory.push(runningJobs > 0 ? 68 : 4);
    if (state.progHistory.length > 16) state.progHistory.shift();

    const toPoints = (arr) => arr.map((v, idx) => {
      const x = Math.round((idx / Math.max(1, arr.length - 1)) * 240);
      const y = Math.round(46 - (v / 100) * 40);
      return `${x},${y}`;
    }).join(" ");
    $("sparkVramPoly").setAttribute("points", toPoints(state.vramHistory));
    $("sparkJobPoly").setAttribute("points", toPoints(state.progHistory));

    const sel = $("targetNodeSelect");
    const prev = sel.value;
    sel.innerHTML = `<option value="">AUTO FLEET (按能力标签 + 空闲显存自动调度)</option>` +
      onlineNodes.map((n) => `<option value="${n.id}">PIN: ${n.name} (${n.os}-${n.arch})</option>`).join("");
    sel.value = prev;
  }

  function renderFleetAdmin() {
    const box = $("fleetAdminList");
    if (!state.nodes.length) {
      box.innerHTML = `<div class="field-box">当前暂无已接入算力设备，点击顶栏「配对」生成二维码与 6 位口令，或双击运行子设备上的 TelaX Node 应用完成图形配对。</div>`;
      return;
    }
    box.innerHTML = state.nodes.map((n) => `
      <div class="field-box" style="margin-bottom:8px;">
        <div style="display:flex;justify-content:space-between;font-family:var(--font-mono);font-weight:800;color:var(--accent);">
          <span>${n.name}</span>
          <span>${n.online ? "ONLINE" : "OFFLINE"} · ${n.os}/${n.arch}</span>
        </div>
        <div style="font-family:var(--font-mono);font-size:10.5px;color:var(--text-dim);">
          P2P 共享做种: ${n.seeding_enabled ? "已开启 (" + n.seeding_quota_gb + " GB)" : "已关闭"} · ENDPOINT: ${n.p2p_endpoint || "WS-RELAY"}
        </div>
        <div style="font-family:var(--font-mono);font-size:10px;color:var(--text-muted);">
          PACKS: ${(n.installed_packs || []).join(", ") || "base"}
        </div>
        <div style="display:flex;gap:5px;flex-wrap:wrap;margin-top:4px;">
          <button class="btn" type="button" data-ctrl="toggle_seeding" data-nid="${n.id}" data-seed="${!n.seeding_enabled}" style="height:22px;">
            ${n.seeding_enabled ? "关闭 P2P 做种" : "开启 P2P 做种"}
          </button>
          <button class="btn" type="button" data-ctrl="install_pack" data-nid="${n.id}" data-pack="moss-tts-vsr" style="height:22px;">
            下发语音/超分能力包
          </button>
        </div>
      </div>
    `).join("");

    box.querySelectorAll("button[data-ctrl]").forEach((btn) => {
      btn.onclick = async () => {
        try {
          const payload = { node_id: btn.dataset.nid, action: btn.dataset.ctrl };
          if (btn.dataset.ctrl === "toggle_seeding") {
            payload.seeding_enabled = btn.dataset.seed === "true";
          } else if (btn.dataset.ctrl === "install_pack") {
            payload.pack_id = btn.dataset.pack;
          }
          await api("/api/v1/nodes/control", { method: "POST", body: JSON.stringify(payload) });
          toast("节点指令已下发");
          await refreshAll();
          renderFleetAdmin();
        } catch (err) {
          toast(err.message);
        }
      };
    });
  }

  function renderBatchRuns() {
    $("batchCountBadge").textContent = `${state.batches.length} RUNS`;
    const box = $("batchRunsList");
    if (!state.batches.length) {
      box.innerHTML = `<div class="field-box">在左侧填写 ${"${a}"} 模板与输入文件列表，即可将任务切片并行分发到多台算力节点。</div>`;
      return;
    }
    box.innerHTML = state.batches.map((b) => `
      <div class="field-box" style="margin-bottom:8px;font-family:var(--font-mono);">
        <div style="display:flex;justify-content:space-between;color:var(--accent);font-weight:700;">
          <span>${b.name} (${b.scene})</span>
          <span>DONE ${b.completed_items} / ${b.total_items}</span>
        </div>
        <div style="font-size:10.5px;color:var(--text-dim);">TEMPLATE: ${b.prompt_template}</div>
      </div>
    `).join("");
  }

  async function renderReviewWorkspace() {
    const sel = $("reviewPipelineSelect");
    if (!state.pipelines.length) {
      sel.innerHTML = `<option value="">[QA] 暂无审查批次</option>`;
      $("reviewShotsList").innerHTML = `<div class="field-box">点击上方「从当前资产新建审查批次」进入 ABCD 多人协同审片。</div>`;
      return;
    }
    if (!state.selectedPipelineId || !state.pipelines.some((p) => p.id === state.selectedPipelineId)) {
      state.selectedPipelineId = state.pipelines[0].id;
    }
    sel.innerHTML = state.pipelines.map((p) =>
      `<option value="${p.id}" ${p.id === state.selectedPipelineId ? "selected" : ""}>[QA] ${p.name} (Round ${p.round_num})</option>`
    ).join("");

    state.reviewItems = await api(`/api/v1/pipelines/items?pipeline_id=${encodeURIComponent(state.selectedPipelineId)}`);
    renderTopDomains();
    if (!state.selectedReviewItemId && state.reviewItems.length) {
      state.selectedReviewItemId = state.reviewItems[0].id;
    }

    $("reviewShotsList").innerHTML = state.reviewItems.map((it) => `
      <div class="field-box" data-rit="${it.id}" style="margin-bottom:6px;cursor:pointer;border-color:${it.id === state.selectedReviewItemId ? "var(--accent)" : "var(--border)"};">
        <div style="display:flex;justify-content:space-between;font-family:var(--font-mono);font-weight:700;">
          <span style="color:var(--accent);">${it.shot_id} · v${it.version}</span>
          <span>[${it.grade}] ${it.locked_by_director ? "LOCKED" : ""}</span>
        </div>
        <div style="font-size:10.5px;color:var(--text-dim);">${it.note || "待填写审查意见"}</div>
      </div>
    `).join("");

    $("reviewShotsList").querySelectorAll("[data-rit]").forEach((el) => {
      el.onclick = () => {
        state.selectedReviewItemId = el.dataset.rit;
        syncSelectedReviewShot();
        renderReviewWorkspace();
      };
    });
    syncSelectedReviewShot();
  }

  function syncSelectedReviewShot() {
    const it = state.reviewItems.find((x) => x.id === state.selectedReviewItemId);
    if (!it) return;
    $("reviewShotHeader").textContent = `${it.shot_id} // GRADE: ${it.grade} · v${it.version} ${it.locked_by_director ? "[A_LOCKED]" : ""}`;
    $("reviewNoteInput").value = it.note || "";
    $("chkDirectorLock").checked = !!it.locked_by_director;

    const asset = state.assets.find((a) => a.id === it.asset_id);
    const pbox = $("reviewPlayerBox");
    if (asset && asset.meta && asset.meta.kind === "video") {
      pbox.innerHTML = `<video id="reviewVideoEl" src="${state.hubBase}${asset.stream_url}" controls loop style="max-width:100%;max-height:420px;border:1px solid var(--border);"></video>`;
    } else if (asset) {
      pbox.innerHTML = `<img src="${state.hubBase}${asset.stream_url}" alt="${asset.name}" style="max-width:100%;max-height:420px;object-fit:contain;" />`;
    } else {
      pbox.innerHTML = `<div style="color:var(--text-muted);font-family:var(--font-mono);">SHOT ASSET: ${it.asset_id}</div>`;
    }
  }

  async function submitReviewGrade(explicitGrade) {
    const it = state.reviewItems.find((x) => x.id === state.selectedReviewItemId);
    if (!it) return;
    try {
      const updated = await api(`/api/v1/pipelines/grade?item_id=${encodeURIComponent(it.id)}`, {
        method: "POST",
        body: JSON.stringify({
          grade: explicitGrade || it.grade,
          note: $("reviewNoteInput").value,
          lock_by_director: $("chkDirectorLock").checked,
          expected_version: it.version
        })
      });
      toast(`已保存 ${updated.shot_id} -> ${updated.grade} (v${updated.version})`);
      await renderReviewWorkspace();
    } catch (err) {
      toast(err.message);
    }
  }

  async function submitSingleJob() {
    try {
      const promptTxt = state.theme === "d" && $("dSpotlightPrompt")
        ? $("dSpotlightPrompt").value
        : $("promptInput").value;
      const job = await api("/api/v1/jobs", {
        method: "POST",
        body: JSON.stringify({
          project_id: state.projectId,
          scene: state.scene,
          required_caps: [currentCapTag()],
          min_vram_mb: parseInt($("vramGateSelect").value, 10) || 8000,
          pinned_node_id: $("targetNodeSelect").value,
          parameters: {
            prompt: promptTxt,
            aspect_ratio: $("ratioSelect").value,
            resolution_tier: $("resSelect").value,
            dit_quant: $("quantSelect").value,
            mesh_preset: state.meshPreset
          }
        })
      });
      $("cliJobStatus").textContent = `DISPATCHED: ${job.job_id} -> ${job.assigned_node_id}`;
      toast(`已派发至节点 ${job.assigned_node_id}`);
      await refreshAll();
    } catch (err) {
      toast(err.message);
    }
  }

  // ==================== Zero-CLI Service & Boot Autostart GUI Console ====================
  async function refreshServiceModalStatus() {
    $("inpHubBaseUrl").value = state.hubBase;
    try {
      const [health, auto] = await Promise.all([
        api("/api/v1/health"),
        api("/api/v1/system/autostart").catch(() => null)
      ]);
      state.hubOnline = true;
      state.health = health;
      state.autostart = auto;
      $("srvConnBadge").textContent = `ONLINE · ${health.os}/${health.arch}`;
      $("srvConnBadge").style.color = "var(--ok)";

      if (auto) {
        $("srvAutostartBadge").textContent = auto.enabled ? `已开启 (${auto.mechanism})` : `未开启 (${auto.mechanism})`;
        $("srvAutostartBadge").style.color = auto.enabled ? "var(--ok)" : "var(--text-muted)";
        $("srvAutostartDetail").textContent = `系统机制: ${auto.mechanism} · 配置路径: ${auto.config_path || "--"}`;
        $("btnToggleAutostart").textContent = auto.enabled ? "关闭开机自启" : "开启开机自启";
        $("btnToggleAutostart").className = auto.enabled ? "btn" : "btn btn-primary";
        $("btnToggleAutostart").disabled = false;
      } else {
        $("srvAutostartBadge").textContent = "服务端版本待升级";
        $("btnToggleAutostart").disabled = true;
      }

      $("srvRuntimeInfo").innerHTML = `
        <div>主机地址: <strong>${state.hubBase}</strong> · PID: <strong>${health.pid || "--"}</strong></div>
        <div>存储引擎: <strong>${health.postgres_mode || "snapshot"}</strong> · 数据目录: <strong>${health.data_dir || "~/.telax/hub"}</strong></div>
      `;
    } catch (err) {
      state.hubOnline = false;
      $("srvConnBadge").textContent = "OFFLINE (未检测到运行中的服务端)";
      $("srvConnBadge").style.color = "var(--danger)";
      $("srvAutostartBadge").textContent = "需先启动或连接服务端";
      $("btnToggleAutostart").disabled = true;
      $("srvRuntimeInfo").innerHTML = `
        <div>当前无法连接 <strong>${state.hubBase}</strong>。</div>
        <div>请在主机上直接双击打开 <strong>TelaX Hub</strong> 应用程序（无需打开命令行），或点击上方「局域网发现」搜寻同一网络下的主机。</div>
      `;
    }
  }

  async function openServiceModal() {
    $("serviceModal").classList.add("open");
    await refreshServiceModalStatus();
  }

  async function openPairingModal(role) {
    state.inviteRole = role || state.inviteRole || "node";
    $("pairModal").classList.add("open");
    $("inpPairHubAddr").value = state.hubBase;
    document.querySelectorAll("[data-inv-role]").forEach((b) => {
      b.classList.toggle("active", b.dataset.invRole === state.inviteRole);
    });
    const ttlSec = parseInt(($("selInviteTtl") && $("selInviteTtl").value) || "86400", 10) || 86400;
    $("pairPinValue").textContent = "生成中...";
    try {
      const inv = await api("/api/v1/invites", {
        method: "POST",
        body: JSON.stringify({ role: state.inviteRole, max_uses: 20, ttl_seconds: ttlSec })
      });
      state.hubOnline = true;
      $("pairOfflineBox").style.display = "none";
      $("pairPinValue").textContent = inv.pin_display;
      $("pairPinValue").dataset.rawPin = inv.pin || inv.pin_display.replace(/-/g, "");
      $("pairPagesUrl").value = inv.pages_url;
      $("pairQrContainer").innerHTML = inv.pixel_svg_qr;
      const eps = (inv.endpoints && inv.endpoints.length) ? inv.endpoints.join(" / ") : state.hubBase;
      $("pairEndpointHint").textContent = `主机地址: ${eps}`;
      if (inv.expires_at) {
        const exp = new Date(inv.expires_at);
        $("pairExpiryLabel").textContent = `有效至 ${exp.toLocaleString()}`;
      }
    } catch (err) {
      state.hubOnline = false;
      $("pairOfflineBox").style.display = "flex";
      $("pairPinValue").textContent = "待连主机";
      $("pairPagesUrl").value = "";
      $("pairEndpointHint").textContent = `当前地址不可达: ${state.hubBase}`;
      $("pairQrContainer").innerHTML = `<div style="padding:10px;color:#334155;font-weight:700;line-height:1.45;">未检测到运行中的<br/>TelaX Hub (:8798)<br/><span style="font-weight:400;font-size:10px;">请先打开 TelaX Hub 应用或在上方连接主机</span></div>`;
    }
  }

  function openCmdPalette() {
    $("cmdModal").classList.add("open");
    const inp = $("cmdSearchInput");
    inp.value = "";
    const renderCmdList = () => {
      const q = inp.value.trim().toLowerCase();
      const hits = DOMAINS.filter((d) => !q || d.label.includes(q) || d.bLabel.includes(q) || d.key.includes(q) || d.idx.includes(q));
      $("cmdResultsList").innerHTML = hits.map((d) => `
        <button class="btn" type="button" data-cmd-dom="${d.key}" style="justify-content:space-between;width:100%;">
          <span>${d.idx} // ${d.bLabel} (${d.label})</span>
          <span style="color:var(--accent);">${d.key.toUpperCase()}</span>
        </button>
      `).join("");
      $("cmdResultsList").querySelectorAll("[data-cmd-dom]").forEach((b) => {
        b.onclick = () => {
          $("cmdModal").classList.remove("open");
          switchDomain(b.dataset.cmdDom);
        };
      });
    };
    inp.oninput = renderCmdList;
    renderCmdList();
    inp.focus();
  }

  function connectClientWebSocket() {
    try {
      if (state.wsSock) {
        try { state.wsSock.close(); } catch (_) {}
      }
      const wsBase = state.hubBase.replace(/^http/, "ws");
      const sock = new WebSocket(`${wsBase}/api/v1/ws/client`);
      state.wsSock = sock;
      sock.onmessage = () => { refreshAll(); };
      sock.onclose = () => {
        if (state.wsSock === sock) setTimeout(connectClientWebSocket, 3500);
      };
    } catch (_) {}
  }

  async function refreshAll() {
    try {
      const [health, projs, nodes, assets, jobs, batches, pipes] = await Promise.all([
        api("/api/v1/health"),
        api("/api/v1/projects"),
        api("/api/v1/nodes"),
        api(`/api/v1/assets?project_id=${encodeURIComponent(state.projectId)}`),
        api("/api/v1/jobs"),
        api(`/api/v1/batches?project_id=${encodeURIComponent(state.projectId)}`),
        api(`/api/v1/pipelines?project_id=${encodeURIComponent(state.projectId)}`)
      ]);
      state.hubOnline = true;
      state.health = health;
      state.nodes = nodes || [];
      state.assets = assets || [];
      state.jobs = jobs || [];
      state.batches = batches || [];
      state.pipelines = pipes || [];

      if (Array.isArray(projs) && projs.length) {
        $("projectSelect").innerHTML = projs.map((p) => `<option value="${p.id}">PROJ: ${p.name}</option>`).join("");
      }
    } catch (_) {
      state.hubOnline = false;
    }
    renderTelemetryAndNodes();
    renderTopDomains();
    renderStyleBContactSheet();
    renderStyleDArchitecture();
    if (!state.selectedAssetId) renderStageMedia();
    renderVirtualizedList($("railVirtualViewport"), $("railVirtualSpacer"), $("railVirtualLayer"));
    if (state.domain === "assets") {
      renderFleetAdmin();
      renderVirtualizedList($("catVirtualViewport"), $("catVirtualSpacer"), $("catVirtualLayer"));
    } else if (state.domain === "batch") {
      renderBatchRuns();
    }
  }

  async function autoBindPairingOrLanHub() {
    if (!window.TelaHost) return;
    try {
      const pairPayload = await window.TelaHost.consumePairingPayload();
      if (pairPayload) {
        const u = new URL(pairPayload.replace(/^telax-pair:\/\//, "https://telax.local/"));
        const h = (u.searchParams.get("h") || "").split(",")[0].trim();
        if (h) {
          state.hubBase = h.startsWith("http") ? h : `http://${h}`;
          localStorage.setItem("telax_hub_base", state.hubBase);
        }
      }
    } catch (_) {}
  }

  document.addEventListener("DOMContentLoaded", async () => {
    await autoBindPairingOrLanHub();
    mountStaticIcons();
    state.viewport3d = window.TelaStage3D.createInteractiveViewport($("stage3dCanvas"), () => state.domain);
    syncDomainLayoutVisibility();
    renderTopDomains();
    renderSubNav();
    renderStyleBArchitecture();
    renderStyleDArchitecture();
    syncCreationPanels();

    // Sync Role across Style E & Style B selectors
    const onRoleChange = (val) => {
      state.role = val;
      $("roleSelect").value = val;
      $("bRoleSelect").value = val;
      toast(`已切换身份为 ${state.role.toUpperCase()}`);
      refreshAll();
    };
    $("roleSelect").onchange = () => onRoleChange($("roleSelect").value);
    $("bRoleSelect").onchange = () => onRoleChange($("bRoleSelect").value);

    // Sync Prompt across E/B textarea & D Spotlight Dock input
    $("promptInput").addEventListener("input", () => {
      if ($("dSpotlightPrompt")) $("dSpotlightPrompt").value = $("promptInput").value;
      updateCompiledCli();
    });
    $("dSpotlightPrompt").addEventListener("input", () => {
      $("promptInput").value = $("dSpotlightPrompt").value;
      updateCompiledCli();
    });
    ["ratioSelect", "resSelect", "quantSelect", "targetNodeSelect"].forEach((id) => {
      $(id).addEventListener("change", updateCompiledCli);
    });

    $("meshPresetChips").querySelectorAll(".chip").forEach((c) => {
      c.onclick = () => {
        state.meshPreset = c.dataset.preset;
        $("meshPresetChips").querySelectorAll(".chip").forEach((x) => x.classList.toggle("active", x === c));
        updateCompiledCli();
      };
    });
    $("poseCamChips").querySelectorAll("[data-cam]").forEach((c) => {
      c.onclick = () => {
        $("poseCamChips").querySelectorAll("[data-cam]").forEach((x) => x.classList.toggle("active", x === c));
        state.viewport3d.setCameraPreset(c.dataset.cam);
      };
    });
    $("btnTogglePoseArm").onclick = () => state.viewport3d.togglePoseAction();
    $("btnToggle3DWire").onclick = () => state.viewport3d.toggleWireMode();
    $("btnClearStage").onclick = () => { state.selectedAssetId = ""; renderStageMedia(); };

    // Style B & D exclusive interactive controls
    $("bSearchTrigger").onclick = openCmdPalette;
    $("dBtnCmdK").onclick = openCmdPalette;
    $("bTabCliToggle").onclick = () => $("consoleStrip").classList.toggle("b-drawer-open");
    $("dBtnCliPopover").onclick = () => $("consoleStrip").classList.toggle("d-popover-open");
    $("bTabWireToggle").onclick = () => {
      if (state.domain !== "mesh3d" && state.domain !== "pose3d") switchDomain("mesh3d");
      else if (state.viewport3d) state.viewport3d.toggleWireMode();
    };
    $("bContactFilterTabs").querySelectorAll("[data-b-kind]").forEach((btn) => {
      btn.onclick = () => {
        state.bKindFilter = btn.dataset.bKind;
        $("bContactFilterTabs").querySelectorAll("[data-b-kind]").forEach((x) => x.classList.toggle("active", x === btn));
        renderStyleBContactSheet();
      };
    });
    document.querySelectorAll("[data-quick-scene]").forEach((btn) => {
      btn.onclick = () => {
        const sc = btn.dataset.quickScene;
        const dom = sc.startsWith("image_") ? "image" : "video";
        state.domain = dom;
        state.scene = sc;
        syncDomainLayoutVisibility();
        renderTopDomains();
        renderSubNav();
        renderStyleBArchitecture();
        renderStyleDArchitecture();
        syncCreationPanels();
      };
    });
    document.querySelectorAll("[data-quick-dom]").forEach((btn) => {
      btn.onclick = () => switchDomain(btn.dataset.quickDom);
    });

    $("btnSubmitJob").onclick = submitSingleJob;
    $("dBtnSubmit").onclick = submitSingleJob;
    const copyCliFn = () => {
      navigator.clipboard && navigator.clipboard.writeText($("liveCliPre").textContent);
      toast("已复制编译 CLI");
    };
    $("btnCopyCli").onclick = copyCliFn;
    $("btnDryRunCopy").onclick = copyCliFn;
    $("dActCopyCli").onclick = copyCliFn;

    // Pairing Modal across all 3 skins (with 1-click Refresh, TTL selector, Copy PIN, and inline Hub discovery)
    $("btnOpenPairModal").onclick = () => openPairingModal("node");
    $("bBtnPair").onclick = () => openPairingModal("node");
    $("dBtnPair").onclick = () => openPairingModal("node");
    $("btnClosePairModal").onclick = () => $("pairModal").classList.remove("open");
    $("btnRefreshInvite").onclick = () => {
      openPairingModal(state.inviteRole);
      toast("已刷新 6 位配对口令与二维码");
    };
    $("selInviteTtl").onchange = () => openPairingModal(state.inviteRole);
    document.querySelectorAll("[data-inv-role]").forEach((b) => {
      b.onclick = () => openPairingModal(b.dataset.invRole);
    });
    $("btnCopyPinOnly").onclick = () => {
      const raw = $("pairPinValue").dataset.rawPin || $("pairPinValue").textContent.replace(/\D/g, "");
      if (!raw) { toast("请先连接主机生成口令"); return; }
      navigator.clipboard && navigator.clipboard.writeText(raw);
      toast(`已复制 6 位配对口令: ${raw}`);
    };
    $("btnCopyPairLink").onclick = () => {
      if (!$("pairPagesUrl").value) { toast("请先连接主机生成配对链接"); return; }
      navigator.clipboard && navigator.clipboard.writeText($("pairPagesUrl").value);
      toast("已复制完整配对链接");
    };
    $("btnPairConnectHub").onclick = async () => {
      let v = ($("inpPairHubAddr").value || "").trim().replace(/\/+$/, "");
      if (!v) v = "http://127.0.0.1:8798";
      if (!/^https?:\/\//i.test(v)) v = `http://${v}`;
      state.hubBase = v;
      try { localStorage.setItem("telax_hub_base", state.hubBase); } catch (_) {}
      await refreshAll();
      connectClientWebSocket();
      await openPairingModal(state.inviteRole);
    };
    $("btnPairDiscoverLan").onclick = async () => {
      const box = $("pairLanList");
      box.innerHTML = `<span style="font-size:10px;color:var(--text-muted);">正在扫描本机 :8798 与局域网主机...</span>`;
      const found = window.TelaHost ? await window.TelaHost.discoverLanHubs() : [{ hub_name: "本机默认主机", endpoint: "127.0.0.1:8798" }];
      box.innerHTML = (found || []).map((h) => `
        <button class="chip active" type="button" data-pair-ep="http://${h.endpoint}">
          ${h.hub_name || "TelaX-Hub"} (${h.endpoint})
        </button>
      `).join("");
      box.querySelectorAll("[data-pair-ep]").forEach((c) => {
        c.onclick = () => {
          $("inpPairHubAddr").value = c.dataset.pairEp;
          $("btnPairConnectHub").click();
        };
      });
    };

    // Service & Boot Autostart Modal across all 3 skins
    $("btnOpenServiceModal").onclick = openServiceModal;
    $("bBtnService").onclick = openServiceModal;
    $("dBtnService").onclick = openServiceModal;
    $("btnCloseServiceModal").onclick = () => $("serviceModal").classList.remove("open");
    $("btnSaveHubBase").onclick = async () => {
      let v = ($("inpHubBaseUrl").value || "").trim().replace(/\/+$/, "");
      if (!v) v = "http://127.0.0.1:8798";
      if (!/^https?:\/\//i.test(v)) v = `http://${v}`;
      state.hubBase = v;
      try { localStorage.setItem("telax_hub_base", state.hubBase); } catch (_) {}
      await refreshServiceModalStatus();
      await refreshAll();
      connectClientWebSocket();
      toast(state.hubOnline ? `已连接主机 ${state.hubBase}` : `无法连接 ${state.hubBase}`);
    };
    $("btnScanLanHubs").onclick = async () => {
      const box = $("lanHubChips");
      box.innerHTML = `<span style="font-size:10px;color:var(--text-muted);">正在探测局域网 UDP :8789 主机...</span>`;
      const found = window.TelaHost ? await window.TelaHost.discoverLanHubs() : [{ hub_name: "本机默认主机", endpoint: "127.0.0.1:8798" }];
      box.innerHTML = (found || []).map((h) => `
        <button class="chip active" type="button" data-lan-ep="http://${h.endpoint}">
          ${h.hub_name || "TelaX-Hub"} (${h.endpoint})
        </button>
      `).join("");
      box.querySelectorAll("[data-lan-ep]").forEach((c) => {
        c.onclick = () => {
          $("inpHubBaseUrl").value = c.dataset.lanEp;
          $("btnSaveHubBase").click();
        };
      });
    };
    $("btnToggleAutostart").onclick = async () => {
      const next = !(state.autostart && state.autostart.enabled);
      try {
        await api("/api/v1/system/autostart", {
          method: "POST",
          body: JSON.stringify({ enabled: next })
        });
        await refreshServiceModalStatus();
        toast(next ? "已开启服务端开机自动启动" : "已关闭服务端开机自动启动");
      } catch (err) {
        toast(err.message);
      }
    };

    $("btnCmdPalette").onclick = openCmdPalette;
    $("btnCloseCmdModal").onclick = () => $("cmdModal").classList.remove("open");
    $("btnSyncAll").onclick = () => { refreshAll(); toast("集群状态已同步"); };
    const purgeFn = async () => {
      const nid = $("targetNodeSelect").value || (state.nodes[0] && state.nodes[0].id);
      if (!nid) { toast("暂无在线节点"); return; }
      try {
        await api("/api/v1/nodes/control", { method: "POST", body: JSON.stringify({ node_id: nid, action: "free_vram" }) });
        toast(`已向节点 ${nid} 下发清显存指令`);
      } catch (err) { toast(err.message); }
    };
    $("btnFreeFleetVram").onclick = purgeFn;
    $("bBtnPurge").onclick = purgeFn;

    $("railVirtualViewport").addEventListener("scroll", () => {
      renderVirtualizedList($("railVirtualViewport"), $("railVirtualSpacer"), $("railVirtualLayer"));
    }, { passive: true });
    $("catVirtualViewport").addEventListener("scroll", () => {
      renderVirtualizedList($("catVirtualViewport"), $("catVirtualSpacer"), $("catVirtualLayer"));
    }, { passive: true });
    $("railSearchInput").oninput = () => {
      renderVirtualizedList($("railVirtualViewport"), $("railVirtualSpacer"), $("railVirtualLayer"));
    };
    $("btnToggle10kBench").onclick = () => {
      state.bench10k = !state.bench10k;
      renderVirtualizedList($("catVirtualViewport"), $("catVirtualSpacer"), $("catVirtualLayer"));
      toast(state.bench10k ? "已开启 10,000 资产定高虚拟滚动压测" : "已切回真实数据库资产列表");
    };

    $("btnSendLlm").onclick = async () => {
      const txt = ($("llmPromptInput").value || "").trim();
      if (!txt) return;
      $("llmPromptInput").value = "";
      try {
        const res = await api("/api/v1/chats/messages", {
          method: "POST",
          body: JSON.stringify({ project_id: state.projectId, content: txt })
        });
        $("llmNodeBadge").textContent = `ROUTED NODE: ${res.conversation.target_node_id}`;
        $("llmMessagesBox").innerHTML = (res.messages || []).map((m) => `
          <div class="field-box" style="border-color:${m.role === "assistant" ? "var(--accent-border)" : "var(--border)"};">
            <div style="font-family:var(--font-mono);font-size:10px;color:var(--accent);">${m.role.toUpperCase()} ${m.executed_node_id ? "· " + m.executed_node_id : ""}</div>
            <div>${m.content}</div>
          </div>
        `).join("");
      } catch (err) { toast(err.message); }
    };

    $("btnLaunchBatch").onclick = async () => {
      const files = ($("batchFilesInput").value || "").split(/\r?\n/).map((s) => s.trim()).filter(Boolean);
      try {
        const b = await api("/api/v1/batches", {
          method: "POST",
          body: JSON.stringify({
            project_id: state.projectId,
            name: $("batchNameInput").value,
            scene: "video_swap",
            required_caps: ["tela_h3_video"],
            min_vram_mb: 8000,
            prompt_template: $("batchTemplateInput").value,
            input_files: files
          })
        });
        toast(`已分片派发 ${b.total_items} 个并行任务`);
        await refreshAll();
        renderBatchRuns();
      } catch (err) { toast(err.message); }
    };

    $("btnCreatePipeline").onclick = async () => {
      const ids = state.assets.slice(0, 12).map((a) => a.id);
      if (!ids.length) { toast("请先生成至少 1 条资产"); return; }
      try {
        const res = await api("/api/v1/pipelines", {
          method: "POST",
          body: JSON.stringify({ project_id: state.projectId, name: `批次验收-${state.pipelines.length + 1}`, asset_ids: ids })
        });
        state.selectedPipelineId = res.pipeline.id;
        await refreshAll();
        await renderReviewWorkspace();
      } catch (err) { toast(err.message); }
    };
    $("reviewPipelineSelect").onchange = () => {
      state.selectedPipelineId = $("reviewPipelineSelect").value;
      state.selectedReviewItemId = "";
      renderReviewWorkspace();
    };
    document.querySelectorAll("[data-grade]").forEach((b) => {
      b.onclick = () => submitReviewGrade(b.dataset.grade);
    });
    $("btnSaveGrade").onclick = () => submitReviewGrade("");
    $("btnStepPrevFrame").onclick = () => {
      const v = $("reviewVideoEl");
      if (v) { v.pause(); v.currentTime = Math.max(0, v.currentTime - 1 / 24); }
    };
    $("btnStepNextFrame").onclick = () => {
      const v = $("reviewVideoEl");
      if (v) { v.pause(); v.currentTime = v.currentTime + 1 / 24; }
    };
    $("btnExportAgentReport").onclick = async () => {
      if (!state.selectedPipelineId) return;
      try {
        const res = await api(`/api/v1/pipelines/export?pipeline_id=${encodeURIComponent(state.selectedPipelineId)}`);
        $("reviewAgentPreview").textContent = res.markdown;
        navigator.clipboard && navigator.clipboard.writeText(res.markdown);
        toast("已复制结构化审查报告给 Agent");
      } catch (err) { toast(err.message); }
    };

    window.addEventListener("keydown", (e) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        openCmdPalette();
      } else if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
        e.preventDefault();
        submitSingleJob();
      } else if (e.key === "Escape") {
        $("pairModal").classList.remove("open");
        $("serviceModal").classList.remove("open");
        $("cmdModal").classList.remove("open");
      }
    });

    await refreshAll();
    connectClientWebSocket();

    // Auto-open Service & Autostart GUI Console when launched from TelaX Hub desktop icon (?console=1)
    if (urlParams.get("console") === "1" || urlParams.get("hub_console") === "1") {
      openServiceModal();
    }
  });
})();
