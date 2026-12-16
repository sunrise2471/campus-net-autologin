"use strict";
// token 从本页 URL 提取一次（面板 URL 即凭据；不写 localStorage 不外发）。
const TOKEN = new URLSearchParams(location.search).get("token") || "";
const H = { "Authorization": "Bearer " + TOKEN };
// 首跑配置模式（URL setup=1）：隐藏运行期动作/诊断卡与历史账号切换，
// 只留状态标题 + 设置表单——这些端点未接线时点了只会报 501，徒增困惑。
const SETUP = new URLSearchParams(location.search).get("setup") === "1";

// 状态图标用固定形状词汇 + DOM 构建（不用 innerHTML，见 setGlyph）。// 颜色/文案唯一出处 = 回路 /state 快照的 color/label（rule #6，不在此重抄词表）。
// 形状不在契约里，留本地表；空闲色从 CSS 变量取（DESIGN.md 链路：md→:root→JS）。
const IDLE = getComputedStyle(document.documentElement).getPropertyValue("--idle").trim();
const SHAPES = { online:"solid", offline:"ring", portal_down:"ring", rejected:"ring_slash" };

const SVG_NS = "http://www.w3.org/2000/svg";

function svgEl(name, attrs) {
  const el = document.createElementNS(SVG_NS, name);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  return el;
}

function setGlyph(color, state) {
  // currentColor 读 CSS color 属性（不是 fill 属性）——设在 svg 上，子元素 currentColor 才生效。
  document.querySelector(".state-icon").style.color = color || IDLE;
  const g = document.getElementById("glyph");
  g.replaceChildren();
  const shape = SHAPES[state] || "lamp";
  // 盾牌路径（与托盘图标/internal/icondraw 同形，平顶圆角肩收尖底）：
  // 环带用描边（stroke-linejoin: round），与 icondraw 曲线轮廓同工艺。
  const OUTER = "M6.5,4L25.5,4C27.2,4,28,4.8,28,6.5L28,14.5C28,21.2,23.8,26.4,16,30C8.2,26.4,4,21.2,4,14.5L4,6.5C4,4.8,4.8,4,6.5,4Z";
  if (shape === "solid") {
    g.appendChild(svgEl("path", { d: OUTER, fill: "currentColor" }));
    return;
  }
  g.appendChild(svgEl("path", {
    d: OUTER, fill: "none", stroke: "currentColor",
    "stroke-width": 3, "stroke-linejoin": "round",
  }));
  if (shape === "ring_slash") {
    g.appendChild(svgEl("line", {
      x1: 9.2, y1: 22.8, x2: 22.8, y2: 9.2, stroke: "currentColor", "stroke-width": 2.4,
    }));
  } else if (shape === "lamp") {
    g.appendChild(svgEl("circle", { cx: 16, cy: 16, r: 5.2, fill: "currentColor" }));
  }
}

