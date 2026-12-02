"use strict";
const $ = (id) => document.getElementById(id);
const st = { name: null, hash: "", clean: "", view: "edit", tab: "links", saving: null, timer: null, histBody: null, isNew: false };

async function api(path, opts) {
  const r = await fetch(path, opts);
  let data = null;
  try { data = await r.json(); } catch (e) { /* empty body */ }
  if (!r.ok) { const err = new Error((data && data.error) || r.statusText); err.status = r.status; throw err; }
  return data;
}

function esc(s) { return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;"); }
function ago(t) {
  const d = new Date(t), s = (Date.now() - d) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return Math.floor(s / 60) + " min ago";
  if (s < 86400) return Math.floor(s / 3600) + " h ago";
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}
function stamp(t) { return new Date(t).toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit" }); }

/* ---- small, safe markdown ---- */
function inline(s) {
  const codes = [];
  s = s.replace(/`([^`]+)`/g, (_, c) => { codes.push(c); return "\u0000" + (codes.length - 1) + "\u0000"; });
  s = esc(s);
  s = s.replace(/\[\[([^\]|#\n]+?)(?:[|#][^\]\n]*)?\]\]/g, (_, t) => '<a href="#" class="wiki" data-wiki="' + t.trim() + '">' + t.trim() + "</a>");
  s = s.replace(/\[([^\]]+)\]\((https?:\/\/[^\s)]+|mailto:[^\s)]+)\)/g, '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>');
  s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>").replace(/(^|[\s(])\*([^*\n]+)\*/g, "$1<em>$2</em>");
  return s.replace(/\u0000(\d+)\u0000/g, (_, i) => "<code>" + esc(codes[+i]) + "</code>");
}
function md(src) {
  const lines = src.replace(/\r\n?/g, "\n").split("\n");
  const out = []; let list = null, para = [], code = null;
  const flushP = () => { if (para.length) { out.push("<p>" + inline(para.join(" ")) + "</p>"); para = []; } };
  const flushL = () => { if (list) { out.push("</" + list + ">"); list = null; } };
  for (const line of lines) {
    if (code !== null) {
      if (/^```/.test(line)) { out.push("<pre><code>" + esc(code.join("\n")) + "</code></pre>"); code = null; } else code.push(line);
      continue;
    }
    if (/^```/.test(line)) { flushP(); flushL(); code = []; continue; }
    let m;
    if ((m = /^(#{1,3})\s+(.*)$/.exec(line))) { flushP(); flushL(); out.push("<h" + m[1].length + ">" + inline(m[2]) + "</h" + m[1].length + ">"); continue; }
    if (/^(-{3,}|\*{3,})\s*$/.test(line)) { flushP(); flushL(); out.push("<hr>"); continue; }
    if ((m = /^>\s?(.*)$/.exec(line))) { flushP(); flushL(); out.push("<blockquote>" + inline(m[1]) + "</blockquote>"); continue; }
    if ((m = /^\s*([-*]|\d+\.)\s+(.*)$/.exec(line))) {
      flushP(); const kind = /\d/.test(m[1]) ? "ol" : "ul";
      if (list !== kind) { flushL(); out.push("<" + kind + ">"); list = kind; }
      out.push("<li>" + inline(m[2]) + "</li>"); continue;
    }
    if (line.trim() === "") { flushP(); flushL(); continue; }
    flushL(); para.push(line.trim());
  }
  if (code !== null) out.push("<pre><code>" + esc(code.join("\n")) + "</code></pre>");
  flushP(); flushL();
  return out.join("\n");
}

/* ---- status and banner ---- */
function status(text, cls) { const e = $("status"); e.textContent = text; e.className = "status small " + (cls || "muted"); }
function banner(html) { const b = $("banner"); if (!html) { b.hidden = true; b.textContent = ""; return; } b.hidden = false; b.innerHTML = html; }

/* ---- sidebar ---- */
let listCache = [];
async function refreshList() {
  const q = $("q").value.trim();
  let rows;
  if (q) {
    const hits = await api("/api/search?q=" + encodeURIComponent(q));
    rows = hits.map((h) => ({ name: h.name, title: h.title, sub: h.snippet }));
    $("count").textContent = hits.length + " match" + (hits.length === 1 ? "" : "es");
  } else {
    listCache = await api("/api/notes");
    rows = listCache.map((n) => ({ name: n.name, title: n.title, sub: n.name !== n.title ? n.name + " · " + ago(n.mod) : ago(n.mod) }));
    $("count").textContent = rows.length + " note" + (rows.length === 1 ? "" : "s");
  }
  const ul = $("list"); ul.textContent = "";
  if (!rows.length) { const li = document.createElement("li"); li.className = "empty"; li.textContent = q ? "No notes match." : "No notes yet. Make the first one."; ul.appendChild(li); }
  const terms = q.toLowerCase().split(/\s+/).filter(Boolean);
  for (const r of rows) {
    const li = document.createElement("li"); li.dataset.name = r.name;
    if (r.name === st.name) li.className = "on";
    li.innerHTML = '<span class="t">' + esc(r.title) + '</span><span class="s">' + highlight(r.sub, terms) + "</span>";
    li.addEventListener("click", () => go({ note: r.name }));
    ul.appendChild(li);
  }
}
function highlight(text, terms) {
  let s = esc(text);
  for (const t of terms) { if (t.length > 0) s = s.replace(new RegExp("(" + t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + ")", "ig"), "<mark>$1</mark>"); }
  return s;
}

/* ---- opening and saving ---- */
async function openNote(name) {
  await flush();
  banner(null);
  try {
    const n = await api("/api/note?name=" + encodeURIComponent(name));
    st.name = name; st.hash = n.hash; st.clean = n.body; st.isNew = false;
    $("editor").value = n.body;
  } catch (e) { status(e.message, "bad"); return; }
  $("editor").disabled = false;
  $("title").textContent = name;
  status("Saved", "ok");
  setView(st.view);
  loadSide();
  refreshList();
}
async function createNote(name) {
  name = name.trim().replace(/\.md$/i, "");
  if (!name) return;
  await flush();
  try {
    const hash = await api("/api/note?name=" + encodeURIComponent(name), { method: "PUT", body: JSON.stringify({ body: "# " + name.split("/").pop() + "\n\n", base: "" }) });
    st.name = name; st.hash = hash.hash; st.clean = "# " + name.split("/").pop() + "\n\n";
    $("editor").value = st.clean; $("editor").disabled = false; $("title").textContent = name;
    banner(null); setView("edit"); $("editor").focus(); $("editor").setSelectionRange(st.clean.length, st.clean.length);
    status("Saved", "ok"); refreshList(); loadSide();
  } catch (e) {
    if (e.status === 409) { await openNote(name); return; }
    status(e.message, "bad");
  }
}
function dirty() { return st.name && !$("editor").disabled && $("editor").value !== st.clean; }
function scheduleSave() {
  if (!dirty()) { status("Saved", "ok"); return; }
  status("Unsaved…");
  clearTimeout(st.timer);
  st.timer = setTimeout(save, 700);
}
async function flush() { clearTimeout(st.timer); if (dirty()) await save(); }
async function save() {
  clearTimeout(st.timer);
  if (st.saving) { await st.saving; }
  if (!dirty()) return;
  const body = $("editor").value, name = st.name;
  st.saving = (async () => {
    try {
      const r = await api("/api/note?name=" + encodeURIComponent(name), { method: "PUT", body: JSON.stringify({ body, base: st.hash }) });
      if (st.name === name) { st.hash = r.hash; st.clean = body; status($("editor").value === body ? "Saved " + new Date().toLocaleTimeString() : "Unsaved…", $("editor").value === body ? "ok" : ""); }
      refreshList(); loadSide();
    } catch (e) {
      if (e.status === 409) conflict(name, body); else status("Not saved: " + e.message, "bad");
    }
  })();
  await st.saving; st.saving = null;
}
function conflict(name, mine) {
  status("Not saved: file changed on disk", "bad");
  banner('This note was changed outside inkwell. Your text is safe in the editor. <button id="c-copy">Keep both</button> <button id="c-mine">Overwrite with mine</button> <button id="c-disk">Load the disk version</button>');
  $("c-copy").onclick = async () => {
    const copy = name + " (conflict copy " + new Date().toISOString().slice(0, 16).replace("T", " ").replace(":", "-") + ")";
    await api("/api/note?name=" + encodeURIComponent(copy), { method: "PUT", body: JSON.stringify({ body: mine, base: "" }) });
    st.clean = mine; await openNote(name);
  };
  $("c-mine").onclick = async () => {
    const disk = await api("/api/note?name=" + encodeURIComponent(name));
    st.hash = disk.hash; banner(null); await save();
  };
  $("c-disk").onclick = async () => {
    const copy = name + " (unsaved copy " + Date.now() + ")";
    await api("/api/note?name=" + encodeURIComponent(copy), { method: "PUT", body: JSON.stringify({ body: mine, base: "" }) });
    st.clean = mine; await openNote(name);
  };
}

/* ---- view toggle ---- */
function setView(v) {
  st.view = v;
  const prev = v === "preview";
  $("editor").hidden = prev; $("preview").hidden = !prev;
  $("toggle").textContent = prev ? "Edit" : "Preview";
  if (prev) renderPreview();
}
async function renderPreview() {
  const p = $("preview"); p.innerHTML = md($("editor").value);
  for (const a of p.querySelectorAll("a.wiki")) {
    a.href = "#note=" + encodeURIComponent(a.dataset.wiki);
    try { const r = await api("/api/resolve?target=" + encodeURIComponent(a.dataset.wiki)); if (!r.name) a.classList.add("missing"); else a.dataset.target = r.name; } catch (e) { /* ignore */ }
  }
}
$("preview").addEventListener("click", async (e) => {
  const a = e.target.closest("a.wiki"); if (!a) return;
  e.preventDefault();
  const target = a.dataset.target || a.dataset.wiki;
  if (a.classList.contains("missing")) await createNote(a.dataset.wiki); else go({ note: target });
});

/* ---- side panel ---- */
function setTab(t) {
  st.tab = t;
  $("tab-links").className = "tab" + (t === "links" ? " on" : ""); $("tab-hist").className = "tab" + (t === "hist" ? " on" : "");
  $("panel-links").hidden = t !== "links"; $("panel-hist").hidden = t !== "hist";
}
async function loadSide() {
  const ul = $("links"), hl = $("hist");
  ul.textContent = ""; hl.textContent = "";
  if (!st.name) return;
  const [links, hist] = await Promise.all([api("/api/backlinks?name=" + encodeURIComponent(st.name)), api("/api/history?name=" + encodeURIComponent(st.name))]);
  if (!links.length) ul.innerHTML = '<li class="empty">No note links here yet. Write [[' + esc(st.name) + "]] in another note.</li>";
  for (const n of links) {
    const li = document.createElement("li"); li.innerHTML = '<span class="t">' + esc(n.title) + '</span><span class="s">' + esc(n.name) + "</span>";
    li.addEventListener("click", () => go({ note: n.name })); ul.appendChild(li);
  }
  if (!hist.length) hl.innerHTML = '<li class="empty">No older versions yet. Every save keeps the one before it.</li>';
  for (const v of hist) {
    const li = document.createElement("li"); li.innerHTML = '<span class="t">' + esc(stamp(v.time)) + '</span><span class="s">' + v.size + " bytes</span>";
    li.addEventListener("click", () => showVersion(v)); hl.appendChild(li);
  }
  $("tab-hist").textContent = "History (" + hist.length + ")";
  $("tab-links").textContent = "Backlinks (" + links.length + ")";
}
async function showVersion(v) {
  const r = await api("/api/version?name=" + encodeURIComponent(st.name) + "&id=" + encodeURIComponent(v.id));
  st.histBody = r.body;
  $("histview").hidden = false; $("histwhen").textContent = "Version from " + stamp(v.time);
  $("histtext").textContent = r.body;
}
$("restore").addEventListener("click", async () => {
  if (st.histBody === null) return;
  $("editor").value = st.histBody; $("histview").hidden = true;
  await save(); setView(st.view);
  status("Restored. The version you replaced is in History.", "ok");
});

/* ---- wiring ---- */
$("editor").addEventListener("input", scheduleSave);
$("toggle").addEventListener("click", () => go({ view: st.view === "edit" ? "preview" : "edit" }));
$("tab-links").addEventListener("click", () => setTab("links"));
$("tab-hist").addEventListener("click", () => setTab("hist"));
$("del").addEventListener("click", async () => {
  if (!st.name || !confirm('Move "' + st.name + '" to .inkwell/trash? The file is kept, not erased.')) return;
  await flush();
  try { await api("/api/note?name=" + encodeURIComponent(st.name), { method: "DELETE" }); } catch (e) { status(e.message, "bad"); return; }
  st.name = null; $("editor").value = ""; $("editor").disabled = true; $("title").textContent = "No note open"; status("Moved to .inkwell/trash");
  $("links").textContent = ""; $("hist").textContent = ""; refreshList();
});
$("new").addEventListener("click", () => { $("newform").hidden = false; $("new").hidden = true; $("newname").focus(); });
$("newform").addEventListener("submit", (e) => { e.preventDefault(); const v = $("newname").value; $("newname").value = ""; $("newform").hidden = true; $("new").hidden = false; createNote(v); });
$("newname").addEventListener("keydown", (e) => { if (e.key === "Escape") { $("newform").hidden = true; $("new").hidden = false; } });
let qt = null;
$("q").addEventListener("input", () => { clearTimeout(qt); qt = setTimeout(refreshList, 80); });
document.addEventListener("keydown", (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") { e.preventDefault(); $("q").focus(); $("q").select(); }
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") { e.preventDefault(); save(); }
});
window.addEventListener("beforeunload", (e) => { if (dirty()) { e.preventDefault(); e.returnValue = ""; } });
window.addEventListener("pagehide", () => {
  if (dirty()) fetch("/api/note?name=" + encodeURIComponent(st.name), { method: "PUT", keepalive: true, body: JSON.stringify({ body: $("editor").value, base: st.hash }) });
});
window.addEventListener("focus", () => { refreshList(); if (st.name) loadSide(); });

/* ---- address bar state: #note=name&view=preview&tab=hist&q=text ---- */
function readHash() { const p = new URLSearchParams(location.hash.slice(1)); return { note: p.get("note"), view: p.get("view"), tab: p.get("tab"), q: p.get("q"), ver: p.get("ver") }; }
function go(patch) {
  const cur = readHash(); const next = Object.assign({}, cur, patch);
  const p = new URLSearchParams();
  for (const k of ["note", "view", "tab", "q"]) if (next[k]) p.set(k, next[k]);
  const h = "#" + p.toString();
  if (h === location.hash) apply(); else location.hash = h;
}
async function apply() {
  const h = readHash();
  if (h.q !== null && h.q !== $("q").value) { $("q").value = h.q; }
  if (h.tab) setTab(h.tab);
  if (h.view) { st.view = h.view; }
  if (h.note && h.note !== st.name) await openNote(h.note); else { setView(st.view); await refreshList(); }
  if (h.ver !== null && h.ver !== undefined) { const vs = await api("/api/history?name=" + encodeURIComponent(st.name)); const i = +h.ver; if (vs[i]) showVersion(vs[i]); }
}
window.addEventListener("hashchange", apply);
(async () => { setTab("links"); await refreshList(); await apply(); if (!st.name && listCache.length && !location.hash) go({ note: listCache[0].name }); })();
