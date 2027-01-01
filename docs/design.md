# Design

Why the extension is built so, and how it works inside. What it does is in [openspec/specs](../openspec/specs), one
file for each capability; if this page and a spec disagree about behaviour, the spec counts. For how to use the
extension, see the [guide](wiki/MCP.md).

## Transport

- JSON-RPC is written by hand with Go's standard library. An MCP library would bring sessions and streams, which the
  extension contract cannot carry, and more code into the module.
- 2025-03-26 is not among the protocol versions because it obliges a server to take batches.
- An unknown `MCP-Protocol-Version` gets -32600 and not -32022. By the revision 2026-07-28 its own codes mark a server that
  has that revision; anything else sends a newer client on to `initialize`.
- With sign-in on the credential is looked at before the method, because the 401 is what starts a sign-in, also after a `GET`.
  Without a credential the answer to a `GET` is therefore 401 then, and 405 otherwise.
- The settings hook and the settings card arrive with an empty mount, which no client can produce. So these two need no key.
- The manifest asks for no database view, because REST tells everything and keeps the rules of roles in Streamline.

## Credentials

- Streamline is never called without a key. Loopback may be in `auth.trusted_networks`, and a request without a credential
  would then get `trusted_role`.
- `GET /auth/me` comes before every message, also for `initialize` and `tools/list`, so that a dead key is seen when a client
  connects. A success without a readable account, such as a proxy's login page, proves nothing about the key: 502.
- The guest repeats no table of roles. It turns 401, 403, 404, 409, 422, 429 and 5xx into texts of its own. Bodies of errors are matched
  and never repeated, because they can hold addresses and links. One short sentence is passed on, `member role required` or `admin role required`,
  and only when it is the whole body: it tells the person what to ask for.
- The caller's address goes on as `X-Forwarded-For`. Streamline ignores it unless loopback is a trusted proxy.

## What counts as an answer

- Streamline answers a request that it does not know with 200 and the page of its web interface, for any method. That page,
  recognised by its title and root element, is `errNoRoute`, and where something is read it says that a newer version is needed. Any other HTML is unreadable.
  In answer to a change that page is unreadable as well: every supported version knows all changes that are made here, so it can only come from something in between, and that may have let the request through.
- A status of success alone proves no change, since a proxy's page has one too. What 4.2.0 and 4.3.0 really answer:

  | Request | Answer |
  | --- | --- |
  | start of a movie | 202 with `movie_id` and `dispatched_at` |
  | start of a season or an episode | 202, no body |
  | pause, resume, `DELETE` of a queue entry | 204, no body |
  | test of a download client | 200, no body in 4.2.0, a JSON object in 4.3.0 |

  Everything else with a status of success is unreadable (`bare` in `host.go`), and the change is told as not known. If a later Streamline
  changes such an answer, the weekly run of the stand shows it; until then the tools say "not known", which is the harmless mistake.
- A refusal counts only in Streamline's own form as well: JSON with a `message`, or one of the four plain texts that it writes before a
  request reaches the REST handlers (`plainRefusals` in `host.go`). A redirect, a 408, a proxy's 403 or 404 is somebody else's and does not tell
  whether Streamline got the request, so the change is not known. For the same reason a 401 of that kind ends no connection.
- A program in between can write JSON with a `message` too. For most reads that costs a wrong reason at most. For a change it would be told as
  "nothing was changed", and for the check of a key it could end a connection, so there the words count as well (`knownRefusals`), and only for the request to which Streamline gives them: the role that it asks for, the number in the path, for a 422 the
  code and the message, and in that the title of the release that was sent. In front of a reason that it finds while it starts a season it writes "grab pack: ", and nothing for a film or an episode. They were read off 4.2.0 and 4.3.0. Three of Streamline's own are left out: "authentication required" and
  "operation is not authorized", which it says only of requests without a key and of ones that it has no rule for, and any gateway can say them, and "request-only role cannot add directly", since the check of
  the role comes first and answers "member role required". The four plain texts count only as plain text. New words of a
  later Streamline are told as "not known" until they are added, which is the harmless mistake again.
