// A small page model that runs the real scripts of both cards in a fake chat, and
// the checks of a scene. pageScript puts the two pages in PAGES in front of it.
"use strict";
const out = typeof print === "function" ? print : console.log;
class El {
  constructor(tag, doc) { this.tag = tag; this.doc = doc; this.children = []; this.parentNode = null; this.attrs = {}; this.dataset = {}; this.style = {}; this.on = {}; this.own = ""; this.hidden = false; this.disabled = false; this.className = ""; }
  get textContent() { return this.own + this.children.map(c => c.textContent).join(" "); }
  set textContent(v) { this.replaceChildren(); this.own = String(v); }
  append(...all) { for (const c of all) { c.remove(); this.children.push(c); c.parentNode = this; } }
  insertBefore(c, at) { c.remove(); this.children.splice(at ? this.children.indexOf(at) : this.children.length, 0, c); c.parentNode = this; }
  remove() {
    if (!this.parentNode) return;
    if (this.contains(this.doc.activeElement)) this.doc.activeElement = this.doc.body;
    this.parentNode.children = this.parentNode.children.filter(c => c !== this);
    this.parentNode = null;
  }
  replaceChildren(...all) { for (const c of [...this.children]) c.remove(); this.own = ""; this.append(...all); }
  contains(e) { for (; e; e = e.parentNode) if (e === this) return true; return false; }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return this.attrs[k]; }
  removeAttribute(k) { delete this.attrs[k]; }
  all() { return this.children.flatMap(c => [c, ...c.all()]); }
  is(s) { return s.split(",").some(p => p[0] === "." ? this.className.split(" ").includes(p.slice(1)) : p === this.tag); }
  querySelectorAll(s) { return this.all().filter(e => e.is(s)); }
  querySelector(s) { return this.querySelectorAll(s)[0] || null; }
  closest(s) { if (s === "main") { let e = this; while (e && e.tag !== s) e = e.parentNode; return e; } if (s !== "#rows article") throw new Error(s); for (let e = this; e; e = e.parentNode) if (e.tag === "article" && e.parentNode && e.parentNode.id === "rows") return e; return null; }
  addEventListener(k, f) { this.on[k] = f; }
  focus() { this.doc.activeElement = this; }
  getBoundingClientRect() { return {height: 100}; }
  shown() { for (let e = this; e; e = e.parentNode) if (e.hidden) return false; return true; }
}
const tick = async () => { for (let i = 0; i < 60; i++) await null; };

// One card in one chat. `answer` maps a tool to a function that returns its
// result, throws for a host error or returns "never".
async function load(html, {answer = {}, tools = true, locale = "en-US"} = {}) {
  const doc = {on: {}, hidden: false, addEventListener(k, f) { this.on[k] = f; }};
  doc.documentElement = new El("html", doc);
  doc.body = doc.activeElement = new El("body", doc);
  doc.createElement = tag => new El(tag, doc);
  const stack = [doc.body];
  for (const m of html.slice(html.indexOf("<main>"), html.indexOf("</main>")).matchAll(/<(\/?)(\w+)([^>]*)>/g)) {
    if (m[1]) { stack.pop(); continue; }
    const e = new El(m[2], doc);
    e.id = (/ id="?(\w+)/.exec(m[3]) || [])[1];
    e.hidden = / hidden/.test(m[3]);
    stack[stack.length - 1].append(e);
    stack.push(e);
  }
  doc.getElementById = id => doc.body.all().find(e => e.id === id);
  let now = Date.UTC(2026, 11, 25, 12), timers = [], nextTimer = 1, listener;
  class Clock extends Date { constructor(...a) { super(...(a.length ? a : [now])); } static now() { return now; } }
  const calls = [], c = {doc, calls, told: [], $: id => doc.getElementById(id), answer};
  const send = m => listener({source: parent, data: {jsonrpc: "2.0", ...m}});
  const parent = {postMessage(m) {
    if (m.method === "ui/initialize") return send({id: m.id, result: {hostCapabilities: tools ? {serverTools: {}} : {}, hostContext: {theme: "dark", locale, timeZone: "UTC"}}});
    if (m.method !== "tools/call") return c.told.push(m);
    calls.push(m.params.name + " " + JSON.stringify(m.params.arguments));
    let r;
    try { r = answer[m.params.name](m.params.arguments); } catch (e) { return send({id: m.id, error: {code: e && e.code || 1, message: e && e.message || "x"}}); }
    if (r !== "never") Promise.resolve(r).then(result => send({id: m.id, result}));
  }};
  class Watch { observe() {} }
  const code = html.slice(html.indexOf("<script>") + 8, html.lastIndexOf("</script>"));
  new Function("document", "parent", "addEventListener", "matchMedia", "navigator", "ResizeObserver", "IntersectionObserver", "Date", "setTimeout", "clearTimeout", code)(
    doc, parent, (k, f) => { listener = f; }, () => ({matches: false}), {language: "en"}, Watch, Watch, Clock,
    (f, ms) => { timers.push({id: nextTimer, f, at: now + ms}); return nextTimer++; }, id => { timers = timers.filter(x => x.id !== id); });
  await tick();
  c.input = args => send({method: "ui/notifications/tool-input", params: {arguments: args}});
  c.result = async r => { send({method: "ui/notifications/tool-result", params: r}); await tick(); };
  c.context = async params => { send({method: "ui/notifications/host-context-changed", params}); await tick(); };
  c.close = async () => { send({id: "close", method: "ui/resource-teardown", params: {}}); await tick(); };
  c.locale = locale => c.context({locale});
  c.pass = async ms => {
    for (const end = now + ms; ;) {
      const due = timers.filter(x => x.at <= end).sort((a, b) => a.at - b.at)[0];
      if (!due) { now = end; return tick(); }
      timers = timers.filter(x => x !== due);
      now = Math.max(now, due.at);
      due.f();
      await tick();
    }
  };
  // As a browser: a disabled or invisible control gets no press.
  c.press = async e => { if (e && !e.disabled && e.shown() && doc.body.contains(e)) e.on.click(); await tick(); };
  c.pick = async i => { const e = c.radios()[i]; if (!e.disabled) { e.checked = true; e.focus(); e.on.change(); } await tick(); };
  c.choose = async (id, v) => { c.$(id).value = v; c.$(id).on.change(); await tick(); };
  c.rows = () => c.$("rows").children.filter(b => b.tag === "article" && !b.hidden);
  c.radios = () => c.$("rows").querySelectorAll("input");
  c.go = () => c.$("go");
  c.text = () => doc.body.all().filter(e => e.own && e.shown()).map(e => e.tag === "h3" ? e.textContent : e.own).join("\n");
  c.writes = () => calls.filter(x => /^(add|start|control|cancel|replace)_/.test(x));
  return c;
}

let failed = 0;
const ok = (v, what) => { if (!v) { failed++; out("FAIL " + scene + ": " + what); } };
const has = (c, s) => ok(c.text().includes(s), "no text " + JSON.stringify(s) + " in\n" + c.text());
const hasNot = (c, s) => ok(!c.text().includes(s), "text " + JSON.stringify(s));
const same = (a, b) => ok(JSON.stringify(a) === JSON.stringify(b), JSON.stringify(a) + " is not " + JSON.stringify(b));
let scene = "";
const scenes = {};
const play = async () => {
  for (scene of Object.keys(scenes)) { try { await scenes[scene](); } catch (e) { failed++; out("FAIL " + scene + ": " + e + "\n" + e.stack); } }
  out(failed ? failed + " FAILED" : "PASS " + Object.keys(scenes).length);
};
