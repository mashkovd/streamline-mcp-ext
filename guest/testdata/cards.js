// Drives both cards with made-up answers. TestCardPages runs it after page.js.
// What the server says when a change fails, and what a card makes of it. The Go
// test looks for each part of these texts in the server's sources.
const ROLE = "the role of this API key's account is too low: ", READONLY = "this API key is read-only: use a full-scope key", STALE = "release choice is invalid, expired or already used; search again";
const MAYSHARE = "Both may write to files of the same name, and these would be deleted too";
const UNSURE = ["Streamline does not show for certain that another download of this title (id ", "8", ") is unfinished. ", MAYSHARE, ". Try it when download_queue shows a speed for the other one, which control_download can resume if it is paused, or when that has been imported. If neither gets any data,", " the user can look which files both have, and remove one of them in the download client or in Streamline's web UI"];
const FAILED = ["another download of this title (id %d) has failed, and its files may still be there. ".replace("%d", "8"), MAYSHARE, ". It can go once the import of the other one was retried and has worked, or its entry was deleted from Streamline's history because nobody needs its files: an administrator can do both in Streamline's web UI"];
const LEFT = ["another download of this title (id %d) left the queue during this call, and Streamline does not tell how it ended. ".replace("%d", "8"), MAYSHARE, ". Try again"];
const HISTORY = "the download history could not be read, and another download of this title may have left files there";
const SAYS = [
  ["unknown", "dispatch unconfirmed, check the queue before any further action"],
  ["unknown", "it is not known whether the download was cancelled: look at the queue before any further action"],
  ["unknown", "Streamline did not confirm the cancellation and the download is still in the queue. Its torrent and files may be deleted already: look at the queue and in the download client before repeating it"],
  ["unknown", "the download left Streamline's queue during this call: it was cancelled, by this call or another one, or its title was deleted from the library. In that case its torrent may still be in the download client, paused or running: tell the user to look there"],
  ["unknown", "it is not known whether the ", "movie", " was added (", "Streamline's API did not answer: check the extension setting \"api\" and that it is in \"hosts\"", "): it is not in the library now, but the request may still be at work, and then it will be monitored. Check the library and the ", "TMDB", " ID before trying again"],
  ["unknown", "it is not known whether the download was ", "pause", "d", " (", "Streamline failed to handle the request (HTTP ", "500", ")", "): look at download_queue before trying again"],
  ["unknown", "it is not known whether the download was ", "resume", "d", " (", "Streamline's answer could not be read", "): look at download_queue before trying again"],
  ["unknown", "it is not known whether the download was ", "resume", "d", " (", "something else answered in Streamline's place (HTTP ", "302", ")", "): look at download_queue before trying again"],
  ["unknown", "it is not known whether the download was ", "pause", "d", " (", "Streamline's API did not answer: check the extension setting \"api\" and that it is in \"hosts\"", "): look at download_queue before trying again"],
  ["monitored", "the ", "movie", " was added with library ID ", "5", " and IS monitored, so Streamline may download it by itself: turning monitoring off was not confirmed ("],
  ["monitored", "the ", "movie", " was added with library ID ", "5", " and may be monitored, so Streamline may download it by itself: turning monitoring off was not confirmed (", "x", "), and the library could not be read. Look in Streamline"],
  ["monitored", "the ", "movie", " is in the library with library ID ", "5", " and ", "IS monitored, so Streamline may download it by itself", ". Whether this call added it is not certain (", "x", "), so its monitoring was left as it was"],
  ["unknown", "it is not known whether the ", "movie", " was added (", "x", "), and the library could not be read (", "x", "); if it is in the library, it may be monitored: check before trying again"],
  ["unknown", "Streamline could not register the ", "movie", ", and it is not in the library: check the ", "TMDB", " ID before trying again"],
  ["monitored", "the ", "movie", " is in the library with library ID ", "5", " and ", "IS monitored, so Streamline may download it by itself", ". Whether this call added it is not certain (", READONLY, "), so its monitoring was left as it was", ": if nobody wants it, turn it off in Streamline"],
  ["unknown", "the ", "movie", " is in the library with library ID ", "5", " and ", "is not monitored", ". Whether this call added it is not certain (", READONLY, "), so its monitoring was left as it was"],
  ["unknown", "Streamline refused to add the ", "movie", ": ", READONLY, ". Whether it is in the library could not be read ("],
  ["unknown", "it is not known whether the download was ", "pause", "d", " (", "a refusal came that Streamline is not known to give (HTTP ", "403", "), so something else may have sent it", "): look at download_queue before trying again"],
  ["stale", STALE], ["stale", "the release link has expired; search again"], ["stale", "the wanted episodes have changed since the search; nothing was started, search again"],
  ["stale", "the title has changed since the search; nothing was changed, ask for the alternatives again"], ["stale", "Streamline was too slow to answer, so the download was not started; search again"],
  ["role", "nothing was started", ": ", READONLY], ["role", "nothing was changed, could not ", "resume", " the download", ": ", ROLE, "admin role required"], ["role", "nothing was changed", ": ", "Streamline does not allow this for this API key"],
  ["refused", "the title is no longer available; nothing was started"], ["refused", "release already exists in the download client"], ["refused", "not enough space on the download disk; nothing was started"],
  ["refused", "Streamline rejected this release; nothing was started, choose another"], ["refused", "cannot verify payload within the limit of ", "10 GB", ", nothing was started", "; choose another release"], ["refused", "the files of this release are together larger than the limit of ", "10 GB", ", nothing was started; choose another release. ", "Whoever runs Streamline can change this limit with"],
  ["refused", "this release is larger than the limit of ", "10 GB", ", nothing was started; choose another release. ", "in the settings of the extension \"mcp\" in Streamline's configuration file and a restart. It cannot be changed from the chat"],
  ["refused", "the release choice could not be read; nothing was started"], ["refused", "configure a default ", "movie", " quality profile first"],
  ["refused", "Streamline did not reach the download client, so the download could not be replaced; nothing was changed"], ["refused", "nothing was started", ": ", "Streamline refused the request as invalid", "; the old download was left as it was"],
  ["refused", "nothing was changed, could not ", "pause", " the download", ": ", "Streamline refused: it conflicts with the present state"], ["refused", "nothing was changed, the ", "movie", " was not registered", ": ", "too many requests or failed sign-ins: try again later"],
  ["refused", "download was not found"], ["refused", "download is held for an import decision"], ["refused", "the download is neither in the queue nor in the history: it was cancelled already or never existed; nothing was changed"],
  ["refused", "the download was not cancelled: Streamline could not show that it read the torrent after the stop, so it may have finished", ". If its torrent is no longer in that client, an administrator can remove the entry in Streamline's web UI", ". If its client had only kept it waiting in a queue of its own, this call has paused it: resume it then, and cancel it once it shows as downloading"],
  ["refused", "the download was not cancelled: its progress fell when it was started, so its client is checking its files again or no longer has the torrent, and it is not known how far it is", ". If its torrent is no longer in that client, an administrator can remove the entry in Streamline's web UI", ". ", "It may be running now: control_download can pause it"],
  ["refused", "the download was not cancelled: it is in an error, and Streamline could not show that it is unfinished. Tell the user to look at it in its download client", ". It was not started again, so it may be paused now"],
  ["never", "NOT_CANCELLABLE: ", "another download of this title has finished and is still in the queue. ", MAYSHARE, ". It can go once the other one has been imported"],
  ["refused", "the download was not cancelled: ", ...UNSURE],
  ["refused", "nothing was changed: ", ...UNSURE],
  ...[FAILED, LEFT, [HISTORY, ": ", "Streamline's answer could not be read"]].flatMap(all => [["refused", "the download was not cancelled: ", ...all], ["refused", "nothing was changed: ", ...all]]),
  ["refused", "the download was not cancelled: its download client was too slow to stop it, so it may have finished", ". ", "It may have been left paused: control_download can resume it"],
  ["refused", "the download was not cancelled: Streamline was too slow, and there was no time left to see whether it has finished. Try again"],
  ["refused", "the download was not cancelled: could not read its torrent in the built-in client", ": ", "Streamline's answer could not be read"],
  ["refused", "the download was not cancelled: the built-in client is still checking its files, so it is not known how far it is. Try again later"],
  ["refused", "the download was not cancelled", ": ", "Streamline does not list its download client"], ["role", "the download was not cancelled", ": ", ROLE, "admin role required"],
  ["never", "NOT_CANCELLABLE: ", "it has finished downloading and is being imported", "; nothing was changed"], ["never", "NOT_REPLACEABLE: ", "it is already finished; nothing was changed"],
  ["off", "WRITES_OFF: changes and release searches are not allowed here, nothing was done; ", "they are off for this whole server", "; and ", "they are off for this API key's account", "; and ", "this connection was allowed to read only"]];
const A = "A".repeat(26), B = "B".repeat(26), C = "C".repeat(26);
const data = o => ({content: [], structuredContent: o});
const refuse = (text, off) => ({isError: true, content: [{type: "text", text}], ...(off ? {_meta: {"streamline/off": off}} : {})});
const closed = off => o => ({...data(o), _meta: {"streamline/off": off}});
const release = (id, title, more) => ({id, title, size_bytes: 4e9, seeders: 5, ...more});
const dune = {releases: [
  release(A, "Дюна · Dune (2021) WEB-DL 1080p | D, P | Лицензия", {seeders: 7, size_bytes: 8.4e9}),
  release(B, "Дюна · Dune (2021) BDRip 720p", {seeders: 90, size_bytes: 2.1e9}),
  release(C, "Дюна · Dune [Трейлер] (2021) HDR", {seeders: 0, size_bytes: 9e7})]};
const movies = {movies: [
  {title: "Dune", year: 2021, tmdb_id: 11, movie_id: 3, already_added: true},
  {title: "<img src=x>", year: 1984, tmdb_id: 12, already_added: false},
  {title: "Dune 3", year: 0, tmdb_id: 13}]};
const JUDGE = html => { const at = html.indexOf("function judge("); return new Function("off", html.slice(at, html.indexOf("let words=", at)) + "return judge;")([]); };
const running = {id: 77, title: "Дюна · Dune (2021) BDRip 720p", status: "downloading", progress: .25, download_speed: 5e6, eta: 100};
const queue = (...items) => () => data({items, refreshed_at: "2026-12-25T12:00:00Z"});
const film = async (o, shown = dune, args = {movie_id: 3}) => { const c = await load(PAGES.film, o); if (args) c.input(args); await c.result(data(shown)); return c; };
// Sorted by seeds, the first row is B.
const pressed = async o => { const c = await film(o); await c.pick(0); await c.press(c.go()); return c; };
const locked = async c => { const n = c.writes().length; await c.press(c.go()); await c.press(c.go()); await c.pass(20 * 60000); await c.press(c.go()); ok(c.writes().length === n, "sent again"); };
const blocked = c => ok(c.go().getAttribute("aria-disabled") === "true", "download is enabled");

scenes.releases = async () => {
  const c = await film();
  same(c.rows().map(r => r.dataset.id), [B, A, C]);
  has(c, "1080p · WEB-DL"); has(c, "dubbed, professional voice-over, licensed"); same(c.rows()[1].querySelector(".nums").children.map(e => e.textContent), ["8.4 GB", "Seeds: 7"]);
  has(c, "HDR"); has(c, "Translation unknown"); has(c, "Trailer"); has(c, "Seeds: 0, nobody is sharing");
  has(c, dune.releases[0].title); has(c, "nine minutes");
  ok(!c.go(), "a button without a choice");
  await c.choose("sort", "size"); same(c.rows().map(r => r.dataset.id), [A, B, C]);
  await c.choose("sort", "quality"); same(c.rows().map(r => r.dataset.id), [A, B, C]);
  await c.pick(0); ok(c.go().closest("#rows article").dataset.id === A, "the button is in another row");
  await c.choose("only", "720p"); same(c.rows().map(r => r.dataset.id), [B]);
  ok(!c.go(), "a button without its row");
  await c.choose("only", "?"); same(c.rows().map(r => r.dataset.id), [C]);
  await c.locale("ru-RU"); has(c, "Качество неизвестно".slice(0, 8)); has(c, "Трейлер"); has(c, "никто не раздаёт");
  same(c.calls, []);
};
scenes["nothing is sent by drawing, choosing or a second delivery"] = async () => {
  const c = await film();
  await c.pick(1); await c.pick(2); await c.result(data(dune)); await c.pass(3600000);
  same(c.calls, []);
  // Delivered again, the same choices are as old as before.
  await c.result(data(dune)); await c.pick(0); has(c, "out of date"); blocked(c);
  const d = await film(); await d.pass(300000); await d.result(data(dune)); await d.pick(0); hasNot(d, "out of date"); await d.pass(241000); blocked(d);
  await d.result(data({releases: [release("D".repeat(26), "Dune (2021)")]})); await d.pick(0); ok(d.go().getAttribute("aria-disabled") === "false", "a new list is old");
};
scenes["the row decides, not its place"] = async () => {
  const c = await film({answer: {start_movie_download: () => data({movie_id: 3, download_id: 77}), download_queue: queue(running, {...running, id: 5, title: "Other"})}});
  await c.pick(1); await c.choose("sort", "size"); await c.press(c.go());
  same(c.writes(), ["start_movie_download " + JSON.stringify({choice_id: A, confirm: true})]);
  has(c, "The download was started."); has(c, "25%"); hasNot(c, "Other"); same(c.rows().map(r => r.dataset.id), [A]);
  const reads = c.calls.length;
  await c.pass(30000); same(c.calls.length, reads + 3);
  await c.pass(3600000); ok(c.calls.length < reads + 45, "refresh has no end: " + c.calls.length);
  await locked(c);
};
scenes["a finished download is not an unknown start"] = async () => {
  for (const [locale, sent, jellyfin, not] of [["en-US", "The download was started.", "Whether it can be played was not checked", "not known"], ["ru-RU", "Загрузка запущена.", "Можно ли это смотреть, не проверялось", "Неизвестно"]]) {
    const c = await pressed({locale, answer: {start_movie_download: () => data({movie_id: 3, download_id: 77}), download_queue: queue(), download_status: () => data({download_id: 77, title: "Dune (2021)", status: "completed", jellyfin: "unknown"})}});
    has(c, sent); has(c, jellyfin); hasNot(c, not);
  }
};
// One name has one meaning: shared code would show the text of the page.
scenes["texts of a page do not replace shared ones"] = async () => {
  for (const [name, html] of Object.entries(PAGES)) {
    const at = html.indexOf("let texts={"), all = new Function(html.slice(at, html.indexOf("},every=", at) + 1) + ";return texts;")();
    let own = 0;
    for (const m of html.matchAll(/Object\.assign\(texts,(\{[\s\S]*?\})\);/g)) for (const [k, v] of Object.entries(new Function("return " + m[1])())) { own++; ok(!(k in all), name + " redefines " + k); all[k] = v; }
    // Each in both languages, also inside a group.
    const pair = (v, k) => (v = v.split ? v.split("|") : v, Array.isArray(v)) ? ok(v.length === 2 && v.every(x => x && typeof x === typeof v[0]), name + " lacks a language of " + k) : Object.entries(v).forEach(([key, x]) => pair(x, k + "." + key));
    ok(own, name + " has no texts"); pair(all, "texts");
  }
};
scenes["one press while in flight"] = async () => {
  const c = await film({answer: {start_movie_download: () => "never", download_queue: queue()}});
  await c.pick(0); const b = c.go(); b.focus(); b.on.click(); b.on.click(); await tick();
  await c.press(b); blocked(c); has(c, "Starting the download");
  ok(c.doc.activeElement === b, "focus lost"); ok(c.radios().every(r => r.disabled), "another row can be chosen");
  await c.result(data(dune)); same(c.writes().length, 1);
  // No answer at all.
  await c.pass(121000); has(c, "It is not known whether the download started"); has(c, "No active downloads"); blocked(c);
  await locked(c);
};
for (const [name, answer] of Object.entries({
  "host error": () => { throw 1; }, unconfirmed: () => refuse("dispatch unconfirmed, check the queue before any further action"),
  "a text it does not know": () => refuse("The user did something else."), empty: () => ({}), nothing: () => null}))
  scenes["unknown result: " + name] = async () => {
    const c = await pressed({answer: {start_movie_download: answer, download_queue: queue(running)}});
    has(c, "It is not known"); has(c, "Download ID: 77"); blocked(c); await locked(c);
  };
