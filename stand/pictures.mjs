// The pictures of the README: node stand/pictures.mjs docs/pictures
// It needs what browser.mjs needs. The cards and their answers are real ones from the stand. The names of films
// are replaced by made-up ones on the way to the card, and the posters are drawn here, so no artwork is in them.
// Every card is taken twice, <name>-light.webp and <name>-dark.webp, each set from a stand of its own.
import {spawn} from 'node:child_process';
import {createInterface} from 'node:readline';
import {createRequire} from 'node:module';
import crypto from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
const {chromium} = createRequire(import.meta.url)('playwright-core');

const out = process.argv[2];
if (!out) throw new Error('usage: node stand/pictures.mjs <folder>');
const NAMES = [['On the Edge of Blade Runner', 'The Making of Paper Lighthouse'], ['Blade Runner 2049', 'Paper Lighthouse Returns'], ['Blade Runner', 'Paper Lighthouse'], ['Dune', 'Nine Clocks for Marta'], ['Arrival', 'The Quiet Orchard'], ['Interstellar', 'Salt and Radio']];
const TITLES = NAMES.map(n => n[1]);
const rename = x => JSON.parse(NAMES.reduce((s, [from, to]) => s.replaceAll(from, to), JSON.stringify(x)));
// The files of posters that the stand's films have, each with a drawing of its own.
const poster = url => {
  const hue = crypto.createHash('sha256').update(url.split('/').pop()).digest()[0] * 360 / 256;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 300"><rect width="200" height="300" fill="hsl(${hue} 45% 30%)"/><circle cx="100" cy="115" r="48" fill="hsl(${hue} 60% 62%)"/><path d="M0 300V215q50-45 100 0t100 0v85z" fill="hsl(${hue} 50% 18%)"/></svg>`;
};

// The README shows a card 270 wide, so its smallest text must not be scaled down much further.
const WIDTH = 360;
let s, tell;
const site = http.createServer((q, r) => r.setHeader('content-type', 'text/html').end('<!doctype html>'));
await new Promise(r => site.listen(0, '127.0.0.1', r));
const home = `http://127.0.0.1:${site.address().port}/`;
const browser = await chromium.launch({executablePath: process.env.CHROMIUM || undefined, headless: true});
const rpc = async (method, params = {}) => (await (await fetch(s.mcp + '/', {method: 'POST', headers: {authorization: 'Bearer ' + s.keys.admin}, body: JSON.stringify({jsonrpc: '2.0', id: 1, method, params})})).json()).result;

// What the card shows but the picture lacks: every text, button and poster must have more than one colour in its
// place, a button and a poster in the upper half and in the lower one.
async function unpainted(page, card, picture) {
  const parts = await card.locator('body').evaluate(body => {
    const parts = [], add = (what, {left, top, width, height}, halves) => { if (width > 2 && height > 2) parts.push({what, left, top, width, height, halves}); };
    const seen = e => e.checkVisibility({opacityProperty: true, visibilityProperty: true});
    for (const e of body.querySelectorAll('button,img')) if (seen(e)) add(e.tagName + ' ' + e.innerText, e.getBoundingClientRect(), true);
    const texts = document.createTreeWalker(body, NodeFilter.SHOW_TEXT), range = document.createRange();
    for (let t; t = texts.nextNode();) {
      if (!t.data.trim() || t.parentElement.closest('script,style,option') || !seen(t.parentElement)) continue;
      range.selectNodeContents(t);
      for (const box of range.getClientRects()) add(t.data.trim(), box, false);
    }
    return parts;
  });
  if (!parts.some(p => p.halves) || !parts.some(p => !p.halves)) throw new Error('nothing to look for in the picture');
  const frame = await page.locator('iframe').boundingBox();
  return page.evaluate(async ({parts, frame, png}) => {
    const image = await createImageBitmap(await (await fetch('data:image/png;base64,' + png)).blob()), scale = devicePixelRatio;
    const cv = Object.assign(document.createElement('canvas'), {width: image.width, height: image.height}).getContext('2d', {willReadFrequently: true});
    cv.drawImage(image, 0, 0);
    const painted = (x, y, w, h) => {
      const at = [x + frame.x, y + frame.y, w, h].map(v => Math.round(v * scale));
      if (at[0] < 0 || at[1] < 0 || at[0] + at[2] > image.width || at[1] + at[3] > image.height) return false;
      const points = new Uint32Array(cv.getImageData(...at).data.buffer);
      return points.some(p => p !== points[0]);
    };
    return parts.filter(p => p.halves ? !painted(p.left, p.top, p.width, p.height / 2) || !painted(p.left, p.top + p.height / 2, p.width, p.height / 2) : !painted(p.left, p.top, p.width, p.height)).map(p => p.what);
  }, {parts, frame, png: picture.toString('base64')});
}

