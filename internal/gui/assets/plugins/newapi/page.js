// The newapi plugin's code: run after app.js, whose helpers it shares
// (el, t, api, svg, segs, input, tick, openModal, openRowMenu,
// openProtoMenu, copy, status, show). magpie is signed in to one New API
// site at a time. Until it is, the gate covers the whole window and
// nothing behind it can be reached (naGate). Signed in, three pages lead
// the sidebar: Overview, the account at a glance, Token management, the
// account's API tokens, each of which can be made a provider (a channel)
// of its own, and Usage logs, each request the site counted. Every call goes through /api/newapi, so the page never holds
// the sign-in; a token's key is asked for only when the user copies it or
// makes it a provider.

const NA_FORMATS = [
  ["chat", "OpenAI Chat Completions", "/v1/chat/completions"],
  ["responses", "OpenAI Responses", "/v1/responses"],
  ["anthropic", "Anthropic Messages", "/v1/messages"],
  ["gemini", "Google Gemini", "/v1beta/models/…:generateContent"],
];
// the state both pages share: the site signed in to, the main sites the
// gate offers, the page shown, and what was last read
const na = { site: null, presets: [], page: "site", days: 7, overview: null, tokens: null, providers: {}, keyword: "", pageNo: 1, loading: false, error: "", seq: 0,
  // Usage logs: the page read, its filters (as the site's own page has
  // them) and the page of rows
  logs: null, logPage: 1, lq: { range: "today", type: 0, token_name: "", model_name: "", group: "", request_id: "" } };

const naCall = (action, body) => api("newapi/" + action, { site: na.site?.id, ...body });

window.naOpen = async (page) => {
  na.page = page;
  if (!na.site) await naLoadSite();
  naDraw();
  naLoad();
};

async function naLoadSite() {
  try {
    const r = await api("newapi");
    na.presets = r.presets || [];
    na.site = (r.sites || []).find((s) => s.signedIn) || null;
  } catch (e) { statusErr(e); }
}

// naLoad reads what the page shown needs; the overview (with the site's
// currency) is read for both pages
async function naLoad(quiet) {
  if (!na.site) { naDraw(); return; }
  const seq = ++na.seq, page = na.page;
  na.error = "";
  if (!quiet) { na.loading = true; naDraw(); }
  try {
    if (page === "site" || !na.overview) na.overview = await naCall("overview", { days: na.days });
    if (page === "logs") na.logs = await naCall("logs", { log: naLogQuery() });
    if (page === "tokens") {
      const r = await naCall("tokens", { page: na.pageNo, size: 50, keyword: na.keyword });
      na.tokens = r.page;
      na.providers = r.providers || {};
    }
  } catch (e) {
    if (seq !== na.seq) return;
    na.error = e.message;
    // a sign-in the site refuses: the gate, again
    if (/sign in again/i.test(e.message)) { await naCheckGate(); return; }
  }
  if (seq !== na.seq) return;
  na.loading = false;
  naDraw();
}

window.naDraw = naDraw;
function naDraw() {
  for (const [whoId, bodyId, page] of [["#naWho", "#naOverview", "site"], ["#naWhoTokens", "#naTokens", "tokens"], ["#naWhoLogs", "#naLogs", "logs"]]) {
    const who = $(whoId), body = $(bodyId);
    if (!who || !body) continue;
    const view = who.closest(".view");
    naDrawWho(who);
    // the refresh turns while the page reads, as the Usage page's does
    const reload = view.querySelector(".na-reload");
    reload.onclick = () => naLoad();
    reload.classList.toggle("busy", na.loading && na.page === page);
    if (page === "site") {
      // the period, the Usage page's segs, drawn again only when the words change
      const days = $("#naDays"), sig = locale + na.days;
      if (days.dataset.sig !== sig) {
        const box = segs([["7", t("7 days")], ["14", t("14 days")], ["30", t("30 days")]], String(na.days), (v) => { na.days = +v; box.dataset.sig = locale + v; naLoad(); });
        box.id = "naDays";
        box.dataset.sig = sig;
        days.replaceWith(box);
      }
      $("#naDays").hidden = !na.site;
    } else if (page === "logs") {
      naDrawLogHead();
    } else {
      const q = $("#naQ");
      q.value = na.keyword;
      q.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") { na.keyword = q.value; na.pageNo = 1; naLoad(); } };
      q.onsearch = () => { if (!q.value && na.keyword) { na.keyword = ""; na.pageNo = 1; naLoad(); } };
      $("#naNew").onclick = () => naTokenEditor(null);
    }
    body.replaceChildren();
    if (!na.site) continue;
    if (na.error) body.append(el("p", "na-error", na.error));
    if (page === "site") naDrawOverview(body);
    else if (page === "logs") naDrawLogs(body);
    else naDrawTokens(body);
  }
}

// naDrawWho: the site signed in to and its account in a card, Open site
// and Sign out on its right
function naDrawWho(box) {
  box.replaceChildren();
  box.hidden = !na.site;
  const s = na.site;
  if (!s) return;
  const row = el("div", "row na-who");
  const words = el("div", "who");
  words.append(el("div", "name", s.name), el("div", "sub", [s.username && t("Signed in as {user}", { user: s.username }), s.url].filter(Boolean).join(" · ")));
  const open = el("button", "na-btn", t("Open site"));
  open.type = "button";
  open.prepend(svg("M6 3H3.5A1.5 1.5 0 0 0 2 4.5v8A1.5 1.5 0 0 0 3.5 14h8a1.5 1.5 0 0 0 1.5-1.5V10M9 2h5v5M14 2 8 8", 12, 1.5));
  open.onclick = () => api("open", { url: s.url }).catch(statusErr);
  const out = el("button", "na-btn danger", t("Sign out"));
  out.type = "button";
  out.prepend(svg("M6 14H3.5A1.5 1.5 0 0 1 2 12.5v-9A1.5 1.5 0 0 1 3.5 2H6M10.5 11.5 14 8l-3.5-3.5M14 8H6", 12, 1.5));
  out.onclick = () => naSignOut();
  row.append(naLogo(s), words, open, out);
  box.append(row);
}

// naLogo: the site's own logo (its settings' Logo, else the /logo.png every
// New API serves), else its name's first letter
function naLogo(s) {
  const box = el("span", "na-logo");
  const letter = () => box.replaceChildren(document.createTextNode((s?.name || "?").slice(0, 1).toUpperCase()));
  const srcs = [s?.logo, s?.url && s.url + "/logo.png"].filter((u) => u && /^(https?:|data:image\/)/i.test(u));
  if (!srcs.length) { letter(); return box; }
  const img = el("img");
  img.alt = "";
  img.referrerPolicy = "no-referrer";
  img.onerror = () => { srcs.shift(); if (srcs.length) img.src = srcs[0]; else letter(); };
  img.src = srcs[0];
  box.append(img);
  return box;
}