scenes["unknown result, seen in the queue later"] = async () => {
  for (const answer of [() => { throw 1; }, () => refuse("dispatch unconfirmed, x")]) {
    const c = await pressed({answer: {start_movie_download: answer, download_queue: queue()}});
    has(c, "No active downloads"); c.answer.download_queue = queue(running); await c.pass(10000); has(c, "Download ID: 77"); blocked(c);
    c.answer.download_queue = queue(); await c.pass(3600000); ok(c.calls.length < 45, "refresh has no end"); same(c.writes().length, 1);
  }
};
scenes["the texts of the server"] = async () => {
  for (const html of Object.values(PAGES)) { const judge = JUDGE(html); for (const [end, ...parts] of SAYS) same([parts.join(""), judge(parts.join("")).end], [parts.join(""), end]); same(judge("x").end, "unknown"); same(judge("").end, "unknown"); }
};
scenes["started, but not found in the queue"] = async () => {
  const c = await pressed({answer: {start_movie_download: () => data({movie_id: 3, dispatched_at: "x", note: "the download was started, but"}), download_queue: queue(running, {...running, id: 5, title: "Other"})}});
  has(c, "The download was started, but it is not certain which one in the queue it is."); has(c, "Other"); hasNot(c, "not known whether"); hasNot(c, "season pack"); blocked(c); await locked(c);
  // A pack that is started once more for other episodes joins the download that runs.
  for (const [locale, says] of [["en-US", "A season pack that was loading already takes in the new episodes."], ["ru-RU", "Пакет сезона, который уже скачивался, взял новые серии к себе."]]) {
    const d = await film({locale, answer: {start_series_download: () => data({series_id: 5, season: 1, note: "x"}), download_queue: queue(running)}}, {series_id: 5, series_title: "Show", ...dune}, {series_id: 5, season: 1}); await d.pick(0); await d.press(d.go()); has(d, says);
  }
};
scenes["nothing was started"] = async () => {
  let n = 0;
  const c = await pressed({answer: {start_movie_download: () => n++ ? refuse(STALE) : refuse("not enough space on the download disk; nothing was started"), download_queue: queue()}});
  has(c, "Nothing was started or added. Reason: not enough space on the download disk"); hasNot(c, "not known");
  await c.press(c.go()); same(c.writes().length, 2); has(c, "used or out of date"); blocked(c);
};
scenes["refused by role and by the switches"] = async () => {
  for (const [r, says] of [[refuse("nothing was started: " + READONLY, []), "your API key, does not allow this"], [refuse("WRITES_OFF: x", ["server"]), "switched off on this server"], [refuse("WRITES_OFF: x", ["account"]), "An administrator can switch them on"],
    [refuse("WRITES_OFF: x", ["connection"]), "connect again"], [refuse("WRITES_OFF: x"), "could not be checked"], [refuse("WRITES_OFF: x; they are off for this API key's account: x"), "An administrator can switch them on"], [refuse("WRITES_OFF: x; they are off for this whole server: x"), "switched off on this server"], [refuse("WRITES_OFF: x", ["new"]), "could not be checked"]]) {
    const c = await pressed({answer: {start_movie_download: () => r}}); has(c, says); hasNot(c, "not known"); hasNot(c, "was started."); same(c.writes().length, 1);
    if (r.content[0].text.startsWith("WRITES")) { ok(!c.go(), "still offered"); same(c.radios().length, 0); }
    const d = await film({answer: {add_movie_to_library: () => r}}, movies, {query: "dune"});
    await d.press(d.$("rows").querySelectorAll("button")[1]); has(d, says); hasNot(d, "not known"); same(d.writes().length, 1);
  }
};
scenes["with changes switched off a card shows data only"] = async () => {
  for (const [code, says] of [["server", "Whoever runs Streamline"], ["account", "Settings, Users"], ["connection", "may only read"]]) {
    const c = await load(PAGES.film, {}); c.input({query: "dune"}); await c.result(closed([code])(movies));
    has(c, "Dune (2021)"); has(c, says); hasNot(c, "in the chat"); same(c.$("rows").querySelectorAll("button").length, 0); same(c.calls, []);
    // Nor may the text send the person to the chat for what the server refuses there.
    for (const shown of [{series: [{title: "Show", year: 2024, tvdb_id: 4, series_id: 5}]}, dune]) { const s = await load(PAGES.film, {tools: shown !== dune}); await s.result(closed([code])(shown)); has(s, says); hasNot(s, "in the chat"); }
    const d = await load(PAGES.card, {answer: {download_queue: () => closed([code])({items: [running], refreshed_at: "2026-12-25T12:00:00Z"})}}); await d.result(closed([code])({items: [running]}));
    has(d, "25%"); has(d, says); same(d.$("list").querySelectorAll("button").filter(b => b.shown()).length, 0); ok(d.$("refresh").shown(), "refresh"); same(d.writes(), []);
  }
  const both = await load(PAGES.card, {tools: true, locale: "ru-RU", answer: {download_queue: () => closed(["server", "account"])({items: []})}}); await both.result(closed(["server", "account"])({items: []})); has(both, "На этом сервере изменения выключены"); has(both, "Для вашей учётной записи");
};
scenes["an unknown number of seeds is not zero"] = async () => {
  const some = {releases: [release(A, "Dune (2021) A", {seeders: 0}), release(B, "Dune (2021) B", {seeders: undefined}), release(C, "Dune (2021) C", {seeders: 1})]};
  const c = await film({}, some); same(c.rows().map(r => r.dataset.id), [C, B, A]); same(c.rows().map(r => r.querySelector(".nums").textContent), ["4 GB Seeds: 1", "4 GB Seeds: unknown", "4 GB Seeds: 0, nobody is sharing"]);
  await c.locale("ru-RU"); has(c, "Сиды: неизвестно");
  const d = await card({download_alternatives: () => data({...offer, releases: some.releases.slice(1)})}); await d.act("Replace", 77); has(d, "Seeds: unknown"); hasNot(d, "nobody is sharing");
  has(await film({}, {releases: [release(A, "x", {seeders: "9"})]}), "There is no list in this answer");
};
scenes["a role refusal takes the buttons of the titles card away"] = async () => {
  const low = () => refuse("movie release search failed: " + ROLE + "member role required", []);
  for (const [i, answer] of [[0, {search_movie_releases: low}], [1, {add_movie_to_library: () => refuse("nothing was changed, the movie was not registered: " + READONLY, [])}]]) {
    const c = await film({answer}, movies, {query: "dune"}); const b = c.$("rows").querySelectorAll("button")[i]; b.focus(); await c.press(b);
    has(c, "the role of your account"); hasNot(c, "Try again"); hasNot(c, "in the chat"); same(c.$("rows").querySelectorAll("button").length, 0); same(c.calls.length, 1); ok(c.doc.activeElement === c.$("title"), "focus lost"); has(c, "Dune (2021)");
  }
  const d = await pressed({answer: {start_movie_download: () => refuse("nothing was started: " + ROLE + "member role required", [])}}); has(d, "the role of your account"); ok(!d.go() && !d.radios().length, "still offered");
};
scenes["a clear refusal to add is not an unknown add"] = async () => {
  const c = await film({answer: {add_movie_to_library: () => refuse("nothing was changed, the movie was not registered: Streamline refused the request as invalid", [])}}, movies, {query: "dune"});
  await c.press(c.$("rows").querySelectorAll("button")[1]); has(c, "Nothing was started or added. Reason: the movie was not registered"); hasNot(c, "not known"); hasNot(c, "out of date");
};
scenes["the reason of an error is shown"] = async () => {
  const none = "no aired episode is wanted there: it is unknown to Streamline";
  const c = await load(PAGES.film, {locale: "ru-RU", answer: {search_series_releases: () => refuse(none, [])}}); c.input({series_id: 5, season: 1, episode: 1}); await c.result(refuse(none, []));
  has(c, "В этом ответе нет списка. Причина: " + none); await c.press(c.$("refresh")); has(c, "Поиск не удался. Причина: " + none);
  for (const [r, says] of [[refuse("WRITES_OFF: x; they are off for this whole server: x"), "switched off on this server"], [refuse("movie release search failed: " + READONLY), "your API key, does not allow this"]]) { const e = await load(PAGES.film, {}); e.input({movie_id: 3}); await e.result(r); has(e, says); hasNot(e, "Streamline says"); }
  const d = await load(PAGES.card, {answer: {download_queue: () => refuse("could not read the download queue: x")}}); await d.result(refuse("download not found or history expired")); has(d, "No download data in this answer. Reason: download not found");
  await d.press(d.$("refresh")); has(d, "could not read the download queue: x"); hasNot(d, "history expired"); d.answer.download_queue = queue(running); await d.press(d.$("refresh")); has(d, "25%"); hasNot(d, "Streamline says");
};
scenes["a malformed context spoils nothing"] = async () => {
  for (const bad of [{}, [], 5, "", "x_y", null]) { const c = await film(); await c.context({locale: bad, timeZone: "Asia/Tokyo", theme: 7}); has(c, "Seeds: 7"); await c.press(c.$("refresh")); has(c, "Seeds: 7"); }
};
scenes["switched off and on while a card is open"] = async () => {
  const c = await card(); await c.act("Remove", 77);
  c.answer.download_queue = () => closed(["account"])({items: two}); await c.pass(10000); ok(!c.btn("Yes, remove") && !c.btn("Pause", 77), "still offered"); has(c, "An administrator can switch them on"); same(c.writes(), []);
  c.answer.download_queue = () => closed([])({items: two}); await c.press(c.$("refresh")); ok(c.btn("Pause", 77), "not offered again"); hasNot(c, "An administrator");
};
scenes["out of date"] = async () => {
  let found = dune;
  const c = await pressed({answer: {start_movie_download: () => refuse(STALE), download_queue: queue(), search_movie_releases: () => data(found)}});
  has(c, "used or out of date. This press started nothing. The queue has no download with this name, but"); blocked(c); await c.press(c.go()); same(c.writes().length, 1);
  await c.pick(1); has(c, "This list is out of date. Refresh it"); hasNot(c, "started nothing"); blocked(c);
  found = {releases: [release(C, "Dune (2021) BDRip 1080p")]};
  await c.press(c.$("refresh")); same(c.calls[c.calls.length - 1], 'search_movie_releases {"movie_id":3}');
  same(c.rows().map(r => r.dataset.id), [C]); hasNot(c, "out of date"); hasNot(c, "nine minutes");
  await c.pick(0); await c.press(c.go()); ok(c.writes()[1].includes(C), "old choice");
};
scenes["out of date, but the queue has it"] = async () => {
  const c = await pressed({answer: {start_movie_download: () => refuse(STALE), download_queue: queue(running)}});
  has(c, "already in the queue"); has(c, "Download ID: 77"); blocked(c); await locked(c);
  const d = await pressed({answer: {start_movie_download: () => refuse(STALE), download_queue: () => refuse("x")}});
  has(d, "The queue could not be checked");
};
scenes["a list gets old"] = async () => {
  const c = await film({answer: {search_movie_releases: () => refuse("x")}});
  await c.pick(0); await c.pass(541000); has(c, "out of date"); blocked(c); await c.press(c.go()); same(c.calls, []);
  await c.press(c.$("refresh")); has(c, "The search failed."); same(c.rows().length, 3); blocked(c);
};
// The check in Jellyfin: offered only where it is set up, and only "ready" is called ready.
const jelly = (o, on = true) => ({...data(o), _meta: {"streamline/off": [], "streamline/jellyfin": on}});
const verdict = (status, reason) => ({status, reason, explanation: "words of the server", checked_at: "2026-12-25T12:00:00Z"});
const checks = c => c.doc.body.querySelectorAll("button").filter(b => b.shown() && /^(Check in Jellyfin|Проверить в Jellyfin)$/.test(b.textContent));
scenes["check in Jellyfin: titles"] = async () => {
  let said = verdict("not_ready", "not_in_jellyfin"), go;
  const answer = {get_playback_status: () => new Promise(done => { go = () => done(jelly({movie_id: 3, ...said})); }), search_movie_releases: () => data(dune)};
  const c = await load(PAGES.film, {answer}); c.input({query: "dune"}); await c.result(jelly(movies));
  same(checks(c).length, 1); same(c.calls, []);
  const b = checks(c)[0]; b.focus(); b.on.click(); await tick(); await c.press(checks(c)[0]);
  same(c.calls, ['get_playback_status {"movie_id":3}']); has(c, "Checking in Jellyfin"); hasNot(c, "Ready to play");
  go(); await tick(); has(c, "Not ready to play. Jellyfin does not list it yet"); ok(c.doc.activeElement === checks(c)[0], "focus lost");
  said = verdict("ready", "server_ready"); await c.press(checks(c)[0]); go(); await tick(); has(c, "Ready to play in Jellyfin. Whether your device can play it was not checked."); hasNot(c, "Not ready");
  said = verdict("unknown", "something new"); await c.press(checks(c)[0]); go(); await tick(); has(c, "It is not known whether Jellyfin can play it. Reason: words of the server"); hasNot(c, "Ready to play in"); same(c.writes(), []);
  await c.locale("ru-RU"); has(c, "Неизвестно, можно ли это смотреть в Jellyfin."); has(c, "Проверить в Jellyfin");
  for (const [o, meta] of [[{answer}, false], [{answer}, undefined], [{answer, tools: false}, true]]) { const d = await load(PAGES.film, o); d.input({query: "dune"}); await d.result({...data(movies), _meta: {"streamline/off": [], "streamline/jellyfin": meta}}); same(checks(d).length, 0); has(d, "Dune (2021)"); }
  // It reads, so it stays with changes switched off.
  const e = await load(PAGES.film, {answer}); await e.result({...jelly(movies), _meta: {"streamline/off": ["server"], "streamline/jellyfin": true}}); same(checks(e).length, 1); same(e.$("rows").querySelectorAll("button").length, 1);
};
scenes["check in Jellyfin: an answer that says nothing"] = async () => {
  for (const [r, says] of [[() => { throw 1; }, "It is not known"], [() => refuse("could not read the movie: x"), "Reason: could not read the movie: x"], [() => jelly({}), "It is not known"], [() => jelly({status: "fine"}), "It is not known"], [() => jelly(verdict("not_configured", "not_configured"), false), "Jellyfin is not set up"]]) {
    const c = await load(PAGES.film, {answer: {get_playback_status: r}}); await c.result(jelly(movies)); await c.press(checks(c)[0]); has(c, says); hasNot(c, "eady to play"); hasNot(c, "undefined"); has(c, "Dune (2021)");
  }
};
scenes["check in Jellyfin: downloads"] = async () => {
  const done = more => ({download_id: 77, title: "Dune (2021)", status: "completed", jellyfin: "unknown", ...more});
  const at = async (more, answer = {}) => { const c = await load(PAGES.card, {answer: {download_queue: () => jelly({items: [], refreshed_at: "2026-12-25T12:00:00Z"}), download_status: () => jelly(done(more)), ...answer}}); c.input({download_id: 77}); await c.result(jelly(done(more))); return c; };
  const asks = c => c.calls.filter(x => x.startsWith("get_playback_status"));
  // Asked by itself once, not with every reading of the list, and again when the person refreshes or presses the button. The newest verdict counts, whichever way it turns.
  let said = verdict("not_ready", "not_in_jellyfin"), c = await at({movie_id: 3, playback: verdict("unknown", "not_asked")}, {get_playback_status: () => jelly(said)});
  same(asks(c), ['get_playback_status {"movie_id":3}']); has(c, "Not ready to play. Jellyfin does not list it yet, or took it for another title. Checked at 12:00:00"); hasNot(c, "was not checked"); same(checks(c).length, 1);
  await c.pass(20 * 60000); same(asks(c).length, 1); has(c, "another title. Checked at 12:00:00");
  said = {...verdict("ready", "server_ready"), checked_at: "2026-12-25T12:20:00Z"}; await c.press(c.$("refresh")); same(asks(c).length, 2); has(c, "Ready to play in Jellyfin. Whether your device can play it was not checked. Checked at 12:20:00"); hasNot(c, "Not ready");
  said = verdict("not_ready", "file_missing"); await c.press(c.$("refresh")); has(c, "Not ready to play. Streamline does not find its file"); hasNot(c, "Ready to play in");
  said = verdict("unknown", "jellyfin_unanswered"); await c.press(checks(c)[0]); same(asks(c).length, 4); has(c, "It is not known whether Jellyfin can play it. Jellyfin did not answer."); hasNot(c, "Not ready");
  // The list cannot be read: the old verdict stays, with its own time.
  c.answer.download_queue = () => refuse("x"); await c.press(c.$("refresh")); same(asks(c).length, 4); has(c, "Jellyfin did not answer. Checked at 12:00:00");
  c = await at({series_id: 5, season: 0, episode: 2}, {get_playback_status: () => jelly(verdict("not_ready", "no_source"))}); same(asks(c), ['get_playback_status {"series_id":5,"season":0,"episode":2}']); has(c, "without a file");
  // A verdict in a download's answer is not used: nobody has asked yet.
  c = await at({movie_id: 3, jellyfin: "ready", playback: verdict("ready", "server_ready")}, {get_playback_status: () => "never"}); has(c, "Checking in Jellyfin"); hasNot(c, "Ready to play");
  c = await at({series_id: 5, season: 1, note: "x"}); same(checks(c).length, 0); has(c, "Whether it can be played was not checked");
  c = await load(PAGES.card, {answer: {download_queue: () => refuse("x")}}); await c.result(jelly(done({movie_id: 3}), false)); same(checks(c).length, 0); has(c, "Whether it can be played was not checked");
  c = await at({movie_id: 3, status: "downloading", jellyfin: undefined}); same(checks(c).length, 0);
  // Seen to its end in the queue card.
  let left = [running];
  const d = await load(PAGES.card, {answer: {download_queue: () => jelly({items: left, refreshed_at: "2026-12-25T12:00:00Z"}), download_status: () => jelly(done({movie_id: 3})), get_playback_status: () => jelly(verdict("ready", "server_ready"))}});
  await d.result(jelly({items: [running], refreshed_at: "2026-12-25T12:00:00Z"})); await d.press(d.$("refresh")); same(checks(d).length, 0); left = []; await d.press(d.$("refresh")); has(d, "In the library"); has(d, "Ready to play in Jellyfin."); same(checks(d).length, 1);
  same(d.calls.slice(-3).map(x => x.split(" ")[0]), ["download_queue", "download_status", "get_playback_status"]);
};
scenes["check in Jellyfin: several arrive at once"] = async () => {
  const rows = [5, 6, 7].map(id => ({...running, id})), go = [];
  let left = rows;
  const c = await load(PAGES.card, {answer: {download_queue: () => jelly({items: left, refreshed_at: "2026-12-25T12:00:00Z"}), download_status: a => jelly({download_id: a.download_id, title: "x", status: "completed", jellyfin: "unknown", movie_id: a.download_id}),
    get_playback_status: () => new Promise(done => go.push(() => done(jelly(verdict("ready", "server_ready")))))}});
  await c.result(jelly({items: rows, refreshed_at: "2026-12-25T12:00:00Z"})); left = []; await c.press(c.$("refresh"));
  // One after the other, so that a silent Jellyfin does not take all that the server can do at a time.
  for (let i = 1; i <= 3; i++) { same(go.length, i); same(c.text().split("Checking in Jellyfin").length - 1, 4 - i); go[i - 1](); await tick(); }
  same(c.text().split("Ready to play in Jellyfin").length - 1, 3);
};
scenes["add, then releases"] = async () => {
  const add = a => data({id: 9, movie_id: 9, tmdb_id: a.tmdb_id, title: "x", year: 1984, monitored: false});
  const c = await film({answer: {add_movie_to_library: add, search_movie_releases: () => data(dune), download_queue: queue(running), start_movie_download: () => data({movie_id: 9, download_id: 77})}}, movies, {query: "dune"});
  has(c, "Dune (2021)"); has(c, "In the library"); has(c, "Not in the library"); has(c, "Adding a film downloads nothing."); has(c, "<img src=x> (1984)");
  same(c.calls, []);
  const b = c.$("rows").querySelectorAll("button");
  // One short label. That a press adds the film is said in the row, and in the whole name of the button.
  same(b.map(x => x.textContent), ["Show releases", "Show releases", "Show releases"]);
  same(b.map(x => x.getAttribute("aria-label")), [undefined, "Add to the library and show releases", "Add to the library and show releases"]);
  same(c.rows().map(x => x.querySelector("p").textContent), ["In the library", "Not in the library · will be added", "Not in the library · will be added"]);
  b[1].on.click(); b[1].on.click(); b[2].on.click(); await tick();
  same(c.calls, ['add_movie_to_library {"tmdb_id":12,"confirm":true}', 'search_movie_releases {"movie_id":9}']);
  ok(c.doc.activeElement === c.$("title"), "focus"); same(c.$("title").textContent, "<img src=x> (1984)"); same(c.rows().length, 3);
  await c.press(c.$("back")); same(c.$("rows").querySelectorAll("button").map(x => x.textContent).slice(0, 2), ["Show releases", "Show releases"]);
  await c.press(c.$("rows").querySelectorAll("button")[0]); same(c.calls[2], 'search_movie_releases {"movie_id":3}');
  same(c.writes().length, 1);
};
// The mark of the server, never a guess: of two films with the name that was asked for neither comes first.
const found = marked => ({movies: [{title: "Blade Runner 2049", year: 2017, tmdb_id: 21, movie_id: 5}, {title: "Blade Runner", year: 1982, tmdb_id: 22, ...(marked ? {exact_match: true} : {})}, {title: "Blade Runner: Black Out 2022", year: 2017, tmdb_id: 23}]});
const names = c => c.rows().map(r => r.querySelector("h3").textContent);
scenes["the exact title first, the others folded"] = async () => {
  const c = await film({answer: {search_movie_releases: () => data(dune), add_movie_to_library: () => refuse("nothing was changed, the movie was not registered: x", []), search_movie_titles: () => data(found(true))}}, found(true), {query: "blade runner"});
  const fold = () => c.$("fold"), open = () => fold().getAttribute("aria-expanded");
  same(names(c), ["Blade Runner (1982)"]); same(c.rows()[0].className, "film top"); same(fold().textContent, "Other titles: 2"); same(open(), "false"); has(c, "Adding a film downloads nothing.");
  fold().focus(); await c.press(fold()); same(names(c), ["Blade Runner (1982)", "Blade Runner 2049 (2017)", "Blade Runner: Black Out 2022 (2017)"]); same(open(), "true"); ok(c.doc.activeElement === fold(), "focus lost");
  await c.locale("ru-RU"); same(fold().textContent, "Другие названия: 2"); same(open(), "true"); ok(c.doc.activeElement === fold(), "focus lost by drawing again");
  has(c, "Нет в библиотеке · будет добавлен"); same(c.rows()[2].querySelector("button").getAttribute("aria-label"), "Добавить в библиотеку и показать релизы"); await c.locale("en");
  // What was said about a title is not folded away, and the way back leads to the same list.
  await c.press(c.rows()[2].querySelector("button")); has(c, "Nothing was started or added."); await c.press(fold()); same(names(c), ["Blade Runner (1982)", "Blade Runner: Black Out 2022 (2017)"]); has(c, "Nothing was started or added.");
  await c.press(fold()); await c.press(c.rows()[1].querySelector("button")); same(c.$("title").textContent, "Blade Runner 2049 (2017)"); await c.press(c.$("back")); same(names(c).length, 3);
  await c.press(c.$("refresh")); same(names(c).length, 3); await c.press(fold()); same(names(c), ["Blade Runner (1982)"]);
  for (const [shown, args] of [[found(false), {query: "blade runner", year: 1982}], [{movies: found(true).movies.map(m => ({...m, exact_match: true}))}, {}], [{movies: found(true).movies.map(m => ({...m, exact_match: "true"}))}, {}]]) { const d = await film({}, shown, args); same(names(d)[0], "Blade Runner 2049 (2017)"); same(d.rows().length, 3); ok(!d.$("fold"), "folded without a mark"); }
  const one = await film({}, {movies: [found(true).movies[1]]}); same(one.rows()[0].className, "film top"); ok(!one.$("fold"), "nothing to fold");
  const tv = await film({}, {series: [{title: "Fargo Stories", year: 2001, tvdb_id: 1}, {title: "Fargo", year: 2014, tvdb_id: 2, exact_match: true}]}, {query: "fargo"}); same(names(tv), ["Fargo (2014)"]); same(tv.$("fold").textContent, "Other titles: 1"); has(tv, "Not in the library"); hasNot(tv, "will be added");
};
scenes.posters = async () => {
  const good = "https://image.tmdb.org/t/p/w342/v1tRXZ4JtD2Iv6fj_kPvT-4G.jpg", img = e => e.querySelectorAll("img").map(x => x.src);
  const with_ = (url, more) => ({movies: [{title: "Dune", year: 2021, tmdb_id: 11, movie_id: 3, poster_url: url, ...more}]});
  for (const bad of [undefined, "", 5, "http://image.tmdb.org/t/p/w342/a.jpg", "https://image.tmdb.org.evil.test/t/p/w342/a.jpg", "https://evil.test/https://image.tmdb.org/t/p/w342/a.jpg", "https://image.tmdb.org/a.jpg", "https://image.tmdb.org/t/p/../../a.jpg", "https://image.tmdb.org@evil.test/t/p/w342/a.jpg", "https://image.tmdb.org/t/p/w342/a.jpg?x=1", "https://image.tmdb.org/t/p/w342/a.jpg\nx"]) {
    const c = await film({}, with_(bad)); same([bad, img(c.rows()[0])], [bad, []]); same(c.rows()[0].querySelectorAll(".art").length, 1); has(c, "Dune (2021)");
  }
  const answer = {search_movie_releases: () => data(dune), start_movie_download: () => data({movie_id: 3, download_id: 77}), download_queue: queue(running)};
  const c = await film({answer}, with_(good), {query: "dune"}); same(img(c.rows()[0]), [good]); same(c.rows()[0].querySelector("img").alt, ""); ok(!c.$("art").shown(), "a poster of a list");
  // The same picture in the heads of the releases and of the started download.
  await c.press(c.rows()[0].querySelector("button")); same(img(c.$("art")), [good]); ok(c.$("art").shown(), "head");
  await c.press(c.$("refresh")); same(img(c.$("art")), [good]);
  await c.pick(0); await c.press(c.go()); same(img(c.$("art")), [good]);
  // One that fails leaves the placeholder.
  c.$("art").querySelector("img").onerror(); same(img(c.$("art")), []); ok(c.$("art").shown(), "placeholder");
  const s = await film({}, {series: [{title: "A", year: 2000, tvdb_id: 1, poster_url: good}, {title: "B", year: 2001, tvdb_id: 2, poster_url: "https://artworks.thetvdb.com/banners/a.jpg"}]}, {query: "a"}); same(s.rows().map(img), [[good], []]);
  const r = await film(); ok(!r.$("art").shown(), "a list without a film has no poster");
};
scenes["the started view says the title once"] = async () => {
  const at = async (item, movies) => { const c = await film({answer: {search_movie_releases: () => data(dune), start_movie_download: () => data({movie_id: 3, download_id: 77}), download_queue: queue(item)}}, movies || {movies: [{title: "Dune", year: 2021, tmdb_id: 11, movie_id: 3}]}, {query: "dune"}); await c.press(c.rows()[0].querySelector("button")); await c.pick(0); await c.press(c.go()); return c; };
  let c = await at(running); same(c.text().split("Dune (2021)").length - 1, 2); same(c.$("title").textContent, "Dune (2021)"); same(c.$("list").querySelectorAll("h2").length, 0); same(c.text().split("BDRip 720p").length - 1, 1);
  has(c, "25%"); has(c, "Downloading"); has(c, "Download ID: 77"); has(c, "Speed"); ok(c.$("about").contains(c.$("list")), "not beside the poster");
  // The buttons are about the title of the card then.
  same(c.$("list").querySelectorAll("button").filter(b => b.shown()).map(b => [b.textContent, b.getAttribute("aria-describedby")]), [["Pause", "title"], ["Remove", "title"]]);
  // Another name is not left out.
  c = await at({...running, title: "Something else (2020) x"}); has(c, "Something else (2020)"); has(c, "x");
  c = await at({...running, title: "Dune (2021) WEBRip"}); same(c.$("list").querySelectorAll("h2").length, 0); has(c, "WEBRip");
};
scenes["releases that the chat searched for name their film"] = async () => {
  const url = "https://image.tmdb.org/t/p/w185/a.jpg", img = c => c.$("art").querySelectorAll("img").map(x => x.src), head = {title: "Dune", year: 2021, poster_url: url};
  const answer = {search_movie_releases: () => data(dune), start_movie_download: () => data({movie_id: 3, download_id: 77}), download_queue: queue(running)};
  const c = await film({answer}, {...head, ...dune}); same(c.$("title").textContent, "Dune (2021)"); same(img(c), [url]); ok(c.$("art").shown(), "no poster"); same(c.calls, []);
  // A new list without them does not take them away.
  await c.press(c.$("refresh")); same(c.$("title").textContent, "Dune (2021)"); same(img(c), [url]);
  await c.pick(0); await c.press(c.go()); same(img(c), [url]); ok(c.$("about").contains(c.$("list")), "not beside the poster");
  for (const [more, title, posters, art] of [[{title: "Dune", year: 2021}, "Dune (2021)", 0, true], [{title: "Dune"}, "Dune", 0, true], [{...head, poster_url: "https://evil.test/t/p/w185/a.jpg"}, "Dune (2021)", 0, true], [{title: 5, year: 2021}, "Releases", 0, false], [{}, "Releases", 0, false]]) {
    const d = await film({}, {...more, ...dune}); same([d.$("title").textContent, img(d).length, d.$("art").shown()], [title, posters, art]); same(d.rows().length, 3);
  }
  const tv = await film({}, {series_id: 5, series_title: "Show", year: 2008, ...dune}, {series_id: 5, season: 1}); same(tv.$("title").textContent, "Show (2008) · Season 1");
  // Name and poster that were missing come with a refresh, and so does a poster that the list of titles lacked.
  const full = {answer: {search_movie_releases: () => data({...head, ...dune})}}, late = await film(full); await late.press(late.$("refresh")); same([late.$("title").textContent, img(late)], ["Dune (2021)", [url]]);
  const row = await film(full, {movies: [{title: "Dune", year: 2021, tmdb_id: 11, movie_id: 3}]}, {query: "dune"}); await row.press(row.rows()[0].querySelector("button")); same(img(row), [url]);
  // TVDB puts the year into the name of some shows. It is not said twice.
  const who = {title: "Doctor Who (2005)", year: 2005, tvdb_id: 1, series_id: 5};
  const twice = await film({}, {series_id: 5, series_title: who.title, year: 2005, ...dune}, {series_id: 5, season: 1}); same(twice.$("title").textContent, "Doctor Who (2005) · Season 1");
  same((await film({}, {series: [who]}, {query: "doctor who"})).rows()[0].querySelector("h3").textContent, "Doctor Who (2005)");
  same((await film({}, {movies: [{title: "2012", year: 2009, tmdb_id: 1}, {title: "1917", year: 2019, tmdb_id: 2}]}, {query: "x"})).rows().map(r => r.querySelector("h3").textContent), ["2012 (2009)", "1917 (2019)"]);
};
// The chat added the film meanwhile; nothing tells the first card of it.
scenes["a card from before the film was added"] = async () => {
  const before = {movies: [{title: "Dune", year: 2021, tmdb_id: 11, exact_match: true}]}, after = {movies: [{...before.movies[0], movie_id: 3, already_added: true}]};
  const answer = {add_movie_to_library: a => data({id: 3, movie_id: 3, tmdb_id: a.tmdb_id, title: "Dune", year: 2021, monitored: true}), search_movie_releases: () => data(dune), search_movie_titles: () => data(after)};
  const c = await film({answer}, before, {query: "dune"}); await c.pass(3600000); same(c.calls, []);
  await c.press(c.rows()[0].querySelector("button")); same(c.calls, ['add_movie_to_library {"tmdb_id":11,"confirm":true}', 'search_movie_releases {"movie_id":3}']); same(c.rows().length, 3);
  await c.press(c.$("back")); has(c, "In the library"); hasNot(c, "will be added");
  const d = await film({answer}, before, {query: "dune"}); has(d, "Not in the library · will be added");
  await d.press(d.$("refresh")); same(d.calls, ['search_movie_titles {"query":"dune"}']); has(d, "In the library"); hasNot(d, "will be added"); ok(!d.rows()[0].querySelector("button").getAttribute("aria-label"), "still offers to add");
  await d.press(d.rows()[0].querySelector("button")); same(d.calls[1], 'search_movie_releases {"movie_id":3}'); same(d.writes(), []);
};
scenes["add without a clear answer"] = async () => {
  for (const [text, says, more] of [["it is not known whether the movie was added; x", "It is not known whether the film was added", 0], ["the movie was added with library ID 5 and IS monitored, so x", "and download it by itself", 0], ["configure a default movie quality profile first", "Nothing was started or added. Reason: configure a default movie quality profile first", 1]]) {
    const c = await film({answer: {add_movie_to_library: () => refuse(text), search_movie_titles: () => data(movies)}}, movies, {query: "dune", year: 2021});
    await c.press(c.$("rows").querySelectorAll("button")[1]); has(c, says);
    await c.press(c.$("rows").querySelectorAll("button")[1]); same(c.calls.length, 1 + more);
    await c.press(c.$("refresh")); same(c.calls[1 + more], 'search_movie_titles {"query":"dune","year":2021}'); hasNot(c, says);
  }
};
// The words about the role stand in answers that leave open what became of the film, too.
scenes["a refused add that may have been made"] = async () => {
  for (const text of ["Streamline refused to add the movie: " + ROLE + "member role required. Whether it is in the library could not be read (x)",
    "the movie is in the library with library ID 5 and is not monitored. Whether this call added it is not certain (" + ROLE + "member role required), so its monitoring was left as it was"]) {
    const c = await film({answer: {add_movie_to_library: () => refuse(text, []), search_movie_titles: () => data(movies)}}, movies, {query: "dune"});
    await c.press(c.$("rows").querySelectorAll("button")[1]); has(c, "It is not known whether the film was added. Refresh the list to check."); hasNot(c, "Nothing was"); ok(c.$("rows").querySelectorAll("button").length, "no buttons left");
  }
};
// The server's refusal beside another download of the title is written for a model.
scenes["short words beside another download of the title"] = async () => {
  const may = ["another download of this title (ID 8) may be complete and have the same files. Resume it, wait for its import, or remove one of them in Streamline.", "другая загрузка этого названия (ID 8) может быть завершена и иметь те же файлы. Продолжите её"],
    failed = ["another download of this title (ID 8) has failed and may have the same files. Retry its import or delete its history entry in Streamline.", "другая загрузка этого названия (ID 8) не удалась, но файлы могут быть те же. Повторите её импорт"];
  for (const [text, says, no] of [["the download was not cancelled: " + UNSURE.join(""), may, 0], ["the download was not cancelled: " + LEFT.join(""), may, 0], ["the download was not cancelled: " + FAILED.join(""), failed, 0],
    ["NOT_CANCELLABLE: another download of this title has finished and is still in the queue. " + MAYSHARE + ". It can go once the other one has been imported", may.map(s => s.replace(" (ID 8)", "")), 1]])
    for (const [i, locale, drop, sure, lead] of [[0, "en-US", "Remove", "Yes, remove", ["This was not done. Reason: ", "This download cannot be removed now. Reason: "][no]], [1, "ru-RU", "Удалить", "Да, удалить", ["Это не выполнено. Причина: ", "Удалить её сейчас нельзя. Причина: "][no]]]) {
      const c = await card({cancel_download: () => refuse(text, [])}, two, {locale}); await c.act(drop, 77); await c.act(sure, 77); has(c, lead + says[i]);
      for (const word of ["download_queue", "control_download", "Both may write", "not cancelled"]) hasNot(c, word);
      const f = await begun({locale, answer: {cancel_download: () => refuse(text, [])}}); await f.act(drop); await f.act(sure); has(f, lead + says[i]); hasNot(f, "download_queue");
    }
  // The same reason for an old download that a replacement has kept, and one that is no such refusal.
  const r = await card({replace_download: a => { r.home.list = [two[0], running, fresh88()]; return data({id: a.id, status: "started_old_kept", download_id: 88, note: "The chosen release was started, but the old download was not cancelled: the download was not cancelled: " + FAILED.join("") + ". Both downloads may be running now. Tell the user"}); }}); await r.swap(1); has(r, "Reason: " + failed[0]);
  const h = await card({cancel_download: () => refuse("the download was not cancelled: " + HISTORY + ": x", [])}); await h.act("Remove", 77); await h.act("Yes, remove", 77); has(h, HISTORY);
};
scenes["an unknown add stays unknown"] = async () => {
  const c = await film({answer: {add_movie_to_library: () => { throw 1; }, search_movie_releases: () => data(dune)}}, movies, {query: "dune"});
  await c.press(c.$("rows").querySelectorAll("button")[1]); has(c, "It is not known whether the film was added");
  await c.press(c.$("rows").querySelectorAll("button")[0]); await c.press(c.$("back")); has(c, "This list is out of date. Refresh it"); hasNot(c, "Nothing was");
};
scenes["added, but the search failed"] = async () => {
  const c = await film({answer: {add_movie_to_library: a => data({movie_id: 9, tmdb_id: a.tmdb_id}), search_movie_releases: () => refuse("x")}}, movies, {query: "dune"});
  const b = c.$("rows").querySelectorAll("button")[1]; b.focus(); await c.press(b);
  has(c, "The search failed."); ok(c.doc.activeElement.textContent === "Show releases", "focus");
  await c.press(c.$("rows").querySelectorAll("button")[1]); same(c.writes().length, 1);
};
scenes.series = async () => {
  const c = await film({}, {series: [{title: "Show", year: 2024, tvdb_id: 4, series_id: 5}, {title: "Other", year: 0, tvdb_id: 6}]}, {query: "show"});
  has(c, "Show (2024)"); has(c, "In the library"); has(c, "Not in the library"); has(c, "name the series and the season"); same(c.$("rows").querySelectorAll("button").length, 0);
  const o = {answer: {start_series_download: () => data({series_id: 5, season: 1, download_id: 77}), download_queue: queue(running), search_series_releases: () => data({series_id: 5, series_title: "Show", ...dune})}};
  const d = await film(o, {series_id: 5, series_title: "Show", ...dune}, {series_id: 5, season: 1, episode: 2});
  same(d.$("title").textContent, "Show · Season 1, episode 2");
  await d.press(d.$("refresh")); same(d.calls, ['search_series_releases {"series_id":5,"season":1,"episode":2}']);
  await d.pick(0); await d.press(d.go()); same(d.writes(), ["start_series_download " + JSON.stringify({choice_id: B, confirm: true})]);
};
scenes["no tools from the host"] = async () => {
  const c = await film({tools: false}); same(c.rows().length, 3); same(c.radios().length, 0); has(c, "name the film or the release in the chat"); ok(!c.$("refresh").shown(), "refresh");
  const d = await film({tools: false}, movies); same(d.$("rows").querySelectorAll("button").length, 0); has(d, "name the film or the release in the chat");
};
scenes["an answer that cannot be read is not an empty list"] = async () => {
  for (const bad of [{releases: [dune.releases[0], {id: "1", title: "x"}]}, {movies: [{title: "x"}]}, {}, null]) { const c = await film({}, bad); has(c, "There is no list in this answer"); hasNot(c, "No releases found"); same(c.rows().length, 0); }
  has(await film({}, {releases: []}), "No releases found"); has(await film({}, {movies: []}), "Nothing found");
  const c = await load(PAGES.film, {answer: {search_movie_releases: () => data(dune)}}); c.input({movie_id: 3}); await c.result(refuse("Release search failed"));
  await c.press(c.$("refresh")); same(c.rows().length, 3); hasNot(c, "There is no list");
};
scenes.names = async () => {
  const of = async (title, resolution) => { const c = await film({}, {releases: [release(A, title, {resolution})]}); const f = c.rows()[0].querySelector(".facts").children; return [f[0].children.map(e => e.textContent).join(" + "), f[1].textContent]; };
  for (const [title, quality, voice, field] of [
    ["Название · Name [S01] (2024) WEBRip 2160p | HDrezka", "2160p · WEBRip", "HDrezka"],
    ["О чём говорят · A Brief Affair (2025) BDRip 1080p от MegaPeer | P-Кириллица", "1080p · BDRip", "professional voice-over, Кириллица"],
    ["Дюна · Dune (Дени Вильнёв) [2021, США, фантастика, WEB-DLRip 720p] Dub + MVO + Original (Eng) + Sub (Rus)", "720p · WEB-DLRip", "dubbed, professional voice-over, original track, subtitles"],
    ["Дюна · Dune · 2021 · ДБ, СТ · Blu-Ray Remux (2160p)", "2160p · BDRemux", "dubbed, subtitles"],
    ["Blade.Runner.2049.2017.2160p.UHD.BluRay.x265.HDR.DV-GRP", "2160p · Blu-ray · HDR · Dolby Vision", "Translation unknown"],
    ["Dune (2021) UHD BDRip-AVC 4K [3D] Extended", "2160p · BDRip + 3D + Extended", "Translation unknown"],
    ["Dune (2021) TS | L", "Telesync + Camera copy", "amateur voice-over"],
    ["Дюна: Трейлер (2021) 1080p | Самоделкин", "1080p + Trailer", "Translation unknown"],
    ["Шаг вперёд 3D (2010) BDRip 1080p | P2, A", "1080p · BDRip", "two-voice, single author's voice"],
    ["Trailer Park Boys (2001) DVDRip", "DVDRip", "Translation unknown"],
    ["Original Dub", "Quality unknown", "Translation unknown"], ["4K", "Quality unknown", "Translation unknown"],
    ["Dune (2021) 1080p 2160p", "Quality unknown", "Translation unknown"], ["Dune (2021) 1080p 2160p", "2160p", "Translation unknown", "2160p"],
    ["Dune (2021)", "1080p", "Translation unknown", "1080p"], ["Dune (2021) D | P", "Quality unknown", "professional voice-over", "HD"]]) same([title, ...await of(title, field)], [title, quality, voice]);
};
scenes["download card"] = async () => {
  const c = await load(PAGES.card, {answer: {download_queue: queue({...running, id: 5}, running), download_status: () => data({download_id: 77, title: "Dune (2021)", status: "completed", jellyfin: "unknown"})}});
  c.input({download_id: 77}); await c.result(data({download_id: 77, title: "Dune", status: "downloading"}));
  same(c.calls, ["download_queue {}"]); has(c, "25%"); has(c, "Download ID: 77"); hasNot(c, "Download ID: 5");
  await c.pass(10000); same(c.calls.length, 2);
  c.answer.download_queue = queue(); await c.pass(10000); same(c.calls[3], 'download_status {"download_id":77}'); has(c, "Whether it can be played was not checked");
  await c.pass(3600000); same(c.calls.length, 4);
  c.answer.download_queue = () => { throw 1; }; await c.press(c.$("refresh")); has(c, "Could not refresh.");
  const d = await load(PAGES.card, {tools: false, locale: "ru-RU"}); await d.result(data({items: []})); has(d, "Активных загрузок фильмов и сериалов нет"); same(d.calls, []);
  await d.result(refuse("x")); has(d, "В этом ответе нет данных о загрузке");
  const e = await load(PAGES.card, {tools: false}); e.input({download_id: 77}); await e.result(queue({...running, id: 5}, running)()); has(e, "Download ID: 77"); hasNot(e, "Download ID: 5");
  await e.result(queue(running, {id: 6, title: "x", status: "checking"})()); has(e, "No download data in this answer");
};