- After an add that is refused or unclear the library is read by the TMDB or TVDB ID, whatever the answer was. Monitoring is not touched then: a
  title that is there may have been there before, and somebody wants its monitoring as it is. The library is not read before the add, which would cost every add up to 20 seconds of
  the 30 and could leave a new title monitored. So of a title that is found nobody claims that it was there already or that nothing was changed, whatever the refusal says.
- A row of the queue is no proof either. When Streamline cannot read a torrent it repeats the last status and progress (`refreshQueue`, the same in both versions) and leaves out speed and time left, which it never keeps.
  So a speed proves a reading of now, and with a progress below 100 percent an unfinished torrent: a client that checks files loads nothing. For the built-in client that was read off the source; of Transmission, qBittorrent and Deluge it is taken for granted and was not tried.
  A progress that rises proves the reading only, as a check of a finished torrent raises it, too. The time left is not used: it says nothing that a speed does not. That is how other downloads of the title are judged (`beside` in `cancel.go`). In the built-in client the torrent itself tells.
- The download that a replacement has just started is judged more mildly: only when it is seen to have finished does the old one stay. It has no speed within seconds, a magnet has not even files, and to wait for one
  would make most replacements fail. What it can lose is what it loaded since the call began, and it can be started again; a neighbour from before the call may hold hours of loading and the only copy.
- Cancelling does not depend on the answers to its steps: what is read afterwards shows whether the download stopped, and queue and
  history whether it is gone.
- A list is read whole or it is an error, and a part of it never stands for the whole.

## Sign-in (OAuth 2.1)

- Issuer, resource and MCP address are one: `<public_url>/extensions/mcp`. Nothing is taken from the request's `Host`, which anybody can write.
- Self mount: `.well-known/oauth-protected-resource`, `.well-known/openid-configuration` (also as `oauth-authorization-server`), `jwks` (empty),
  `token`, `revoke`, `key/<ticket>` and `register`. Session mount `/account`: consent, list of connections, disconnect.
- Callbacks: ChatGPT's `/connector_platform_oauth_redirect` and `/connector/oauth/<id>`, Claude's `/api/mcp/auth_callback`, and `http://` in lower case
  on loopback, port ignored. An open list would let anybody's client collect codes. `oauth_callbacks` adds whole `https` addresses, compared letter by
  letter: whoever runs the server names each, and a pattern could match a page that somebody else controls.
- Streamline lets an extension act for nobody, so a connection holds a key of the person. A page of an extension can hold neither script nor form;
  the password of a Basic prompt is the only field there is.
- The key is sealed with AES-GCM under a key made from the current code or token. The database has only the SHA-256 of these, so a copy of it opens nothing.
- Successors of a token are an HMAC of the old token and a random seed. So a lost answer can be repeated without storing a token, and
  the seed is deleted when the minute for that is over.
- A refused key ends a connection only at the second refresh, a minute or more later: Streamline also says 401 when it cannot read its own table of keys.
- A code is kept for its one minute, used or not. Used twice within it, the grant ends. After it, the code is unknown and refused, and
  the grant stays. That is on purpose: who exchanged the code had the PKCE verifier, so a late copy, from a browser's history or a log,
  has gained nothing. Keeping used codes longer would only let the holder of such a copy end somebody's connection.
- A change of several rows is one transaction (`BEGIN IMMEDIATE`), which first clears what has expired and what belongs to another `public_url`.
  A grant and its first token must be one change, or another request's clearing takes the grant away between the two. There is no network call inside.
  Spending a one-time link and counting a wrong key are single statements outside of it; each is atomic by itself.
- Registration is bounded in every way and removes only clients unused for a day, so nobody can push out one that is in use. Use is a registration,
  an opened consent page, and the end of a connection.

## Two switches

