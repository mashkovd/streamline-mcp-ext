  // Used by both cards after the shared part and the releases: pause, resume and
  // remove one download, what is said about it, and where the focus goes.
  Object.assign(texts, {
    absent: ["Not in the queue, its state is unknown", "В очереди нет, состояние неизвестно"],
    removed: ["Removed", "Удалено"],
    pause: ["Pause", "Пауза"],
    resume: ["Resume", "Продолжить"],
    drop: ["Remove", "Удалить"],
    keep: ["Keep it", "Оставить"],
    sure: ["Yes, remove", "Да, удалить"],
    dropAsk: ["This stops the download and tells its client to delete what it has so far. The title stays in the library.", "Загрузка остановится, клиент получит команду удалить скачанное. Название останется в библиотеке."],
    working: ["Sending the change", "Изменение отправляется"],
    late: ["Sent. The queue does not show it yet.", "Отправлено. В очереди пока не видно."],
    dropped: ["Removed from the queue. The title stays in the library.", "Удалено из очереди. Название осталось в библиотеке."],
    dropLate: ["The removal was confirmed, but the queue still lists this download.", "Удаление подтверждено, но загрузка ещё в очереди."],
    shareSame: ["It wrote to the same files as the other download of this title, so that one will probably fail.", "Она писала те же файлы, что и другая загрузка этого названия: та, похоже, не удастся."],
    shareMaybe: ["If another download of this film or series had the same files, it has lost them.", "Если у другой загрузки этого фильма или сериала были те же файлы, она их лишилась."],
    shareOld: ["An imported download of this title may have lost files it was sharing. The library has its own.", "Импортированная загрузка этого названия могла потерять файлы для раздачи. В библиотеке они есть."],
    clientUnsaid: ["Streamline does not say whether its client deleted the removed torrent and its files.", "Streamline не сообщает, удалил ли клиент торрент с файлами."],
    clientFiles: ["Its files are not deleted yet, Streamline will try again.", "Её файлы ещё не удалены, Streamline попробует снова."],
    clientStays: ["But the removed torrent is still in the download client.", "Но убранный торрент остался в клиенте загрузок."],
    changed: ["The download changed in the meantime, so nothing was sent.", "Загрузка уже изменилась, ничего не отправлено."],
    staleRow: ["The list was out of date, so nothing was changed. Try again.", "Список устарел, ничего не изменено. Повторите."],
    unsure: ["It is not known whether this change happened. It is not repeated by itself: check the queue.", "Неизвестно, выполнено ли это. Повтора не будет: проверьте очередь."],
    refused: ["This was not done.", "Это не выполнено."],
    noDrop: ["This download cannot be removed now.", "Удалить её сейчас нельзя."]
  });

  // The one open question, the row of the running change and of the last press, and
  // the element that gets the focus next.
  let open = null, flying = null, touched = null, aim = null;
  // What was said about a row.
  const says = new Map();
  const listed = id => (items || []).find(it => it.id === id && !["absent", "removed"].includes(it.status));
  const stops = it => !!it && runs(it) && !(it.progress >= 1);
  const flips = it => !stops(it) ? "" : it.status === "paused" ? "resume" : it.status === "error" ? "" : "pause";
  const same = (a, b) => String(a) === String(b);
  // Actions are offered as long as nothing is known to forbid them.
  const may = () => canCall && !closed && !barred && !off.length;
  // Something was sent, and the queue has not told yet what came of it.
  const doubts = more => [...says.values()].some(s => (more ? /^(unsure|swapUnknown|swapStart|swapBlind|late|dropLate)/ : /^(unsure|swapUn|swapStart)/).test(s.key));

  // An open question is of no use when nothing can be sent, or when its download has
  // changed.
  function guard() {
    if (open && !acting && !may()) open = null;
    if (open && !acting && !stops(listed(open.id))) {
      const n = nodes.get(open.id);
      says.set(open.id, {key: "changed", tone: "warn"});
      open = null;
      if (n && n.box.contains(focused())) aim = () => n.say;
    }
  }
  // A text ends, or gives way to another one, when the queue contradicts it.
  function fade() {
    for (const [id, s] of says) {
      const next = s.over && s.over();
      if (next === true) says.delete(id); else if (next) says.set(id, next);
    }
  }

  // One change of one row. fits looks at the row again, because a refresh may have
  // ended between the press and this. The queue is read after every answer.
  const press = (id, fits, step) => act(async () => {
    if (!may()) return;
    if (!fits(listed(id))) { open = null; says.set(id, {key: "changed", tone: "warn"}); return; }
    flying = touched = id;
    says.set(id, {key: "working"});
    opened = Date.now();
    draw();
    const r = await step();
    if (closed) return;
    // All these changes need an administrator's full key.
    if (r.end === "role") barred = true;
    if (["role", "off"].includes(r.end)) open = null;
    // Streamline shows the same queue for two seconds, so an earlier look would
    // contradict what has just been done.
    if (["done", "unknown"].includes(r.end)) await new Promise(go => setTimeout(go, 2200));
    if (closed) return;
    const fresh = await reread();
    flying = null;
    if (closed) return;
    const what = r.says ? r.says(fresh) : null;
    if (what) says.set(id, what); else says.delete(id);
  });
  // The words for an answer that is not a plain success.
  const plain = (r, no) => r.end === "never" ? {key: no, tone: "warn", why: r.why} : ["role", "off"].includes(r.end) ? null :
    {key: {stale: "staleRow", refused: "refused"}[r.end] || "unsure", tone: "warn", why: r.why};

  const flip = (id, action) => press(id, it => flips(it) === action, async () => {
    const r = await send("control_download", {id, action});
    if (r.end === "done" && !(same(r.data.id, id) && r.data.action === action)) r.end = "unknown";
    // The state it asked for, seen in the queue, ends the doubt.
    const there = () => !!listed(id) && flips(listed(id)) === (action === "pause" ? "resume" : "pause");
    return {end: r.end, says: fresh => r.end === "unknown" ? fresh && there() ? null : {...plain(r), over: there} : r.end !== "done" ? plain(r) : fresh && listed(id) && flips(listed(id)) !== action ? null : {key: "late", over: () => !listed(id) || flips(listed(id)) !== action}};
  });
  const lineOf = id => () => nodes.get(id) && nodes.get(id).say;
  const drop = id => press(id, stops, async () => {
    open = null;
    aim = lineOf(id);
    draw();
    const r = await change("cancel_download", {id});
    if (r.end === "done" && !(same(r.data.id, id) && r.data.status === "cancelled")) r.end = "unknown";
    if (r.end === "done") { cut.add(id); page.cut(id); }
    if (["done", "unknown"].includes(r.end)) page.free();
    return {end: r.end, says: () => r.end !== "done" ? plain(r, "noDrop") : listed(id) ? still(id) : {key: "dropped", ...rests(r.data)}};
  });
  // What a removal left behind. An answer that does not say it counts as not known.
  const rests = d => {
    const and = [...new Set([{confirmed: "", files_pending: "clientFiles", still_in_client: "clientStays"}[d.client_removal] ?? "clientUnsaid", ...[d.shared_files, ...d.also_shared || []].map(k => ({same: "shareSame", unknown: "shareMaybe", season: "shareMaybe", imported: "shareOld"}[k]))])].filter(Boolean);
    return {and, tone: and.some(k => k !== "clientUnsaid") ? "warn" : "ok"};
  };
  const still = id => ({key: "dropLate", tone: "warn", over: () => !listed(id)});

  function drawRow(n, it) {
    if (!n.acts) {
      const id = it.id;
      attrs(n.box, {tabindex: -1});
      n.acts = add(n.box, "div", "acts");
      n.flip = button(n.acts, () => flip(id, flips(n.it)), "main");
      if (page.extra) page.extra(n, id);
      n.drop = button(n.acts, () => { if (acting) return; says.delete(id); open = {id, kind: "drop"}; aim = () => n.what; draw(); }, "cut");
      n.ask = add(n.box, "div", "ask");
      n.what = add(n.ask, "p");
      attrs(n.what, {tabindex: -1});
      const two = add(n.ask, "div", "acts");
      n.sure = button(two, () => drop(id), "drop");
      n.keep = button(two, () => { if (acting) return; open = null; aim = () => n.drop; draw(); });
      n.say = add(n.box, "p", "seen");
      attrs(n.say, {role: "status", tabindex: -1});
    }
    const live = may() && listed(it.id) && page.known(it), ends = live && stops(it), mine = open && open.id === it.id ? open.kind : "";
    n.flip.hidden = !live || !flips(it);
    n.drop.hidden = !ends;
    const more = page.show ? page.show(n, it, ends, mine) : [];
    n.acts.hidden = !!mine || n.flip.hidden && !ends;
    n.ask.hidden = mine !== "drop";
    // The browser drops the focus of a button that goes away.
    const at = focused();
    if (!aim && !acting && !mine && n.acts.contains(at) && (n.acts.hidden || at.hidden)) aim = () => rest(n);
    // The name of the download is in its row, or it is the title of the card.
    const name = page.named && page.named(it) ? "title" : "q" + it.id;
    for (const [b, key] of [[n.flip, flips(it) || "pause"], [n.drop, "drop"], [n.sure, "sure"], [n.keep, "keep"], ...more]) {
      say(b, t(key));
      attrs(b, {"aria-describedby": name});
      block(b, acting);
    }
    say(n.what, t("dropAsk"));
    const s = says.get(it.id);
    n.say.className = "seen " + (s && s.tone || "dim");
    say(n.say, !s || mine === "swap" ? "" : tell(s));
  }

  // Where the focus goes when its button is gone. An empty text cannot take it.
  const rest = n => !n || !$("list").contains(n.box) ? page.home() : n.say.textContent ? n.say : n.box;
  const lost = () => rest(nodes.get(touched) || [...nodes.values()].find(n => n.say.textContent)).focus();
  function refocus() {
    const next = aim && aim();
    aim = null;
    if (next) next.focus();
  }