// The actions of the download card. The fake home keeps a queue of its own.
const two = [{...running, id: 5, title: "Alien (1979) BDRip 1080p", status: "paused"}, running];
const offer = {id: 77, current_release: running.title, replaceable: true, excluded: [{title: "a", reason: "the current release"}, {title: "b", reason: "a trailer or sample"}, {title: "c", reason: "a trailer or sample"}, {title: "d", reason: "only the first 15 are shown"}, {title: "e", reason: "names another year"}], excluded_count: 7, releases: dune.releases};
async function card(answer, list = two, o = {}) {
  const home = {list: [...list]};
  const c = await load(PAGES.card, {...o, answer: {
    download_queue: () => queue(...home.list)(), download_status: () => refuse("download not found or history expired"), download_alternatives: () => data(offer),
    control_download: a => { home.list = home.list.map(it => it.id === a.id ? {...it, status: a.action === "pause" ? "paused" : "downloading"} : it); return data(a); },
    cancel_download: a => { home.list = home.list.filter(it => it.id !== a.id); return data({id: a.id, status: "cancelled", client_removal: "confirmed"}); },
    replace_download: a => { home.list = [...home.list.filter(it => it.id !== a.id), {...running, id: 88, title: dune.releases[0].title, progress: 0}]; return data({id: a.id, status: "replaced", client_removal: "confirmed", title: "x", download_id: 88}); },
    ...answer}});
  c.home = home;
  c.box = id => c.$("list").children.find(b => b.tag === "article" && b.textContent.includes("Download ID: " + id));
  c.btn = (text, id) => (id ? c.box(id) : c.doc.body).querySelectorAll("button").find(b => b.shown() && b.textContent === text);
  c.sent = name => c.calls.filter(x => x.startsWith(name + " "));
  c.act = async (text, id) => { const b = c.btn(text, id); ok(b, "no button " + text); if (b) b.focus(); await c.press(b); await c.pass(2200); };
  c.swap = async i => { await c.act("Replace", 77); await c.pick(i); await c.press(c.go()); await c.pass(2200); };
  await c.result(queue(...list)());
  return c;
}
const off = c => c.doc.body.querySelectorAll("button").filter(b => b.shown()).every(b => b.getAttribute("aria-disabled") === "true");
const quiet = async c => { const n = c.writes().length; await c.pass(20 * 60000); same(c.writes().length, n); };

