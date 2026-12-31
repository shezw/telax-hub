/*
    telax-client
    ui/stage3d.js    2026-12-31
     ______     __  __     ______     ______     __     __
    /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
    \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
     \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
      \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

    @link    : https://github.com/shezw/telax-client
    @author  : shezw
    @email   : hello@shezw.com
*/

// Zero-dependency deterministic 3D Pose Director & Low-Poly Mesh Viewport renderer.
// Adapts automatically across Style E (Volt Matrix), Style B (Crisp Daylight Air), and Style D (Tahoe Spatial Glass).
(() => {
  "use strict";

  function themePalette() {
    const th = document.documentElement.dataset.theme || "e";
    if (th === "b") {
      return { th, bg0: "#f9fbff", bg1: "#e9f0f8", grid: "rgba(2, 132, 199, 0.16)", accent: "#ff5520", cyan: "#0284c7", joint: "#0f172a" };
    }
    if (th === "d") {
      return { th, bg0: "#071019", bg1: "#04080d", grid: "rgba(16, 185, 129, 0.20)", accent: "#10b981", cyan: "#38bdf8", joint: "#f1f5f9" };
    }
    return { th: "e", bg0: "#08090b", bg1: "#08090b", grid: "rgba(196, 248, 42, 0.18)", accent: "#c4f82a", cyan: "#38bdf8", joint: "#eef1f6" };
  }

  function projectPoint(p, yaw, pitch, dist, cx, cy, fovScale) {
    const cosY = Math.cos(yaw), sinY = Math.sin(yaw);
    const x1 = p[0] * cosY - p[2] * sinY;
    const z1 = p[0] * sinY + p[2] * cosY;
    const cosP = Math.cos(pitch), sinP = Math.sin(pitch);
    const y2 = p[1] * cosP - z1 * sinP;
    const z2 = p[1] * sinP + z1 * cosP + dist;
    const zSafe = Math.max(0.25, z2);
    const s = fovScale / zSafe;
    return [cx + x1 * s, cy - y2 * s, zSafe];
  }

  function createInteractiveViewport(canvas, modeGetter) {
    let yaw = 0.52;
    let pitch = 0.24;
    let dist = 4.2;
    let dragging = false;
    let lastX = 0, lastY = 0;
    let armLift = 0.45;
    let wireMode = "shaded_wire";

    canvas.addEventListener("mousedown", (e) => {
      dragging = true;
      lastX = e.clientX;
      lastY = e.clientY;
    });
    window.addEventListener("mousemove", (e) => {
      if (!dragging) return;
      yaw += (e.clientX - lastX) * 0.012;
      pitch = Math.max(-1.1, Math.min(1.1, pitch + (e.clientY - lastY) * 0.01));
      lastX = e.clientX;
      lastY = e.clientY;
      draw();
    });
    window.addEventListener("mouseup", () => { dragging = false; });
    canvas.addEventListener("wheel", (e) => {
      e.preventDefault();
      dist = Math.max(2.0, Math.min(9.0, dist + e.deltaY * 0.004));
      draw();
    }, { passive: false });

    function drawFloorGrid(ctx, w, h, scale, pal) {
      const cx = w / 2, cy = h * 0.56;
      ctx.strokeStyle = pal.grid;
      ctx.lineWidth = 1;
      for (let i = -4; i <= 4; i++) {
        const a = projectPoint([i * 0.5, -1.0, -2.0], yaw, pitch, dist, cx, cy, scale);
        const b = projectPoint([i * 0.5, -1.0, 2.0], yaw, pitch, dist, cx, cy, scale);
        ctx.beginPath(); ctx.moveTo(a[0], a[1]); ctx.lineTo(b[0], b[1]); ctx.stroke();

        const c = projectPoint([-2.0, -1.0, i * 0.5], yaw, pitch, dist, cx, cy, scale);
        const d = projectPoint([2.0, -1.0, i * 0.5], yaw, pitch, dist, cx, cy, scale);
        ctx.beginPath(); ctx.moveTo(c[0], c[1]); ctx.lineTo(d[0], d[1]); ctx.stroke();
      }
    }

    function drawPoseRig(ctx, w, h, scale, pal) {
      const cx = w / 2, cy = h * 0.54;
      const joints = {
        pelvis: [0, -0.1, 0],
        chest: [0, 0.42, 0],
        head: [0, 0.82, 0],
        lShoulder: [-0.32, 0.40, 0],
        rShoulder: [0.32, 0.40, 0],
        lHand: [-0.62, 0.15 + armLift * 0.5, 0.18],
        rHand: [0.62, 0.35 + armLift * 0.4, -0.12],
        lKnee: [-0.20, -0.55, 0.08],
        rKnee: [0.20, -0.55, -0.06],
        lFoot: [-0.22, -1.0, 0.12],
        rFoot: [0.22, -1.0, -0.08]
      };
      const bones = [
        ["pelvis", "chest"], ["chest", "head"],
        ["chest", "lShoulder"], ["lShoulder", "lHand"],
        ["chest", "rShoulder"], ["rShoulder", "rHand"],
        ["pelvis", "lKnee"], ["lKnee", "lFoot"],
        ["pelvis", "rKnee"], ["rKnee", "rFoot"]
      ];
      ctx.strokeStyle = pal.accent;
      ctx.lineWidth = 3;
      bones.forEach(([k1, k2]) => {
        const p1 = projectPoint(joints[k1], yaw, pitch, dist, cx, cy, scale);
        const p2 = projectPoint(joints[k2], yaw, pitch, dist, cx, cy, scale);
        ctx.beginPath(); ctx.moveTo(p1[0], p1[1]); ctx.lineTo(p2[0], p2[1]); ctx.stroke();
      });
      Object.keys(joints).forEach((k) => {
        const p = projectPoint(joints[k], yaw, pitch, dist, cx, cy, scale);
        ctx.fillStyle = k === "head" ? pal.cyan : pal.joint;
        const r = k === "head" ? 9 : 4;
        ctx.fillRect(Math.round(p[0] - r), Math.round(p[1] - r), r * 2, r * 2);
      });
    }

    function drawLowPolyMesh(ctx, w, h, scale, pal) {
      const cx = w / 2, cy = h * 0.52;
      const verts = [
        [0, 0.95, 0],
        [-0.7, 0.15, 0.7], [0.7, 0.15, 0.7], [0.7, 0.15, -0.7], [-0.7, 0.15, -0.7],
        [-0.45, -0.85, 0.45], [0.45, -0.85, 0.45], [0.45, -0.85, -0.45], [-0.45, -0.85, -0.45]
      ];
      const faces = [
        [0, 1, 2], [0, 2, 3], [0, 3, 4], [0, 4, 1],
        [1, 5, 6], [1, 6, 2], [2, 6, 7], [2, 7, 3],
        [3, 7, 8], [3, 8, 4], [4, 8, 5], [4, 5, 1]
      ];
      const proj = verts.map((v) => projectPoint(v, yaw, pitch, dist, cx, cy, scale));
      faces.forEach((f, idx) => {
        const a = proj[f[0]], b = proj[f[1]], c = proj[f[2]];
        ctx.beginPath();
        ctx.moveTo(a[0], a[1]); ctx.lineTo(b[0], b[1]); ctx.lineTo(c[0], c[1]);
        ctx.closePath();
        if (wireMode !== "wire_only") {
          if (pal.th === "b") {
            const v = 224 + (idx * 5) % 26;
            ctx.fillStyle = `rgba(${v}, ${Math.min(255, v + 5)}, ${Math.min(255, v + 11)}, 0.92)`;
          } else {
            const shade = 22 + (idx * 7) % 34;
            ctx.fillStyle = `rgba(${shade}, ${shade + 10}, ${shade + 18}, 0.88)`;
          }
          ctx.fill();
        }
        ctx.strokeStyle = pal.accent;
        ctx.lineWidth = 1.4;
        ctx.stroke();
      });
    }

    function draw() {
      const rect = canvas.parentElement.getBoundingClientRect();
      const w = Math.max(320, Math.floor(rect.width - 20));
      const h = Math.max(240, Math.floor(rect.height - 20));
      if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
      }
      const pal = themePalette();
      const ctx = canvas.getContext("2d");
      const bg = ctx.createLinearGradient(0, 0, 0, h);
      bg.addColorStop(0, pal.bg0);
      bg.addColorStop(1, pal.bg1);
      ctx.fillStyle = bg;
      ctx.fillRect(0, 0, w, h);
      const scale = Math.min(w, h) * 0.85;
      drawFloorGrid(ctx, w, h, scale, pal);
      const mode = modeGetter();
      if (mode === "pose3d") {
        drawPoseRig(ctx, w, h, scale, pal);
      } else {
        drawLowPolyMesh(ctx, w, h, scale, pal);
      }
      ctx.fillStyle = pal.accent;
      ctx.font = "700 11px monospace";
      ctx.fillText(
        mode === "pose3d"
          ? `3D POSE STAGE // YAW ${(yaw * 57.3).toFixed(0)}deg · LMB DRAG ORBIT · WHEEL ZOOM`
          : `3D LOW-POLY MESH // 6,000 TRIS · QUAD TOPOLOGY READY · MODE: ${wireMode.toUpperCase()}`,
        12, 20
      );
    }

    return {
      draw,
      setCameraPreset(preset) {
        if (preset === "front") { yaw = 0; pitch = 0.15; }
        else if (preset === "three_quarter") { yaw = 0.65; pitch = 0.25; }
        else if (preset === "low_hero") { yaw = 0.35; pitch = -0.32; }
        else if (preset === "top") { yaw = 0; pitch = 1.02; }
        draw();
      },
      togglePoseAction() {
        armLift = armLift > 0.6 ? 0.15 : 0.95;
        draw();
      },
      toggleWireMode() {
        wireMode = wireMode === "shaded_wire" ? "wire_only" : "shaded_wire";
        draw();
      }
    };
  }

  window.TelaStage3D = { createInteractiveViewport };
})();
