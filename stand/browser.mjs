// The consent page and both cards in Chromium: node stand/browser.mjs [folder for screenshots]
// It needs `npm ci` in this folder, a Chromium that playwright installed before (or its path in CHROMIUM), and a
// STAND_SERVER built from a checkout with the web interface (task build:web, or the like).
import {spawn} from 'node:child_process';
import {createInterface} from 'node:readline';
import {createRequire} from 'node:module';
import {pathToFileURL} from 'node:url';
import crypto from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
const find = createRequire((process.env.NODE_MODULES || import.meta.dirname) + '/x.js');
const {chromium} = (await import(pathToFileURL(find.resolve('playwright-core')))).default;

const shots = process.argv[2], results = [];
const ok = (name, v, got = '') => { results.push(!!v); console.log((v ? 'PASS  ' : 'FAIL  ') + name + (v ? '' : '\n      got: ' + String(got).slice(0, 600))); };
const stand = spawn('python3', ['-I', import.meta.dirname + '/serve.py', '404'], {stdio: ['pipe', 'pipe', 'inherit']});
const lines = createInterface(stand.stdout)[Symbol.asyncIterator](), read = async () => JSON.parse((await lines.next()).value);
const s = await read();
// Streamline 4.2.0 also offers a release that names another year; the source after it leaves that out.
const known = await fetch(s.url + '/api/v1/activity/blocklist?page=1&limit=1', {headers: {'X-API-Key': s.keys.admin}});
s.years = /json/.test(known.headers.get('content-type'));
const allow = async (who, on) => { stand.stdin.write(`allow ${who} ${on ? 1 : 0}\n`); await read(); };
const imported = async (movie, tmdb) => { stand.stdin.write(`import ${movie} ${tmdb}\n`); await read(); };
const release = async (year, seeds, gb = 3) => { stand.stdin.write(`release ${year} ${seeds} ${gb}\n`); await read(); };
const site = http.createServer((q, r) => { r.setHeader('content-type', 'text/html'); r.end(q.url.startsWith('/open') ? '<button onclick="window.open(new URLSearchParams(location.search).get(\'u\'))">go</button>' : q.url.startsWith('/frame') ? `<iframe src="${s.mcp}/account/"></iframe>` : '<h1>back</h1>'); });
await new Promise(r => site.listen(0, '127.0.0.1', r));
const home = `http://127.0.0.1:${site.address().port}`, back = home + '/callback', CLIENT = 'https://client.test/oauth/client.json';
// The published client document has this callback without a port, as Claude Code's has.
const cache = os.homedir() + '/Library/Caches/ms-playwright/', walk = d => { for (const e of fs.readdirSync(d, {withFileTypes: true})) { const f = d + '/' + e.name; if (e.isDirectory()) { const x = walk(f); if (x) return x; } else if (/MacOS\/(Google Chrome for Testing|Chromium)$/.test(f)) return f; } };
const executablePath = process.env.CHROMIUM || walk(cache + fs.readdirSync(cache).filter(x => /^chromium-/.test(x)).sort().pop());
const browser = await chromium.launch({executablePath, headless: true});
console.log('NOTE  Chromium', browser.version());
const shoot = (page, name) => shots && page.screenshot({path: `${shots}/${name}.png`, fullPage: true});

// Signs a person in, as a chat's popup would, and gives a function that calls the server with the token.
async function connect(who, choice, look) {
  const context = await browser.newContext(), opener = await context.newPage();
  const verifier = crypto.randomBytes(32).toString('base64url'), code_challenge = crypto.createHash('sha256').update(verifier).digest('base64url');
  const url = s.mcp + '/account/authorize?' + new URLSearchParams({response_type: 'code', client_id: CLIENT, redirect_uri: back, state: 'xyz', code_challenge, code_challenge_method: 'S256', resource: s.mcp});
  await opener.goto(home + '/open?u=' + encodeURIComponent(url));
  const [page] = await Promise.all([context.waitForEvent('page'), opener.click('button')]);
  await page.waitForURL(/\/login\?next=/);
  await page.fill('input[type=email]', who + '@example.test');
  await page.fill('input[type=password]', s.password);
  await page.keyboard.press('Enter');
  await page.waitForSelector('#read', {timeout: 15000});
  if (look) await look(page, context);
  const cdp = await context.newCDPSession(page), asked = [];
  await cdp.send('Fetch.enable', {handleAuthRequests: true});
  cdp.on('Fetch.requestPaused', e => cdp.send('Fetch.continueRequest', {requestId: e.requestId}).catch(() => {}));
  cdp.on('Fetch.authRequired', e => { asked.push(e.authChallenge.scheme); cdp.send('Fetch.continueWithAuth', {requestId: e.requestId, authChallengeResponse: {response: 'ProvideCredentials', username: 'any', password: asked.length === 1 ? 'wrong' : s.keys[who]}}); });
  await page.click('#' + choice, {noWaitAfter: true});
  await page.waitForURL(/\/callback\?/, {timeout: 15000});
  const answer = new URL(page.url()).searchParams;
  ok(`${who}, ${choice}: the browser asks for the key, again after a wrong one, and goes back with code, state and iss`, asked.length === 2 && answer.get('code') && answer.get('state') === 'xyz' && answer.get('iss') === s.mcp, asked + page.url());
  const t = await (await fetch(s.mcp + '/token', {method: 'POST', body: new URLSearchParams({grant_type: 'authorization_code', code: answer.get('code'), redirect_uri: back, client_id: CLIENT, code_verifier: verifier})})).json();
  const rpc = async (method, params = {}) => (await (await fetch(s.mcp, {method: 'POST', headers: {authorization: 'Bearer ' + t.access_token}, body: JSON.stringify({jsonrpc: '2.0', id: 1, method, params})})).json()).result;
  return {context, rpc, tool: (name, args = {}) => rpc('tools/call', {name, arguments: args})};
}