scenes["drawing, reopening and polling change nothing"] = async () => {
  const c = await card();
  ok(c.btn("Resume", 5) && !c.btn("Pause", 5) && c.btn("Pause", 77) && !c.btn("Resume", 77), "pause and resume by state");
  await c.result(queue(...two)()); await c.locale("ru-RU"); await quiet(c); same(c.writes(), []); same(c.sent("download_alternatives"), []);
  ok(c.calls.length < 50, "refresh has no end");
  const d = await card({}, two, {tools: false}); same(d.doc.body.querySelectorAll("button").filter(b => b.shown()).length, 0); same(d.calls, []);
};
scenes["buttons follow the state"] = async () => {
  for (const [more, want] of [[{status: "downloading"}, ["Pause", "Replace", "Remove"]], [{status: "stalled"}, ["Pause", "Replace", "Remove"]], [{status: "paused"}, ["Resume", "Replace", "Remove"]], [{status: "error"}, ["Replace", "Remove"]],
    [{status: "held"}, []], [{status: "importing"}, []], [{status: "downloading", progress: 1}, []]]) {
    const c = await card({}, [{...running, ...more}]); same([more, c.box(77).querySelectorAll("button").filter(b => b.shown()).map(b => b.textContent)], [more, want]);
  }
};
scenes["a reason is said once"] = async () => {
  const c = await card({download_alternatives: () => refuse("NOT_REPLACEABLE: Streamline does not let another release take over from this kind of download; nothing was changed")}); await c.act("Replace", 77);
  has(c, "This download cannot be replaced now, nothing was changed. Reason: Streamline does not let another release take over from this kind of download"); hasNot(c, "Streamline says"); hasNot(c, "; nothing was changed");
  const d = await card({control_download: () => refuse("nothing was changed, could not pause the download: Streamline refused: it conflicts with the present state")}); await d.act("Pause", 77);
  has(d, "Reason: could not pause the download"); hasNot(d, "nothing was changed, could");
};
scenes["blocked releases not told"] = async () => {
  const c = await card({download_alternatives: () => data({...offer, blocklist_note: "x"})}); await c.act("Replace", 77); has(c, "does not say which releases are blocked"); hasNot(c, "does not say which files");
  const d = await card(); await d.act("Replace", 77); hasNot(d, "does not say which releases are blocked");
};
scenes["pause and resume"] = async () => {
  const c = await card();
  await c.act("Pause", 77); same(c.writes(), ['control_download {"id":77,"action":"pause"}']); ok(c.btn("Resume", 77), "the queue decides"); ok(c.calls[c.calls.length - 1] === "download_queue {}", "no read after the change");
  ok(c.doc.activeElement === c.btn("Resume", 77), "focus lost");
  await c.act("Resume", 77); same(c.writes()[1], 'control_download {"id":77,"action":"resume"}'); ok(c.btn("Pause", 77), "resumed");
  // An accepted change that the queue does not show yet, and later does.
  const d = await card({control_download: a => data(a)}); await d.act("Pause", 77); has(d, "The queue does not show it yet"); d.home.list = [{...running, status: "paused"}]; await d.pass(10000); hasNot(d, "does not show it yet");
};
scenes["a double press sends one change"] = async () => {
  let done;
  const c = await card({control_download: a => new Promise(r => { done = () => r(data(a)); })});
  const b = c.btn("Pause", 77), other = c.btn("Resume", 5); b.focus(); b.on.click(); b.on.click(); other.on.click(); c.$("refresh").on.click(); await tick();
  same(c.writes().length, 1); ok(off(c), "a button is on"); has(c, "Sending the change"); await c.pass(60000); same(c.sent("download_queue").length, 1);
  done(); await tick(); ok(off(c), "read too early"); await c.pass(2200); same(c.writes().length, 1); ok(!off(c), "buttons stay off"); ok(c.doc.activeElement === b, "focus lost");
  // While a pointer is down nothing is redrawn, so the buttons do not look off yet.
  const d = await card(), again = d.btn("Pause", 77); d.doc.on.pointerdown(); again.on.click(); again.on.click(); await tick(); same(d.writes().length, 1);
};
scenes["a press during a refresh waits for it"] = async () => {
  const c = await card(); let go;
  c.answer.download_queue = () => new Promise(r => { go = () => r(queue({...running, status: "importing"})()); });
  await c.pass(10000); await c.act("Pause", 77); same(c.writes(), []); go(); await tick();
  same(c.writes(), []); has(c, "The download changed in the meantime"); await quiet(c);
};
scenes["remove needs a second press"] = async () => {
  const c = await card(), b = c.btn("Remove", 77); b.focus(); b.on.click(); b.on.click(); await tick();
  same(c.writes(), []); has(c, "tells its client to delete what it has so far"); has(c, "stays in the library"); ok(c.doc.activeElement.textContent.includes("This stops the download"), "focus");
  // Polling keeps the question and the focus.
  const sure = c.btn("Yes, remove"); sure.focus(); await c.pass(30000); ok(c.btn("Yes, remove") === sure && c.doc.activeElement === sure, "polling took the press"); same(c.writes(), []);
  await c.act("Keep it"); hasNot(c, "to delete what"); ok(c.doc.activeElement === c.btn("Remove", 77), "focus after keep"); same(c.writes(), []);
  await c.act("Remove", 77); const yes = c.btn("Yes, remove"); yes.focus(); yes.on.click(); yes.on.click(); await tick(); await c.pass(2200);
  same(c.writes(), ['cancel_download {"id":77,"confirm":true}']); has(c, "Removed from the queue. The title stays in the library."); hasNot(c, "does not say whether its client"); ok(!c.btn("Remove", 77), "removed again"); ok(c.doc.activeElement.textContent.startsWith("Removed from the queue."), "focus after remove");
  same(c.sent("download_status"), []); await quiet(c); has(c, "Alien");
  // The chat delivers the first answer again.
  await c.result(queue(...two)()); has(c, "Removed from the queue."); ok(!c.btn("Remove", 77), "a stored answer undid it"); await c.press(c.$("refresh")); hasNot(c, "Download ID: 77");
};
scenes["a question about a changed download closes"] = async () => {
  const c = await card(); await c.act("Remove", 77); const sure = c.btn("Yes, remove"); sure.focus();
  c.home.list = [two[0]]; c.answer.download_status = () => data({download_id: 77, title: "x", status: "completed", jellyfin: "unknown"}); await c.pass(10000);
  ok(!c.btn("Yes, remove"), "still asks"); has(c, "In the library"); has(c, "nothing was sent"); await c.press(sure); same(c.writes(), []); ok(c.doc.activeElement !== c.doc.body, "focus lost");
};
scenes["an unknown change is not repeated and not called done"] = async () => {
  for (const answer of [() => { throw 1; }, () => refuse("it is not known whether the download was cancelled: x"), () => refuse("a new text"), () => data({}), () => data({id: 5, status: "cancelled"}), () => ({})]) {
    const c = await card({cancel_download: answer}); await c.act("Remove", 77); const n = c.sent("download_queue").length; await c.act("Yes, remove");
    has(c, "It is not known whether this change happened"); hasNot(c, "Removed"); same(c.sent("download_queue").length, n + 1); await quiet(c); same(c.writes().length, 1);
    const d = await card({control_download: answer}); await d.act("Pause", 77); has(d, "It is not known whether"); await quiet(d);
    const e = await card({cancel_download: answer}); await e.act("Remove", 77); e.answer.download_queue = () => refuse("x"); await e.act("Yes, remove"); has(e, "It is not known whether"); has(e, "Could not refresh");
  }
  const c = await card({cancel_download: () => "never"}); await c.act("Remove", 77); await c.act("Yes, remove"); ok(off(c), "on"); await c.pass(121000); has(c, "It is not known whether"); same(c.writes().length, 1);
};
scenes["gone from the queue is not removed"] = async () => {
  const c = await card({cancel_download: a => { c.home.list = [two[0]]; throw 1; }}); await c.act("Remove", 77); await c.act("Yes, remove");
  has(c, "Not in the queue, its state is unknown"); hasNot(c, "Removed");
  const d = await card(); d.home.list = []; d.answer.download_status = a => a.download_id === 5 ? data({download_id: 5, title: "x", status: "completed", jellyfin: "unknown"}) : refuse("x"); await d.pass(10000);
  has(d, "Whether it can be played"); has(d, "its state is unknown"); hasNot(d, "No active downloads"); await d.pass(3600000); ok(d.sent("download_status").length <= 7, "asks for ever: " + d.sent("download_status").length);
};
scenes["each refusal has its words"] = async () => {
  for (const [text, says] of [["the download was not cancelled: could not read the download queue: x", "This was not done. Reason: the download was not cancelled"], ["NOT_CANCELLABLE: it is held <b>by</b> the import; nothing was changed", "cannot be removed now. Reason: it is held <b>by</b> the import"]]) {
    const c = await card({cancel_download: () => refuse(text)}); await c.act("Remove", 77); await c.act("Yes, remove"); has(c, says); hasNot(c, "not known"); hasNot(c, "nothing was changed"); same(c.calls[c.calls.length - 1], "download_queue {}"); await quiet(c); ok(c.btn("Remove", 77), "no other try");
  }
  for (const r of [refuse("NOT_REPLACEABLE: it is being imported; nothing was changed"), data({...offer, replaceable: false, note: "NOT_REPLACEABLE: it is being imported", releases: [{title: "x", size_bytes: 1, seeders: 1}]})]) { const c = await card({download_alternatives: () => r}); await c.act("Replace", 77); has(c, "cannot be replaced now, nothing was changed. Reason: it is being imported"); ok(!c.$("swap").shown(), "open"); }
};
// Before a removal and before a replacement: what the client is told, not what it has done. After a refusal: only the reason.
scenes["no promise about the files"] = async () => {
  for (const [locale, replace, remove, yes, told, no] of [["en-US", "Replace", "Remove", "Yes, remove", "its client is told to delete what was downloaded so far", "This download cannot be removed now. Reason: x"], ["ru-RU", "Заменить", "Удалить", "Да, удалить", "клиент получит команду удалить скачанное", "Удалить её сейчас нельзя. Причина: x"]]) {
    const c = await card({}, two, {locale}); await c.act(replace, 77); has(c, told);
    const d = await card({cancel_download: () => refuse("NOT_CANCELLABLE: x")}, two, {locale}); await d.act(remove, 77); await d.act(yes); has(d, no);
  }
};
scenes["a role that is too low"] = async () => {
  for (const [name, press] of [["control_download", c => c.act("Pause", 77)], ["cancel_download", async c => { await c.act("Remove", 77); await c.act("Yes, remove"); }], ["replace_download", c => c.swap(1)]]) {
    const c = await card({[name]: () => refuse("x, nothing was changed: " + ROLE + "admin role required", [])}); await press(c);
    has(c, "the role of your account"); hasNot(c, "not known"); same(c.$("list").querySelectorAll("button").filter(b => b.shown()).length, 0); same(c.writes().length, 1); has(c, "25%"); ok(c.doc.activeElement !== c.doc.body, "focus"); await quiet(c);
  }
};
// The answers tell when the role is known not to be allowed that, so no press is needed to find out.
scenes["a role that is known to be too low"] = async () => {
  const says = (control, ...items) => ({...queue(...items)(), _meta: {"streamline/off": [], ...(control === undefined ? {} : {"streamline/control": control})}});
  for (const [locale, words] of [["en-US", "Only an administrator can pause, replace or remove downloads."], ["ru-RU", "Приостановить, заменить или удалить загрузку может только администратор."]]) {
    const c = await card({download_queue: () => says(false, ...two)}, two, {locale});
    has(c, words); has(c, "25"); hasNot(c, "Nothing was changed"); same(c.$("list").querySelectorAll("button").filter(b => b.shown()).length, 0); ok(c.$("refresh").shown(), "no refresh");
    // Of a download that nobody could change that is not said. A later answer tells that the role is another one now.
    c.answer.download_queue = () => says(false, {...running, status: "importing"}); await c.press(c.$("refresh")); hasNot(c, words);
    c.answer.download_queue = () => says(true, ...two); await c.press(c.$("refresh")); hasNot(c, words); ok(c.$("list").querySelectorAll("button").filter(b => b.shown()).length > 2, "no buttons");
  }
  // A question that is open when the answer comes is of no use any more.
  const c = await card({}); await c.act("Remove", 77); c.answer.download_queue = () => says(false, ...two); await c.pass(10000); same(c.$("list").querySelectorAll("button").filter(b => b.shown()).length, 0); hasNot(c, "This stops the download"); same(c.writes(), []);
  // The card of titles: the start is allowed, the rest is not. Not told, everything is offered as before.
  for (const [control, buttons] of [[false, []], [true, ["Pause", "Remove"]], [undefined, ["Pause", "Remove"]]]) {
    const d = await begun({answer: {download_queue: () => says(control, running)}}); has(d, "The download was started."); has(d, "25%"); same(d.shows(), buttons); hasNot(d, "the role of your account"); same(d.changes(), []); await quiet(d);
  }
};
// What the removal left behind stands next to it, from the codes and never from the words of the note.
scenes["files of the same name"] = async () => {
  const gone = async (more, locale) => { const c = await card({cancel_download: a => { c.home.list = [two[0]]; return data({id: a.id, status: "cancelled", client_removal: "confirmed", note: "x", ...more}); }}, two, {locale}); const ru = locale === "ru-RU"; await c.act(ru ? "Удалить" : "Remove", 77); await c.act(ru ? "Да, удалить" : "Yes, remove"); return c; };
  const c = await gone({shared_files: "unknown"}); has(c, "Removed from the queue. The title stays in the library. If another download of this film or series had the same files, it has lost them.");
  const e = await gone({shared_files: "same"}); has(e, "wrote to the same files as the other download of this title, so that one will probably fail"); hasNot(e, "If another download");
  // Another episode of the season, alone or beside another download of the title. What is the same for the person is said once.
  for (const more of [{shared_files: "season"}, {shared_files: "unknown", also_shared: ["season"]}]) { const s = await gone(more); same(s.text().split("If another download of this film or series").length, 2); has(await gone(more, "ru-RU"), "Если были общие файлы, другая загрузка этого фильма или сериала их лишилась."); }
  const both = await gone({shared_files: "imported", also_shared: ["season"]}); has(both, "An imported download of this title"); has(both, "If another download of this film or series");
  // A replacement beside an imported download has two risks: for the new one and for what the imported one shares.
  const s = await card({replace_download: a => { s.home.list = [two[0], fresh88()]; return data({id: a.id, status: "replaced", download_id: 88, client_removal: "not_confirmed", shared_files: "unknown", also_shared: ["imported"]}); }}); await s.swap(1); has(s, "If another download of this film or series had the same files, it has lost them. An imported download of this title may have lost files it was sharing.");
  const f = await gone({shared_files: "imported"}); has(f, "An imported download of this title may have lost files it was sharing. The library has its own."); hasNot(f, "will probably fail"); has(await gone({shared_files: "imported"}, "ru-RU"), "могла потерять файлы для раздачи");
  hasNot(await gone({}), "the other download"); hasNot(await gone({}), "does not say");
  const d = await card({download_alternatives: () => data({...offer, note: "Tell the user"}), replace_download: a => { d.home.list = [two[0], fresh88()]; return data({id: a.id, status: "replaced", download_id: 88, client_removal: "not_confirmed", shared_files: "unknown"}); }}); await d.act("Replace", 77); has(d, "does not say which files"); await d.pick(1); await d.press(d.go()); await d.pass(2200); has(d, "had the same files, it has lost them");
  await d.pass(20000); has(d, "had the same files, it has lost them"); has(d, "does not say whether its client deleted"); same(d.writes().length, 1);
  // The torrent and its files in the client.
  for (const [code, en, ru, tone] of [["not_confirmed", "does not say whether its client deleted the removed torrent and its files", "не сообщает, удалил ли клиент торрент", "ok"],
    ["files_pending", "Its files are not deleted yet", "Её файлы ещё не удалены", "warn"], ["still_in_client", "the removed torrent is still in the download client", "торрент остался в клиенте", "warn"], [undefined, "does not say whether its client", "не сообщает, удалил ли", "ok"], ["new", "does not say whether its client", "не сообщает, удалил ли", "ok"]]) {
    for (const [locale, text] of [["en-US", en], ["ru-RU", ru]]) { const c = await gone({client_removal: code}, locale); has(c, text); same(c.box(77).querySelectorAll("p").find(p => p.textContent.includes(text)).className, "seen " + tone); }
    const r = await card({replace_download: a => { r.home.list = [two[0], fresh88()]; return data({id: a.id, status: "replaced", download_id: 88, client_removal: code}); }}); await r.swap(1); has(r, en); has(r, "the previous one is not"); same(r.writes().length, 1);
  }
};
scenes.replace = async () => {
  const c = await card({replace_download: a => { c.home.list = [two[0], running, {...running, id: 88, title: dune.releases[0].title, progress: .01}]; return data({id: a.id, status: "replaced", title: "x", download_id: 88}); }});
  await c.act("Replace", 77); same(c.sent("download_alternatives"), ['download_alternatives {"id":77}']); same(c.writes(), []); ok(c.box(77).contains(c.$("swap")), "not in its row");
  has(c, "Another release instead of Дюна (2021)"); has(c, "the current release 1, trailers and samples 2, naming another year 1, others 3"); same(c.rows().map(r => r.dataset.id), [B, A, C]); ok(c.doc.activeElement === c.$("swapName"), "focus"); ok(!c.go(), "a button without a choice");
  await c.pick(1); await c.choose("sort", "size"); const radio = c.radios()[0]; radio.focus(); await c.pass(30000); ok(c.doc.activeElement === radio && c.go(), "polling took the choice"); same(c.writes(), []);
  const b = c.go(); b.focus(); b.on.click(); b.on.click(); await tick(); await c.pass(2200);
  same(c.writes(), ["replace_download " + JSON.stringify({id: 77, choice_id: A, confirm: true})]);
  // The queue still has the old one, so both are shown next to each other.
  has(c, "Previous download"); has(c, "New download"); has(c, "still lists this download"); same(c.$("list").children.map(e => e.className), ["", "half", "half"]);
  c.home.list = [two[0], c.home.list[2]]; await c.pass(10000); hasNot(c, "Previous download"); hasNot(c, "Download ID: 77"); ok(c.$("list").children[1] === c.box(88), "the new one jumps"); has(c, "The new download is in the queue, the previous one is not."); await quiet(c);
};
scenes["a replacement that is only half done"] = async () => {
  for (const [status, note, says] of [["started_old_kept", "The chosen release was started, but the old download was not cancelled: it is held. Both downloads may be running now. x", "was NOT removed. Both are here: remove the one you do not need. Reason: it is held"], ["started_old_unknown", "x", "not known whether the previous one was removed"]]) {
    const c = await card({replace_download: a => { c.home.list = [...two, fresh88()]; return data({id: a.id, status, download_id: 88, note}); }}); await c.swap(1);
    has(c, "The new download has started"); has(c, says); has(c, "Download ID: 77"); has(c, "Download ID: 88"); await quiet(c); ok(c.btn("Remove", 77), "the old one cannot be removed");
  }
  const g = await card({replace_download: a => { g.home.list = [two[0], fresh88()]; return data({id: a.id, status: "started_old_gone", download_id: 88, note: "x"}); }}); await g.swap(1); has(g, "had already left the queue"); hasNot(g, "was removed."); has(g, "Download ID: 88"); await quiet(g);
  const b = await card({replace_download: a => { b.home.list = [...two, fresh88()]; return data({id: a.id, status: "started_old_kept", note: "x"}); }}); await b.swap(1); has(b, "not certain which one in the queue it is"); has(b, "NOT removed"); has(b, "Download ID: 88"); await quiet(b);
  // Started, but not in the queue yet.
  const c = await card({replace_download: a => { c.home.list = [two[0]]; return data({id: a.id, status: "replaced", title: "x", download_id: 88}); }}); await c.swap(1); has(c, "Download ID: 88"); has(c, "its state is unknown"); hasNot(c, "Failed");
};
scenes["a replacement without a clear answer"] = async () => {
  for (const answer of [() => { throw 1; }, () => data({id: 77}), () => data({id: 77, status: "replaced"}), () => data({id: 77, download_id: 77, status: "replaced"}), () => data({id: 5, download_id: 88, status: "replaced"}), () => data({id: 77, status: "new", download_id: 88}), () => refuse("x")]) {
    const c = await card({replace_download: answer}); await c.swap(1); has(c, "It is not known whether the new download started"); hasNot(c, "has started"); ok(!c.$("swap").shown(), "a second try is open"); await quiet(c); same(c.writes().length, 1);
  }
  for (const [text, says, open] of [["nothing was started: x; the old download was left as it was", "This was not done. Reason: nothing was started", 1], ["NOT_REPLACEABLE: it is finished; nothing was changed", "cannot be replaced now, nothing was changed. Reason: it is finished", 0], [STALE, "This list is out of date", 1]]) {
    const c = await card({replace_download: () => refuse(text)}); await c.swap(1); has(c, says); same(!!c.$("swap").shown(), !!open); await quiet(c); same(c.writes().length, 1);
  }
  const u = await card({replace_download: a => data({id: a.id, status: "unconfirmed", title: "x", note: "x"})}); await u.swap(1); has(u, "It is not known whether the new download started. The previous one was not touched."); ok(u.btn("Remove", 77), "gone"); same(u.writes().length, 1);
  const c = await card({replace_download: () => { c.home.list = [...two, {...running, id: 88, title: dune.releases[0].title}]; return refuse(STALE); }}); await c.swap(1); has(c, "already in the queue. Nothing was sent again"); ok(!c.$("swap").shown(), "open");
};
scenes["old alternatives"] = async () => {
  const c = await card({}, [{...two[0], id: 77}]); await c.act("Replace", 77); await c.pick(0); await c.pass(541000); has(c, "out of date"); blocked(c); await c.press(c.go()); same(c.writes(), []);
  await c.act("Search again"); hasNot(c, "out of date"); same(c.radios().length, 3); await c.pick(0); ok(c.go().getAttribute("aria-disabled") === "false", "blocked");
  c.answer.download_alternatives = () => refuse("x"); await c.act("Search again"); has(c, "could not be listed"); same(c.radios().length, 3);
  await c.act("Close"); ok(c.doc.activeElement === c.btn("Replace", 77), "focus after close"); same(c.writes(), []);
  for (const bad of [{...offer, id: 5}, {...offer, releases: [{id: "1", title: "x"}]}, {...offer, releases: undefined}, {}]) { const d = await card({download_alternatives: () => data(bad)}); await d.act("Replace", 77); has(d, "could not be listed"); hasNot(d, "No releases found"); }
  const e = await card({download_alternatives: () => data({...offer, releases: []})}); await e.act("Replace", 77); has(e, "No releases found"); has(e, "trailers and samples 2"); has(e, "naming another year 1");
};
// The limit in force comes with the numbers, and the card names it.
scenes["left out for its size"] = async () => {
  const excluded = [{title: "a", reason: "larger than the limit of 25 GB"}, {title: "b", reason: "of unknown size"}, {title: "c", reason: "larger than the limit of 25 GB"}, {title: "d", reason: "the current release"}, {title: "e", reason: "refused by the quality profile"}, {title: "f", reason: "x"}];
  for (const [locale, some, one, cap] of [["en-US", "larger than 25 GB: 2, of unknown size 1, the current release 1, refused by the quality profile 1, others 1. The server's owner", "of unknown size 1", "max_release_gb in the extension's settings"],
    ["ru-RU", "больше 25 ГБ: 2, неизвестного размера 1, текущий релиз 1, не подходят профилю качества 1, другие 1. Предел задаёт владелец", "неизвестного размера 1", "max_release_gb в настройках расширения"]]) {
    const size = (larger, unknown_size) => ({left_out_by_size: {limit_gb: 25, larger, unknown_size, note: "x"}});
    const c = await card({download_alternatives: () => data({...offer, excluded, excluded_count: 6, ...size(2, 1)})}, two, {locale}); await c.act(locale === "en-US" ? "Replace" : "Заменить", 77); has(c, some); has(c, cap);
    const d = await card({download_alternatives: () => data({...offer, excluded: [excluded[1]], excluded_count: 1, ...size(0, 1)})}, two, {locale}); await d.act(locale === "en-US" ? "Replace" : "Заменить", 77); has(d, one); hasNot(d, "max_release_gb");
    // The list of reasons ends at 30, the numbers do not: here none of the large ones is in it.
    const e = await card({download_alternatives: () => data({...offer, excluded: Array(30).fill(excluded[3]), excluded_count: 45, ...size(12, 1)})}, two, {locale}); await e.act(locale === "en-US" ? "Replace" : "Заменить", 77);
    has(e, locale === "en-US" ? "larger than 25 GB: 12, of unknown size 1, the current release 30, others 2. The" : "больше 25 ГБ: 12, неизвестного размера 1, текущий релиз 30, другие 2. Предел"); has(e, cap);
    const said = (larger, unknown_size) => ({left_out_by_size: {limit_gb: 1000, larger, unknown_size, note: "x"}});
    const f = await film({locale}, {releases: [], ...said(3, 1)}); has(f, locale === "en-US" ? "Not shown: larger than 1,000 GB: 3, of unknown size 1. The" : "Не показаны: больше 1\u00a0000 ГБ: 3, неизвестного размера 1. Предел"); has(f, cap);
    const g = await film({locale}, {...dune, ...said(0, 2)}); has(g, locale === "en-US" ? "Not shown: of unknown size 2" : "Не показаны: неизвестного размера 2"); hasNot(g, "max_release_gb");
    const h = await film({locale}); same(h.$("skipped").textContent, "");
  }
};
scenes["a long queue is short at first"] = async () => {
  const many = Array.from({length: 12}, (_, i) => ({...running, id: 100 + i, title: "Film " + i + " (2020)"})), c = await card({}, many);
  same(c.$("list").children.length, 5); same(c.$("more").textContent, "Show others: 7"); hasNot(c, "Film 5");
  await c.press(c.$("more")); same(c.$("list").children.length, 12); same(c.$("more").textContent, "Show fewer");
  await c.act("Remove", 109); await c.press(c.$("more")); same(c.$("list").children.length, 6); ok(c.btn("Yes, remove", 109), "the open question is hidden");
  // Another order in the queue moves nothing under the pointer.
  c.home.list = [...many].reverse(); await c.pass(10000); same(c.$("list").children.map(b => b.querySelector("h2").textContent), ["Film 0 (2020)", "Film 1 (2020)", "Film 2 (2020)", "Film 3 (2020)", "Film 4 (2020)", "Film 9 (2020)"]);
};
scenes["unknown values are named"] = async () => {
  const c = await card({}, [{id: 77, title: "Dune", status: "downloading"}]); has(c, "Progress: unknown"); same(c.box(77).querySelectorAll("dd").map(e => e.textContent), ["unknown", "unknown", "unknown"]);
  const d = await card({}, [{...running, download_speed: 0, eta: 0}]); same(d.box(77).querySelectorAll("dd").map(e => e.textContent), ["0 B/s", "unknown", "unknown"]);
  // The size is a value of the queue. What is gone has none.
  const size = c => { const e = c.box(77).querySelectorAll("dt").find(e => ["Size", "Размер"].includes(e.textContent)); return e && e.parentNode.children[1].textContent; };
  for (const [more, want] of [[{size_bytes: 8.4e9}, "8.4 GB"], [{size_bytes: 7e8}, "700 MB"], [{size_bytes: 0}, "unknown"], [{size_bytes: "x"}, "unknown"], [{size_bytes: -1}, "unknown"], [{size_bytes: 8.4e9, status: "paused"}, "8.4 GB"], [{status: "paused"}, "unknown"], [{size_bytes: 8.4e9, status: "importing"}, "8.4 GB"], [{status: "importing"}, undefined]])
    same([more, size(await card({}, [{...running, ...more}]))], [more, want]);
  same(size(await card({}, [{...running, size_bytes: 8.4e9}], {locale: "ru-RU"})), "8,4 ГБ");
};
scenes["nothing moves under a pressed pointer"] = async () => {
  const c = await card(), b = c.btn("Pause", 77); await c.pass(8000); c.home.list = [{...running, status: "paused"}]; c.doc.on.pointerdown(); await c.pass(2500);
  ok(c.sent("download_queue").length === 2 && b.shown() && b.textContent === "Pause", "moved"); c.doc.on.pointerup(); await c.pass(1); ok(c.btn("Resume", 77), "not drawn after the release");
  c.doc.on.pointerdown(); c.home.list = [running]; await c.pass(1); await c.press(c.$("refresh")); ok(c.btn("Resume", 77), "moved"); await c.pass(3000); ok(c.btn("Pause", 77), "a lost release holds the card");
};
scenes["one download, then the whole queue"] = async () => {
  const c = await load(PAGES.card, {answer: {download_queue: queue(...two), cancel_download: a => { c.answer.download_queue = queue(two[0]); return data({id: a.id, status: "cancelled"}); }}});
  c.input({download_id: 77}); await c.result(data({download_id: 77, title: "Dune", status: "downloading"})); hasNot(c, "Alien");
  const press = async s => { await c.press(c.doc.body.querySelectorAll("button").find(b => b.shown() && b.textContent === s)); await c.pass(2200); }; await press("Remove"); await press("Yes, remove"); has(c, "Removed from the queue."); has(c, "Alien"); hasNot(c, "Could not refresh");
};
scenes["both languages in the actions"] = async () => {
  const c = await card({}, two, {locale: "ru-RU"}); for (const s of ["Пауза", "Продолжить", "Удалить", "Заменить"]) has(c, s);
  await c.act("Удалить", 77); has(c, "получит команду удалить скачанное"); await c.act("Да, удалить"); has(c, "Удалено из очереди. Название осталось в библиотеке.");
};

