"use strict";
const test = require("node:test");
const assert = require("node:assert");
const { highlight, md, esc } = require("../web/lib.js");

test("highlight never matches inside its own markup or entities", () => {
  assert.strictEqual(highlight("name & a <b>", ["name", "a"]), "<mark>name</mark> &amp; <mark>a</mark> &lt;b&gt;");
});

test("highlight escapes the text it wraps and the terms are literal", () => {
  assert.strictEqual(highlight("<script>x</script>", ["script"]), "&lt;<mark>script</mark>&gt;x&lt;/<mark>script</mark>&gt;");
  assert.strictEqual(highlight("a.b axb", ["a.b"]), "<mark>a.b</mark> axb");
  assert.strictEqual(highlight("plain", []), "plain");
});

test("highlight prefers the longest term at one position", () => {
  assert.strictEqual(highlight("garden", ["gar", "garden"]), "<mark>garden</mark>");
});

test("wikilinks show the label when there is one", () => {
  assert.match(md("see [[Garden|the garden]]"), /data-wiki="Garden">the garden<\/a>/);
  assert.match(md("see [[Garden#soil]]"), /data-wiki="Garden">Garden<\/a>/);
  assert.match(md("[[Plain]]"), /data-wiki="Plain">Plain<\/a>/);
});

test("html in notes is shown as text", () => {
  const out = md("<img src=x onerror=alert(1)> [x](javascript:alert(1))");
  assert.ok(!out.includes("<img"));
  assert.ok(!out.includes('href="javascript'));
  assert.strictEqual(esc('<&">'), "&lt;&amp;&quot;&gt;");
});