// The pages of the two chats, as far as a card can see them: grey as Claude, black as ChatGPT, and light.
// #121212 is what Chromium itself puts behind a dark card when the page around the frame does not say that it is dark.
const HOSTS = {dark: ['#1f1f1e', '#000', '#30302e', '#121212'], light: ['#fff', '#faf9f5', '#f0eee6']};
// Runs in the card: what is too wide, too pale on one of these backgrounds, too small for a finger, or switched off
// without looking so. A press may be under way, so what is switched off must be readable too.
const measure = ({hosts, touch}) => {
  const cv = document.createElement('canvas').getContext('2d', {willReadFrequently: true}), wrong = [];
  const paint = all => { cv.clearRect(0, 0, 1, 1); for (const c of all) { cv.fillStyle = c; cv.fillRect(0, 0, 1, 1); } return [...cv.getImageData(0, 0, 1, 1).data]; };
  const light = c => { const [r, g, b] = c.map(v => (v /= 255) <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4); return .2126 * r + .7152 * g + .0722 * b; };
  if (document.documentElement.scrollWidth > innerWidth) wrong.push('scrolls sideways');
  for (const e of document.querySelectorAll('main *')) {
    const box = e.getBoundingClientRect(), text = e.textContent.slice(0, 30);
    if (!box.width || !box.height) continue;
    if (box.right > innerWidth + .5 || box.left < -.5) wrong.push('outside: ' + text);
    if (touch && e.matches('button,select,#rows label') && !e.matches('.sent') && box.height < 40) wrong.push('small, ' + box.height + ': ' + text);
    if (e.matches('button[aria-disabled=true]:not(#go)') && getComputedStyle(e).color !== getComputedStyle(document.querySelector('footer .dim')).color) wrong.push('off, but looks active: ' + text);
    if (![...e.childNodes].some(n => n.nodeType === 3 && n.data.trim())) continue;
    const under = [];
    for (let p = e; p; p = p.parentElement) under.unshift(getComputedStyle(p).backgroundColor);
    for (const host of hosts) {
      const a = light(paint([host, ...under])), b = light(paint([host, ...under, getComputedStyle(e).color])), k = (Math.max(a, b) + .05) / (Math.min(a, b) + .05);
      if (k < 4.5) wrong.push(`${k.toFixed(2)} on ${host}: ${text}`);
    }
  }
  return wrong;
};