// Streamline repeats a queue for two seconds: what it says right after a change is old.
scenes["the queue is read when it can know of the change"] = async () => {
  const c = await card(); const n = c.sent("download_queue").length;
  const b = c.btn("Pause", 77); await c.press(b); await c.pass(2000); same(c.sent("download_queue").length, n); has(c, "Sending the change"); await c.pass(300); same(c.sent("download_queue").length, n + 1); ok(c.btn("Resume", 77), "not read");
};

// What the card says after a replacement follows the state of both downloads.
const both = "Both are here", settledText = "The new download is in the queue, the previous one is not.";
const fresh88 = more => ({...running, id: 88, title: dune.releases[0].title, ...more});
const swapped = async (status, more, answer) => { const c = await card({replace_download: a => { c.home.list = status === "replaced" ? [two[0], fresh88(more)] : [...two, fresh88(more)]; return data({id: a.id, status, download_id: 88}); }, ...answer}); await c.swap(1); return c; };
const ends = (c, status) => { c.answer.download_status = a => data({download_id: a.download_id, title: "x", status}); };
scenes["the advice about two downloads ends with either of them"] = async () => {
  const c = await swapped("started_old_kept"); has(c, both); await c.act("Remove", 88); await c.act("Yes, remove"); hasNot(c, both); has(c, "Removed from the queue."); await c.pass(60000); hasNot(c, both); ok(c.btn("Remove", 77), "the old one is gone");
  // Also when the queue cannot be read after that.
  const d = await swapped("started_old_kept"); await d.act("Remove", 88); d.answer.download_queue = () => refuse("x"); await d.act("Yes, remove"); has(d, "Could not refresh"); hasNot(d, both);
  for (const [status, kept] of [["failed", true], ["completed", false]]) for (const cancelled of ["started_old_kept", "started_old_unknown"]) {
    const e = await swapped(cancelled); has(e, cancelled === "started_old_unknown" ? "look at both" : both); ends(e, status); e.home.list = [...two]; await e.pass(10000);
    hasNot(e, both); hasNot(e, "look at both"); same(e.text().includes("The previous one was kept"), kept && cancelled === "started_old_kept"); ok(e.btn("Remove", 77), "the old one is gone");
  }
  // The new one works, breaks and works again.
  const f = await swapped("started_old_kept"); f.home.list = [...two, fresh88({status: "error"})]; await f.pass(10000); hasNot(f, both); has(f, "The previous one was kept"); f.home.list = [...two, fresh88()]; await f.pass(10000); has(f, both);
  // A later text about the old one is not replaced by the advice.
  const g = await swapped("started_old_kept"); await g.act("Pause", 77); hasNot(g, both); await g.pass(20000); hasNot(g, both);
};
scenes["the new download is not called queued after it has left"] = async () => {
  for (const [status, state] of [["completed", "In the library"], ["failed", "Failed"]]) {
    const c = await swapped("replaced"); has(c, settledText); ends(c, status); c.home.list = [two[0]]; await c.pass(10000);
    has(c, state); hasNot(c, settledText); same(c.text().includes("The new download failed, and the previous one is not in the queue"), status === "failed");
    // It has ended before the first read of the queue.
    const d = await card({replace_download: a => { d.home.list = [two[0]]; return data({id: a.id, status: "replaced", title: "x", download_id: 88}); }, download_status: a => data({download_id: a.download_id, title: "x", status})});
    await d.swap(1); has(d, state); hasNot(d, settledText); hasNot(d, "Download ID: 77"); same(d.text().includes("The new download failed, and"), status === "failed");
  }
};
scenes["a text about a moment ends"] = async () => {
  // The answer is lost and the queue shows the change, at once or later.
  const lost = later => a => { const go = () => { d.home.list = [two[0], {...running, status: "paused"}]; }; if (!later) go(); else d.later = go; throw 1; };
  let d = await card({control_download: a => lost(false)(a)}); await d.act("Pause", 77); has(d, "Paused"); hasNot(d, "It is not known whether");
  d = await card({control_download: a => lost(true)(a)}); await d.act("Pause", 77); has(d, "It is not known whether"); d.later(); await d.pass(10000); hasNot(d, "It is not known whether");
};
scenes["a stored answer that comes again does not stay"] = async () => {
  const c = await card(); c.home.list = [{...running, progress: .5}]; await c.pass(10000); has(c, "50%");
  await c.result(queue({...running, status: "paused", progress: .1})()); has(c, "50%"); hasNot(c, "Paused");
};
scenes["the focus outlives a button that polling hides"] = async () => {
  const c = await card(); c.btn("Pause", 77).focus(); c.home.list = [two[0], {...running, status: "importing"}]; await c.pass(10000);
  ok(c.doc.activeElement.shown() && c.box(77).contains(c.doc.activeElement), "focus lost");
};