// --- the money a site counts in quota --------------------------------

function naMoney(quota, st) {
  st = st || {};
  const per = st.quota_per_unit || 500000;
  const type = st.quota_display_type || (st.display_in_currency === false ? "TOKENS" : "USD");
  if (type === "TOKENS") return naNum(quota);
  let v = quota / per, sym = "$";
  if (type === "CNY") { v *= st.usd_exchange_rate || 7.3; sym = "¥"; }
  else if (type === "CUSTOM") { v *= st.custom_currency_exchange_rate || 1; sym = st.custom_currency_symbol || "¤"; }
  return sym + v.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: Math.abs(v) < 1 && v ? 4 : 2 });
}

function naNum(n) {
  n = n || 0;
  if (Math.abs(n) >= 1e9) return (n / 1e9).toFixed(2).replace(/\.?0+$/, "") + "B";
  if (Math.abs(n) >= 1e6) return (n / 1e6).toFixed(2).replace(/\.?0+$/, "") + "M";
  if (Math.abs(n) >= 1e4) return (n / 1e3).toFixed(1).replace(/\.0$/, "") + "K";
  return n.toLocaleString();
}

// --- Overview ----------------------------------------------------------

function naKPI(value, label, small) {
  const k = el("div", "kpi");
  k.append(el("b", "", value), el("span", "", label));
  if (small) k.append(el("small", "", small));
  return k;
}

// naSkeleton: the tiles and rows the Usage page shows while it reads
function naSkeleton(body, tiles, rows) {
  if (tiles) {
    const stats = el("section", "stats na-stats");
    for (let i = 0; i < tiles; i++) {
      const tile = el("div", "kpi loading-kpi");
      tile.append(el("span", "skeleton sk-number"), el("span", "skeleton sk-label"));
      stats.append(tile);
    }
    body.append(stats);
  }
  const list = el("div", "list");
  for (let i = 0; i < rows; i++) {
    const r = el("div", "row sess-sk");
    r.append(el("span", "skeleton sk-title"), el("span", "skeleton sk-line short"));
    list.append(r);
  }
  body.append(list);
}

function naDrawOverview(body) {
  const o = na.overview;
  if (o) { o.days = o.days || []; o.models = o.models || []; }
  if (!o) { if (na.loading) naSkeleton(body, 8, 4); return; }
  const st = o.status, u = o.user;
  const stats = el("section", "stats na-stats");
  stats.append(
    naKPI(naMoney(u.quota, st), t("Balance")),
    naKPI(naMoney(u.used_quota, st), t("Used in all")),
    naKPI(naNum(u.request_count), t("Requests")),
    naKPI(String(o.tokens), t("Tokens made")),
    naKPI(naMoney(o.today.quota, st), t("Spent today")),
    naKPI(naNum(o.today.rpm), t("Requests a minute")),
    naKPI(naNum(o.today.tpm), t("Tokens a minute")),
    naKPI(naMoney(o.days.reduce((a, d) => a + d.quota, 0), st), t("Spent in {n} days", { n: na.days }), t("{n} requests", { n: naNum(o.days.reduce((a, d) => a + d.count, 0)) })),
  );
  body.append(stats);

  // the days, as bars of what was spent, drawn as the Usage page's
  const chart = el("section", "chart na-chart");
  const peak = Math.max(1, ...o.days.map((d) => d.quota));
  const bars = el("div", "bars"), labels = el("div", "labels");
  const every = o.days.length <= 8 ? 1 : Math.ceil(o.days.length / 6);
  const dayOf = (d) => new Date(d.day + "T00:00").toLocaleDateString(intlLang(), { month: "short", day: "numeric" });
  o.days.forEach((d, i) => {
    const b = el("div", "bar");
    const fill = el("i");
    fill.style.height = (100 * d.quota / peak).toFixed(1) + "%";
    b.append(fill);
    b.title = `${dayOf(d)} · ${naMoney(d.quota, st)} · ${t("{n} requests", { n: naNum(d.count) })}`;
    bars.append(b);
    labels.append(el("span", "", i % every === 0 || i === o.days.length - 1 ? dayOf(d) : ""));
  });
  const ch = el("div", "row-head na-rh");
  ch.append(el("span", "label", t("Spent each day")));
  chart.append(el("div", "peak", naMoney(peak, st)), bars, labels);
  body.append(ch, chart);

  const mh = el("div", "row-head na-rh");
  mh.append(el("span", "label", t("Models")));
  body.append(mh);
  const list = el("div", "list na-models");
  if (!o.models.length) list.append(el("div", "row na-none", t("No use in these days")));
  const top = Math.max(1, ...o.models.map((m) => m.quota));
  for (const m of o.models.slice(0, 12)) {
    const r = el("div", "row");
    const w = el("div", "who");
    w.append(el("div", "name", m.model || "—"), el("div", "sub", t("{n} requests", { n: naNum(m.count) }) + " · " + naNum(m.tokens) + " tokens"));
    const meter = el("span", "na-meter");
    const f = el("i");
    f.style.width = Math.round((m.quota / top) * 100) + "%";
    meter.append(f);
    r.append(w, meter, el("span", "na-amt", naMoney(m.quota, st)));
    list.append(r);
  }
  body.append(list);
  if (o.errors) body.append(el("p", "na-note", t("Some figures couldn't be read: {why}", { why: Object.values(o.errors).join("; ") })));
}

// --- Usage logs ----------------------------------------------------------

// The account's usage log, as the site's own Usage logs page shows it
// (web/default features/usage-logs): each request's time and type, token
// and group, model, stream and speed, tokens in and out, cost, first
// token and duration, and its details; filtered by time, type, token,
// model, group and request ID, with what the filters spent and the last
// minute's pace above.

// the log's types, as the site numbers them (model/log.go)
const NA_LOG_TYPES = [[0, "All types"], [1, "Top-up"], [2, "Consumption"], [3, "Management"], [4, "System event"], [5, "Error"], [6, "Refund"], [7, "Invite reward"], [8, "Activity reward"], [9, "Sign-in"]];
// a row with tokens and a cost (use, error, refund), and one timed
const NA_LOG_SPENT = [0, 2, 5, 6], NA_LOG_TIMED = [2, 5];