- The server's switch alone would open changes to every key at once; the user's alone would let one click override whoever runs the server.
- The user's switch is on Streamline's settings card, which refuses API keys: a client cannot let itself in.
- `readTools` in `writes.go` lists what works without them, so a forgotten entry closes a new tool and does not open it.
- Release searches count as writing. They store choices, cost every indexer a request, and Streamline refuses them to read-only keys.
- `_meta["streamline/off"]` has the codes for the cards. It only hides buttons, the server refuses by itself.
- `_meta["streamline/control"]` is false for an account that may not pause, resume, cancel or replace. It costs no request: `GET /auth/me`, which comes before every message, has the role. It is false only for the two lower roles by
  name, so a role that this extension does not know keeps its buttons until Streamline refuses. That answer does not say whether the key may only read, and finding it out would take a further request with every call, or a change as a test.

## Jellyfin

- Jellyfin ignores a filter by provider ID without a word, so whole lists are read, and each row is checked for what was asked.
- An item whose files are all others is `unknown` and not `not_ready`: the path mapping may be wrong.
- A request of an extension has no time limit and cannot be given up, so a silent Jellyfin costs the whole call. Each check therefore writes a mark
  with its account and time before it asks. Any check that comes back, whatever Jellyfin said, removes all marks. A mark also stays when a client
  went away, so one proves nothing. Two of one account, begun at least 8 seconds apart and both at least 8 seconds old, keep that account away. Marks older than five minutes are
  dropped, so this ends five minutes after the first. A mark that cannot be written means that Jellyfin is not asked.
- `download_status` does not ask Jellyfin for the same reason: Streamline's answer would be lost with it. The cards ask in a call of their own.
- No link to the title: Streamline's `play-on` is built from the server's internal address and falls back to a match by title.

## Tools

- Downloads of music and books are left out where the queue and the history are read (`video` in `downloads.go`), so that a new tool cannot forget it.
  Their number is told, because an empty list would otherwise say that nothing is downloading. When a title is deleted from the library, Streamline
  takes its download out of the queue in the same step. The torrent goes on in its client, and neither the queue nor `not_shown` shows it.
- Twelve of the sixteen tools keep the names, arguments and hints in `stand/tools.json`, so that chats and habits from the server they come from
  go on working.
- Series are identified by TVDB, because that is what Streamline's REST takes to add one.
- Adding takes two requests, since REST has no way to add a title unmonitored.
- The start does not name its download. The new record is looked for by title, target and time, and one that is not certain is not named.
  - It must have been created before the start was answered. Otherwise somebody who removes the new download and starts the same release while the answer is on its way leaves one match, the wrong one.
    For a movie `dispatched_at` is that moment: Streamline takes it right after it has made the record, from the same clock, and both have microseconds at least.
  - The start of a season or an episode is answered without a body. There the `Date` of the answer counts, also from Streamline's clock, plus the rest of its second, since most
    records are made in the same second. What is left open is a removal and a second start within that second. The moment at which the answer arrives would leave open however long it takes.
  - Of two dates, as a program in between may add its own, the earlier one counts. Without a date nothing is named: Streamline always sends it.
- `seeders` is 0 in REST for "none" and for "not told"; `no_seeders` tells them apart.
- The poster of a movie comes from `GET /search/movie` only, which asks TMDB. After a release search it is not asked again, because a silent TMDB would
  cost the releases. So the title search leaves the addresses in the store.
- Streamline gives series the pictures of TVDB. The rule for posters is one for both, `https://image.tmdb.org` and nothing else, so series show none.
- Texts for the model and the title, year and poster for the card are apart: what only a card needs is in `structuredContent` alone.
- The exact match is decided here and marked, so that neither the model nor the card compares names. The rules are in the spec `titles`.

## Versions of Streamline

- `can_replace`, `retryable`, `blocked_at` and `GET /activity/blocklist` came together in upstream 252c93d4, released with 4.3.0. `can_replace` is left out both for
  no and by an old server, so the blocklist decides: a list means that the server knows, `errNoRoute` that it does not, anything else that it is not known.
- The rule for names with another year is that of 4.3.0, which 4.2.0 lacks.
- 4.3.0 loads only the wanted files of a season pack by default. A second start of the pack joins the running download and makes no new record, so none is found and no `download_id` is given. It also says "release
  contains no wanted file" where 4.2.0 says "no wanted episode file".

## Size limit

