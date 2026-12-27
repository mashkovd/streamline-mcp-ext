  // Shared by both cards: host messages, language, theme, size, the state of
  // downloads and the switches for changes. It only reads; the changes are in
  // card_controls.js and in the page.
  // A page adds its own texts under names that are not taken here.
  // Each text in English and in Russian.
  const texts = {
    downloading: ["Downloading", "Скачивается"],
    paused: ["Paused", "На паузе"],
    stalled: ["No data from peers", "Нет данных от раздающих"],
    error: ["Download error", "Ошибка загрузки"],
    held: ["Needs attention", "Требует внимания"],
    importing: ["Moving to the library", "Переносится в библиотеку"],
    completed: ["In the library", "В библиотеке"],
    failed: ["Failed", "Не удалось"],
    pending: ["Starting", "Запускается"],
    dismissed: ["Removed from the queue", "Убрано из очереди"],
    moving: ["Downloaded, waiting for the move to the library", "Скачано, ждёт переноса в библиотеку"],
    speed: ["Speed", "Скорость"],
    left: ["Time left", "Осталось"],
    refresh: ["Refresh", "Обновить"],
    loading: ["Loading", "Загрузка"],
    empty: ["No active downloads of films or series", "Активных загрузок фильмов и сериалов нет"],
    checked: ["Checked at", "Проверено в"],
    id: ["Download ID", "Download ID"],
    progress: ["Progress", "Прогресс"],
    ended: ["Access has ended. Connect Streamline again in the settings of the chat.", "Доступ закончился. Подключите Streamline заново в настройках чата."],
    undone: ["Nothing was changed by the last press.", "Последнее нажатие ничего не изменило."],
    failure: ["Could not refresh. The data may be out of date.", "Не удалось обновить. Данные могли устареть."],
    unplayed: ["Whether it can be played was not checked", "Можно ли это смотреть, не проверялось"],
    check: ["Check in Jellyfin", "Проверить в Jellyfin"],
    checking: ["Checking in Jellyfin", "Проверяется в Jellyfin"],
    plays: {
      ready: ["Ready to play in Jellyfin. Whether your device can play it was not checked.", "Готово к просмотру в Jellyfin. Подойдёт ли это вашему устройству, не проверялось."],
      not_ready: ["Not ready to play.", "К просмотру не готово."],
      unknown: ["It is not known whether Jellyfin can play it.", "Неизвестно, можно ли это смотреть в Jellyfin."],
      not_configured: ["Jellyfin is not set up in this extension.", "Jellyfin в этом расширении не настроен."]},
    because: {
      not_downloaded: ["It is not downloaded.", "Это не скачано."],
      downloading: ["The download has not finished.", "Загрузка не закончена."],
      importing: ["It is downloaded, but not in the library yet.", "Скачано, но ещё не в библиотеке."],
      import_failed: ["It was downloaded, but Streamline could not move it to the library. Its history has the reason.", "Скачано, но Streamline не смог перенести это в библиотеку. Причина в его истории."],
      download_failed: ["The last download failed or was rejected.", "Последняя загрузка не удалась или отклонена."],
      download_or_import_failed: ["The last download failed, or was not moved to the library. Streamline's history has the reason.", "Последняя загрузка или её перенос не удались. Причина есть в истории Streamline."],
      file_not_registered: ["It was downloaded once, but Streamline has no file for it now.", "Было скачано, но файла у Streamline сейчас нет."],
      history_unreadable: ["The download history could not be read.", "Не удалось прочитать историю загрузок."],
      store_failed: ["The extension could not use its own database.", "Расширение не открыло свою базу данных."],
      file_missing: ["Streamline does not find its file on the disk.", "Streamline не находит файл на диске."],
      not_in_jellyfin: ["Jellyfin does not list it yet, or took it for another title.", "Jellyfin его ещё не видит или принял за другое."],
      no_source: ["Jellyfin lists it, but without a file.", "Jellyfin его видит, но без файла."],
      other_file: ["Jellyfin lists it with another file: the new one is not scanned yet, or the folders differ.", "В Jellyfin у него другой файл: новый ещё не найден, или папки не совпадают."],
      queue_unreadable: ["The download queue could not be read.", "Не удалось прочитать очередь загрузок."],
      path_hidden: ["Streamline does not tell your account where the file is.", "Streamline не сообщает вам, где лежит файл."],
      no_provider_id: ["Streamline has no provider ID for it.", "У Streamline нет для него ID провайдера."],
      jellyfin_unanswered: ["Jellyfin did not answer.", "Jellyfin не ответил."],
      jellyfin_refused: ["Jellyfin refused the key of this extension.", "Jellyfin не принял ключ этого расширения."],
      jellyfin_unreadable: ["Jellyfin's answer was incomplete. Check again.", "Ответ Jellyfin неполный. Повторите проверку."],
      jellyfin_waiting: ["Your earlier checks got no answer from Jellyfin. Try again in five minutes.", "Jellyfin не ответил на ваши прошлые проверки. Попробуйте через пять минут."],
      jellyfin_too_slow: ["Jellyfin's library took too long to read.", "Библиотека Jellyfin читалась слишком долго."]},
    unsaid: ["unknown", "неизвестно"],
    season: ["Season", "Сезон"],
    episode: ["episode", "серия"],
    off: {
      server: ["Changes are switched off on this server. Whoever runs Streamline can switch them on in its configuration file.", "На этом сервере изменения выключены. Владелец может включить их в конфигурации Streamline."],
      account: ["Changes are switched off for your account. An administrator can switch them on in Streamline: Settings, Users, your user, Extensions.", "Для вашей учётной записи изменения выключены. Включить их может администратор в Streamline: Settings, Users, ваш пользователь, Extensions."],
      connection: ["This connection may only read. To allow changes, disconnect it and connect again.", "Это подключение только для чтения. Чтобы разрешить изменения, создайте его заново."],
      unknown: ["It could not be checked whether you may make changes. Refresh to check again.", "Не удалось проверить, можно ли вам что-то менять. Обновите карточку."]},
    h: ["h", "ч"],
    m: ["min", "мин"],
    s: ["s", "с"],
    units: [["B/s", "KB/s", "MB/s", "GB/s"], ["Б/с", "КБ/с", "МБ/с", "ГБ/с"]]
  };
  const every = 10000, later = 30000, fast = 2 * 60000, until = 15 * 60000;
  const root = document.documentElement, body = document.body, $ = id => document.getElementById(id), int = Number.isInteger, json = JSON.stringify, focused = () => document.activeElement;
  const waiting = new Map(), ui = "ui/notifications/";
  let lang = "en", locale = "en", zone, next = 1, canCall = false, busy = false, closed = false, timer;
  let wanted = null, items = null, checked = null, note = "loading", opened = Date.now();
  let started = false, seen = true, height = 0;
  // The chat has closed the card. The access has ended, and what that says about a
  // change. After either of them nothing is sent.
  let shut = false, ended = false, doubt = "";
  // The role of the account may start downloads, but not change them.
  let tied = false;
  // Downloads whose removal was confirmed to this card.
  const cut = new Set();
  let reading = null, acting = false, acted = false, renew = false, pressing = 0, off = [], jelly = false, barred = false, cause = "";

  const said = pair => (pair.split ? pair.split("|") : pair)[lang === "ru" ? 1 : 0], t = key => said(texts[key]);
  const post = msg => parent.postMessage({jsonrpc: "2.0", ...msg}, "*");
  const ask = (method, params, wait = 45000) => new Promise((done, fail) => {
    const id = next++;
    const late = setTimeout(() => { waiting.delete(id); fail(new Error("timeout")); }, wait);
    waiting.set(id, {done, fail, late});
    post({id, method, params});
  });
  const add = (parent, tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    parent.append(e);
    return e;
  };
  const click = (e, press) => e.addEventListener("click", press);
  const attrs = (e, all) => { for (const k in all) e.setAttribute(k, String(all[k])); };
  // The disabled property would take the keyboard focus away.
  const block = (e, off) => attrs(e, {"aria-disabled": !!off});
  const num = (v, digits) => new Intl.NumberFormat(locale, {maximumFractionDigits: digits}).format(v);
  const speed = v => {
    let i = 0;
    while (v >= 1000 && i < 3) { v /= 1000; i++; }
    return num(v, i > 1 ? 1 : 0) + " " + t("units")[i];
  };
  const left = s => {
    const h = Math.floor(s / 3600), m = Math.floor(s % 3600 / 60);
    if (h) return h + " " + t("h") + " " + m + " " + t("m");
    return m ? m + " " + t("m") + " " + Math.floor(s % 60) + " " + t("s") : Math.floor(s) + " " + t("s");
  };
  // A release name is "Title · Other title (2025) details". Without a year it stays whole.
  const split = name => {
    const m = /^(.+?)\s*[(\[]((?:19|20)\d\d)[)\]]\s*(.*)$/.exec(name);
    if (!m) return [name, ""];
    const names = m[1].split(/\s+[·|]\s+/);
    return [names[0] + " (" + m[2] + ")", [names.slice(1).join(" · "), m[3]].filter(Boolean).join(" · ")];
  };

  // Told once per height, and only after the handshake.
  function size() {
    const now = Math.ceil(root.getBoundingClientRect().height);
    if (!started || shut || closed && !ended || now === height) return;
    height = now;
    post({method: ui + "size-changed", params: {height}});
  }

  function button(parent, press, cls) {
    const b = add(parent, "button", cls);
    b.type = "button";
    click(b, () => { if (b.getAttribute("aria-disabled") !== "true") press(); });
    return b;
  }
  const say = (e, text) => { if (e.textContent !== text) e.textContent = text; };

  // A row keeps its place and its elements while its download is listed, and an
  // unchanged part stays as it is. So a refresh takes neither the focus nor a
  // selected text.
  const nodes = new Map();
  let blank;
  function drawList() {
    guard();
    const list = $("list"), rows = items ? page.rows(items) : [];
    for (const [id, n] of nodes) if (!rows.some(it => it.id === id)) { page.leave(n); n.box.remove(); nodes.delete(id); }
    rows.forEach((it, i) => {
      let n = nodes.get(it.id);
      if (!n) {
        nodes.set(it.id, n = {box: document.createElement("article")});
        n.info = add(n.box, "div");
        n.play = playPart(n.box, () => n.it.target);
      }
      n.it = it;
      const key = json([it, lang, locale]);
      if (key !== n.key) { n.key = key; n.info.replaceChildren(); drawInfo(n.info, it); }
      n.play(it, it.status === "completed" && it.jellyfin === "unknown" ? t("unplayed") : "");
      if (list.children[i] !== n.box) {
        const focus = focused(), inside = n.box.contains(focus);
        list.insertBefore(n.box, list.children[i] || null);
        if (inside) focus.focus();
      }
      drawRow(n, it);
    });
    if (blank) blank.remove();
    if (items && !rows.length) blank = add(list, "p", "", t("empty"));
  }
  const runs = it => ["downloading", "paused", "stalled", "error"].includes(it.status);
  function drawInfo(box, it) {
    const [name, rest] = split(it.title), bare = page.named ? page.named(it) : 0;
    box.className = bare ? "info bare" : "info";
    if (it.mark) add(box, "p", "dim", t(it.mark));
    if (!bare) add(box, "h2", "", name).id = "q" + it.id;
    const done = it.progress >= 1, moving = done && it.status === "downloading", live = runs(it);
    const tone = {error: "bad", failed: "bad", paused: "warn", stalled: "warn", held: "warn", absent: "warn", dismissed: "dim", removed: "dim", completed: "ok"}[it.status] || "on";
    add(box, "p", "state " + tone, t(moving ? "moving" : it.status));
    if (it.progress !== undefined) {
      // Never round an unfinished download up to 100.
      const pct = done ? 100 : Math.floor(it.progress * 1000) / 10;
      add(box, "p", "percent", num(pct, 1) + (lang === "ru" ? " %" : "%"));
      const bar = add(box, "div", "bar " + tone);
      attrs(bar, {role: "progressbar", "aria-label": t("progress"), "aria-valuemin": 0, "aria-valuemax": 100, "aria-valuenow": pct});
      add(bar, "span").style.width = pct + "%";
    } else if (live) add(box, "p", "dim", t("progress") + ": " + t("unsaid"));
    if (live || it.size && it.status !== "removed") {
      const facts = add(box, "dl"), fact = (k, v) => { const d = add(facts, "div"); add(d, "dt", "", t(k)); add(d, "dd", "", v); };
      if (it.status === "downloading" && !done) {
        fact("speed", it.speed === undefined ? t("unsaid") : speed(it.speed));
        // The service sends 0 when it has no estimate.
        fact("left", it.eta > 0 ? left(it.eta) : t("unsaid"));
      }
      fact("size", it.size ? bytes(it.size) : t("unsaid"));
    }
    if (rest && bare < 2) add(box, "p", "tech dim", rest);
    if (it.id) add(box, "p", "tech dim", t("id") + ": " + it.id);
  }

  // What Jellyfin said about a title and when, by the arguments of the question. It
  // only reads, so it works with changes switched off and beside a running step. One
  // question at a time, so that a silent Jellyfin does not hold up the whole server.
  const plays = new Map();
  let line = Promise.resolve();
  const target = v => {
    const whole = (...all) => all.every(n => int(n) && n >= 0);
    return whole(v.movie_id) ? {movie_id: v.movie_id} : whole(v.series_id, v.season, v.episode) ? {series_id: v.series_id, season: v.season, episode: v.episode} : null;
  };
  const readPlay = d => d && Object.hasOwn(texts.plays, d.status) ? {status: d.status, reason: d.reason, why: d.explanation, at: stamp(d.checked_at)} : null;
  function checkPlay(args) {
    const key = json(args);
    if (closed || !canCall || plays.get(key) === "checking") return;
    plays.set(key, "checking");
    line = line.then(async () => {
      if (closed) return;
      let got;
      try { got = readPlay(await load("get_playback_status", args)); } catch (e) { got = {status: "unknown", why: e.why}; }
      plays.set(key, {status: "unknown", ...got, at: got && got.at || new Date()});
      if (!closed) draw();
    });
  }
  // What has arrived is asked about once by itself, and all of it when the person
  // refreshes: an older verdict must not pass for a new one.
  function checkArrived(all) {
    const now = jelly && canCall && !closed ? [...nodes.values()].map(n => n.it.target).filter(it => it && (all || !plays.has(json(it)))) : [];
    now.forEach(checkPlay);
    return now.length > 0;
  }
  const playText = p => p === "checking" ? t("checking") : said(texts.plays[p.status]) + (Object.hasOwn(texts.because, p.reason) ? " " + said(texts.because[p.reason]) : p.why && p.status === "unknown" ? " " + t("reason") + " " + p.why.replace(/\.?$/, ".") : "") +
    (p.status === "not_configured" ? "" : " " + time(p.at));
  const playTone = p => p === "checking" ? "dim" : {ready: "ok", not_ready: "warn", unknown: "warn"}[p.status] || "dim";
  // A text and a button that stay where they are, so a new state takes no focus.
  function playPart(box, args) {
    const text = add(box, "p"), b = button(box, () => { checkPlay(args()); draw(); }, "quiet");
    attrs(text, {role: "status"});
    return (it, none) => {
      const got = it.target && plays.get(json(it.target));
      say(text, got ? playText(got) : none);
      text.className = got ? playTone(got) : "dim";
      text.hidden = !text.textContent;
      b.hidden = !jelly || !canCall || closed || !it.target;
      block(b, got === "checking");
      say(b, t("check"));
    };
  }

  // Nothing moves between the press of a pointer and its release.
  function release() {
    if (!pressing) return;
    clearTimeout(pressing);
    pressing = 0;
    draw();
  }
  // Another day needs its date: the chat may be an old one.
  function time(d) {
    const day = d => new Intl.DateTimeFormat("en", {dateStyle: "short", timeZone: zone}).format(d);
    const style = day(d) === day(new Date()) ? {} : {dateStyle: "medium"};
    return t("checked") + " " + new Intl.DateTimeFormat(locale, {...style, timeStyle: "medium", timeZone: zone}).format(d);
  }
  function draw() {
    if (pressing) return;
    root.lang = lang;
    if (ended) { say($("note"), t("ended") + (doubt ? " " + t(doubt) : "")); return size(); }
    drawList();
    if (checkArrived()) drawList();
    say($("note"), !note ? "" : cause && note !== "loading" ? t(note).replace(/\.?$/, ". ") + t("reason") + " " + cause : t(note));
    say($("checked"), checked ? time(checked) : "");
    const b = $("refresh");
    b.hidden = !canCall || closed || !page.refreshable();
    block(b, busy || acting);
    say(b, t(busy ? "busy" : "refresh"));
    page.draw();
    refocus();
    size();
  }

  // Whether an answer (r) or an error (e) says that the connection has ended: "own" in
  // the words of the server, which looks at that before anything else, or "chat" in what
  // the chat makes of a 401. A tool of the server may name a 401 of something else.
  // TestCardsKnowTheEndOfAccess holds these words against the server.
  const no401 = /\bHTTP 401\b|\bstatus(?: code)?:? 401\b|\b401:? Unauthorized\b|\binvalid_token\b/i;
  function refuses(r, e) {
    if (e) return e.code === 401 || no401.test(e.message) ? "chat" : "";
    if (!r || !r.isError) return "";
    const text = textOf(r), hint = r._meta && r._meta["mcp/www_authenticate"];
    return /^(?:this connection has ended: connect again|Streamline does not accept (?:this API key|the API key of this connection: if this stays so, connect again))$/.test(text) || /error="invalid_token"/.test(hint) ? "own" : no401.test(text) && !text.includes("Streamline") ? "chat" : "";
  }
  // Of a card without access nothing stays but these words. An answer that comes later
  // does not count. changing: it was the answer to a change.
  function end(r, e, changing) {
    const how = closed ? "" : refuses(r, e);
    if (!how) return;
    doubt = doubts() || page.unsure && page.unsure() || changing && how === "chat" ? "unsure" : changing ? "undone" : "";
    closed = ended = true;
    clearTimeout(timer);
    const at = $("note"), focus = focused() !== body;
    at.className = "warn";
    attrs(at, {tabindex: -1});
    $("list").closest("main").replaceChildren(at);
    draw();
    if (focus) at.focus();
  }

  const states = new Set(["downloading", "paused", "stalled", "error", "held", "importing", "completed", "failed", "pending", "dismissed"]);
  const row = v => !!v && states.has(v.status) && typeof v.title === "string" && int(v.id) &&
    {id: v.id, title: v.title, status: v.status, jellyfin: v.jellyfin, target: v.status === "completed" ? target(v) : null, speed: v.download_speed >= 0 ? Number(v.download_speed) : undefined, eta: Number(v.eta) || 0, size: v.size_bytes > 0 ? Number(v.size_bytes) : 0,
      progress: typeof v.progress === "number" ? Math.min(1, Math.max(0, v.progress)) : undefined};
  const stamp = v => { const d = new Date(typeof v === "string" ? v : NaN); return isNaN(d) ? null : d; };

  // Returns false when the answer holds no download data. The chat may deliver a
  // stored answer again, so only the card's own call (live) counts as checked now.
  function take(result, live) {
    const data = result && !result.isError && result.structuredContent;
    if (!data) return false;
    if (Array.isArray(data.items)) {
      const rows = data.items.map(row);
      // An item this page cannot read is not an absent item.
      if (rows.includes(false)) return false;
      items = rows.filter(it => wanted === null || it.id === wanted);
      checked = stamp(data.refreshed_at) || (live ? new Date() : null);
      return true;
    }
    const one = row({...data, id: data.download_id});
    if (!one) return false;
    wanted = one.id;
    items = [one];
    checked = live ? new Date() : null;
    return true;
  }
  // Every answer says what keeps this person from making changes. A chat that
  // drops this loses only the notice: the server refuses by itself.
  const heed = r => {
    const meta = r && r._meta || {}, codes = meta["streamline/off"], on = meta["streamline/jellyfin"];
    if (typeof on === "boolean") jelly = on;
    if (Array.isArray(codes)) {
      off = codes.map(c => Object.hasOwn(texts.off, c) ? c : "unknown");
      tied = meta["streamline/control"] === false;
    }
  };
  const offText = () => [...new Set(off)].map(c => said(texts.off[c])).join(" ");
  const textOf = r => { const part = (r && Array.isArray(r.content) ? r.content : []).find(c => c && c.type === "text"); return part ? String(part.text) : ""; };
  const call = async (name, args) => {
    let r;
    try { r = await ask("tools/call", {name, arguments: args}); } catch (e) { end(null, e); throw e; }
    end(r);
    heed(r);
    if (!r || r.isError || !r.structuredContent) throw Object.assign(new Error("tool"), {why: textOf(r)});
    return r;
  };
  const load = async (name, args) => (await call(name, args)).structuredContent;
  const active = () => (items || []).some(it => ["downloading", "stalled", "importing", "pending"].includes(it.status));

  // Reads only: this never changes a download.
  async function refresh() {
    if (busy || acting || closed || !canCall) return;
    const asked = renew;
    renew = false;
    if (await (reading = reread()) && asked) { checkArrived(true); draw(); }
    plan();
  }
  // Tells whether the queue could be read.
  async function reread() {
    busy = true;
    draw();
    let fresh = false;
    try {
      const queue = await call("download_queue", {}), id = wanted;
      if (closed) return;
      let answer = queue;
      if (id !== null && !(queue.structuredContent.items || []).some(it => it.id === id)) {
        // A download that this card has removed has no record. The server says "not found"
        // only when it has read the queue and the whole history.
        const was = (items || []).find(it => it.id === id);
        try { answer = cut.has(id) ? null : await call("download_status", {download_id: id}); } catch (e) { if (!was || !/^download not found or history expired$/.test(e.why)) throw e; answer = null; }
        if (closed) return;
        if (!answer) {
          items = [{...was, status: cut.has(id) ? "removed" : "absent", progress: undefined}];
          checked = new Date();
        }
      }
      if (answer && !take(answer, true)) throw new Error("data");
      await page.after();
      if (closed) return;
      fade();
      note = cause = "";
      fresh = true;
    } catch (e) {
      if (closed) return;
      note = "failure";
      cause = e.why || "";
    }
    busy = false;
    draw();
    return fresh;
  }
  // One press at a time. The flag is set before anything is sent, so a second
  // press finds it. A press during a refresh waits for its end, so that it is
  // decided on the newest state.
  async function act(step) {
    if (acting || closed || !canCall) return;
    acting = acted = true;
    clearTimeout(timer);
    const from = focused();
    draw();
    await reading;
    if (closed) return;
    await step();
    if (closed) return;
    acting = false;
    draw();
    // The pressed button may be gone now.
    let e = from;
    while (e && e !== body && !e.hidden) e = e.parentNode;
    if (from !== body && e !== body && [from, body].includes(focused())) lost();
    plan();
  }

  function plan() {
    clearTimeout(timer);
    if (closed || acting || !canCall || document.hidden || !seen || note || !(active() || page.expects())) return;
    const age = Date.now() - opened;
    if (age < until) timer = setTimeout(refresh, age < fast ? every : later);
  }
  function context(c) {
    if (!c) return;
    if (c.theme) root.dataset.theme = c.theme === "dark" ? "dark" : "light";
    if (c.locale) {
      try { locale = Intl.getCanonicalLocales(String(c.locale))[0]; } catch { locale = "en"; }
      lang = locale.toLowerCase().startsWith("ru") ? "ru" : "en";
    }
    if (c.timeZone) {
      try { new Intl.DateTimeFormat("en", {timeZone: c.timeZone}); zone = c.timeZone; } catch { zone = undefined; }
    }
  }

  // A page calls this last, after it has defined its own part (page).
  function start(name) {
    addEventListener("message", ev => {
      const m = ev.data;
      if (ev.source !== parent || !m || m.jsonrpc !== "2.0") return;
      if (m.method === undefined) {
        const w = waiting.get(m.id);
        if (!w) return;
        waiting.delete(m.id);
        clearTimeout(w.late);
        return m.error ? w.fail(Object.assign(new Error(String(m.error.message)), {code: m.error.code})) : w.done(m.result);
      }
      if (ended && /tool-/.test(m.method)) return;
      switch (m.method) {
        case ui + "tool-input":
          return page.input(m.params && m.params.arguments || {});
        case ui + "tool-result":
          if (!acted) {
            heed(m.params);
            // The switches and the role have words of their own.
            const text = m.params && m.params.isError ? textOf(m.params) : "", {end} = judge(text);
            barred = barred || end === "role";
            cause = ["off", "role"].includes(end) ? "" : text;
          }
          page.result(m.params);
          // It may be a stored one, from before the chat was connected again. So the card
          // asks by itself, and only the answer to that ends it.
          if (!acted && refuses(m.params)) { if (canCall) page.check(); else end(m.params); }
          return;
        case ui + "tool-cancelled":
          note = "unreadable";
          return draw();
        case ui + "host-context-changed":
          context(m.params);
          return draw();
        case "ui/resource-teardown":
          shut = closed = true;
          clearTimeout(timer);
          for (const w of waiting.values()) clearTimeout(w.late);
          waiting.clear();
          return post({id: m.id, result: {}});
        case "ping":
          return post({id: m.id, result: {}});
        default:
          if (m.id !== undefined) post({id: m.id, error: {code: -32601, message: "Method not found"}});
      }
    });
    click($("refresh"), () => { if (!busy && !acting) { opened = Date.now(); renew = true; page.refresh(); } });
    document.addEventListener("visibilitychange", plan);
    document.addEventListener("pointerdown", () => { clearTimeout(pressing); pressing = setTimeout(release, 3000); });
    // The click comes after these.
    for (const end of ["pointerup", "pointercancel"]) document.addEventListener(end, () => { if (pressing) setTimeout(release, 0); });
    new ResizeObserver(size).observe(root);
    // A card scrolled out of view does not spend the calls of the others.
    new IntersectionObserver(all => {
      const now = all[all.length - 1].isIntersecting;
      if (now !== seen) { seen = now; plan(); }
    }).observe(root);

    root.dataset.theme = matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
    context({locale: navigator.language});
    draw();
    ask("ui/initialize", {protocolVersion: "2026-01-26", appInfo: {name, version: "1"}, appCapabilities: {}}).then(r => {
      context(r && r.hostContext);
      canCall = !!(r && r.hostCapabilities && r.hostCapabilities.serverTools);
      post({method: ui + "initialized"});
      started = true;
      draw();
      page.ready();
    }, () => { if (note === "loading") { note = "unreadable"; draw(); } });
  }