// naLogQuery: the filters as the site reads them; the time range ends an
// hour from now, as the site's own page's does, so a row just written
// isn't missed for a clock a little ahead
function naLogQuery() {
  const q = na.lq, now = Math.floor(Date.now() / 1000);
  let start;
  if (q.range === "today") { const d = new Date(); d.setHours(0, 0, 0, 0); start = Math.floor(d / 1000); }
  else start = now - (+q.range) * 86400;
  return { page: na.logPage, size: 50, type: q.type, start, end: now + 3600, token_name: q.token_name, model_name: q.model_name, group: q.group, request_id: q.request_id };
}

function naDrawLogHead() {
  const range = $("#naLogRange"), sig = locale + na.lq.range;
  if (range.dataset.sig !== sig) {
    const box = segs([["today", t("Today")], ["7", t("7 days")], ["14", t("14 days")], ["30", t("30 days")]], na.lq.range, (v) => { na.lq.range = v; box.dataset.sig = locale + v; na.logPage = 1; naLoad(); });
    box.id = "naLogRange";
    box.dataset.sig = sig;
    range.replaceWith(box);
  }
  $("#naLogRange").hidden = !na.site;
  const type = $("#naLogType");
  type.textContent = t(NA_LOG_TYPES.find(([v]) => v === na.lq.type)?.[1] || "All types");
  type.onclick = () => openProtoMenu(type, NA_LOG_TYPES.map(([v, name]) => ({ v, name: t(name), note: "" })), na.lq.type, (v) => { na.lq.type = v; na.logPage = 1; naLoad(); }, "Log type");
  // the text filters: Enter reads, clearing one reads again
  for (const [id, key] of [["#naLogToken", "token_name"], ["#naLogModel", "model_name"], ["#naLogGroup", "group"], ["#naLogReq", "request_id"]]) {
    const f = $(id);
    if (document.activeElement !== f) f.value = na.lq[key];
    f.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") { na.lq[key] = f.value.trim(); na.logPage = 1; naLoad(); } };
    f.onsearch = () => { if (!f.value && na.lq[key]) { na.lq[key] = ""; na.logPage = 1; naLoad(); } };
  }
}

// naLogOther: a row's details, which the site sends as a JSON string
function naLogOther(l) {
  try { return JSON.parse(l.other || "{}") || {}; } catch { return {}; }
}

// naLogMoney: a row's cost as the site's page writes it, to 6 places
// under one and 4 above, with no trailing zeros
function naLogMoney(quota, st) {
  st = st || {};
  const per = st.quota_per_unit || 500000;
  const type = st.quota_display_type || (st.display_in_currency === false ? "TOKENS" : "USD");
  if (type === "TOKENS") return (quota || 0).toLocaleString();
  let v = (quota || 0) / per, sym = "$";
  if (type === "CNY") { v *= st.usd_exchange_rate || 7.3; sym = "¥"; }
  else if (type === "CUSTOM") { v *= st.custom_currency_exchange_rate || 1; sym = (st.custom_currency_symbol || "¤") + " "; }
  return sym + v.toLocaleString(undefined, { minimumFractionDigits: 0, maximumFractionDigits: Math.abs(v) >= 1 ? 4 : 6 });
}

// naSecs: a span the site's way, 2.4s or 1m 5s
function naSecs(s) {
  if (s < 60) return (Math.round(s * 10) / 10) + "s";
  return Math.floor(s / 60) + "m " + Math.round(s % 60) + "s";
}

const naLogTime = (sec) => {
  const d = new Date(sec * 1000), p = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
};

// the group's rate the row was charged at, when not 1: the user's own
// rate in the group, else the group's
function naLogRatio(o) {
  const r = o.user_group_ratio !== undefined && o.user_group_ratio !== -1 ? o.user_group_ratio : o.group_ratio;
  return r !== undefined && r !== 1 ? r + "x" : "";
}

function naDrawLogs(body) {
  const p = na.logs;
  if (!p) { if (na.loading) naSkeleton(body, 4, 6); return; }
  const st = na.overview?.status;
  const stats = el("section", "stats na-stats");
  stats.append(
    naKPI(naLogMoney(p.stat.quota, st), t("Spent in this time")),
    naKPI(naLogMoney(p.stat.refund_quota, st), t("Refunded")),
    naKPI(naNum(p.stat.rpm), "RPM", t("Requests a minute")),
    naKPI(naNum(p.stat.tpm), "TPM", t("Tokens a minute")),
  );
  body.append(stats);
  if (p.statError) body.append(el("p", "na-note", t("Some figures couldn't be read: {why}", { why: p.statError })));
  const wrap = el("div", "na-logs-wrap");
  const table = el("table", "na-logs");
  const head = el("tr");
  for (const h of ["Time", "Token", "Model", "Stream", "Tokens", "Cost", "Timing", "Details"]) head.append(el("th", "", t(h)));
  table.append(el("thead"));
  table.tHead.append(head);
  const tb = el("tbody");
  if (!p.items.length) {
    const r = el("tr"), c = el("td", "na-none", t("No logs in this time"));
    c.colSpan = 8;
    r.append(c);
    tb.append(r);
  }
  for (const l of p.items) tb.append(naLogRow(l, st));
  table.append(tb);
  wrap.append(table);
  body.append(wrap);
  const pages = Math.max(1, Math.ceil(Math.min(p.total, 10000) / (p.page_size || 50)));
  const nav = el("div", "na-pages");
  if (pages > 1) {
    const prev = el("button", "text", "‹");
    prev.disabled = na.logPage <= 1;
    prev.onclick = () => { na.logPage--; naLoad(); };
    const next = el("button", "text", "›");
    next.disabled = na.logPage >= pages;
    next.onclick = () => { na.logPage++; naLoad(); };
    nav.append(prev, el("span", "", `${na.logPage} / ${pages}`), next);
  }
  nav.append(el("span", "", t("{n} rows", { n: p.total >= 10000 ? "10000+" : naNum(p.total) })));
  body.append(nav);
}