- 1000 GB at most: no film or season is near it, and it still catches a value in megabytes or bytes. There is no "no limit": 0 can as well mean
  "nothing", and whoever wants none writes 1000 and sees it in the answers.
- The descriptions of the tools name no number, because chats keep them.
- A choice is held against the present limit again when it is used, since it may have been stored under another one.
- For a season the files are read before the start: packs are often larger than they say. For a movie REST has no such request.
- The cards take the numbers from `left_out_by_size` and not from `excluded`, which ends after 30.

## Cancel and replace

- The queue repeats the last status and progress of a torrent that Streamline cannot read, renews its time and does not mark it, and removing a
  finished torrent deletes its files. So a repeated "paused" or "error" proves nothing. What does, is in `cancel.go`:
  - The built-in client is read itself, `GET /torrents/{hash}`. It says "paused" also at 100 percent, so the progress counts.
  - For the others a changed status is the proof. A download that is paused already shows no change, so it is resumed for about two seconds.
    Refusing it instead would leave no way to cancel a paused download; finishing in these two seconds is harmless, it is then not cancelled.
    If its progress falls with the start, its client is checking the files, and it is not cancelled either.
  - A download in an error is stopped and never started, not even to undo the stop. A client that has lost sight of the files may check or fetch them
    anew when it starts, and Streamline shows a torrent that is being checked as downloading, so a finished one would pass for unfinished. An error whose progress
    falls with the stop proves nothing for the same reason. The price is that most downloads whose error stays cannot be cancelled here.
  - The stop must be answered within 1.8 seconds of the queue that it is compared with. Streamline keeps a queue for two seconds, so no other
    reader's queue can have been begun before the stop and pass for a later one.
  - Speed and time left are not used. Real clients give none for a stopped torrent, so their absence proves nothing.
- Two gaps stay. Another program can resume the torrent between the proof and the removal, and it can finish. And qBittorrent shows a torrent that
  waits in its own queue as paused, so such a download can be refused although all is well, and is really paused after that; the answer says so. A removal under a condition, and a mark for entries that
  were not read, would have to come from Streamline.
- `DELETE` answers 204 whatever the client did; Streamline only logs its failure. The built-in client is asked afterwards. The others are not even tested:
  a client that is silent then may have removed the torrent before, one that answers may be back just now, and one that hangs would cost the whole answer.
- `DELETE` removes the torrent first and the entry last. So an entry that is still there after a failure does not say that the torrent is.
- An entry that vanishes during the call was cancelled, or its title was deleted; in the second case the torrent stays in its client. After the stop or the start the
  answer says both. After a `DELETE` that was not confirmed the title is read: if it is there, the download counts as cancelled.
- The proof begins at the latest after 14 seconds, that of a paused download after 10, and nothing is removed after 20, so that the call can still undo
  the stop and answer within Streamline's 30.
- `note` is for people and models, `client_removal`, `shared_files` and `also_shared` are for the cards, which read no words. `shared_files` stays a single value, as in 0.5.0; what else holds is in the second field.
- Streamline's own `/replace` chooses the release by itself and blocklists the old one. The choice of the person would not count.
- The test of the download client before a replacement is an administrator's request. A key that could not cancel is refused there, before anything is started.
- Names on disk are known for the built-in client only (`GET /torrents`, 404 without it). Beside another download of the title that has finished nothing is removed
  unless the names are known to differ: that one may be all there is of the title. Beside one that is still running a replacement spares the old download when the names are the same or that client's
  list cannot be read. When they are only not told, it goes on and says so, since cancelling later would remove the same files.
- Downloads of other episodes are compared by what is known: the episodes in the name of the release, the hash of the torrent, and in the built-in client the name on disk. These lead to the same refusals as one title. For the rest
  there is only a warning. A refusal beside every finished episode would leave nobody a way to cancel in a series that is loading, and the names of releases do not help: the case that was seen had two unlike ones and one folder.
  - It is left out where it tells nothing: names that are known to differ, an imported episode, a failed one that has left no files or of which all episodes were imported since. Otherwise nearly every cancellation in a series would bring it, and nobody would read it.
  - A dash in a name counts as a range only before an episode number, or before a number of its own of up to three digits, so `S02E07-1080p` and `S02E07-10bit` are one episode. A wrong reading costs a refusal, not a file.
  - Such a range is kept as its two ends and compared in the order of season and episode, not as a list: over the end of a season nobody has to know how many episodes that one has, and a season pack is a range as well.
  - If the built-in client's list cannot be read a second time, the names from the first reading stay: they do not change, and forgetting them would turn a refusal into a warning.
