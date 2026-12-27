  // Used by both cards after the shared part: the list of releases, and a change
  // that is sent once.
  Object.assign(texts, {
    releases: ["Releases", "Релизы"],
    noReleases: ["No releases found", "Релизов не найдено"],
    sort: ["Sort by", "Сортировка"],
    only: ["Quality", "Качество"],
    all: ["Any", "Любое"],
    seeds: ["Seeds", "Сиды"],
    size: ["Size", "Размер"],
    quality: ["Quality", "Качество"],
    noQuality: ["Quality unknown", "Качество неизвестно"],
    noVoice: ["Translation unknown", "Перевод неизвестен"],
    reason: ["Reason:", "Причина:"],
    role: ["Nothing was changed: the role of your account in Streamline, or your API key, does not allow this.", "Ничего не изменено: этого не позволяет ваша роль или ваш API-ключ."],
    twin: ["another download of this title", "другая загрузка этого названия"],
    beside: ["may be complete and have the same files. Resume it, wait for its import, or remove one of them in Streamline.", "может быть завершена и иметь те же файлы. Продолжите её, дождитесь импорта или удалите одну в Streamline."],
    besideFailed: ["has failed and may have the same files. Retry its import or delete its history entry in Streamline.", "не удалась, но файлы могут быть те же. Повторите её импорт или удалите запись в истории Streamline."],
    noSeeds: ["nobody is sharing", "никто не раздаёт"],
    stale: ["This list is out of date. Refresh it and choose again.", "Список устарел. Обновите его и выберите снова."],
    dub: ["dubbed", "дубляж"],
    pro: ["professional voice-over", "проф. многоголосый"],
    two: ["two-voice", "двухголосый"],
    amateur: ["amateur voice-over", "любительский"],
    author: ["single author's voice", "авторский"],
    licence: ["licensed", "лицензия"],
    original: ["original track", "оригинал"],
    subs: ["subtitles", "субтитры"],
    trailer: ["Trailer", "Трейлер"],
    extended: ["Extended", "Расширенная версия"],
    director: ["Director's cut", "Режиссёрская версия"],
    theatrical: ["Theatrical", "Театральная версия"],
    unrated: ["Unrated", "Без цензуры"],
    remaster: ["Remastered", "Ремастер"],
    bonus: ["Extras", "Доп. материалы"],
    screen: ["Camera copy", "Запись с экрана"],
    bytes: [["MB", "GB"], ["МБ", "ГБ"]],
    skipped: ["Not shown:", "Не показаны:"],
    big: ["larger than", "больше"],
    odd: ["of unknown size", "неизвестного размера"],
    cap: ["The server's owner sets this limit: max_release_gb in the extension's settings.", "Предел задаёт владелец: max_release_gb в настройках расширения."]
  });

  // What a release name says about itself. Only known marks count, and most of
  // them only after the year, where the title has ended. The rest is unknown.
  const mark = words => new RegExp("(?:^|[^\\p{L}\\p{N}])(" + words + ")(?![\\p{L}\\p{N}])", "iu");
  const table = o => Object.entries(o).map(([k, words]) => [k, mark(words)]);
  const lines = /(?:^|[^\p{L}\p{N}])(2160|1440|1080|720|576|480)[piр](?![\p{L}\p{N}])/giu;
  const sources = table({"WEB-DLRip": "WEB-?DL-?Rip", "WEB-DL": "WEB-?DL", WEBRip: "WEB-?Rip", BDRemux: "(?:BD|Blu-?Ray|UHD)[ .-]?Remux", BDRip: "(?:BD|BR|Blu-?Ray)-?Rip",
    DVDRip: "DVD-?Rip", HDTVRip: "HDTV-?Rip", HDTV: "HDTV", HDRip: "HD-?Rip", TVRip: "(?:Sat|TV)-?Rip", DVDScr: "DVD-?Scr|Screener", CAMRip: "(?:HD)?CAM-?Rip|HD-?CAM", Telesync: "Telesync|HD-?TS",
    Remux: "Remux", "Blu-ray": "Blu-?Ray|BDMV", DVD: "DVD[59]?"});
  const shortSources = table({CAMRip: "CAM", Telesync: "TS"});
  const ranges = table({HDR: "HDR(?:10)?", "Dolby Vision": "Dolby[ .]?Vision|DV"});
  const voices = table({dub: "ДБ|Дубляж|Дублированный|Dub|Dubbed", pro: "ПМ|MVO|Профессиональный|Проф\\.? многоголосый", two: "ПД|DVO|Двухголосый", amateur: "ЛМ|ЛД|ЛО|Любительский", author: "АП|AVO|Авторский",
    licence: "Лицензия", original: "ОР|Оригинал|Original", subs: "СТ|Sub|Subs|Субтитры"});
  const codes = {D: "dub", P: "pro", "Р": "pro", P2: "two", "Р2": "two", L: "amateur", L1: "amateur", L2: "amateur", A: "author", "А": "author"};
  const studios = /(?:^|[^\p{L}\p{N}])(HDrezka|LostFilm|NewStudio|AlexFilm|Кубик в Кубе|Кураж-Бамбей|Jaskier|Red Head Sound|TVShows|Amedia|Пифагор|Невафильм|BaibaKo|ColdFilm|IdeaFilm|Novamedia|LE-Production|ViruseProject|Flarrow Films)(?![\p{L}\p{N}])/giu;
  const edition = {"3D": "3D|H-?SBS|H-?OU|Half-?(?:SBS|OU)", trailer: "Трейлер|Trailer|Тизер|Teaser"};
  const early = Object.entries(edition).map(([k, words]) => [k, new RegExp("(?:[\\[(:—–-]\\s*|official\\s|официальный\\s)(?:" + words + ")(?![\\p{L}\\p{N}])", "iu")]);
  const editions = table({...edition, extended: "Extended|Расширенная", director: "Director['’]?s[ .]Cut|Режисс[её]рская", theatrical: "Theatrical|Театральная", unrated: "Unrated|Uncut", remaster: "Remaster(?:ed)?|Ремастер",
    IMAX: "IMAX", "Open Matte": "Open[ .]Matte", bonus: "Bonus|Бонусы|Extras|Доп\\.? материалы"});
  function parse(name, field) {
    let at = /[(\[](?:19|20)\d\d(?!\d)/.exec(name);
    if (!at) for (const m of name.matchAll(/[\s._·-](?:19|20)\d\d(?=[\s._·,-]|$)/g)) at = m;
    const bar = name.indexOf("|"), head = at ? name.slice(0, at.index) : "";
    const tail = at ? name.slice(at.index + at[0].length) : name, info = at ? tail : bar < 0 ? "" : name.slice(bar);
    const found = (list, s) => list.filter(([, re]) => re.test(s)).map(([k]) => k);
    const given = /^(2160|1440|1080|720|576|480)[pi]?$/i.exec(field || ""), stated = given ? Number(given[1]) : /^4K$/i.test(field || "") ? 2160 : 0;
    const said = [...new Set([...name.matchAll(lines)].map(m => Number(m[1])))];
    // Two different resolutions in one name say nothing for sure.
    const height = said.length === 1 ? said[0] : said.length ? (said.includes(stated) ? stated : 0) : at && mark("4K").test(tail) ? 2160 : stated;
    const source = found(sources, tail)[0] || found(shortSources, info)[0];
    const voice = [], put = v => { if (!voice.includes(v)) voice.push(v); };
    if (bar >= 0) for (const piece of name.slice(bar + 1).split(/[|,]/)) {
      // "D", "P2" or "P-Studio".
      const m = /^([DPРLAА]|[PР]2|L[12])(?:-(.+))?$/u.exec(piece.trim());
      if (m) { put(codes[m[1]]); if (m[2]) put("=" + m[2]); }
    }
    for (const v of found(voices, info)) put(v);
    for (const m of info.matchAll(studios)) put("=" + m[1]);
    const tags = [...new Set([...found(early, head), ...found(editions, tail)])];
    if (source === "CAMRip" || source === "Telesync") tags.push("screen");
    return {height, source, range: found(ranges, info), voice, tags};
  }

  const quality = r => [r.height ? r.height + "p" : "", r.source, ...r.range].filter(Boolean).join(" · ") || t("noQuality");
  const word = v => v[0] === "=" ? v.slice(1) : texts[v] ? t(v) : v;
  const group = r => r.height ? r.height + "p" : "?";
  const bytes = v => v >= 1e9 ? num(v / 1e9, 1) + " " + t("bytes")[1] : num(v / 1e6, 1) + " " + t("bytes")[0];
  // What was left out: names with their numbers, and after a size limit who can change it.
  const over = gb => t("big") + " " + num(gb, 0) + " " + t("bytes")[1] + ":";
  const sized = o => !o ? [] : [[over(o.limit_gb), o.larger], [t("odd"), o.unknown_size]].filter(x => x[1] > 0);
  const unseen = (all, o) => all.length ? t("skipped") + " " + all.map(([name, n]) => name + " " + num(n, 0)).join(", ") + (o && o.larger ? ". " + t("cap") : "") : "";
  // An unknown number of seeds comes after the known ones and before none.
  const seeds = r => r.seeds ?? .5;
  const orders = {seeds: (a, b) => seeds(b) - seeds(a), size: (a, b) => b.size - a.size, quality: (a, b) => b.height - a.height || seeds(b) - seeds(a)};
  // Streamline's choices end after ten minutes, so this list ends a little before.
  const life = 540000;
  let sort = "seeds", only = "", picked = null;
  const go = document.createElement("button");
  go.id = "go";
  go.type = "button";
  // Null when a row cannot be read: a hidden row is not an absent one.
  const readReleases = all => {
    const out = all.map(v => v && typeof v.title === "string" && /^[A-Z2-7]{26}$/.test(v.id) && (v.seeders === undefined || int(v.seeders)) && v.size_bytes > 0 ?
      {id: v.id, title: v.title, seeds: v.seeders ?? null, size: v.size_bytes, ...parse(v.title, v.resolution)} : null);
    return out.includes(null) ? null : out;
  };
  $("sort").addEventListener("change", () => { sort = $("sort").value; draw(); });
  $("only").addEventListener("change", () => { only = $("only").value; draw(); });
  function options(id, all, value) {
    $(id).replaceChildren();
    for (const [key, text] of all) add($(id), "option", "", text).value = key;
    $(id).value = value;
  }
  function drawTools(all) {
    options("sort", ["seeds", "size", "quality"].map(k => [k, t(k)]), sort);
    const groups = [...new Set([...all].sort(orders.quality).map(group))];
    options("only", [["", t("all")], ...groups.map(g => [g, g === "?" ? t("noQuality") : g])], only);
    $("onlyBox").hidden = groups.length < 2;
    say($("sortName"), t("sort"));
    say($("onlyName"), t("only"));
  }
  function drawReleases(rows, all, act, choose) {
    if (act) { attrs(rows, {role: "radiogroup", "aria-label": t("releases")}); }
    [...all].sort(orders[sort]).filter(r => !only || group(r) === only).forEach((r, i) => {
      const box = add(rows, "article"), line = add(box, act ? "label" : "div");
      box.dataset.id = r.id;
      if (act) {
        const pick = add(line, "input");
        Object.assign(pick, {type: "radio", name: "release", checked: r.id === picked});
        pick.addEventListener("change", () => choose(r));
      }
      const facts = add(line, "span", "facts"), top = add(facts, "span");
      add(top, "b", "", quality(r));
      for (const tag of r.tags) add(top, "i", "tag " + (["3D", "trailer", "screen"].includes(tag) ? "warn" : "dim"), word(tag));
      add(facts, "span", r.voice.length ? "" : "dim", r.voice.length ? r.voice.map(word).join(", ") : t("noVoice"));
      const nums = add(facts, "span", "nums");
      add(nums, "b", "", bytes(r.size));
      add(nums, "span", r.seeds === 0 ? "bad" : "dim", t("seeds") + ": " + (r.seeds === null ? t("unsaid") : num(r.seeds, 0) + (r.seeds ? "" : ", " + t("noSeeds"))));
      add(facts, "span", "name dim", r.title).id = "r" + i;
    });
  }
  // The button and the state of the press belong next to the selected release.
  function drawPicked(rows, act, off, alone) {
    let mine = null;
    for (const box of rows.children) {
      if (!box.dataset.id) continue;
      if (box.dataset.id === picked) mine = box;
      box.className = box === mine ? "mine" : "";
      box.hidden = !!alone && box.dataset.id !== picked;
      for (const pick of box.querySelectorAll("input")) pick.disabled = off;
    }
    if (!mine) return go.remove();
    if (act && go.parentNode !== mine) {
      attrs(go, {"aria-describedby": mine.querySelector(".name").id});
      mine.append(go);
    }
    if ($("say").parentNode !== mine) mine.append($("say"));
  }

  // A change is sent once. An answer that says that nothing was done allows another
  // try; no answer, or one this page does not know, is an unknown result.
  const change = (name, args) => send(name, {...args, confirm: true});
  async function send(name, args) {
    let r;
    const writes = !name.startsWith("download_");
    // The chat may ask the person first, so this waits longer than a read. A call
    // to a tool that is not there changed nothing.
    try { r = await ask("tools/call", {name, arguments: args}, 120000); } catch (e) { end(null, e, writes); return {end: [-32601, -32602].includes(e.code) ? "refused" : "unknown", why: ""}; }
    end(r, null, writes);
    heed(r);
    if (r && !r.isError && r.structuredContent) return {end: "done", data: r.structuredContent};
    return judge(textOf(r));
  }
  // What the texts of the server say about a change that failed. cards_test.go
  // checks these texts against the server.
  function judge(text) {
    // If the chat drops the codes of the switches, the text still names them.
    const named = Object.entries({server: "they are off for this whole server", account: "they are off for this API key's account", connection: "this connection was allowed to read only"}).filter(([, s]) => text.includes(s)).map(([k]) => k);
    if (/^WRITES_OFF\b/.test(text)) { if (!off.length) off = named.length ? named : ["unknown"]; return {end: "off"}; }
    const never = /^NOT_(?:CANCELLABLE|REPLACEABLE): /.exec(text);
    if (never) return {end: "never", why: text.slice(never[0].length).replace(/; nothing was changed$/, "")};
    if (/ (?:IS|may be) monitored,/.test(text)) return {end: "monitored"};
    if (/not known whether|unconfirmed|did not confirm the cancellation|refused to add the|added it is not certain/.test(text)) return {end: "unknown"};
    if (/choice is invalid, expired or already used|[;,] (?:search|ask for the alternatives) again\b/.test(text)) return {end: "stale"};
    if (/this API key is read-only|role of this API key's account is too low|does not allow this for this API key/.test(text)) return {end: "role"};
    if (/nothing was (?:started|changed)|the download was not cancelled:|left as it was|^download (?:was not found|is held)|already exists in the download client|^configure a default/.test(text)) return {end: "refused", why: text.replace(/; nothing was changed$/, "").replace(/^nothing was changed[,:] /, "")};
    return {end: "unknown"};
  }
  // A text is a key, or a key with further ones and the words of the server. A plus stands
  // for the sentence with which several texts begin. The server's longest refusals, those beside
  // another download of the title, are written for a model, so a card has shorter words for them.
  const words = why => {
    const m = /another download of this title( \(id \d+\))? (has finished|has failed|left|is unfinished)/.exec(why);
    return m ? t("twin") + (m[1] || "").replace("id", "ID") + " " + t(m[2] === "has failed" ? "besideFailed" : "beside") : why;
  };
  const tell = s => typeof s === "string" ? t(s) : [s.key, ...s.and || []].map(k => t(k).replace("+", () => t("begun") + " ")).join(" ") + (s.why ? " " + t("reason") + " " + words(s.why) : "");