function naLogRow(l, st) {
  const o = naLogOther(l), r = el("tr");
  r.onclick = () => naLogDetails(l, st);
  const spent = NA_LOG_SPENT.includes(l.type), timed = NA_LOG_TIMED.includes(l.type);
  const typeName = NA_LOG_TYPES.find(([v]) => v === l.type)?.[1] || "Unknown";
  const cell = (...kids) => { const c = el("td"); c.append(...kids.filter(Boolean)); r.append(c); return c; };
  const line = (cls, text) => el("div", cls, text);

  cell(line("na-mono", naLogTime(l.created_at)), el("span", "na-pill t" + l.type, t(typeName)));
  if (!spent) {
    // a top-up, a sign-in…: the site's own words for it, across the row
    const c = el("td", "na-content", l.content || "—");
    c.colSpan = 7;
    r.append(c);
    return r;
  }
  const grp = l.group || o.group || "";
  cell(line("na-strong", l.token_name || "—"), grp && line("na-dim", [grp, naLogRatio(o)].filter(Boolean).join(" · ")));
  cell(line("na-strong", l.model_name || "—"));
  if (timed) {
    const tps = l.use_time > 0 ? Math.round(l.completion_tokens / l.use_time) : 0;
    const bad = o.stream_status && o.stream_status.status && o.stream_status.status !== "ok";
    cell(el("span", "na-pill" + (bad ? " bad" : ""), t(o.is_task ? "Async" : l.is_stream ? "Stream" : "Non-stream")), tps ? line("na-dim", tps + " t/s") : null);
  } else cell(line("na-dim", "—"));
  const write = (o.cache_creation_tokens_5m || 0) + (o.cache_creation_tokens_1h || 0) || o.cache_creation_tokens || 0;
  if (l.prompt_tokens || l.completion_tokens) {
    cell(line("na-mono", `${(l.prompt_tokens || 0).toLocaleString()} / ${(l.completion_tokens || 0).toLocaleString()}`),
      o.cache_tokens || write ? line("na-dim", [o.cache_tokens ? t("Cache read {n}", { n: o.cache_tokens.toLocaleString() }) : "", write ? t("written {n}", { n: write.toLocaleString() }) : ""].filter(Boolean).join(" · ")) : null);
  } else cell(line("na-dim", "—"));
  cell(o.billing_source === "subscription" ? el("span", "na-pill s1", t("Paid by subscription")) : line("na-mono", naLogMoney(l.quota, st)));
  if (timed) {
    const c = cell();
    if (l.is_stream) c.append(naTimed(t("First token"), o.frt > 0 ? o.frt / 1000 : 0, naFirstColor(o.frt / 1000)));
    c.append(naTimed(t("Duration"), l.use_time, naUseColor(l)));
  } else cell(line("na-dim", "—"));
  cell(line("na-detail", naLogSummary(l, o)));
  return r;
}

function naTimed(label, secs, color) {
  const d = el("div", "na-timed");
  d.append(el("span", "na-dim", label + " "), el("span", "na-mono " + (secs ? color : "na-dim"), secs ? naSecs(secs) : "N/A"));
  return d;
}
// the site's colours: the first token under 5s is good, under 10s slow
const naFirstColor = (s) => (s < 5 ? "ok" : s < 10 ? "warn" : "bad");
// a short reply is judged by its time, a long one by its speed
function naUseColor(l) {
  if ((l.completion_tokens || 0) < 100) return l.use_time < 10 ? "ok" : l.use_time < 30 ? "warn" : "bad";
  const tps = l.use_time > 0 ? l.completion_tokens / l.use_time : Infinity;
  return tps >= 30 ? "ok" : tps >= 15 ? "warn" : "bad";
}

// naLogSummary: how the row was charged, in a line
function naLogSummary(l, o) {
  if (l.type === 6) return t("Async task refund");
  if (l.type !== 2) return l.content || "—";
  if (o.model_price > 0) return t("Per call · {price}", { price: "$" + o.model_price });
  if (o.model_ratio !== undefined) {
    const inp = o.model_ratio * 2, out = inp * (o.completion_ratio ?? 1);
    return t("Input ${in} · output ${out} per 1M tokens", { in: +inp.toFixed(6), out: +out.toFixed(6) });
  }
  return l.content || "—";
}

// naLogDetails: everything the site says of a row, in a sheet
function naLogDetails(l, st) {
  const o = naLogOther(l);
  const ed = el("div", "editor na-editor na-log-sheet");
  const head = el("div", "ehead");
  head.append(el("b", "", t("Log details")));
  ed.append(head);
  const typeName = NA_LOG_TYPES.find(([v]) => v === l.type)?.[1] || "Unknown";
  const write = (o.cache_creation_tokens_5m || 0) + (o.cache_creation_tokens_1h || 0) || o.cache_creation_tokens || 0;
  const rows = [
    ["Time", naLogTime(l.created_at)],
    ["Log type", t(typeName)],
    ["Request ID", l.request_id, true],
    ["Upstream request ID", l.upstream_request_id, true],
    ["Token", l.token_name],
    ["Group name", [l.group || o.group, naLogRatio(o)].filter(Boolean).join(" · ")],
    ["Model", l.model_name],
    ["Request path", o.request_path],
    ["Reasoning effort", o.reasoning_effort],
    ["Stream", NA_LOG_TIMED.includes(l.type) ? t(o.is_task ? "Async" : l.is_stream ? "Stream" : "Non-stream") : ""],
    ["First token", o.frt > 0 ? naSecs(o.frt / 1000) : ""],
    ["Duration", NA_LOG_TIMED.includes(l.type) ? naSecs(l.use_time || 0) : ""],
    ["Input tokens", l.prompt_tokens ? l.prompt_tokens.toLocaleString() : ""],
    ["Output tokens", l.completion_tokens ? l.completion_tokens.toLocaleString() : ""],
    ["Cache read tokens", o.cache_tokens ? o.cache_tokens.toLocaleString() : ""],
    ["Cache write tokens", write ? write.toLocaleString() : ""],
    ["Billing", NA_LOG_SPENT.includes(l.type) ? naLogSummary(l, o) : ""],
    ["Model ratio", o.model_ratio !== undefined ? String(o.model_ratio) : ""],
    ["Completion ratio", o.completion_ratio !== undefined ? String(o.completion_ratio) : ""],
    ["Cache ratio", o.cache_ratio !== undefined && o.cache_tokens ? String(o.cache_ratio) : ""],
    ["Cost", NA_LOG_SPENT.includes(l.type) ? (o.billing_source === "subscription" ? t("Paid by subscription") : naLogMoney(l.quota, st)) : ""],
    ["IP", l.ip],
    ["Content", l.content],
  ];
  const grid = el("div", "na-log-grid");
  for (const [label, value, copyable] of rows) {
    if (value === undefined || value === null || value === "") continue;
    const v = el("div", "na-log-v", value);
    if (copyable) {
      const b = el("button", "copy");
      b.title = t("Copy");
      b.append(svg(COPY_ICON, 12, 1.5));
      b.onclick = (e) => { e.stopPropagation(); copy(value, t(label), b); };
      v.append(b);
    }
    grid.append(el("div", "na-log-k", t(label)), v);
  }
  if (o.is_system_prompt_overwritten) grid.append(el("div", "na-log-k", ""), el("div", "na-log-v na-warn", t("The site overwrote the system prompt")));
  ed.append(grid);
  const bar = el("div", "bar");
  const done = el("button", "text primary", t("Done"));
  done.onclick = (e) => { e.stopPropagation(); closeModal(); };
  bar.append(el("span", "grow"), done);
  ed.append(bar);
  openModal(ed);
  done.focus();
}