async function refresh() {
  try {
    const r = await fetch("/state", { headers: H });
    if (!r.ok) throw new Error(r.status);
    const s = await r.json();
    // state="" 是首拍前的空档（词表对未知状态回退状态名本身→空串）：
    // 大卡不得显示空白，回落「启动中」。
    const label = s.label || s.state || "启动中";
    document.getElementById("label").textContent = label;
    document.getElementById("detail").textContent = s.detail || "";
    renderReadings(s);
    renderLastAction(s);
    setGlyph(s.color, s.state);
    document.getElementById("v4").textContent = s.v4_src || "未绑定";
    document.getElementById("v6").textContent = s.v6_src || "无 IPv6 源";
    renderChannels(s.channels, s.unauth_sources);
    document.getElementById("route").textContent = s.route || "尚未选路";
    document.getElementById("sess").textContent = s.extra && s.extra.session_dead ? "已判死（重连中）" : "正常";
    document.getElementById("free").textContent = s.extra && s.extra.free_mode ? "已进入（自动检测）" : "未触发";
    // 只有门户明确观察「未在线」时才给补绑动作——其余态显示它等于无意义按钮。
    document.getElementById("rebind-btn").hidden = s.v6_state !== "offline";
    renderFlux(s.flux);
    renderDiagnosis(s);
    document.getElementById("acct-online").textContent = s.online_user || "未知";
    const t = new Date();
    let meta = "更新于 " + t.toLocaleTimeString("zh-CN", { hour12: false });
    // 内核版本（唯一出处 internal/buildinfo）：双端排查版本错配时，
    // 面板「内核 X」要与安卓关于页对得上才算同一版；旧内核无此键，不显示。
    if (s.kernel_version) meta += " · 内核 " + s.kernel_version;
    document.getElementById("meta").textContent = meta;
  } catch (e) {
    // 失败不得留上一次的读数：用户会以为「已判死/在线」是当前状态。
    document.getElementById("label").textContent = "守护无响应";
    document.getElementById("detail").textContent = "回路 API 不可达（" + e.message + "）";
    document.getElementById("readings").textContent = "";
    document.getElementById("last-action").textContent = "";
    for (const id of ["v4", "v6", "channels", "route", "sess", "free",
      "layer-link", "layer-local", "layer-auth", "layer-egress", "layer-service"]) {
      document.getElementById(id).textContent = "—";
    }
    document.getElementById("rebind-btn").hidden = true;
    renderFlux(null);
    renderDiagnosis({});
    setGlyph("", "paused");
  }
}

// 通道（2026-11-20 双通道 M1）：门户按源 IP 记会话，每张物理卡各自一份
// 认证态。逐条显示「哪张卡 + 什么态」——只列 IP 用户认不出是哪张卡。
// 旧内核没有 channels 字段时，回落到 unauth_sources 的旧说法，不留空。
//
// 「Windows 可能误报无 Internet」那句解释保留在这里（2026-11-19 起的那行
// 已并入本行——同一事实两处展示是重复）：双网卡下 Windows 联网指示取最差
// 结果，用户看到黄叹号会以为断网，实际是另一张卡没认证。
function renderChannels(list, fallback) {
  const el = document.getElementById("channels");
  if (!el) return;
  const chans = Array.isArray(list) ? list : [];
  const note = "（Windows 可能误报无 Internet）";
  if (chans.length) {
    const unauth = chans.some(c => c.state === "unauth");
    el.textContent = chans
      .map(c => (c.iface || "") + " " + (c.ip || "") + "（" + (c.label || c.state || "未知") + "）")
      .join("、") + (unauth ? note : "");
    return;
  }
  const ips = Array.isArray(fallback) ? fallback.filter(x => typeof x === "string" && x) : [];
  el.textContent = ips.length ? ips.join("、") + "（已连接未认证" + note + "）" : "—";
}

// 双读数（2026-11-18）：认证（物理栈）+ 用户路径（系统栈）+ 原因一句话。
// 字段缺失（旧内核）时整行留空，不编造。
function renderReadings(s) {
  const el = document.getElementById("readings");
  if (!el) return;
  const auth = { online: "认证在线", offline: "认证离线", unknown: "认证未知" }[s.auth_state] || "";
  const path = { ok: "用户路径通", broken: "用户路径不通", unknown: "用户路径未知" }[s.user_path] || "";
  const parts = [];
  if (auth) parts.push(auth);
  if (path) parts.push(path);
  if (s.reason_label) parts.push(s.reason_label);
  el.textContent = parts.join("｜");
}