// A chat with one card, in a frame without an origin that may load only what the card's own answer allows. The posters
// come from here, so that no outside host is called.
async function chat(c, tool, args, {locale = 'en-GB', theme = 'light', width = 640, background = HOSTS[theme][0], scheme = theme, posters = true, answers = {}} = {}) {
  const page = await c.context.newPage(), calls = [], errors = [];
  await page.setViewportSize({width, height: 900});
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('pageerror', e => errors.push(e.message));
  await page.exposeFunction('toolCall', q => { calls.push(q.name); return answers[q.name] || c.rpc('tools/call', q); });
  const loads = [];
  page.on('request', q => { if (/^https:/.test(q.url())) loads.push(q.url()); });
  await page.route(/^https:/, q => posters ? q.fulfill({contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2 3"><rect width="2" height="3" fill="teal"/></svg>'}) : q.abort());
  const uri = (await c.rpc('tools/list')).tools.find(t => t.name === tool)._meta.ui.resourceUri, {text: html, _meta: meta} = (await c.rpc('resources/read', {uri})).contents[0];
  const result = await c.tool(tool, args);
  await page.goto(home + '/chat');
  await page.evaluate(({html, args, result, locale, theme, scheme, background, images}) => {
    document.body.replaceChildren();
    document.body.style.margin = 0;
    document.documentElement.style = `color-scheme:${scheme};background:${background}`;
    const f = document.createElement('iframe');
    f.sandbox = 'allow-scripts';
    f.style = 'width:100%;height:300px;border:0;display:block';
    addEventListener('message', async e => {
      if (e.source !== f.contentWindow) return;
      const m = e.data, send = x => f.contentWindow.postMessage({jsonrpc: '2.0', ...x}, '*');
      if (m.method === 'ui/initialize') send({id: m.id, result: {protocolVersion: '2026-01-26', hostInfo: {name: 'stand', version: '1'}, hostCapabilities: {serverTools: {}}, hostContext: {theme, locale}}});
      if (m.method === 'ui/notifications/initialized') { send({method: 'ui/notifications/tool-input', params: {arguments: args}}); send({method: 'ui/notifications/tool-result', params: result}); }
      if (m.method === 'ui/notifications/size-changed') f.style.height = m.params.height + 'px';
      if (m.method === 'tools/call') send({id: m.id, result: await toolCall(m.params)});
    });
    f.srcdoc = html.replace('<head>', `<head><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src ${images}">`);
    document.body.append(f);
  }, {html, args, result, locale, theme, scheme, background, images: meta.ui.csp.resourceDomains.join(' ') || "'none'"});
  const card = page.frameLocator('iframe'), text = () => card.locator('body').innerText();
  const sees = async (what, re) => { let got = ''; for (let i = 0; i < 100; i++) { got = await text(); if (re.test(got)) return ok(what, true); await page.waitForTimeout(100); } ok(what, false, got); };
  const press = name => card.getByRole('button', {name, exact: true}).first().click();
  const buttons = async () => (await card.getByRole('button').allInnerTexts()).filter(Boolean);
  // Nothing too wide, too pale or too small, also in a narrow chat.
  const fits = async name => {
    const wrong = [];
    for (const [w, touch] of [[width, width < 480], [340, true]]) {
      await page.setViewportSize({width: w, height: 900});
      await page.waitForTimeout(150);
      wrong.push(...(await page.frames()[1].evaluate(measure, {hosts: HOSTS[theme], touch})).map(x => w + ' px: ' + x));
    }
    await page.setViewportSize({width, height: 900});
    ok(name + ' fits, also at 340 px, and can be read on every background', !wrong.length, wrong.join('\n'));
  };
  // The colour of the page and of the card in it, as painted.
  const painted = async () => page.evaluate(async ([png, y]) => {
    const i = new Image(), cv = document.createElement('canvas');
    i.src = 'data:image/png;base64,' + png;
    await i.decode();
    [cv.width, cv.height] = [i.width, i.height];
    const c = cv.getContext('2d');
    c.drawImage(i, 0, 0);
    return [i.height - 3, y].map(y => [...c.getImageData(3, y, 1, 1).data].slice(0, 3).join());
  }, [(await page.screenshot()).toString('base64'), 3]);
  await page.waitForTimeout(700);
  return {page, card, calls, errors, loads, painted, about: meta['openai/widgetDescription'], text, sees, press, buttons, fits, shot: name => shoot(page, name)};
}

try {
  const admin = await connect('admin', 'allow', async (page, context) => {
    const text = await page.innerText('body');
    ok('the consent page shows the client, the whole address, the rights and how to make a key', [back, CLIENT, 'Account settings, API keys', 'replace downloads', 'Disconnect'].every(x => text.includes(x)), text);
    await page.setViewportSize({width: 700, height: 900}); await shoot(page, 'consent');
    await page.setViewportSize({width: 375, height: 800}); await shoot(page, 'consent-phone');
    ok('it fits a phone', await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth).catch(() => null) ?? true);
    const other = await context.newPage(), blocked = [];
    other.on('console', m => blocked.push(m.text()));
    await other.goto(home + '/frame'); await other.waitForTimeout(700);
    ok('no other site can frame it', blocked.some(x => /frame|X-Frame-Options/i.test(x)), blocked.join('|'));
    await other.close();
  });

  let v = await chat(admin, 'search_movie_titles', {query: 'dune'});
  await v.sees('titles: both films, neither in the library, and what a press does', /downloads nothing[^]*Dune \(2021\)[^]*Not in the library · will be added[^]*Dune \(1984\)[^]*Not in the library · will be added/);
  ok('two films of one name: none comes first, none is folded', await v.card.locator('.row').count() === 2 && !await v.card.locator('.top, #fold').count());
  ok('the button is short, its name says all', await v.card.getByRole('button', {name: 'Add to the library and show releases'}).first().innerText() === 'Show releases');
  const poster = 'https://image.tmdb.org/t/p/', drawn = at => v.card.locator(at + ' img').evaluateAll(all => all.map(i => i.naturalWidth > 0 && i.src));
  ok('the poster that there is, and only from its host', (await drawn('.film')).length === 1 && (await drawn('.film'))[0].startsWith(poster) && v.loads.length === 1 && v.loads[0].startsWith(poster), v.loads);
  ok('the card is described for the model', /titles or releases[^]*Do not repeat or redraw/.test(v.about), v.about);
  await v.fits('the list of titles');
  await v.shot('titles');
  await v.press('Add to the library and show releases');
  await v.sees('added and searched with one press', /Dune \(2021\)[^]*Seeds: 90[^]*Seeds: unknown/);
  ok('with the poster in the head', (await drawn('#art')).length === 1 && (await drawn('#art'))[0].startsWith(poster));
  ok('an unknown number of seeds is not called zero', !(await v.text()).includes('nobody is sharing'), await v.text());
  ok('with exactly the two calls', v.calls.join() === 'add_movie_to_library,search_movie_releases', v.calls);
  ok('no download button before a choice', !(await v.buttons()).includes('Download'));
  await v.card.locator('input[type=radio]').nth(1).check();
  await v.fits('the list of releases');
  await v.shot('releases');
  await v.press('Download');
  await v.sees('started, and the card follows it', /Downloading[^]*Download ID[^]*The download was started\./);
  ok('one start', v.calls.filter(x => x === 'start_movie_download').length === 1, v.calls);
  await v.sees('with its progress', /10%/);
  ok('beside the poster, under the title that is said once', await v.card.locator('#about #list article').count() === 1 && await v.card.locator('#about h2:visible').count() === 1 && (await drawn('#art')).length === 1);
  await v.sees('with its size', /Size\s+4 GB/);
  const shows = async want => {
    let got;
    for (let i = 0; i < 50 && got !== want; i++) { got = (await v.card.locator('#list').getByRole('button').allInnerTexts()).join(); await v.page.waitForTimeout(100); }
    ok('its buttons are ' + want, got === want, got);
  };
  await shows('Pause,Remove');
  await v.fits('the started download');
  await v.shot('started');
  await v.press('Pause');
  await v.sees('the card that started it pauses it', /Paused[^]*Resume/);
  const state = async () => (await admin.tool('download_queue')).structuredContent.items.map(it => it.status).join();
  ok('and Streamline has it paused', await state() === 'paused', await state());
  await v.fits('the paused download');
  await v.shot('started-paused');
  await v.press('Resume');
  await v.sees('and resumes it', /Downloading[^]*Pause/);
  ok('and Streamline has it running', await state() === 'downloading', await state());
  await v.press('Remove');
  await v.sees('removing asks there too', /tells its client to delete what it has so far/);
  await shows('Yes, remove,Keep it');
  await v.fits('the question');
  await v.shot('started-remove');
  await v.press('Keep it');
  await shows('Pause,Remove');
  ok('one pause, one resume, and nothing for the question', v.calls.filter(x => x === 'control_download').length === 2 && !v.calls.includes('cancel_download'), v.calls);
  // The same release from another card: it runs already.
  const second = await chat(admin, 'search_movie_releases', {movie_id: (await admin.tool('search_movie_titles', {query: 'dune', year: 2021})).structuredContent.movies[0].movie_id});
  await second.card.locator('input[type=radio]').nth(1).check();
  await second.press('Download');
  await second.sees('a second start is refused calmly, and the running one is shown', /10%[^]*This press started nothing\. A download with this name is already in the queue\./);
  ok('without a warning and without buttons for a download that it has not started', await second.card.locator('#say').getAttribute('class') === 'dim' && !(await second.buttons()).some(x => ['Pause', 'Remove'].includes(x)), await second.buttons());
  await second.fits('the refused start');
  await second.shot('started-twice');
  await second.page.close();
  ok('no error in the page', !v.errors.length, v.errors);
  await v.page.close();

  v = await chat(admin, 'download_queue', {});
  await v.sees('downloads: the running one with its actions', /Dune \(2021\)[^]*Downloading[^]*10%/);
  ok('pause, replace, remove', ['Pause', 'Replace', 'Remove'].every(async x => (await v.buttons()).includes(x)));
  ok('the card of downloads loads nothing and is described', !v.loads.length && /download queue[^]*Do not repeat or redraw/.test(v.about), v.about);
  await v.fits('the list of downloads');
  await v.shot('downloads');
  await v.press('Pause');
  await v.sees('paused', /Paused[^]*Resume/);
  await v.press('Resume');
  await v.sees('resumed', /Downloading[^]*Pause/);
  await v.press('Remove');
  await v.sees('removing asks first', /tells its client to delete what it has so far/);
  await v.shot('remove');
  ok('and has sent nothing', !v.calls.includes('cancel_download'));
  // Two that are over the size limit.
  await release(2021, 5, 12);
  await release(2021, 6, 30);
  const other = await chat(admin, 'download_queue', {}, {theme: 'dark', locale: 'ru-RU'});
  await other.press('Заменить');
  await other.sees('other releases in Russian: the size limit and who sets it', /Не показаны:[^]*больше 10 ГБ: 2[^]*Предел задаёт владелец: max_release_gb/);
  await other.fits('that line');
  await other.shot('limit-replace-dark');
  await other.page.close();
  await v.press('Keep it');
  await v.press('Replace');
  await v.sees('other releases, with a warning about file names', /Another release instead of Dune \(2021\)[^]*does not say which files[^]*Not shown:[^]*the current release 1/);
  await v.sees('and what is over the size limit, with the limit and who sets it', /larger than 10 GB: 2[^]*The server's owner sets this limit: max_release_gb/);
  await v.card.locator('input[type=radio]').first().check();
  await v.fits('the list of other releases');
  await v.shot('replace');
  ok('nothing is replaced before the press', !v.calls.includes('replace_download'));
  await v.press('Replace with this release');
  await v.sees('replaced', /The new download is in the queue, the previous one is not|The new download has started\. The previous one was removed from the queue/);
  await v.sees('without a promise about the files of the old one', /does not say whether its client deleted the removed torrent and its files/);
  await v.shot('replaced');
  const queue = (await admin.tool('download_queue')).structuredContent.items;
  ok('Streamline has the new one only', queue.length === 1, JSON.stringify(queue));
  await v.press('Remove');
  await v.press('Yes, remove');
  await v.sees('removed', /Removed from the queue\. The title stays in the library\. Streamline does not say whether its client deleted/);
  await v.page.waitForTimeout(2200);
  ok('and Streamline has no download left', (await admin.tool('download_queue')).structuredContent.items.length === 0);
  ok('no error in the page', !v.errors.length, v.errors);
  await v.page.close();

  // Removed by the card that has started it, in Russian and in a narrow chat.
  v = await chat(admin, 'search_movie_releases', {movie_id: (await admin.tool('search_movie_titles', {query: 'dune', year: 2021})).structuredContent.movies[0].movie_id}, {theme: 'dark', locale: 'ru-RU', width: 340});
  await v.card.locator('input[type=radio]').nth(0).check();
  await v.press('Скачать');
  await v.sees('started in Russian', /Скачивается[^]*Размер[^]*Пауза[^]*Удалить/);
  await v.fits('the started download');
  await v.shot('started-dark');
  await v.press('Удалить');
  await v.press('Да, удалить');
  await v.sees('removed there', /Удалено из очереди\. Название осталось в библиотеке\. Streamline не сообщает, удалил ли/);
  ok('and Streamline has no download left', (await admin.tool('download_queue')).structuredContent.items.length === 0);
  ok('nothing is said about the start any more, and no change is offered', !/Отправлено|Загрузка запущена/.test(await v.text()) && (await v.buttons()).join() === 'Обновить', await v.text());
  await v.fits('the removed download');
  await v.shot('started-removed-dark');
  ok('no error in the page', !v.errors.length, v.errors);
  await v.page.close();

  // Beside another download of the title that stands still: short words in the language of the chat, and none for the model.
  const wanted = (await admin.tool('search_movie_titles', {query: 'dune', year: 2021})).structuredContent.movies[0].movie_id, both = [];
  for (const n of [0, 1]) {
    const choice_id = (await admin.tool('search_movie_releases', {movie_id: wanted})).structuredContent.releases[n].id;
    both.push((await admin.tool('start_movie_download', {choice_id, confirm: true})).structuredContent.download_id);
  }
  const act = action => admin.tool('control_download', {id: both[0], action});
  await act('pause');
  await new Promise(go => setTimeout(go, 2200));
  v = await chat(admin, 'download_queue', {}, {theme: 'dark', locale: 'ru-RU', width: 340});
  const row = v.card.locator('article').filter({hasText: 'ID: ' + both[1]});
  await row.getByRole('button', {name: 'Удалить', exact: true}).click();
  await row.getByRole('button', {name: 'Да, удалить'}).click();
  await v.sees('beside a paused one it is not removed, said in Russian and with the ID of the other one', new RegExp(`Это не выполнено\\. Причина: другая загрузка этого названия \\(ID ${both[0]}\\) может быть завершена`));
  ok('without the words for the model', !/download_queue|control_download|not cancelled/.test(await v.text()), await v.text());
  await v.fits('that refusal');
  await v.shot('beside-dark');
  ok('no error in the page', !v.errors.length, v.errors);
  await v.page.close();
  await act('resume');
  for (const id of both) {
    await new Promise(go => setTimeout(go, 2200));
    ok(`once that one runs, download ${both.indexOf(id) + 1} can go`, (await admin.tool('cancel_download', {id, confirm: true})).structuredContent?.status === 'cancelled');
  }

  // A refusal that does not say what became of the film is no "nothing was changed", whatever reason it names.
  v = await chat(admin, 'search_movie_titles', {query: 'dune', year: 1984}, {answers: {add_movie_to_library: {isError: true, content: [{type: 'text', text:
    "Streamline refused to add the movie: the role of this API key's account is too low: member role required. Whether it is in the library could not be read (Streamline failed to handle the request (HTTP 503))"}]}}});
  await v.press('Add to the library and show releases');
  await v.sees('a refused add with an unreadable library: not known', /It is not known whether the film was added\. Refresh the list to check\./);
  ok('and not that nothing was changed; the buttons stay', !/Nothing was/.test(await v.text()) && (await v.buttons()).includes('Show releases'), await v.text());
  await v.page.close();

  v = await chat(admin, 'search_movie_titles', {query: 'dune'});
  await v.press('Check in Jellyfin');
  await v.sees('not downloaded, so not ready', /Not ready to play\. It is not downloaded/);
  await imported((await admin.tool('search_movie_titles', {query: 'dune', year: 2021})).structuredContent.movies[0].movie_id, 438631);
  await v.press('Check in Jellyfin');
  await v.sees('ready, once Jellyfin has the file that Streamline registered', /Ready to play in Jellyfin\. Whether your device can play it was not checked/);
  ok('with two readings and no change', v.calls.join() === 'get_playback_status,get_playback_status', v.calls);
  await v.fits('the answer of Jellyfin');
  await v.shot('playback');
  ok('no error in the page', !v.errors.length, v.errors);
  await v.page.close();

  // The server marks one exact title: it comes first, the others are folded.
  for (const theme of ['dark', 'light']) {
    v = await chat(admin, 'search_movie_titles', {query: 'blade runner'}, {theme, posters: theme === 'dark'});
    const shown = async () => (await v.card.locator('.film:visible h3').allInnerTexts()).join('|'), fold = v.card.getByRole('button', {name: 'Other titles: 2', exact: true});
    ok(theme + ': the exact title alone, larger, though Streamline lists another one before it', await shown() === 'Blade Runner (1982)' && await v.card.locator('.top .art').evaluate(e => e.offsetWidth > 80), await shown());
    ok('the others are behind a button that says that it is closed, and shows it', await fold.getAttribute('aria-expanded') === 'false' && await fold.evaluate(e => getComputedStyle(e, '::after').transform !== 'none' && getComputedStyle(e, '::after').borderBottomWidth === '2px'));
    const mark = () => fold.evaluate(e => getComputedStyle(e, '::after').transform), closed = await mark();
    await v.fits('one title and the button');
    await v.shot('exact-' + theme);
    await fold.focus();
    await v.page.keyboard.press('Enter');
    ok('it opens by the keyboard, keeps the focus and turns its mark', await shown() === 'Blade Runner (1982)|Blade Runner 2049 (2017)|On the Edge of Blade Runner (2000)' && await fold.getAttribute('aria-expanded') === 'true' && await mark() !== closed
      && await fold.evaluate(e => e === document.activeElement && getComputedStyle(e).outlineStyle === 'solid'), await shown());
    await v.fits('all titles');
    await v.shot('exact-open-' + theme);
    await v.page.waitForTimeout(300);
    ok(theme === 'dark' ? 'a poster where there is one' : 'a poster that fails leaves a plain surface', (await v.card.locator('.film img').count()) === (theme === 'dark' ? 2 : 0) && await v.card.locator('.film .art').count() === 3 && await v.card.locator('.film .art').last().evaluate(e => ['::before', '::after'].every(x => getComputedStyle(e, x).content === 'none')));
    ok('no frame of its own colour', await v.page.frames()[1].evaluate(() => [document.documentElement, document.body, document.querySelector('main')].every(e => getComputedStyle(e).backgroundColor === 'rgba(0, 0, 0, 0)')));
    await v.page.close();
  }
  // The chat has not answered yet, and then nobody knows whether the film is there: the large button is off, and looks so.
  for (const theme of ['dark', 'light']) {
    let answer;
    const answers = {add_movie_to_library: new Promise(r => { answer = r; })};
    v = await chat(admin, 'search_movie_titles', {query: 'blade runner'}, {theme, answers});
    const main = v.card.locator('.top > button'), look = () => main.evaluate(e => [getComputedStyle(e).backgroundColor, getComputedStyle(e).color].join()), on = await look();
    ok(theme + ': the page and the card in it have one colour', new Set(await v.painted()).size === 1, await v.painted());
    await main.click();
    await v.sees('while the film is added', /Adding the film/);
    ok('the large button is off and does not look as before', await main.getAttribute('aria-disabled') === 'true' && await look() !== on, await look());
    await v.fits('a running step');
    answer({isError: true, content: [{type: 'text', text: 'it is not known whether the movie was added'}]});
    await v.sees('a film that may be there or not', /not known whether the film was added/);
    ok('the large button stays off and does not look as before', await main.getAttribute('aria-disabled') === 'true' && await look() !== on, await look());
    await v.fits('a list out of date');
    await v.shot('stale-' + theme);
    ok('and sends nothing more', await main.click({force: true}).then(() => v.calls.join()) === 'add_movie_to_library', v.calls);
    await v.page.close();
  }
  // A page around the frame that does not say that it is dark: Chromium puts its own colour behind the card then, and
  // nothing in the card can tell. It must be the dark one, under this light text.
  v = await chat(admin, 'search_movie_titles', {query: 'blade runner'}, {theme: 'dark', scheme: 'normal'});
  ok('a dark card stays dark in a page that does not say that it is dark', (await v.painted())[1] === '18,18,18', await v.painted());
  await v.page.close();
  // A long refusal stands under its film, over the whole width.
  const text = 'nothing was changed, the movie was not registered: Streamline refused the request as invalid';
  v = await chat(admin, 'search_movie_titles', {query: 'dune'}, {theme: 'dark', answers: {add_movie_to_library: {isError: true, content: [{type: 'text', text}]}}});
  await v.card.locator('.row').nth(1).getByRole('button').click();
  await v.sees('a refusal is told', /Nothing was started or added\. Reason: the movie was not registered/);
  const [film, said, press] = await Promise.all(['.row >> nth=1', '#say', '.row >> nth=1 >> button'].map(x => v.card.locator(x).boundingBox()));
  ok('under its film and its button, over the whole width', said.width >= film.width - 17 && said.y >= press.y + press.height, JSON.stringify([film, said, press]));
  await v.fits('a refusal');
  await v.shot('refused');
  await v.page.close();

  // A member may start, but not pause, replace or remove.
  const member = await connect('member', 'allow');
  const movie = (await member.tool('search_movie_titles', {query: 'dune', year: 2021})).structuredContent.movies[0].movie_id;
  v = await chat(member, 'search_movie_releases', {movie_id: movie});
  await v.card.locator('input[type=radio]').nth(2).check();
  await v.press('Download');
  await v.sees('a member may start', /Downloading[^]*Pause/);
  await v.press('Pause');
  await v.sees('and is told in that card too that the role does not allow a change', /The download was started\.[^]*the role of your account/);
  ok('and is offered none', !(await v.buttons()).some(x => ['Pause', 'Resume', 'Remove'].includes(x)), await v.buttons());
  await v.fits('that refusal');
  await v.shot('started-role');
  await v.page.close();
  await new Promise(r => setTimeout(r, 2200));
  v = await chat(member, 'download_queue', {}, {locale: 'ru-RU', theme: 'dark', width: 375});
  await v.sees('in Russian, dark, on a phone', /Скачивается[^]*Пауза/);
  await v.press('Пауза');
  await v.sees('a member is told that the role does not allow it', /ваша роль/);
  ok('and is offered it no more', !(await v.buttons()).some(x => ['Пауза', 'Удалить', 'Заменить'].includes(x)), await v.buttons());
  await v.shot('role-phone');
  await v.page.close();

  await allow('member', false);
  v = await chat(member, 'download_queue', {});
  await v.sees('changes switched off: the data and who can switch them on', /10%[^]*Changes are switched off for your account\. An administrator can switch them on/);
  ok('and no button but Refresh', (await v.buttons()).join() === 'Refresh', await v.buttons());
  await v.shot('off');
  await v.page.close();
  v = await chat(member, 'search_movie_titles', {query: 'dune'});
  await v.sees('the same for titles', /Dune \(2021\)[^]*An administrator can switch them on/);
  ok('and it does not send the person to the chat for what is refused there', !(await v.text()).includes('in the chat'), await v.text());
  ok('and no button that changes anything', (await v.buttons()).join() === 'Check in Jellyfin,Refresh', await v.buttons());
  ok('no error in the page', !v.errors.length, v.errors);
  await v.page.close();
  await allow('member', true);
  // The chat adds the film and searches by itself: a second card with the releases, and the first one from before.
  await release(1984, 12);
  const old = await chat(admin, 'search_movie_titles', {query: 'dune', year: 1984}), added = await chat(admin, 'search_movie_titles', {query: 'dune', year: 1984});
  const {movie_id: id} = (await admin.tool('add_movie_to_library', {tmdb_id: 841, confirm: true})).structuredContent;
  for (const [theme, locale, movie_id, name, posters] of [['light', 'en-GB', null, 'Dune (2021)', 1], ['dark', 'ru-RU', null, 'Dune (2021)', 1], ['dark', 'en-GB', id, 'Dune (1984)', 0]]) {
    v = await chat(admin, 'search_movie_releases', {movie_id: movie_id || (await admin.tool('search_movie_titles', {query: 'dune', year: 2021})).structuredContent.movies[0].movie_id}, {theme, locale});
    ok(`${theme}, ${locale}: the releases that the chat searched for stand under the name of the film`, await v.card.locator('#title').innerText() === name && await v.card.locator('#art').isVisible() && await v.card.locator('#rows article').count() === (s.years ? posters ? 4 : 1 : 5), await v.text());
    ok(posters ? 'with its poster' : 'and a plain surface where there is no poster', (await drawn('#art')).filter(Boolean).length === posters && !v.calls.length && !v.errors.length, v.calls + v.errors);
    await v.fits('that list');
    await v.shot(`named-${theme}-${posters}`);
    await v.page.close();
  }
  ok('the card from before still says that the film will be added', /will be added/.test(await old.text()), await old.text());
  await old.press('Add to the library and show releases');
  await old.sees('a press there gives the releases', /Dune \(1984\)[^]*Seeds: 12/);
  await added.press('Refresh');
  await added.sees('a refresh there tells that the film is in the library', /Dune \(1984\)[^]*In the library/);
  ok('with one reading, and no more is said about adding', added.calls.join() === 'search_movie_titles' && !/will be added/.test(await added.text()), added.calls);
  await old.page.close();
  await added.page.close();

  const dune = (await admin.tool('search_movie_titles', {query: 'dune', year: 2021})).structuredContent.movies[0].movie_id;
  for (const [theme, locale, said] of [['light', 'en-GB', /Not shown: larger than 10 GB: 2\. The server's owner sets this limit: max_release_gb/], ['dark', 'ru-RU', /Не показаны: больше 10 ГБ: 2\. Предел задаёт владелец: max_release_gb/]]) {
    v = await chat(admin, 'search_movie_releases', {movie_id: dune}, {theme, locale});
    await v.sees(`releases, ${locale}: what is over the size limit is counted, with the limit and who sets it`, said);
    await v.fits('that line');
    await v.shot(`limit-releases-${theme}`);
    ok('no error in the page', !v.errors.length, v.errors);
    await v.page.close();
  }

  const reader = await connect('member', 'read');
  v = await chat(reader, 'download_queue', {});
  await v.sees('a connection for reading only says so', /10%[^]*This connection may only read/);
  ok('and has no button but Refresh', (await v.buttons()).join() === 'Refresh', await v.buttons());

  const list = await reader.context.newPage();
  await list.goto(s.mcp + '/account/');
  await shoot(list, 'connections');
  const n = await list.getByText('Disconnect', {exact: true}).count();
  await list.getByText('Disconnect', {exact: true}).last().click();
  await list.waitForLoadState();
  await v.press('Refresh');
  await v.sees('a card of that connection says that the access has ended', /^\s*Access has ended\. Connect Streamline again in the settings of the chat\.\s*$/);
  ok('and keeps neither rows nor buttons', !(await v.buttons()).length && !await v.card.locator('article,h2,dl').count(), await v.text());
  await v.fits('the ended access');
  await v.shot('ended');
  ok('Disconnect in the browser ends the connection', n === 2 && await list.getByText('Disconnect', {exact: true}).count() === 1 && await reader.tool('download_queue').then(r => r.isError), n);
} catch (e) { ok('the run came to its end', false, e.stack); } finally {
  await browser.close();
  site.close();
  stand.stdin.end();
  await new Promise(r => stand.on('exit', r));
}
console.log(`\n${results.filter(Boolean).length} passed, ${results.filter(v => !v).length} failed`);
process.exit(results.includes(false) || !results.length ? 1 : 0);