// --- Tokens ------------------------------------------------------------

const NA_STATUS = { 1: "On", 2: "Off", 3: "Past its end date", 4: "Used up" };

function naDrawTokens(body) {
  body.append(el("p", "na-lead-line", t("Each token can be its own channel: set it as a provider in the protocols it serves, and magpie routes to it like any other provider.")));
  const p = na.tokens;
  if (!p) { if (na.loading) naSkeleton(body, 0, 5); return; }
  const st = na.overview?.status;
  const list = el("div", "list na-tokens");
  if (!p.items.length) list.append(el("div", "row na-none", na.keyword ? t("No token matches") : t("No tokens yet")));
  for (const tk of p.items) list.append(naTokenRow(tk, st));
  body.append(list);
  const pages = Math.max(1, Math.ceil(p.total / (p.page_size || 50)));
  if (pages > 1) {
    const nav = el("div", "na-pages");
    const prev = el("button", "text", "‹");
    prev.disabled = na.pageNo <= 1;
    prev.onclick = () => { na.pageNo--; naLoad(); };
    const next = el("button", "text", "›");
    next.disabled = na.pageNo >= pages;
    next.onclick = () => { na.pageNo++; naLoad(); };
    nav.append(prev, el("span", "", `${na.pageNo} / ${pages}`), next);
    body.append(nav);
  }
}

function naTokenRow(tk, st) {
  const r = el("div", "row na-token" + (tk.status !== 1 ? " off" : ""));
  const w = el("div", "who");
  const name = el("div", "name");
  name.append(el("span", "", tk.name || "#" + tk.id), el("span", "na-pill s" + tk.status, t(NA_STATUS[tk.status] || "Unknown")));
  const linked = na.providers[String(tk.id)] || [];
  if (linked.length) {
    const pv = el("span", "na-pill prov", t("Channel: {ids}", { ids: linked.join(", ") }));
    name.append(pv);
  }
  const bits = [
    tk.key,
    tk.unlimited_quota ? t("No limit") : t("{left} remaining", { left: naMoney(tk.remain_quota, st) }),
    t("{used} spent", { used: naMoney(tk.used_quota, st) }),
    tk.group ? t("in group {group}", { group: tk.group }) : "",
    tk.expired_time > 0 ? t("ends {date}", { date: new Date(tk.expired_time * 1000).toLocaleDateString() }) : "",
  ].filter(Boolean);
  w.append(name, el("div", "sub", bits.join(" · ")));
  const copyB = el("button", "copy");
  copyB.title = t("Copy key");
  copyB.append(svg(COPY_ICON, 12, 1.5));
  copyB.onclick = async (e) => {
    e.stopPropagation();
    try { const r = await naCall("token-key", { id: tk.id }); copy(r.key, t("Key"), copyB); } catch (err) { statusErr(err); }
  };
  const prov = el("button", "text na-prov" + (linked.length ? "" : " primary"), t(linked.length ? "Set as another channel" : "Set as channel"));
  prov.onclick = () => naProviderSheet(tk);
  const more = el("button", "icon na-more");
  more.setAttribute("aria-label", t("More"));
  more.append(svg(DOTS, 14, 2.2));
  more.onclick = (e) => {
    e.stopPropagation();
    openRowMenu(more, [
      { icon: "M3 13h3l7-7-3-3-7 7z", name: "Edit…", run: () => naTokenEditor(tk) },
      tk.status === 1 || tk.status === 2
        ? { icon: tk.status === 1 ? CROSS : CHECK, name: tk.status === 1 ? "Turn off" : "Turn on", run: () => naTokenStatus(tk, tk.status === 1 ? 2 : 1) }
        : null,
      { sep: true, icon: CROSS, name: "Delete…", run: () => naTokenDelete(tk) },
    ].filter(Boolean));
  };
  r.append(w, copyB, prov, more);
  return r;
}

async function naTokenStatus(tk, status) {
  try {
    await naCall("token-status", { id: tk.id, status });
    status === 1 ? saidOk(t("{name} turned on", { name: tk.name })) : saidOk(t("{name} turned off", { name: tk.name }));
    naLoad(true);
  } catch (e) { statusErr(e); }
}

function naTokenDelete(tk) {
  const ed = el("div", "editor forget-ask");
  const head = el("div", "ehead");
  head.append(el("b", "", t("Delete {name}?", { name: tk.name })));
  ed.append(head, el("p", "lib-confirm", t("The site deletes the token, and every app using its key stops working. A provider made of it stays in magpie, its key refused.")));
  const bar = el("div", "bar");
  const go = el("button", "text primary danger-fill", t("Delete"));
  go.onclick = async (e) => {
    e.stopPropagation();
    go.disabled = true;
    try { await naCall("token-delete", { id: tk.id }); closeConfirmAsk(); saidOk(t("{name} deleted", { name: tk.name })); naLoad(true); }
    catch (err) { go.disabled = false; statusErr(err); }
  };
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = cancelAsk;
  bar.append(el("span", "grow"), cancel, go);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  cancel.focus();
}

// naRow puts a labelled control in an editor's grid
function naRow(ed, label, control, hint) {
  const l = el("label", "", t(label));
  const box = el("div", "na-field");
  box.append(control);
  if (hint) box.append(el("div", "hint", hint));
  ed.append(l, box);
  return box;
}

function naBar(ed, okName, run) {
  const err = el("div", "editor-error na-err");
  err.hidden = true;
  const bar = el("div", "bar");
  const go = el("button", "text primary", t(okName));
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = (e) => { e.stopPropagation(); closeModal(); };
  go.onclick = async (e) => {
    e.stopPropagation();
    go.disabled = true;
    go.classList.add("busy");
    err.hidden = true;
    try { await run(); }
    catch (x) { err.textContent = x.message; err.hidden = false; }
    finally { go.disabled = false; go.classList.remove("busy"); }
  };
  bar.append(el("span", "grow"), cancel, go);
  ed.append(err, bar);
  ed.addEventListener("keydown", (e) => { if (e.key === "Enter" && e.target.tagName === "INPUT" && e.target.type !== "checkbox") go.click(); });
  return go;
}

