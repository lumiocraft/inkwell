"use strict";
/* Pure helpers: no DOM, so Node can test them (tests/lib.test.js). */
function esc(s) { return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;"); }

/* Wrap every match of any term in <mark>. One pass over the raw text, so a term
   can never match inside markup or entities produced for an earlier term. */
function highlight(text, terms) {
  const ts = terms.filter((t) => t.length > 0).sort((a, b) => b.length - a.length);
  if (!ts.length) return esc(text);
  const re = new RegExp("(" + ts.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|") + ")", "ig");
  return text.split(re).map((part, i) => (i % 2 ? "<mark>" + esc(part) + "</mark>" : esc(part))).join("");
}

function inline(s) {
  const codes = [];
  s = s.replace(/`([^`]+)`/g, (_, c) => { codes.push(c); return "\u0000" + (codes.length - 1) + "\u0000"; });
  s = esc(s);
  s = s.replace(/\[\[([^\]|#\n]+?)(?:#[^\]|\n]*)?(?:\|([^\]\n]*))?\]\]/g, (_, t, label) => '<a href="#" class="wiki" data-wiki="' + t.trim() + '">' + ((label || "").trim() || t.trim()) + "</a>");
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


if (typeof module !== "undefined") module.exports = { esc, inline, md, highlight };