// 五层诊断（2026-12-16 双核心）：链路/本机/认证/出口/服务，每层状态 + 证据 + 下一步。
// 状态词取契约值映射，不自造；无 diagnosis 数据（旧内核）时整卡留空，不编造。
const LAYER_LABEL = { link: "链路", local: "本机", auth: "认证", egress: "出口", service: "服务" };
const LAYER_STATUS = { ok: "正常", abnormal: "异常", unknown: "未知", "n/a": "不适用" };
function renderDiagnosis(s) {
  const dg = s.diagnosis;
  const ids = ["link", "local", "auth", "egress", "service"];
  if (!dg || !Array.isArray(dg.layers)) {
    // 旧内核/未接线：如实标未知，不留「—」让人以为渲染坏了。
    for (const id of ids) {
      const el = document.getElementById("layer-" + id);
      if (el) el.textContent = "未知";
    }
    return;
  }
  for (const l of dg.layers) {
    const el = document.getElementById("layer-" + l.id);
    if (!el) continue;
    const parts = [LAYER_STATUS[l.status] || "未知"];
    if (l.evidence) parts.push(l.evidence);
    if (l.action) parts.push("→ " + l.action);
    el.textContent = parts.join("｜");
  }
}

// 守护动作时间线（2026-11-21 决议 C）：最近一次守护动作「N 分钟前·自动登录」。
// 断网排查时用户第一眼知道守护动没动过，不用翻日志反推；没有动作过整行留空。
// N<1 分钟显示「刚刚」；时刻缺失（旧内核）只显示动作名，不编造时间。
function renderLastAction(s) {
  const el = document.getElementById("last-action");
  if (!el) return;
  if (!s.last_action) { el.textContent = ""; return; }
  const at = s.last_action_at ? new Date(s.last_action_at) : null;
  if (!at || isNaN(at)) { el.textContent = s.last_action; return; }
  const mins = Math.floor((Date.now() - at.getTime()) / 60000);
  el.textContent = (mins < 1 ? "刚刚" : mins + " 分钟前") + "·" + s.last_action;
}

// 今日流量：从 /state 的 flux 快照常驻渲染（内核 10 分钟低频轮询，不额外
// 打门户）。算不出百分比时如实留空——原文照列，绝不编造数字。
function renderFlux(f) {
  const used = document.getElementById("flux-used");
  const quota = document.getElementById("flux-quota");
  const percent = document.getElementById("flux-percent");
  const bar = document.getElementById("flux-bar");
  const track = document.getElementById("flux-track");
  const unknown = () => {
    track.removeAttribute("aria-valuenow");
    track.setAttribute("aria-valuetext", "未知");
  };
  if (!f) {
    used.textContent = "未查询";
    quota.textContent = "";
    percent.textContent = "—";
    bar.style.width = "0";
    bar.removeAttribute("data-level");
    unknown();
    return;
  }
  used.textContent = f.used || "已用未知";
  quota.textContent = f.quota ? "/ " + f.quota : "";
  // 旧内核的 percent 可能被 omitempty 省掉；0 是有效值，不能当未知。
  if (f.has_percent && Number.isFinite(f.percent)) {
    const pct = Math.max(0, Math.min(100, Math.round(f.percent)));
    percent.textContent = pct + "%";
    bar.style.width = pct + "%";
    track.setAttribute("aria-valuenow", String(pct));
    track.removeAttribute("aria-valuetext");
  } else {
    percent.textContent = "—";
    bar.style.width = "0";
    unknown();
  }
  if (f.level === "warn" || f.level === "critical") {
    bar.setAttribute("data-level", f.level);
  } else {
    bar.removeAttribute("data-level");
  }
}

document.getElementById("login").addEventListener("click", async (ev) => {
  const b = ev.currentTarget;
  b.disabled = true;
  b.textContent = "检测中…";
  try {
    const r = await fetch("/login", { method: "POST", headers: H });
    if (!r.ok) {
      const msg = await r.text();
      document.getElementById("detail").textContent = "手动重连：" + msg;
    }
  } finally {
    b.disabled = false;
    b.textContent = "立即检测重连";
    refresh();
  }
});