// naTokenEditor makes a token (tk null) or changes one
async function naTokenEditor(tk) {
  const ed = el("div", "editor na-editor");
  const head = el("div", "ehead");
  head.append(el("b", "", tk ? t("Edit token {name}", { name: tk.name }) : t("New token")));
  ed.append(head);
  const st = na.overview?.status || {};
  const per = st.quota_per_unit || 500000;
  const name = input(tk?.name || "", t("Such as Claude Code"));
  naRow(ed, "Name", name);
  // the group: picked among the account's
  let group = tk?.group || "";
  const gb = el("button", "sess-pick na-group", group || t("Default"));
  gb.type = "button";
  gb.onclick = async () => {
    try {
      const groups = await naCall("groups");
      openProtoMenu(gb, [{ v: "", name: t("Default"), note: "" }, ...groups.map((g) => ({ v: g.name, name: g.name, literalName: true, note: [g.desc, g.ratio !== undefined && g.ratio !== "" ? "×" + g.ratio : ""].filter(Boolean).join(" · ") }))], group, (v) => { group = v; gb.textContent = v || t("Default"); }, "Group");
    } catch (e) { statusErr(e); }
  };
  naRow(ed, "Token group", gb, t("Which of the site's groups the token's requests use: each has its own models and price"));
  // the limit: none, or an amount in the site's currency, the Usage
  // page's segs with the field beside them
  const cur = naMoney(0, st).replace(/[\d.,\s]/g, "") || "$";
  let limited = !!tk && !tk.unlimited_quota;
  const amount = input(limited ? String(+(tk.remain_quota / per).toFixed(4)) : "", "10", "number");
  amount.className = "words na-amount";
  amount.min = "0";
  const amountBox = el("span", "na-unit");
  amountBox.append(el("i", "", st.quota_display_type === "TOKENS" ? "" : cur), amount);
  const qbox = el("div", "na-inline");
  qbox.append(segs([["none", t("No limit")], ["set", t("Set a spending limit")]], limited ? "set" : "none", (v) => { limited = v === "set"; amountBox.hidden = !limited; if (limited) amount.focus(); }), amountBox);
  amountBox.hidden = !limited;
  naRow(ed, "Limit", qbox, t("What the token may spend before the site refuses it"));

  // the end: never, a few days from now, or a number of days typed, the
  // date it comes to said under it
  const DAY = 86400;
  const left = tk && tk.expired_time > 0 ? Math.max(1, Math.ceil((tk.expired_time - Date.now() / 1000) / DAY)) : 0;
  let ends = !tk || tk.expired_time <= 0 ? "never" : [1, 7, 30, 90].includes(left) ? String(left) : "custom";
  const daysIn = input(ends === "custom" ? String(left) : "", "60", "number");
  daysIn.className = "words na-amount";
  daysIn.min = "1";
  const daysBox = el("span", "na-unit after");
  daysBox.append(daysIn, el("i", "", t("days long")));
  const endNote = el("div", "hint");
  const endsAt = () => {
    const n = ends === "never" ? 0 : ends === "custom" ? parseInt(daysIn.value, 10) : +ends;
    return n > 0 ? Math.floor(Date.now() / 1000) + n * DAY : -1;
  };
  const sayEnd = () => {
    const at = endsAt();
    endNote.textContent = at > 0 ? t("Ends {date}", { date: new Date(at * 1000).toLocaleString(intlLang(), { year: "numeric", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }) }) : t("It never ends");
  };
  daysIn.oninput = sayEnd;
  const ebox = el("div", "na-inline");
  ebox.append(segs([["never", t("Never ends")], ["1", t("1 day")], ["7", t("7 days")], ["30", t("30 days")], ["90", t("90 days")], ["custom", t("Custom")]], ends, (v) => { ends = v; daysBox.hidden = v !== "custom"; if (v === "custom") daysIn.focus(); sayEnd(); }), daysBox);
  daysBox.hidden = ends !== "custom";
  const endField = naRow(ed, "Expires on", ebox);
  endField.append(endNote);
  sayEnd();
  const models = input(tk?.model_limits_enabled ? tk.model_limits : "", t("Every model of its group"));
  naRow(ed, "Models", models, t("Only these models, by comma; empty, every model of its group"));
  const ips = input(tk?.allow_ips || "", t("Any address"));
  naRow(ed, "IP addresses", ips, t("Only requests from these, one per line or by comma"));
  naBar(ed, tk ? "Save" : "Create", async () => {
    const unlimited = !limited;
    const lim = parseFloat(amount.value);
    if (!unlimited && !(lim >= 0)) throw new Error(t("Enter the limit, or pick No limit"));
    if (ends === "custom" && !(parseInt(daysIn.value, 10) > 0)) throw new Error(t("Enter how many days the token lasts"));
    const input_ = {
      id: tk?.id || 0,
      name: name.value.trim(),
      group,
      unlimited_quota: unlimited,
      remain_quota: unlimited ? 0 : Math.round(st.quota_display_type === "TOKENS" ? lim : lim * per),
      expired_time: endsAt(),
      model_limits_enabled: !!models.value.trim(),
      model_limits: models.value.split(/[,，\s]+/).filter(Boolean).join(","),
      allow_ips: ips.value.trim(),
      cross_group_retry: !!tk?.cross_group_retry,
    };
    const made = await naCall(tk ? "token-update" : "token-create", { input: input_ });
    closeModal();
    saidOk(tk ? t("{name} saved", { name: input_.name }) : t("{name} created", { name: input_.name }));
    await naLoad(true);
    if (!tk && made?.id) naProviderSheet(made, true);
  });
  openModal(ed);
  name.focus();
}

// naProviderSheet makes a token a provider, in the protocols picked
function naProviderSheet(tk, fresh) {
  const s = na.site;
  const ed = el("div", "editor na-editor");
  const head = el("div", "ehead");
  head.append(el("b", "", t("Set {name} as a channel", { name: tk.name })));
  ed.append(head);
  if (fresh) ed.append(el("p", "na-lead", t("{name} is created. Set it as a channel now, or later from its row.", { name: tk.name })));
  const name = input(`${s.name} · ${tk.name}`, "");
  naRow(ed, "Name", name);
  const boxes = el("div", "na-formats");
  const picks = NA_FORMATS.map(([v, label, path], i) => {
    const [l, c] = tick(label, i === 0);
    l.append(el("span", "na-path", s.url + path));
    boxes.append(l);
    return [v, c];
  });
  naRow(ed, "API formats", boxes, t("The APIs magpie asks the site in with this key. Pick each the site serves for the models you want: Claude models in Anthropic Messages, Gemini in Google Gemini."));
  naBar(ed, "Set as channel", async () => {
    const formats = picks.filter(([, c]) => c.checked).map(([v]) => v);
    if (!formats.length) throw new Error(t("Pick at least one protocol"));
    const r = await naCall("provider", { id: tk.id, name: name.value.trim(), formats });
    closeModal();
    saidOk(r.models ? t("{name} is a channel now, with {n} models", { name: name.value.trim(), n: r.models }) : t("{name} is a channel now", { name: name.value.trim() }));
    window.loadProviders?.();
    naLoad(true);
  });
  openModal(ed);
}

