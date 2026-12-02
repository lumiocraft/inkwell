"use strict";
// Drives the real app in headless Chrome: autosave, an outside edit that causes a
// conflict, then switching notes and deleting while the text is unsaved.
// Usage: INKWELL_BIN=./inkwell node tests/e2e.js   (needs Chrome; CHROME=path to override)
const { spawn } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const assert = require("node:assert");

const BIN = process.env.INKWELL_BIN || "./inkwell";
const CHROME = process.env.CHROME || "google-chrome";
const APP = "http://127.0.0.1:8499", DBG = 9333;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const procs = [];
const dir = fs.mkdtempSync(path.join(os.tmpdir(), "inkwell-e2e-"));
const prof = fs.mkdtempSync(path.join(os.tmpdir(), "inkwell-chrome-"));

async function api(p, opts) { const r = await fetch(APP + p, opts); return { code: r.status, json: await r.json() }; }
async function until(fn, what, ms = 8000) {
  const end = Date.now() + ms;
  for (;;) { try { const v = await fn(); if (v) return v; } catch (e) { /* retry */ } if (Date.now() > end) throw new Error("timed out waiting for " + what); await sleep(100); }
}

async function main() {
  procs.push(spawn(BIN, ["-dir", dir, "-addr", "127.0.0.1:8499"], { stdio: "inherit" }));
  await until(() => fetch(APP + "/api/notes").then((r) => r.ok), "server");
  for (const n of ["a", "b"]) await api("/api/note?name=" + n, { method: "PUT", body: JSON.stringify({ body: "# " + n + "\n\nstart\n", base: "" }) });

  procs.push(spawn(CHROME, ["--headless=new", "--no-sandbox", "--disable-gpu", "--remote-debugging-port=" + DBG, "--user-data-dir=" + prof, "about:blank"], { stdio: ["ignore", "ignore", "pipe"] }));
  let chromeErr = "";
  procs[procs.length - 1].stderr.on("data", (d) => { chromeErr += d; });
  procs[procs.length - 1].on("error", (e) => { chromeErr += String(e); });
  let target;
  try {
    target = await until(async () => (await (await fetch("http://127.0.0.1:" + DBG + "/json/list")).json()).find((t) => t.type === "page"), "chrome", 30000);
  } catch (e) { console.error("chrome stderr:\n" + chromeErr.slice(-2000)); throw e; }
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((r, j) => { ws.onopen = r; ws.onerror = j; });
  let id = 0; const pending = new Map();
  ws.onmessage = (m) => { const d = JSON.parse(m.data); if (d.id && pending.has(d.id)) { pending.get(d.id)(d); pending.delete(d.id); } };
  const send = (method, params = {}) => new Promise((r) => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });
  const ev = async (expr) => { const r = await send("Runtime.evaluate", { expression: expr, awaitPromise: true, returnByValue: true }); if (r.result.exceptionDetails) throw new Error(JSON.stringify(r.result.exceptionDetails)); return r.result.result.value; };
  const waitFor = (expr, what) => until(() => ev(expr), what);

  await send("Page.navigate", { url: APP + "/#note=a&view=edit" });
  await waitFor("document.getElementById('title').textContent==='a' && !document.getElementById('editor').disabled", "note a to open");
  const type = (text) => ev(`(()=>{const e=document.getElementById('editor');e.value=${JSON.stringify(text)};e.dispatchEvent(new Event('input'));return true})()`);

  // 1. autosave
  await type("# a\n\nautosaved text\n");
  await until(() => fs.readFileSync(path.join(dir, "a.md"), "utf8") === "# a\n\nautosaved text\n", "autosave to disk");
  console.log("ok  autosave writes the file");

  // 2. outside edit, then type: save must be refused and the text kept
  fs.writeFileSync(path.join(dir, "a.md"), "# a\n\nedited in another program\n");
  await type("# a\n\nMY UNSAVED WORDS\n");
  await waitFor("!document.getElementById('banner').hidden && document.getElementById('banner').textContent.includes('changed outside')", "conflict banner");
  assert.strictEqual(fs.readFileSync(path.join(dir, "a.md"), "utf8"), "# a\n\nedited in another program\n", "disk must not be overwritten");
  console.log("ok  conflict refused, disk untouched, banner shown");

  // 3. click another note: must not replace the editor
  await ev("document.querySelector('#list li[data-name=b]').click()");
  await sleep(700);
  assert.strictEqual(await ev("document.getElementById('editor').value"), "# a\n\nMY UNSAVED WORDS\n", "editor text lost on note switch");
  assert.strictEqual(await ev("document.getElementById('title').textContent"), "a");
  assert.strictEqual(await ev("document.getElementById('banner').hidden"), false, "banner must stay");
  assert.ok((await ev("location.hash")).includes("note=a"), "address bar must stay on the open note");
  console.log("ok  switching notes is refused while text is unsaved");

  // 4. New note and Delete are refused too
  await ev("document.getElementById('new').click()");
  await ev("(()=>{document.getElementById('newname').value='fresh';document.getElementById('newform').requestSubmit();return true})()");
  await sleep(700);
  assert.strictEqual(await ev("document.getElementById('editor').value"), "# a\n\nMY UNSAVED WORDS\n", "editor text lost on New");
  assert.strictEqual((await api("/api/notes")).json.some((n) => n.name === "fresh"), false, "New must not create while dirty");
  await ev("window.confirm=()=>true; document.getElementById('del').click()");
  await sleep(700);
  assert.strictEqual(await ev("document.getElementById('editor').value"), "# a\n\nMY UNSAVED WORDS\n", "editor text lost on Delete");
  assert.strictEqual((await api("/api/note?name=a")).code, 200, "note a must still exist");
  console.log("ok  New and Delete are refused while text is unsaved");

  // 5. Keep both: copy has my text, editor loads the disk version
  await ev("document.getElementById('c-copy').click()");
  await waitFor("document.getElementById('editor').value.includes('edited in another program')", "disk version to load");
  const notes = (await api("/api/notes")).json;
  const copy = notes.find((n) => n.name.startsWith("a (conflict copy "));
  assert.ok(copy, "conflict copy note missing");
  assert.strictEqual((await api("/api/note?name=" + encodeURIComponent(copy.name))).json.body, "# a\n\nMY UNSAVED WORDS\n");
  console.log("ok  keep both saves my text as", JSON.stringify(copy.name));

  // 6. after resolving, switching works again
  await ev("document.querySelector('#list li[data-name=b]').click()");
  await waitFor("document.getElementById('title').textContent==='b'", "switch to b");
  console.log("ok  switching works once the text is safe");
}

main().then(() => cleanup(0), (e) => { console.error("FAIL:", e.message); cleanup(1); });
function cleanup(code) {
  for (const p of procs) try { p.kill(); } catch (e) { /* gone */ }
  setTimeout(() => { fs.rmSync(dir, { recursive: true, force: true }); try { fs.rmSync(prof, { recursive: true, force: true }); } catch (e) { /* busy */ } process.exit(code); }, 300);
}