async function chat(tool, args, theme) {
  const page = await browser.newPage({viewport: {width: WIDTH, height: 100}, deviceScaleFactor: 2, timezoneId: 'UTC'});
  await page.route(/^https:/, q => q.fulfill({contentType: 'image/svg+xml', body: poster(q.request().url())}));
  await page.exposeFunction('toolCall', async q => rename(await rpc('tools/call', q)));
  const uri = (await rpc('tools/list')).tools.find(t => t.name === tool)._meta.ui.resourceUri, html = (await rpc('resources/read', {uri})).contents[0].text;
  const result = rename(await rpc('tools/call', {name: tool, arguments: args}));
  await page.goto(home);
  await page.evaluate(({html, args, result, theme}) => {
    document.body.style.margin = '12px';
    document.documentElement.style = `color-scheme:${theme};background:${theme === 'dark' ? '#1f1f1e' : '#fff'}`;
    const f = document.createElement('iframe');
    f.sandbox = 'allow-scripts';
    f.style = 'width:100%;height:300px;border:0;display:block';
    addEventListener('message', async e => {
      if (e.source !== f.contentWindow) return;
      const m = e.data, send = x => f.contentWindow.postMessage({jsonrpc: '2.0', ...x}, '*');
      if (m.method === 'ui/initialize') send({id: m.id, result: {protocolVersion: '2026-01-26', hostInfo: {name: 'stand', version: '1'}, hostCapabilities: {serverTools: {}}, hostContext: {theme, locale: 'en-GB'}}});
      if (m.method === 'ui/notifications/initialized') { send({method: 'ui/notifications/tool-input', params: {arguments: args}}); send({method: 'ui/notifications/tool-result', params: result}); }
      if (m.method === 'ui/notifications/size-changed') f.style.height = m.params.height + 'px';
      if (m.method === 'tools/call') send({id: m.id, result: await toolCall(m.params)});
    });
    f.srcdoc = html;
    document.body.append(f);
  }, {html, args: rename(args), result, theme});
  const card = page.frameLocator('iframe');
  return {
    card, page, press: name => card.getByRole('button', {name, exact: true}).first().click(),
    async shot(name, wait) {
      await card.getByText(wait).first().waitFor({timeout: 15000});
      await page.waitForTimeout(600);
      const text = await card.locator('body').innerText(), left = NAMES.map(n => n[0]).filter(n => text.includes(n));
      if (left.length || !TITLES.some(t => text.includes(t))) throw new Error(`${name}: the names were not replaced: ${left}`);
      // Chromium paints a frame only as far as the window shows it, so the window first grows to the whole card.
      for (let height = 0, next; height !== (next = await page.evaluate(() => document.documentElement.scrollHeight)); height = next) {
        await page.setViewportSize({width: WIDTH, height: next});
        await page.waitForTimeout(400);
      }
      const picture = await page.screenshot(), blank = await unpainted(page, card, picture);
      if (blank.length) throw new Error(`${name}: not painted: ${blank.join(' | ')}`);
      // WebP, as the same picture in PNG has five times the size.
      const small = await page.evaluate(async png => {
        const image = await createImageBitmap(await (await fetch('data:image/png;base64,' + png)).blob());
        const canvas = Object.assign(document.createElement('canvas'), {width: image.width, height: image.height});
        canvas.getContext('2d').drawImage(image, 0, 0);
        return canvas.toDataURL('image/webp', .9);
      }, picture.toString('base64'));
      if (!small.startsWith('data:image/webp')) throw new Error('no WebP');
      fs.writeFileSync(`${out}/${name}-${theme}.webp`, Buffer.from(small.split(',')[1], 'base64'));
      console.log(name, theme);
    }
  };
}

async function take(theme) {
  let v = await chat('search_movie_titles', {query: 'blade runner'}, theme);
  await v.press('Other titles: 2');
  await v.shot('titles', 'Not in the library');
  v = await chat('search_movie_titles', {query: 'dune', year: 2021}, theme);
  await v.press('Add to the library and show releases');
  await v.card.locator('input[type=radio]').nth(1).check();
  await v.shot('releases', 'Seeds: 90');
  await v.press('Download');
  await v.card.getByText('10%').first().waitFor({timeout: 15000});
  const use = async (name, args) => {
    const r = await rpc('tools/call', {name, arguments: args});
    if (r.isError) throw new Error(`${name}: ${r.content[0].text}`);
    return r.structuredContent;
  };
  for (const [id, title] of [[329865, 'Arrival (2016)'], [157336, 'Interstellar (2014)']]) {
    await tell('title ' + title);
    const {movie_id} = await use('add_movie_to_library', {tmdb_id: id, confirm: true});
    const {releases} = await use('search_movie_releases', {movie_id});
    await use('start_movie_download', {choice_id: releases[0].id, confirm: true});
  }
  await tell('torrent 1 62 8.4 running');
  await tell('torrent 2 35 0 paused');
  await tell('torrent 3 8 0 failed');
  await new Promise(r => setTimeout(r, 2500)); // Streamline serves one snapshot of the queue for two seconds
  v = await chat('download_queue', {}, theme);
  for (const text of ['8.4 MB/s', 'Paused', 'Download error']) await v.card.getByText(text).first().waitFor({timeout: 15000});
  await v.shot('downloads', '62%');
}

let failed = 1;
try {
  for (const theme of ['light', 'dark']) {
    const stand = spawn('python3', ['-I', import.meta.dirname + '/serve.py', '404'], {stdio: ['pipe', 'pipe', 'inherit']}), lines = createInterface(stand.stdout);
    const read = () => new Promise(r => lines.once('line', r));
    try {
      s = JSON.parse(await read());
      tell = async line => { const done = read(); stand.stdin.write(line + '\n'); await done; };
      await take(theme);
    } finally {
      stand.stdin.end();
      await new Promise(r => stand.on('exit', r));
    }
  }
  failed = 0;
} finally {
  await browser.close();
  site.close();
}
process.exit(failed);