- One that has left the queue is looked up in the history, always after the queue, so that one that moves in between is not missed. The first look reads all of it, the later ones what has changed since the call began.
  - A failed import leaves its files, and Streamline 4.3.0 says so with `retryable`. It is false as well once a person has blocked the release (`blocked_reason` `by_hand`), and that deletes nothing, so false counts only without
    that. 4.2.0 has no `retryable`; there only the words "rejected by user" say that the torrent was removed. Anything else is not known, and nothing is removed.
  - An imported one has its file in the library as a link or a copy, or moved there, so a removal costs only what its torrent shares. Refusing would block every later download of the title.
  - One that was seen in the queue and is in neither list afterwards was removed by somebody. It is not told whether its files went, and one more call settles it, so this call stops.
  - Proposals (`/activity/pending`) name a title but no ID, and torrents that Streamline does not know are named nowhere. Both are left out, and the guide says so.
- A refusal of a start, a pause or a resume in Streamline's exact words is believed. Whoever stands in between, lets the request through and copies these words cannot be told from Streamline.
  Looking for the new download in the queue would settle only the start, and would cost every ordinary refusal two seconds.

## Cards

- The address has a hash of the page and its description, because chats keep a page.
- The second text of an answer asks the model not to repeat the card. It promises no button, because there is none for changes that are off or for a series title.
- Nothing reaches a card that is already drawn, so a list of titles goes on saying "will be added" after the chat has added the film.
- `testdata/cards.js` lists the server's texts about failed changes and what the cards make of them; a test compares both sides.
- No background, `color-scheme` follows the theme of the chat, all surfaces are translucent. A page around the frame that shows a dark card without
  `color-scheme: dark` gets Chromium's own dark (#121212) behind it: a visible block, but readable. The card cannot tell, and another `color-scheme` would be
  white under light text in a page that does say so.
- `card_controls.js` has the changes of one download for both cards: rules, words, the question before a removal and the focus. The card of titles offers them only for
  the ID that its own start gave: the queue can hold another download of the same name.
- The words for a 401 are the server's own, held against its source by a test. A card cannot renew a token, so one 401 to its own call ends it, and a stored answer
  that says so only makes it ask once. "Nothing was changed" is said only for the server's own words, since it looks at the access before it does anything.
- `tight` and `assemble` in `cards.go` take needless spaces and line breaks out and write `const` as `let`, to stay below 60,000 bytes: some chats refuse or cut a large page.
  The card of titles has less than 100 bytes left, so it does not say why a member has no buttons there; the card of downloads does. A text stands there once as a pair, English and Russian, which becomes one string with a bar in between.
- The refusals beside another download of the title name tools and are long, as a model reads them. `words` in `card_releases.js` puts a short text in both languages in their place.

## Store

- Every request runs in a fresh instance, so memory holds nothing, and what must last is in SQLite.
- A choice is taken with one `DELETE ... RETURNING`: of two requests with one ID only one gets the row. The limit of 512 is part of the insert, so parallel
  searches cannot pass it together. A key loses its own oldest choices beyond 60, so that it cannot fill the table for all others.
- The release is kept as Streamline returned it, because its sealed link works only when it is sent back unchanged.

## Magnet links

A release is offered by a search and its size is held against the limit. A magnet link that the caller brings has neither a size nor
files before its metadata comes from peers, and a call cannot wait for that. So `add_magnet` is behind a setting of its own instead
of the limit. The list of torrents is read first: it tells a missing built-in client and a member apart before anything is sent,
finds a torrent that is there already, and after an answer that cannot be read it shows whether the torrent came.