// The film card after its own start: pause, resume and remove that one download.
const begun = async ({answer, list = [{...running, id: 5, title: "Other"}, running], ...more} = {}, start = () => data({movie_id: 3, download_id: 77})) => {
  const home = {list: [...list]};
  const c = await film({...more, answer: {start_movie_download: start, download_queue: () => queue(...home.list)(), download_status: () => refuse("download not found or history expired"),
    control_download: a => { home.list = home.list.map(it => it.id === a.id ? {...it, status: a.action === "pause" ? "paused" : "downloading"} : it); return data(a); },
    cancel_download: a => { home.list = home.list.filter(it => it.id !== a.id); return data({id: a.id, status: "cancelled", client_removal: "confirmed"}); }, ...answer}});
  c.home = home;
  c.btn = text => c.$("list").querySelectorAll("button").find(b => b.shown() && b.textContent === text);
  c.act = async text => { const b = c.btn(text); ok(b, "no button " + text); if (b) b.focus(); await c.press(b); await c.pass(2200); };
  c.shows = () => c.$("list").querySelectorAll("button").filter(b => b.shown()).map(b => b.textContent);
  c.changes = () => c.writes().slice(1);
  await c.pick(0); await c.press(c.go());
  return c;
};
scenes["the film card changes the download it has started"] = async () => {
  for (const [locale, pause, resume, drop, ask, keep, sure, gone, paused] of [["en-US", "Pause", "Resume", "Remove", "tells its client to delete what it has so far", "Keep it", "Yes, remove", "Removed from the queue. The title stays in the library.", "Paused"],
    ["ru-RU", "Пауза", "Продолжить", "Удалить", "клиент получит команду удалить скачанное", "Оставить", "Да, удалить", "Удалено из очереди. Название осталось в библиотеке.", "На паузе"]]) {
    const c = await begun({locale, list: [{...running, id: 5, title: "Other"}, {...running, size_bytes: 8.4e9}]}); same(c.shows(), [pause, drop]); ok(/8[.,]4/.test(c.$("list").textContent), "no size"); same(c.changes(), []); hasNot(c, "Other");
    same(c.btn(pause).getAttribute("aria-describedby"), "q77");
    await c.act(pause); same(c.changes(), ['control_download {"id":77,"action":"pause"}']); has(c, paused); same(c.shows(), [resume, drop]); ok(c.doc.activeElement === c.btn(resume), "focus lost after pause");
    await c.act(resume); same(c.changes()[1], 'control_download {"id":77,"action":"resume"}'); same(c.shows(), [pause, drop]);
    // The question of the other card, and nothing before the second press.
    await c.act(drop); has(c, ask); same(c.changes().length, 2); same(c.shows(), [sure, keep]); ok(c.doc.activeElement.textContent.includes(ask), "focus is not on the question");
    await c.pass(30000); has(c, ask); await c.act(keep); hasNot(c, ask); ok(c.doc.activeElement === c.btn(drop), "focus after keep"); same(c.changes().length, 2);
    await c.act(drop); const yes = c.btn(sure); yes.focus(); yes.on.click(); yes.on.click(); await tick(); await c.pass(2200);
    same(c.changes().slice(2), ['cancel_download {"id":77,"confirm":true}']); has(c, gone); same(c.shows(), []); hasNot(c, "25"); ok(!/GB|ГБ/.test(c.$("list").textContent), "size of nothing"); ok(!c.go().shown(), "still says that it was sent"); hasNot(c, "The download was started"); ok(c.doc.activeElement.textContent.startsWith(gone), "focus after remove");
    // It stays removed: nothing else of the queue comes in, and no download is offered again.
    const n = c.calls.length; await c.pass(3600000); same(c.calls.length, n); await c.press(c.$("refresh")); has(c, gone); hasNot(c, "Other"); hasNot(c, "Could not"); ok(!c.calls.some(x => x.startsWith("download_status")), "asks for what is gone"); await locked(c); same(c.changes().length, 3);
  }
};
scenes["the film card offers no change of another download"] = async () => {
  // The download is not known by its ID: only a name, or nothing, leads to it.
  for (const start of [() => { throw 1; }, () => data({movie_id: 3, note: "x"}), () => refuse(STALE), () => refuse("release already exists in the download client")]) { const c = await begun({}, start); has(c, "Download ID: 77"); same(c.shows(), []); await c.pass(60000); same(c.shows(), []); }
  // Before a start there is nothing to change, and Replace stays in the other card.
  const d = await film(); same(d.doc.body.querySelectorAll("button").filter(b => b.shown() && ["Pause", "Remove", "Replace"].includes(b.textContent)), []);
  const e = await begun({}, () => data({movie_id: 3, download_id: 5})); await e.act("Pause"); same(e.changes(), ['control_download {"id":5,"action":"pause"}']);
};
scenes["the film card follows the switches and the role"] = async () => {
  // Switched off while a question is open, and on again.
  for (const [code, says] of [["server", "Whoever runs Streamline"], ["account", "An administrator can switch them on"], ["connection", "may only read"]]) {
    const c = await begun(); await c.act("Remove"); c.answer.download_queue = () => closed([code])({items: c.home.list, refreshed_at: "2026-12-25T12:00:00Z"}); await c.pass(10000); same(c.shows(), []); has(c, says); has(c, "25%"); has(c, "The download was started."); same(c.changes(), []);
    c.answer.download_queue = () => closed([])({items: c.home.list, refreshed_at: "2026-12-25T12:00:00Z"}); await c.press(c.$("refresh")); same(c.shows(), ["Pause", "Remove"]); hasNot(c, says);
  }
  // A member may start a download, but not change it.
  for (const press of [["Pause"], ["Remove", "Yes, remove"]]) {
    const low = () => refuse("nothing was changed: " + ROLE + "admin role required", []), c = await begun({answer: {control_download: low, cancel_download: low}}); for (const text of press) await c.act(text);
    same(c.shows(), []); has(c, "the role of your account"); hasNot(c, "not known"); has(c, "The download was started."); has(c, "25%"); same(c.changes().length, 1); ok(c.doc.activeElement !== c.doc.body, "focus lost"); await quiet(c);
  }
};
scenes["the film card offers no change of a download that has ended"] = async () => {
  for (const more of [{status: "importing"}, {status: "held"}, {progress: 1}]) { const c = await begun(); same(c.shows(), ["Pause", "Remove"]); c.home.list = [{...running, ...more}]; c.btn("Pause").focus(); await c.pass(10000); same([more, c.shows()], [more, []]); ok(c.doc.activeElement !== c.doc.body && c.doc.activeElement.shown(), "focus lost"); }
  for (const status of ["completed", "failed"]) { const c = await begun({answer: {download_status: () => data({download_id: 77, title: running.title, status})}}); await c.act("Remove"); c.home.list = []; await c.pass(10000); same([status, c.shows()], [status, []]); hasNot(c, "This stops the download"); has(c, "nothing was sent"); same(c.changes(), []); }
  // In neither list, as the server says: nobody knows how it ended. A failed look is not that.
  const c = await begun(); c.home.list = []; await c.pass(10000); has(c, "Not in the queue, its state is unknown"); same(c.shows(), []); hasNot(c, "Removed"); hasNot(c, "25%"); hasNot(c, "Could not refresh");
  const d = await begun({answer: {download_status: () => refuse("could not read download history: x")}}); d.home.list = []; await d.pass(10000); has(d, "Could not refresh"); has(d, "25%"); hasNot(d, "Not in the queue");
};
scenes["the film card says what came of a change like the other card"] = async () => {
  for (const [text, says] of [["NOT_CANCELLABLE: it is held <b>by</b> the import; nothing was changed", "cannot be removed now. Reason: it is held <b>by</b> the import"], ["the download was not cancelled: it may have finished", "This was not done. Reason: the download was not cancelled"], ["download was not found", "This was not done. Reason: download was not found"]]) {
    const c = await begun({answer: {cancel_download: () => refuse(text)}}); await c.act("Remove"); await c.act("Yes, remove"); has(c, says); hasNot(c, "not known"); same(c.shows(), ["Pause", "Remove"]); same(c.changes().length, 1);
  }
  for (const answer of [() => { throw 1; }, () => refuse("it is not known whether the download was cancelled: x"), () => data({id: 5, status: "cancelled"})]) {
    const c = await begun({answer: {cancel_download: answer}}); await c.act("Remove"); await c.act("Yes, remove"); has(c, "It is not known whether this change happened"); hasNot(c, "Removed"); same(c.changes().length, 1); await quiet(c);
    c.home.list = []; await c.press(c.$("refresh")); has(c, "Not in the queue, its state is unknown"); has(c, "It is not known whether this change happened"); same(c.shows(), []);
  }
  for (const [code, says, tone] of [["not_confirmed", "does not say whether its client deleted", "ok"], ["still_in_client", "the removed torrent is still in the download client", "warn"], ["files_pending", "Its files are not deleted yet", "warn"], [undefined, "does not say whether its client deleted", "ok"]]) {
    const c = await begun({answer: {cancel_download: a => { c.home.list = []; return data({id: a.id, status: "cancelled", client_removal: code, shared_files: "unknown"}); }}}); await c.act("Remove"); await c.act("Yes, remove"); has(c, says); has(c, "had the same files, it has lost them");
    const d = await begun({answer: {cancel_download: a => { d.home.list = []; return data({id: a.id, status: "cancelled", client_removal: code}); }}}); await d.act("Remove"); await d.act("Yes, remove"); same(d.$("list").querySelector(".seen").className, "seen " + tone);
  }
  // Confirmed, but the queue is slow.
  const late = await begun({answer: {cancel_download: a => data({id: a.id, status: "cancelled"})}}); await late.act("Remove"); await late.act("Yes, remove"); has(late, "the queue still lists this download"); same(late.shows(), ["Pause", "Remove"]); late.home.list = []; await late.pass(10000); hasNot(late, "still lists"); has(late, "Removed"); same(late.shows(), []);
};
scenes["a second start that was refused is told calmly"] = async () => {
  for (const [locale, twin, there] of [["en-US", "This press started nothing. A download with this name is already in the queue.", "This press started nothing. The download client already has this release."], ["ru-RU", "Нажатие ничего не запустило. Загрузка с таким названием уже в очереди.", "Нажатие ничего не запустило. Этот релиз уже есть в клиенте загрузок."]])
    for (const text of [STALE, "release already exists in the download client"]) {
      const c = await begun({locale}, () => refuse(text)); has(c, twin); has(c, "Download ID: 77"); same(c.$("say").className, "dim"); blocked(c); await locked(c);
      if (text === STALE) continue;
      // Not in the queue, or the queue cannot be read: the client has it all the same.
      for (const answer of [{download_queue: queue()}, {download_queue: () => refuse("x")}]) { const d = await begun({locale, answer}, () => refuse(text)); has(d, there); same(d.$("say").className, "dim"); hasNot(d, "Download ID"); blocked(d); }
    }
};
scenes["the original title stands under the title when it differs"] = async () => {
  const list = {movies: [{title: "Brother", original_title: "Брат", year: 1997, tmdb_id: 1, movie_id: 3}, {title: "Dune", original_title: "Dune ", year: 2021, tmdb_id: 2}, {title: "Heat", year: 1995, tmdb_id: 3}, {title: "Up", original_title: "<b>Up</b>", year: 2009, tmdb_id: 4}]};
  for (const locale of ["en-US", "ru-RU"]) { const c = await film({locale}, list, {query: "x"}); same(c.rows().map(r => r.querySelectorAll(".also").map(e => e.textContent)), [["Брат"], [], [], ["<b>Up</b>"]]); }
};