// 查流量：手动触发（POST userflux 按源 IP 认会话，频繁轮询既撞限频又刷日志）。
// 失败把门户原因写进行内——「错误」键与 fetch 失败都显示原文，不造假数据。
document.getElementById("flux-btn").addEventListener("click", async (ev) => {
  const b = ev.currentTarget;
  const el = document.getElementById("flux");
  b.disabled = true;
  b.textContent = "查询中…";
  el.textContent = "查询中…";
  try {
    const r = await fetch("/flux", { headers: H });
    // body 只读一次：先取全文再解析 JSON。旧写法 r.json() 消费 body 后，
    // 错误分支再 r.text() 会抛 body stream already read，把真实错误盖掉
    // （真机实证 2026-11-19）。
    const raw = await r.text();
    let data = null;
    try { data = JSON.parse(raw) } catch {}
    if (r.ok && data) {
      // 键名是校事实（参考校：当天流量/日流量额；他校可能：已用流量/剩余流量）。
      // 常见键按优先级展示；全都没有就展示其它字段——绝不把「用户名称」当流量。
      const preferred = ["当天流量", "日流量额", "已用流量", "剩余流量"];
      const parts = preferred.filter((k) => data[k]).map((k) => k + " " + data[k]);
      const others = Object.entries(data)
        .filter(([k, v]) => v && k !== "用户名称" && !preferred.includes(k));
      el.textContent = parts.length ? parts.join(" / ")
        : others.length ? others.map(([k, v]) => k + " " + v).join("，")
        : "已查询（门户未返回流量字段）";
      el.title = "查询于 " + new Date().toLocaleTimeString("zh-CN", { hour12: false }) + "\n" +
        Object.entries(data).map(([k, v]) => k + "：" + v).join("\n");
    } else {
      el.textContent = "查询失败：" + (data && data["错误"] ? data["错误"] : (raw || r.status));
      el.title = "";
    }
  } catch (e) {
    el.textContent = "查询失败：" + e.message;
    el.title = "";
  } finally {
    b.disabled = false;
    b.textContent = "查流量明细";
  }
});

// v6 补绑：仅在 v6_state=offline（门户观察未登记）时可用。成功后 v6 观察有
// 60s 节流，提示用户稍后自动刷新，不假报「已在线」。
document.getElementById("rebind-btn").addEventListener("click", async (ev) => {
  const b = ev.currentTarget;
  b.disabled = true;
  b.textContent = "补绑中…";
  try {
    const r = await fetch("/rebindv6", { method: "POST", headers: H });
    const msg = await r.text();
    document.getElementById("v6").textContent = r.ok
      ? "已提交补绑（观察有 60s 节流，稍后自动刷新）"
      : "补绑失败：" + msg;
  } catch (e) {
    document.getElementById("v6").textContent = "补绑失败：" + e.message;
  } finally {
    b.disabled = false;
    b.textContent = "补绑";
    refresh();
  }
});

// 可视化日志：hidden 卡按需展开（托盘「查看日志」带 logs=1 直达）。
// 只拉尾部 200 行；空文件显示提示而不是空白框。
async function loadLogs() {
  const card = document.getElementById("log-card");
  const view = document.getElementById("log-view");
  card.hidden = false;
  try {
    const r = await fetch("/logs", { headers: H });
    if (!r.ok) {
      view.textContent = "日志读取失败：" + (await r.text());
      return;
    }
    const lines = await r.json();
    view.textContent = lines && lines.length ? lines.join("\n") : "暂无日志（状态变化时自动记录）";
    view.scrollTop = view.scrollHeight; // 新的在最后，默认看最新
  } catch (e) {
    view.textContent = "日志读取失败：" + e.message;
  }
}

document.getElementById("log-btn").addEventListener("click", () => loadLogs());
document.getElementById("log-refresh").addEventListener("click", () => loadLogs());

// URL 带 logs=1（托盘「查看日志」入口）：页面加载即展开并滚动到日志。
if (new URLSearchParams(location.search).get("logs") === "1") {
  loadLogs().then(() => document.getElementById("log-card").scrollIntoView({ block: "end" }));
}

// URL 带 flux=1（托盘「查流量」入口）：页面加载即自动查询一次。
if (new URLSearchParams(location.search).get("flux") === "1") {
  document.getElementById("flux-btn").click();
}