// --- the name --------------------------------------------------------

// Every word the window says goes through t(), which says the product's
// name (i18n.js brand); a line the status shows straight from magpie's
// side (a Go error) and the browser tab's title are said the same way.
{
  const said = status;
  status = (msg, ...rest) => said(brand(msg), ...rest);
  const titled = Object.getOwnPropertyDescriptor(Document.prototype, "title");
  if (titled?.set) Object.defineProperty(document, "title", { configurable: true, get: () => titled.get.call(document), set: (v) => titled.set.call(document, brand(v)) });
  document.title = document.title;
}

// --- signing in --------------------------------------------------------

// The gate: while no site is signed in, it covers the whole window and
// everything behind it is inert, so neither a click, a shortcut nor the
// focus reaches the window. It signs in one of two ways, never with a
// password: approved on the site in the browser (the site sends the
// browser back to magpie with a code, traded for an access token), or a
// system access token pasted. The site is picked among the main sites, or
// typed; signing in to another site replaces the one before.
let naGateBox = null, naGateWait = null, naGateInert = [];

// the window is hidden until the first check says whether a site is
// signed in, so it never shows before the gate
document.documentElement.classList.add("na-checking");

async function naBoot() {
  await naLoadSite();
  document.documentElement.classList.remove("na-checking");
  if (!na.site) naGate();
}

// naCheckGate brings the gate back once the site is signed out
async function naCheckGate() {
  await naLoadSite();
  if (!na.site) { na.overview = na.tokens = null; naDraw(); naGate(); }
}

// keys and focus stay in the gate while it is up
function naGateKeys(e) {
  if (!naGateBox || naGateBox.contains(e.target)) return;
  e.stopPropagation();
  e.preventDefault();
}
function naGateFocus(e) {
  if (naGateBox && !naGateBox.contains(e.target)) naGateBox.querySelector("input:not([disabled]), button:not([disabled])")?.focus();
}

// naGateLogo: the window's logo (index.html's #bird), size px
function naGateLogo(size) {
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  s.setAttribute("viewBox", "0 0 44 44");
  s.setAttribute("width", size);
  s.setAttribute("height", size);
  s.setAttribute("aria-hidden", "true");
  s.innerHTML = '<use href="#bird"/>';
  return s;
}

// NA_FEATURES: what the product does, on the gate's right half: an icon
// (16-unit strokes) and two lines of words each
const NA_FEATURES = [
  ["M3 4.5h10v7H3zM5.5 14h5M8 11.5V14", "Every agent's model in one place", "Claude Code, Codex, Gemini CLI and more pick from the same models, switched in one click"],
  ["M9.5 2.5 5 9h4l-1 4.5L13 7H9l.5-4.5z", "Each token a channel, in one step", "Make any of your site's API tokens a provider in the protocols it serves"],
  ["M2.5 8h4l2.5-4h4.5M6.5 8l2.5 4h4.5M11.5 2.5l2 1.5-2 1.5M11.5 10.5l2 1.5-2 1.5", "Routing that never stalls", "Each request goes where it should, and on to the next when one fails"],
  ["M8 1.8 13 3.6v4.1c0 3-2.1 5.4-5 6.5-2.9-1.1-5-3.5-5-6.5V3.6Z", "Your secrets stay yours", "Keys, passwords and personal data are masked before a request leaves your computer"],
];

// naGateArt: the gate's right half, a picture of the product: its mark,
// what it is, a terminal at work, and what it does
function naGateArt() {
  const art = el("div", "na-gate-art");
  art.setAttribute("aria-hidden", "true");
  const glow = el("div", "na-art-glow");
  const head = el("div", "na-art-head");
  const logo = el("span", "na-art-logo");
  logo.append(naGateLogo(30));
  head.append(logo, el("b", "", brand("magpie")));
  const title = el("h2", "na-art-title", t("One place for every agent's models"));
  const lead = el("p", "na-art-lead", t("Sign in once, and your site's balance, usage and tokens are here, ready for every agent on this computer."));
  // a terminal at work: the prompt the logo draws
  const term = el("div", "na-art-term");
  const bar = el("div", "na-art-bar");
  bar.append(el("i"), el("i"), el("i"));
  const lines = el("div", "na-art-lines");
  for (const [cls, text] of [["cmd", "claude"], ["ok", "✓ claude-sonnet · " + t("routed for you")], ["ok", "✓ " + t("your secrets masked")], ["dim", "> _"]]) lines.append(el("span", cls, text));
  term.append(bar, lines);
  const feats = el("div", "na-art-feats");
  for (const [icon, name, sub] of NA_FEATURES) {
    const f = el("div", "na-art-feat");
    const ic = el("span", "na-art-ic");
    ic.append(svg(icon, 15, 1.5));
    const words = el("div", "");
    words.append(el("b", "", t(name)), el("span", "", t(sub)));
    f.append(ic, words);
    feats.append(f);
  }
  art.append(glow, head, title, lead, term, feats);
  return art;
}