// Neither card keeps a thing of a library that it may no longer see.
const over = "Access has ended. Connect Streamline again in the settings of the chat.", UNKNOWN = " It is not known whether this change happened. It is not repeated by itself: check the queue.", NOTHING = " Nothing was changed by the last press.";
const ENDED = ["this connection has ended: connect again", "Streamline does not accept the API key of this connection: if this stays so, connect again", "Streamline does not accept this API key"];
const cleared = async (c, writes, more = "") => {
  same(c.text(), over + more); same(c.doc.body.querySelectorAll("button").filter(b => b.shown()).length, 0); same(c.doc.body.querySelectorAll("article,h2,h3,img,input").length, 0);
  const n = c.calls.length; await c.pass(3600000); await c.result(queue(...two)()); await c.result(data(dune)); same(c.calls.length, n); same(c.writes().length, writes); hasNot(c, "Dune"); hasNot(c, "Alien");
  await c.locale("ru-RU"); has(c, "Доступ закончился. Подключите Streamline заново"); await c.close(); same(c.told[c.told.length - 1].id, "close");
};
scenes["the end of the access clears both cards"] = async () => {
  const signIn = {isError: true, content: [{type: "text", text: "x"}], _meta: {"mcp/www_authenticate": ['Bearer resource_metadata="https://x", scope="read write", error="invalid_token", error_description="x"']}};
  for (const [say, more] of [...ENDED.map(text => [() => refuse(text), NOTHING]), [() => signIn, NOTHING], [() => { throw {code: 401, message: "x"}; }, UNKNOWN], [() => { throw {code: -32000, message: "HTTP 401"}; }, UNKNOWN], [() => { throw {code: 1, message: "Request failed with status code 401"}; }, UNKNOWN], [() => { throw {code: 1, message: "401 Unauthorized"}; }, UNKNOWN], [() => refuse("HTTP 401"), UNKNOWN]]) {
    // While the card reads by itself, with a question open and with releases open. The old buttons send nothing.
    let c = await card(); await c.act("Remove", 77); c.btn("Yes, remove").focus(); const sure = c.btn("Yes, remove"); c.answer.download_queue = say; await c.pass(10000); ok(c.doc.activeElement === c.$("note"), "focus lost"); sure.on.click(); await tick(); await cleared(c, 0);
    c = await card(); await c.act("Replace", 77); await c.pick(0); const go = c.go(); c.answer.download_queue = say; await c.pass(10000); go.on.click(); await tick(); await cleared(c, 0);
    c = await film({answer: {search_movie_releases: say}}); await c.pick(0); const start = c.go(); await c.press(c.$("refresh")); start.on.click(); await tick(); await cleared(c, 0);
    c = await begun(); const pause = c.btn("Pause"); c.answer.download_queue = say; await c.pass(10000); pause.on.click(); await tick(); await cleared(c, 1);
    // A press. The server looks at the access first, but what the chat makes of a 401 may stand for more than that.
    c = await card({control_download: say}); await c.act("Pause", 77); await cleared(c, 1, more);
    c = await card({replace_download: say}); await c.swap(1); await cleared(c, 1, more);
    c = await pressed({answer: {start_movie_download: say}}); await cleared(c, 1, more);
    c = await begun({answer: {cancel_download: say}}); await c.act("Remove"); await c.act("Yes, remove"); await cleared(c, 2, more);
    c = await film({answer: {add_movie_to_library: say}}, movies, {query: "dune"}); await c.press(c.$("rows").querySelectorAll("button")[1]); await cleared(c, 1, more);
    // These two only read.
    c = await card({download_alternatives: say}); await c.act("Replace", 77); await cleared(c, 0);
    c = await load(PAGES.film, {answer: {get_playback_status: say}}); await c.result(jelly(movies)); await c.press(checks(c)[0]); await cleared(c, 0);
  }
  // An earlier change is still in doubt.
  const ended = () => refuse(ENDED[0]);
  let c = await card({control_download: () => { throw 1; }}); await c.act("Pause", 77); c.answer.download_queue = ended; await c.pass(10000); await cleared(c, 1, UNKNOWN);
  c = await begun({}, () => { throw 1; }); c.answer.download_queue = ended; await c.pass(10000); await cleared(c, 1, UNKNOWN);
  // The first answer of the chat says it already, and a read of the card's own confirms it. Without calls that answer is all there is.
  for (const name of ["card", "film"]) for (const tools of [true, false]) { c = await load(PAGES[name], {tools, answer: {download_queue: ended}}); await c.result(refuse(ENDED[0])); same(c.calls.length, tools ? 1 : 0); await cleared(c, 0); }
};
// The chat was connected again since then, or it renewed its token by itself.
scenes["a stored answer about ended access does not end a card"] = async () => {
  let c = await load(PAGES.card, {answer: {download_queue: queue(...two)}}); await c.result(refuse(ENDED[0])); hasNot(c, "Access has ended"); has(c, "Alien"); same(c.calls, ["download_queue {}"]);
  c = await begun(); await c.result(refuse(ENDED[0])); hasNot(c, "Access has ended"); same(c.shows(), ["Pause", "Remove"]);
  c = await film({answer: {download_queue: queue(running), search_movie_releases: () => data(dune)}}); await c.result(refuse(ENDED[0])); hasNot(c, "Access has ended"); hasNot(c, "Download ID"); await c.press(c.$("refresh")); same(c.rows().length, 3); same(c.writes(), []);
};
scenes["another failure is not the end of the access"] = async () => {
  for (const say of [() => { throw {code: 1, message: "HTTP 503"}; }, () => { throw {code: 1, message: "download 401 failed"}; }, () => refuse("could not read the download queue: something else answered in Streamline's place (HTTP 401)"), () => refuse("could not read the download queue: Streamline does not accept this API key"),
    () => ({...refuse("WRITES_OFF: x"), _meta: {"mcp/www_authenticate": ['Bearer resource_metadata="https://x", scope="read write", error="insufficient_scope", error_description="x"']}})]) {
    const c = await card(); c.answer.download_queue = say; await c.pass(10000); has(c, "Could not refresh"); has(c, "Alien"); ok(c.btn("Pause", 77), "no buttons");
    const d = await begun({answer: {control_download: say}}); await d.act("Pause"); hasNot(d, "Access has ended"); has(d, "25%");
  }
};
play();
