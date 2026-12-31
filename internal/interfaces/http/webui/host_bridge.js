/*
    telax-client
    ui/host_bridge.js    2026-12-31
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

  function detectBackend() {
    if (typeof window !== "undefined" && window.aster && window.aster.studio) {
      return "aster";
    }
    if (typeof window !== "undefined" && (window.__TAURI_INTERNALS__ || window.__TAURI__)) {
      return "tauri";
    }
    return "web";
  }

  async function tauriInvoke(cmd, args = {}) {
    if (window.__TAURI__ && window.__TAURI__.core && window.__TAURI__.core.invoke) {
      return window.__TAURI__.core.invoke(cmd, args);
    }
    if (window.__TAURI_INTERNALS__ && window.__TAURI_INTERNALS__.invoke) {
      return window.__TAURI_INTERNALS__.invoke(cmd, args);
    }
    throw new Error("Tauri IPC bridge unavailable");
  }

  function parsePairText(text) {
    if (!text || typeof text !== "string") return null;
    const trimmed = text.trim();
    if (!trimmed.startsWith("telax-pair://") && !trimmed.includes("/telax/join?")) {
      return null;
    }
    try {
      const normalized = trimmed.startsWith("telax-pair://")
        ? trimmed.replace(/^telax-pair:\/\//i, "https://telax.local/")
        : trimmed;
      const u = new URL(normalized);
      const h = (u.searchParams.get("h") || "").split(",").map((s) => s.trim()).filter(Boolean);
      const p = (u.searchParams.get("p") || "").replace(/[-\s]/g, "");
      if (!h.length || !/^\d{6}$/.test(p)) return null;
      return {
        hubEndpoints: h,
        pin: p,
        role: u.searchParams.get("r") || "client",
        certThumbprint: u.searchParams.get("f") || "",
        hubName: u.searchParams.get("n") || "TelaX-Studio-Hub"
      };
    } catch (_) {
      return null;
    }
  }

  const kind = detectBackend();

  const TelaHost = {
    runtimeKind() {
      return kind;
    },

    async discoverLanHubs() {
      if (kind === "aster") return window.aster.studio.discoverLanHubs();
      if (kind === "tauri") return tauriInvoke("discover_lan_hubs");
      return [{ name: "Localhost Hub", endpoint: window.location.host || "127.0.0.1:8788" }];
    },

    async consumePairingPayload() {
      if (kind === "aster") return window.aster.studio.consumePairingPayload();
      if (kind === "tauri") {
        const raw = await tauriInvoke("consume_pairing_payload");
        if (raw) return parsePairText(raw);
      }
      const fromQuery = parsePairText(window.location.href);
      if (fromQuery) return fromQuery;
      if (navigator.clipboard && navigator.clipboard.readText) {
        try {
          const clip = await navigator.clipboard.readText();
          return parsePairText(clip);
        } catch (_) {
          return null;
        }
      }
      return null;
    },

    async cacheGetOrPrefetch(sha256, streamUrl) {
      if (kind === "aster") return window.aster.studio.cacheGetOrPrefetch(sha256, streamUrl);
      if (kind === "tauri") return tauriInvoke("cache_get_or_prefetch", { sha256, streamUrl });
      return { localUrl: streamUrl, cached: false };
    },

    async exportHardlinkOrCopy(sha256, destDir) {
      if (kind === "aster") return window.aster.studio.exportHardlinkOrCopy(sha256, destDir);
      if (kind === "tauri") return tauriInvoke("export_hardlink_or_copy", { sha256, destDir });
      throw new Error("Zero-copy hardlink export requires TelaX Desktop (Tauri or Aster)");
    },

    async startNativeFileDrag(localPath, thumbPath) {
      if (kind === "aster") return window.aster.studio.startNativeFileDrag(localPath, thumbPath);
      if (kind === "tauri") return tauriInvoke("start_native_file_drag", { localPath, thumbPath });
      return false;
    }
  };

  window.TelaHost = Object.freeze(TelaHost);
})();