function naGate() {
  if (naGateBox) return;
  closeModal?.();
  const box = el("div", "na-gate");
  box.setAttribute("role", "dialog");
  box.setAttribute("aria-modal", "true");
  // two halves in one frame: signing in on the left, the product on the right
  const frame = el("div", "na-gate-frame");
  const card = el("div", "na-gate-card");
  frame.append(card, naGateArt());
  box.append(frame);
  const mark = el("div", "na-gate-mark");
  mark.append(naGateLogo(26), el("b", "", brand("magpie")));
  const intro = el("div", "na-gate-brand");
  intro.append(el("b", "", t("Sign in to your site")), el("p", "", t("Use magpie with your account on a New API site: its balance and usage, its API tokens, each a provider in one step.")));
  card.append(mark, intro);

  // the site: one of the main sites, or typed
  const lab = el("label", "na-gate-label", t("Site address"));
  const url = input("", "https://relay.example");
  url.className = "na-gate-url";
  url.id = "naGateUrl";
  lab.htmlFor = url.id;
  card.append(lab, url);
  if (na.presets.length) {
    const chips = el("div", "na-gate-chips");
    const mark = () => chips.querySelectorAll(".na-chip").forEach((c) => c.classList.toggle("on", c.title === url.value.trim()));
    for (const p of na.presets) {
      const c = el("button", "na-chip", p.name);
      c.type = "button";
      c.title = p.url;
      c.onclick = () => { url.value = p.url; mark(); };
      chips.append(c);
    }
    url.value = na.presets[0].url;
    url.addEventListener("input", mark);
    card.append(chips);
    mark();
  }
  try { url.value = localStorage.getItem("magpie.siteURL") || url.value; } catch { /* no storage */ }
  // a bare address (relay.example, localhost:3000) is written out as the
  // site answers on once the field is left: its scheme found, a path,
  // spaces and full-width punctuation taken off (newapi.ResolveURL)
  let asked = "";
  url.addEventListener("change", async () => {
    const typed = url.value.trim();
    if (!typed || typed === asked) return;
    asked = typed;
    try {
      const r = await api("newapi/probe", { url: typed });
      if (url.value.trim() === typed && r?.url) { url.value = asked = r.url; url.dispatchEvent(new Event("input")); }
    } catch { /* said when signing in */ }
  });

  let how = "authorize";
  const panes = el("div", "na-gate-panes");
  const tabs = segs([["authorize", t("Authorize on the site")], ["token", t("System access token")]], how, (v) => { how = v; draw(); });
  tabs.classList.add("na-gate-tabs");
  card.append(tabs, panes);

  // by the site's authorization
  const auth = el("div", "na-gate-pane");
  const go = el("button", "text primary na-gate-go", t("Authorize on the site"));
  const waiting = el("div", "na-gate-waiting");
  waiting.hidden = true;
  const waitLine = el("span", "", "");
  const reopen = el("button", "text", t("Open the page again"));
  const stop = el("button", "text", t("Cancel"));
  waiting.append(el("span", "na-spin"), waitLine, el("span", "grow"), reopen, stop);
  auth.append(el("p", "na-gate-note", t("magpie opens the site in your browser. Sign in there if you aren't, approve magpie, and you are in. Your password stays with the site.")), go, waiting);

  // by a system access token
  const tok = el("div", "na-gate-pane");
  const tokIn = input("", "nap_…", "password");
  tokIn.className = "na-gate-url";
  const tokGo = el("button", "text primary na-gate-go", t("Sign in"));
  tok.append(tokIn, el("p", "na-gate-note", t("Create one on the site under Profile › Access tokens, with the API keys (view, edit, reveal full keys), profile and usage permissions.")), tokGo);
  panes.append(auth, tok);

  const err = el("p", "na-gate-err");
  err.hidden = true;
  card.append(err);
  const fail = (m) => { err.textContent = t(m); err.hidden = !m; };

  const draw = () => {
    auth.hidden = how !== "authorize";
    tok.hidden = how !== "token";
    fail("");
  };
  const busy = (b, on) => { b.disabled = on; b.classList.toggle("busy", on); };
  const signedIn = async (site) => {
    try { localStorage.setItem("magpie.siteURL", site.url); } catch { /* no storage */ }
    naGateClose();
    na.site = site;
    na.overview = na.tokens = null;
    saidOk(t("Signed in to {site}", { site: site.name }));
    await show("site");
  };

  let started = null;
  const stopWait = () => {
    clearTimeout(naGateWait);
    naGateWait = null;
    if (started) api("newapi/authorize-cancel", { token: started.id }).catch(() => {});
    started = null;
    waiting.hidden = true;
    go.hidden = false;
    url.disabled = false;
  };
  const poll = async () => {
    if (!started) return;
    let a;
    try { a = await api("newapi/authorize-status", { token: started.id }); }
    catch (e) { stopWait(); fail(e.message); return; }
    if (a.state === "waiting") { naGateWait = setTimeout(poll, 1000); return; }
    started = null;
    waiting.hidden = true;
    go.hidden = false;
    url.disabled = false;
    if (a.state === "done" && a.site) signedIn(a.site);
    else if (a.state !== "canceled") fail(a.error || "The sign-in didn't finish");
  };
  go.onclick = async () => {
    fail("");
    if (!url.value.trim()) { fail("Enter the site's address"); url.focus(); return; }
    busy(go, true);
    try {
      started = await api("newapi/authorize", { url: url.value.trim() });
      api("open", { url: started.url }).catch(() => {});
      waitLine.textContent = t("Waiting for you to approve magpie in the browser…");
      waiting.hidden = false;
      go.hidden = true;
      url.disabled = true;
      naGateWait = setTimeout(poll, 1000);
    } catch (e) { fail(e.message); }
    finally { busy(go, false); }
  };
  reopen.onclick = () => started && api("open", { url: started.url }).catch(statusErr);
  stop.onclick = () => stopWait();
  tokGo.onclick = async () => {
    fail("");
    if (!url.value.trim()) { fail("Enter the site's address"); url.focus(); return; }
    if (!tokIn.value.trim()) { fail("Paste the access token"); tokIn.focus(); return; }
    busy(tokGo, true);
    try { const r = await api("newapi/token-login", { url: url.value.trim(), token: tokIn.value }); await signedIn(r.site); }
    catch (e) { fail(e.message); }
    finally { busy(tokGo, false); }
  };
  url.addEventListener("keydown", (e) => { if (e.key === "Enter") (how === "token" ? tokGo : go).click(); });
  tokIn.addEventListener("keydown", (e) => { if (e.key === "Enter") tokGo.click(); });
  box.stopWait = stopWait;
  draw();
  // everything else in the page can't be reached while the gate is up
  naGateInert = [...document.body.children].filter((n) => !n.inert && n.tagName !== "SCRIPT");
  for (const n of naGateInert) n.inert = true;
  document.body.append(box);
  naGateBox = box;
  document.addEventListener("keydown", naGateKeys, true);
  document.addEventListener("focusin", naGateFocus, true);
  url.focus();
}

function naGateClose() {
  if (!naGateBox) return;
  naGateBox.stopWait?.();
  naGateBox.remove();
  naGateBox = null;
  for (const n of naGateInert) n.inert = false;
  naGateInert = [];
  document.removeEventListener("keydown", naGateKeys, true);
  document.removeEventListener("focusin", naGateFocus, true);
}

async function naSignOut() {
  const s = na.site;
  if (!s) return;
  try { await api("newapi/logout", { site: s.id }); saidOk(t("Signed out of {site}", { site: s.name })); }
  catch (e) { statusErr(e); }
  await naCheckGate();
}

// a window with no page kept yet opens on the Overview (start.js reopens
// the page kept, run right after this file)
if (mode === "window") {
  try { if (!localStorage.getItem("magpie.lastView") || localStorage.getItem("magpie.lastView") === "sites") localStorage.setItem("magpie.lastView", "site"); } catch { /* no storage: Agents */ }
}
naBoot();
