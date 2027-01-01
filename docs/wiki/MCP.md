# MCP server for Streamline

A [Streamline](https://github.com/DataHearth/streamline) extension with which a chat such as ChatGPT or Claude
searches titles, adds them to the library, shows releases, starts the one you pick and follows it until Jellyfin
can play it. This is the long guide; the [README](../../README.md) has the short way in. For what an extension is,
see [Extensions](https://github.com/DataHearth/streamline/wiki/Extensions).

It uses only Streamline's public REST API, with the API key of whoever calls it, and knows no roles of its own:
what a key may do is what Streamline allows it. It is read-only until writing is [switched on](#switch-writing-on).

In short, for a normal installation:

1. Add the entry under [Configure](#configure) to the configuration file.
2. Only for ChatGPT, Claude on the web and other clients that sign in: add the
   [sign-in settings](#sign-in-for-chatgpt-and-claude), the owner's API key in a
   file, and the proxy rule.
3. If you have a Jellyfin, let the extension [ask it](#ready-to-play-in-jellyfin).
4. Restart Streamline, approve the extension if it asks, then [connect the client](#connect-a-client).
5. Leave changes off, or [switch them on](#switch-writing-on) for the server and
   for each person who may make them.

If something does not work, see [Troubleshooting](#troubleshooting). A new version: [Upgrading](#upgrading).

**It needs Streamline 4.2.0 or newer** (tested with 4.2.0 and 4.3.0), see [Versions of Streamline](#versions-of-streamline). Title searches go
through Streamline to TMDB (films) and TVDB (series), so Streamline needs its own keys for them:
`metadata.tmdb_api_key` and `metadata.tvdb_api_key`, see
[First-Run Setup](https://github.com/DataHearth/streamline/wiki/First-Run-Setup). Without them the queue works and
a title search fails.

## Configure

In Streamline's configuration file, with Streamline listening on port 8080:

```yaml
extensions:
  - name: mcp
    source: "/path/to/mcp.wasm"
    enabled: true
    hosts: ["127.0.0.1:8080"]
    settings: {api: "127.0.0.1:8080"}   # add writes: true to allow changes
    grants: {mounts: ["/", "/account"], views: [], services: [http]}
```

- `source` is a path here. For a release write its address and add the `sha256`, both from the notes of the
  release, as the [README](../../README.md#quick-start) shows. In a container, mount the file and write its path inside the container.
- `settings.api` is the `host:port` of Streamline's own API, without a scheme or
  a path. The same value must be in `hosts`, or the calls are refused.
- `settings.writes` is `true` or `false`, and `false` when left out. See below.
- `settings.max_release_gb` is the size of the largest release that may be started, 10 when
  left out. See [Size limit](#size-limit).
- `settings.oauth`, `public_url`, `oauth_registration` and `oauth_callbacks` are for
  [signing in](#sign-in-for-chatgpt-and-claude), which is off when they are left out.
- `settings.magnet_links` turns on [magnet links](#magnet-links).
- `settings.jellyfin` and `jellyfin_paths` are for the [check in Jellyfin](#ready-to-play-in-jellyfin).
- [Everything together](#everything-together) shows one entry with all of it.
- Any other setting, a value of another type or an `api` missing in `hosts`
  keeps the extension from starting; Settings, Extensions shows the reason.
- `grants` must match what the extension asks for: the mounts `/` and `/account`,
  the service `http` and no database views. Leave the line out and Streamline shows the
  extension as "needs approval" until an administrator approves it under Settings,
  Extensions. Without sign-in, `/account` answers 404.
- For a moment after a start or an approval the extension is `starting`, and Streamline
  answers `/extensions/mcp` with a redirect to its login page. Connect once it is `running`.
- The key travels to `api` over plain HTTP, so use a loopback address.
- When somebody changes settings in the web interface, Streamline writes this file
  anew, with every value spelled out: short forms like the ones here become long
  lists, and comments are lost. The entry keeps its meaning, but look for it by its
  name, and keep a copy of what you wrote.

## Sign-in for ChatGPT and Claude

ChatGPT cannot send a fixed key, and Claude on the web prefers to sign in. For
them the extension is an OAuth server of its own. It is off by default. Streamline
must be reachable over HTTPS at a public name, because the two chats call it from
their own servers.

**For a home with one owner**, keep the owner's API key in a file on the server. Then
connecting is Streamline's own sign-in and one button, with nothing to paste:

1. In Streamline, signed in as the account that the assistant acts for: Account
   settings, API keys, create a key. **Full access** if it may make changes,
   **Read only** if it may only look. Choose when it expires: with it ends every
   connection that uses it.
2. Put the key into a file that only Streamline can read (`chmod 600`), nothing else in it.
3. Name the file in `secret_files` as `key-` and the number of the account. The first
   account of an installation is usually 1. The page that asks for consent shows it.

These lines go into the entry that you have. It holds each of `hosts`, `secret_files` and
`settings` once, so add to a line that is there already, and keep the rest of it, such as `writes`:

```yaml
    hosts: ["127.0.0.1:8080", "chatgpt.com:443", "claude.ai:443"]
    secret_files: {key-1: "/path/to/owner.key"}
    settings:
      api: "127.0.0.1:8080"
      oauth: true
      public_url: "https://media.example"
```

The key is used only for the account it belongs to, after that person has signed in
to Streamline in the browser. Streamline reads such files when it starts. **With several users**, add a file for each,
or leave them out: without one the person [pastes a key](#without-a-key-in-a-file).

- `public_url` is the address of Streamline as people type it: `https` and no
  path. A final slash does no harm. `http` is accepted for this computer only.
- The two further `hosts`, with `:443`, let the extension read the public
  description of ChatGPT and Claude. A client that describes itself on another
  host needs that host in the list.

**One rule in the reverse proxy.** Clients first ask for documents under
`/.well-known/` at the root of the site. Streamline answers every unknown address
with its login page, and some clients stop at that. So the proxy must answer 404
there. For nginx:

```nginx
location /.well-known/ { return 404; }
location / { proxy_pass http://127.0.0.1:8080; proxy_set_header Host $host; proxy_set_header X-Forwarded-Proto $scheme; proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for; }
```

For Caddy: `respond /.well-known/* 404` in the site's block. Look first whether
something else on that name needs the folder, such as `acme-challenge` for
certificates, and leave that out of the rule. Streamline's own documentation has
the rest of a proxy's setup, such as `server.trusted_proxies`. A client that looks
only at the root needs more: send `/.well-known/<document>/extensions/mcp` on to
`/extensions/mcp/.well-known/<document>` and answer 404 for the rest. Both ways were
tested with a small proxy made for the tests, the nginx lines in nginx too, the Caddy line not.

**Not through a quick tunnel.** The free `trycloudflare.com` tunnels that need no account
answered 403 to the program that Claude calls with (user agent `Claude-User`) when we tried in December 2026. Signing in
worked there, because that is your browser, and then Claude said "Server not
responding". Another tunnel or a domain of your own works.

**What a person does.** The chat opens a page of Streamline. After Streamline's
own sign-in it shows who asks, the whole address the answer goes to and what the
connection may do. **Allow reading and changes**, **Allow reading only** or
**Refuse**: with the key in a file that is all.

"Allow reading only" holds whatever the key could do.

### Without a key in a file

This is the fallback, for several users who each bring their own key. The page then
also explains how to make one:

1. In another tab: Account settings, API keys, create a key, as above. The form
   suggests read only and 90 days.
2. Back on the page, press one of the buttons.
3. The browser opens its own small sign-in window. Any user name, and the key as
   the password. An extension may show neither a form nor a script, so there is
   no other field to paste it into.

The browser may remember the key until it is closed: do not connect on a shared
computer.

### Connections

**To end a connection**, any of these stops it at once:

- open `https://media.example/extensions/mcp/account/` and press Disconnect;
- delete the key in Streamline, which ends every connection with it (Disconnect does not do that). The connection stays
  on the list until the client has tried to renew it twice, a minute apart, because
  Streamline also refuses good keys while it cannot read its own database;
- disconnect in the chat, if it tells the server so.

**What protects it.** Codes are sent only to the published callback addresses of
ChatGPT and Claude, to programs on the person's own computer, on any port, and to
[addresses that you add](#another-client-or-a-gateway).
PKCE with S256 is required. An access token lasts 15 minutes, a refresh token 30
days from its last use. A refresh token works once. Asked again within a minute,
as after a lost answer or by two processes at once, the server gives the same new
tokens. Used later, or after those tokens were renewed in turn, it ends the
connection, because somebody else has a copy. A thief who is as fast as the client
gets the same tokens as it does; the copy is noticed when one of the two renews
them again and the other comes later. Everything else is under
[What it stores](#what-it-stores).

`oauth_registration: true` also lets clients register themselves, for those that
do not publish a description. By their documentation, ChatGPT and Claude do not
need it. Anyone who reaches the server can then register, so it takes at most 4 KB
and five addresses a time, 20 clients in ten minutes and 200 in all. When it is
full, newcomers are refused; only clients make room that are not connected and
that nobody connected or disconnected for a day.

### Another client or a gateway

A client on the web that is neither ChatGPT nor Claude, such as a gateway that puts several MCP
servers behind one address, gets its answer at an address of its own. Name it, as its
documentation gives it, beside the other settings, such as
`oauth_callbacks: ["https://gateway.example/callback"]`, and restart Streamline.

- The list is empty when left out, and holds ten addresses at most. It needs `oauth: true`.
- Each is the whole address, compared letter by letter: `https`, with its path, without `*`, `#` or a user name.
  Anything else keeps the extension from starting.
- **Add only what you trust.** Whoever receives at that address gets the codes of the people who press Allow. If many
  customers of a service share one address, any of them can ask, so look at the page of consent: go on only if you have just started it yourself.
- The client must list the same address in its own description or registration. One that describes itself also needs its
  host in `hosts`, with `:443`. One that does not needs `oauth_registration: true`.

## Ready to play in Jellyfin

"Downloaded" is not "ready to watch". `get_playback_status` follows a movie
(`movie_id`), or one episode (`series_id`, `season`, `episode`), to the end. The extension
asks Jellyfin itself; Streamline's API does not tell. Add this to the entry that you have, as
above: a second `hosts`, `secret_files` or `settings` is an error, and one in place of the old would
switch signing in off:

```yaml
    hosts: ["127.0.0.1:8080", "127.0.0.1:8096"]
    secret_files: {jellyfin: "/path/to/jellyfin.key"}
    settings:
      api: "127.0.0.1:8080"
      jellyfin: "127.0.0.1:8096"
      jellyfin_paths: [{from: "/data/movies", to: "/media/films"}]
```

- `jellyfin` is the `host:port`, or an address such as `https://jellyfin.example/base`. The
  same host must be in `hosts`, always with its port (`jellyfin.example:443`). Over plain
  HTTP the key is readable on the way: keep it to your own machine or network.
- `secret_files` holds a Jellyfin API key (in Jellyfin: Dashboard, API Keys) under the
  name `jellyfin`. Such a key can do everything in Jellyfin; the extension only sends
  `GET /Items` with it.
- `jellyfin_paths` is needed only when Jellyfin sees the folders under other paths than
  Streamline, as with containers. The first `from` that holds the file decides. They are
  the same pairs as the path mappings of the media server in Streamline.

The answer keeps the steps apart:

| Field | Meaning |
| --- | --- |
| `downloaded` | the download has finished |
| `imported` | Streamline has registered a file in the library |
| `in_jellyfin` | Jellyfin lists the title under exactly this TMDB ID (movie) or TVDB ID, season and number (episode). The same name does not count |
| `playable_source` | that entry has a playable file which is the very one Streamline registered |

`status` is `ready` only when all four are `yes`. `not_ready` names the step that is missing,
also when a download failed (`download_failed`) or its import did (`import_failed`: the file is there, but Streamline gave up
moving it to the library). For a title without a file the queue and the whole download history are read.
`unknown` says what could not be observed: a list of Streamline or a part of it could not be read, Jellyfin did not answer, refused the key or gave
an incomplete list, or it lists another file. `not_configured` means that nobody asked it.
`reason` is a code, `explanation` a sentence. File paths and Jellyfin's address are never in
an answer or in the log.

`ready` does not prove that a certain device can play it, that the file is undamaged, or
that a certain Jellyfin user may see it: the key sees the whole library. Whoever may read
the title in Streamline may ask, with changes switched off too.

There is no link to open the title. Streamline has one (`GET /movies/{id}/play-on`), but it is
made from the address under which Streamline reaches the media server, often a private
or a container's one, and it falls back to a title of the same name.

`download_status` does not ask Jellyfin, so a silent one cannot spoil its answer. For an imported
download it gives the IDs of the title and says to call `get_playback_status`. The
cards have a button "Check in Jellyfin", and the card of downloads asks by itself for what has
just arrived and when you press Refresh. Without `jellyfin` everything else works as before.

## Everything together

An entry with signing in, the check in Jellyfin and changes allowed. Leave out what you do not use:

```yaml
extensions:
  - name: mcp
    source: "/path/to/mcp.wasm"
    enabled: true
    hosts: ["127.0.0.1:8080", "chatgpt.com:443", "claude.ai:443", "127.0.0.1:8096"]
    secret_files: {key-1: "/path/to/owner.key", jellyfin: "/path/to/jellyfin.key"}
    settings:
      api: "127.0.0.1:8080"
      writes: true
      max_release_gb: 10
      oauth: true
      public_url: "https://media.example"
      jellyfin: "127.0.0.1:8096"
      jellyfin_paths: [{from: "/data/movies", to: "/media/films"}]
    grants: {mounts: ["/", "/account"], views: [], services: [http]}
```

## Switch writing on

Two switches, both off by default, and writing needs both:

1. **For the server**: `writes: true` in the settings above. Only whoever can edit
   the configuration file can set it, and Streamline reads it at its start.
2. **For the user**: in the web UI, Settings, Users, the user, Extensions, "Allow
   changes through MCP". Only an administrator can set it, and Streamline refuses
   it to API keys, so an MCP client cannot let itself in through this server. It
   works from the next call on, for all API keys of that user. A call that is
   already running goes on: a replacement still cancels the old download.

With `auth.mode: trusted-network` and `trusted_role: admin`, any program on the
trusted network counts as an administrator without a credential and can set the
second switch, also an assistant that may run commands there. Then only the first
one protects: leave it off, or do not trust that network.

The server's switch alone would open writing to every key at once, and the
user's switch alone would let one click override the owner of the server.
Both apply to connections by sign-in as well. There a third one comes on top: the
person may have allowed reading only.
Streamline tells the extension whose key it is (`GET /auth/me`). If it does not, the
answer is HTTP 502 and nothing works. If a switch cannot be read, writing is off and the
answer says why.

Off means: the tools that need writing are missing from `tools/list`, and a
direct call answers `WRITES_OFF` with who can switch it on and where. Nothing but
the key check goes to Streamline. A release choice made before is not spent.
The cards show the data without buttons, and say who can switch it on.
On means: Streamline's own roles and key scopes still apply. Many clients read
the tool list only once: reconnect after a change.

| Works with writing off | Needs writing |
| --- | --- |
| `search_movie_titles`, `search_series_titles`, `get_series_details`, `download_queue`, `download_status`, `get_playback_status` | `add_movie_to_library`, `add_series_to_library`, `search_movie_releases`, `search_series_releases`, `download_alternatives`, `start_movie_download`, `start_series_download`, `control_download`, `cancel_download`, `replace_download`, and `add_magnet` where `magnet_links` is on |

The release searches start nothing, but they are not free of effects: each one
stores choices in the extension's database, may push out older ones, and costs
every indexer a request. Streamline refuses them to a read-only key too. Without
writing nothing could be done with their result.

An exact title that you ask for is added to the library without a further question, unmonitored; adding downloads
nothing. A download starts only after a release was picked.

## Magnet links

`add_magnet` adds a magnet link that you have to Streamline's own torrent client, as "Add torrent" on the
Torrents page does. It is off unless the settings of the extension say so:

```yaml
    settings:
      api: "127.0.0.1:8080"
      writes: true
      magnet_links: true
```

- **The size limit does not hold for it.** A magnet link names no files and no size, so nothing is known before the
  download starts. That is why the tool has its own switch.
- It needs both [switches for changes](#switch-writing-on), the API key of an administrator and Streamline's
  built-in client. With Transmission, qBittorrent or Deluge add the link in that client and give it the category or
  label `streamline`.
- The download is not linked to a film or a series. `download_queue` does not list it, and no tool here pauses or
  cancels it: use the Torrents page. When it has finished, Streamline imports it if it can tell by itself what it is,
  and asks under Needs attention if not.
- A link of a torrent that the client has already is told as `already_there`.
- The tool tells the model to add only a link that you sent yourself. Like `confirm`, that is no proof: a model that
  is misled by text it has read could add another one.

## Size limit

`max_release_gb` in the settings of the extension is the size of the largest release that may be
offered or started, in GB of 1,000,000,000 bytes. A release of exactly that size is let through.

- Left out, it is 10. It takes a whole number from 1 to 1000. With anything else, such as `0`, `12.5`, `"25"`
  or `off`, the extension does not start, and Settings, Extensions shows why.
- **There is no value for "no limit".** A forgotten or misread setting must not open the door to
  everything. 1000 GB is more than any single film or season needs, and small enough to notice a number
  that was meant in megabytes.
- It counts for one release, so a season pack needs more than an episode. It does not count what
  several downloads take together.
- It holds for the releases that are started through this extension, not for [magnet links](#magnet-links). What somebody starts in Streamline's own web interface, or
  Streamline by its automatic searches, is not held back by it, and a download that is already in the queue
  can still be resumed.
- **It does not look at the free space on the disk.** Before you raise it, see that there is room. Streamline checks
  that by itself before each start (`download.space_check`, on by default), as far as the download
  client tells its free space; then the answer is "not enough space on the download disk".
- Only whoever can edit the configuration file can change it, and Streamline reads it at its start. No tool takes it as an
  argument, and no switch in the web interface shows it.
- It holds from that start on, also for a list of releases made before: a choice above the new limit is
  refused when it is used.

For a movie the limit applies to the size that the indexer advertises. For TV the extension also reads the
release's file list right before the start and refuses if the files exceed the limit or cannot be
read. Streamline fetches the torrent once for that list and again for the start, so the limit relies on
the indexer giving the same torrent both times.

A release whose size the indexer does not tell is never offered, whatever the limit.

A search says how many releases it left out for their size, in `left_out_by_size`: `limit_gb` is the limit in
force, `larger` and `unknown_size` are the numbers, `note` says who can change the limit. Releases that the
quality profile refuses anyway are not counted. `download_alternatives` also gives the reasons, for the first 30 that it left out. The cards show the same under the list.
When a start is refused for the size, the answer and the card name the limit in force and this setting.

## Versions of Streamline

The oldest supported release is **4.2.0**, the newest one tested is **4.3.0**. The same `mcp.wasm` serves both; CI tests the oldest and the newest release with every change of the code, with the cards in Chromium and the TypeScript SDK, and once a week the
newest source without these two. The extension finds out by itself what the server can tell:

| | Streamline 4.2.0 | Streamline 4.3.0 |
| --- | --- | --- |
| May another release take over (`can_replace`) | not told: the extension decides by the kind of download, its torrent and its title | told |
| Blocked releases | not told: `download_alternatives` says so in `blocklist_note`. Releases that failed or were rejected in the last 30 days are left out all the same | left out |
| A failed download (`retryable`) | `download_or_import_failed`: the history does not tell which of the two failed | `import_failed` or `download_failed` |
| A release that names another year than the title | not marked: `download_alternatives` leaves it out by itself; `search_movie_releases` and `search_series_releases` offer it, so look at the year in its name | left out |

The extension tells the two apart by the list of blocked releases (`GET /activity/blocklist`),
which came in the same change as `can_replace`. If that request gets no clear answer, nothing is
replaced and the answer says that it is not known.

Since 4.3.0 Streamline loads only the wanted episodes of a season pack (`download.selective_files`, off by default before). If the same pack is started
again for other episodes, they join the download that is there: the answer then has no `download_id` and says so, and cancelling that download cancels all of them.
4.2.0 refuses the second start, as its client has the torrent. The size limit counts the whole pack in both.

Streamline 4.0 and 4.1 start the extension too, but do not say whether a download is an episode
or a season, so no episode can be replaced there.

## Connect a client

**ChatGPT** (after [setting up sign-in](#sign-in-for-chatgpt-and-claude)): in its
settings, add an app or connector with your own server address,
`https://media.example/extensions/mcp` without a final slash, and OAuth as the
authentication. **Claude**: Settings, Connectors, add a custom connector with the
same address. The names of these menus change; the address does not. Then follow
the page that opens. After an update, or after a switch was flipped, let the chat
read the tools again or connect anew.

**Claude Code** and other programs on your computer can sign in too, or use a key.

**A client with a key.** Create an API key in Streamline for the account the
client acts for, and point the client at the extension:

- URL: `http://<streamline>/extensions/mcp/` (keep the final slash)
- transport: Streamable HTTP
- header: `Authorization: Bearer <key>` or `X-API-Key: <key>`

For example, in a client that takes a JSON configuration:

```json
{
  "mcpServers": {
    "streamline": {
      "type": "http",
      "url": "http://127.0.0.1:8080/extensions/mcp/",
      "headers": {"Authorization": "Bearer <key>"}
    }
  }
}
```

With writing on:

| Key | What works |
| --- | --- |
| full scope, member | everything except `control_download`, `cancel_download`, `replace_download` and `add_magnet` |
| full scope, administrator | everything |
| full scope, request-only account | title search, details, queue and status |
| read-only scope | title search, details, queue and status |

A request without a key, with a key Streamline does not accept, or with two
different keys gets 401, also for `initialize` and `tools/list`.

Claude on the web can also send a fixed key in a request header of a custom
connector. That was not tried.

The server is stateless: POST only, plain JSON answers, no sessions, no event
stream, no batches. It speaks protocol versions 2025-11-25 and 2025-06-18.

**One HTTP 400 at the start of a session is normal.** ChatGPT and Claude first try the
revision 2026-07-28, which has no `initialize`: they send a request, by the official SDKs
`server/discover`, with that version in `MCP-Protocol-Version`. This server does not have that revision. For such a server the
specification wants a 400 without one of the revision's own error codes, and that is what
sends the client on to `initialize`. Only the full support of 2026-07-28 would save the call.

## Cards

Two pages for chats that support MCP Apps. Both are in English or Russian, as the
chat says, and call the same tools with the same checks as the chat itself. They
load nothing but the posters of films in the card of titles and releases, from `image.tmdb.org`;
a film without one has a plain surface in its place. Series have none: Streamline gives pictures of TVDB, which
are not passed on. A chat that shows a card is asked not to repeat its data.

- **Titles and releases** (`search_movie_titles`, `search_series_titles`,
  `search_movie_releases`, `search_series_releases`): films with their state in
  the library and the original title if it differs, "Check in Jellyfin" if that is set up, and "Show releases". For a film that is not in the
  library the row says that it will be added; adding downloads nothing. If the server marks one
  title as exact, the others are folded behind "Other titles". Then the releases with
  quality, translation, size and seeds, to sort and filter. "Seeds: unknown" means
  that the indexer gave no number. One is started by
  choosing it and pressing Download. The card then follows this download and has Pause, Resume and Remove
  for it, which need the key of an administrator as everywhere and are missing for other roles. They are also missing when the start did not
  give the ID of the download, since the one in the queue may be another. A second start of a release that is
  loading already is refused, and the card says so and shows the one that runs. The exception is a season pack
  that is started again for other episodes on Streamline 4.3.0: it joins the running download, which the card cannot name,
  so it says so and shows the whole queue. For a
  series, name the season in the chat. A list of titles does not hear what the chat
  does later: a film that the chat has added is still "Not in the library" there until you press
  Refresh. "Show releases" works all the same and changes no setting of the film.
- **Downloads** (`download_queue`, `download_status`): progress and size, refreshed for up
  to 15 minutes, with Pause, Resume, Remove and Replace, and "Check in Jellyfin" for what
  has arrived in the library. Remove asks again before it
  does anything, and then says what is known of the torrent and its files, see [Cancel and replace](#cancel-and-replace). Replace lists the other releases and starts nothing until one is
  chosen and the button is pressed.

Each change is sent once. If the answer is lost, the card says that the outcome is
not known and shows the queue; it never repeats a change by itself. After a change
it waits two seconds, because Streamline shows the same queue for that long.
When the connection has ended, a card that is still open drops its data and buttons at its next call and says to connect again.
With changes switched off there are no buttons that change anything, only the reason. For an account that is not an administrator's
there are no Pause, Resume, Replace and Remove, and the card of downloads says who can do that. Whether a key may only read is not known before the first try. A refusal
by role takes the buttons away, in both cards. A client without cards gets
the same data as text.

## Cancel and replace

Films and series only: `download_queue` counts music, books and entries without a title in `not_shown`, and an ID of one of them is
answered as if it did not exist.

`cancel_download` cancels only what is still downloading. A finished, importing
or held download gives `NOT_CANCELLABLE`. The release is not blocklisted, so for a monitored title Streamline may
take it again by itself. A repeat says that the download is gone.

**It must be proved to be unfinished.** Removing a torrent deletes its files, and Streamline's queue
repeats the last status and progress of a torrent that it cannot read. So the torrent is stopped
first, and it is removed only when Streamline shows that it read it as stopped and unfinished after that:

- For Streamline's built-in client the torrent itself is read.
- For Transmission, qBittorrent and Deluge the status in the queue must change. **A download that is paused already
  is therefore resumed for about two seconds** and paused again. If it finishes in that time, it is not cancelled, and Streamline may import it.
- One that is in an error is stopped and **never started**: its client could then check its files from the beginning, and a finished one
  would look unfinished for that long. If the stop does not end the error, it is mostly not cancelled: look at it in the download client.

Without that proof the answer says that the download was not cancelled, and it goes on as before: running, or paused if
it was paused. If that fails too, the answer says that it may have been left paused, or may be running. One in an error may be left paused as well, and the answer says so. All this happens when Streamline cannot
reach the client, the client answers slowly, or the torrent is no longer in it. In the last case an administrator can remove the entry in the web UI.

**Another download of the same title**, that is of the same film or the same episode, or a season pack with that episode, may write to the same files, and these would go too. A release whose
name has several episodes, such as `S02E07E08`, `S02E07-E08` or `S02E07-08`, is one of each of them, and `S01E12-S02E02` one of all from the first to the last, in both seasons. So nothing is removed beside one that has finished and is still in the queue
(`NOT_CANCELLABLE`: it can go once the other one has been imported), nor beside one that is **not seen to be unfinished**, unless the names of their files are known to differ. The queue alone does not show it,
as it repeats the last status and progress of a torrent that Streamline cannot read:

- In the built-in client the other torrent itself is read. It must be loading, stalled or paused below 100 percent.
- With Transmission, qBittorrent and Deluge the queue must show a **speed** for the other one: Streamline gives one only for a torrent that it has just read. A rising progress does not count, as a client
  that checks the files of a finished torrent shows that too. So beside one that is paused, stalled, in an error or silent the answer is that the download was not cancelled.
  Try again when `download_queue` shows a speed for the other one (`control_download` resumes a paused one), or when it has been imported. **If neither gets any data**, as when nobody shares them,
  that moment may never come. Then look which files both have, and remove one of them in the download client or in Streamline's web UI. Both delete what you tell them to, without these checks.

**One that has left the queue counts as well**, since its files can still be there. The download history tells:

- Its import has **failed**: nothing is removed. Streamline leaves the files where they are and can try the import again. This download can go once that has worked, or once an administrator has deleted the entry from
  Streamline's history because nobody needs its files. It does not stand in the way if it is known to have no files: it never finished, or it was rejected and its torrent removed. Streamline 4.2.0
  tells only the second, so there every other failed download does.
- It was **imported**: the download is removed, as the library has a file of its own. The torrent of the other one can lose the files that it shares; `shared_files` is then `imported`.
- It left the queue during the call and is not in the history either, or the history cannot be read: nothing is removed. Try again.

**Another episode of the same series** can have files in common with this one as well, when both torrents have one folder: a video with two episodes, or a small `Season.nfo`.

- Streamline's built-in client tells the names on disk. So there all downloads of the series are compared, whatever their season, and one with the same name is treated like another download of the title.
- With Transmission, qBittorrent and Deluge nobody can tell. The download is cancelled, as cancelling would be useless in a series otherwise, and `shared_files` is `season` if another episode of the season is in the queue, or its import
  has failed and not all of its episodes were imported since. A failed release that runs over the end of a season, such as `S01E12-S02E02`, is told of even when they were. A name of whole seasons, such as `S01-S03`,
  is compared only by the season that the download is filed under. The `note` has its ID. The person decides whether that matters: normally each torrent has files of its own.
  Nothing is said of episodes that were imported, as the library has them and nearly every series would bring the warning. Their torrents can lose a file that they share.

All of this is looked at before the download is stopped and again right before the removal. If it fails then, the download goes on as before.

**Removed from the queue is not removed from the client.** Streamline says that a download is cancelled also when its
download client did not remove the torrent. `client_removal` says what is known:

| `client_removal` | Meaning |
| --- | --- |
| `confirmed` | the torrent and its files are gone. Only the built-in client can tell |
| `not_confirmed` | Streamline asked its client to remove both and does not say whether that happened. This is the normal answer with Transmission, qBittorrent and Deluge |
| `files_pending` | the torrent is gone, its files could not be deleted yet. Streamline tries again |
| `still_in_client` | the torrent is still in the built-in client |

If Streamline's answer to the removal is lost, the queue and the history decide whether the download is gone; if they cannot be read, the
outcome is reported as unknown. If Streamline fails and the download is still in the queue, its torrent and files may be deleted already, because Streamline removes
those first.

**Deleting a title in Streamline takes its download out of the queue, but not its torrent out of the client.** It goes on there, and no tool here shows it. If that
happens while the download is being cancelled, the answer says that the torrent may have been left in the client, paused or running.

If another download of the same movie or episode is in the queue, `shared_files` is `same`
when their files are the same, or `unknown` when that could not be checked, see below. One of another episode of the season gives `season`, and one that was imported before
`imported`. When more than one of these holds, `shared_files` has the first in this order and `also_shared` lists the others. So a replacement beside a download that was imported before gives
`unknown` for the new release and `imported` for the old one. A `note` says all of this in words.

An answer counts only if it is Streamline's own, whether it says yes or no. If something else answers in its
place, such as a proxy with its login page, a redirect or a 403 of its own, a start, a pause or a resume is
reported as not known and never sent again by itself: look at the queue. The same holds for a page that looks like Streamline's own. A refusal counts only in the words that
Streamline is known to use for that very request, since a proxy can refuse in the same form. Cancelling finds out by the queue
and the history, adding a title by the library. One case cannot be told: something in between lets a start, a pause or a resume through and then answers with an exact copy of
Streamline's own refusal. Then the answer says that nothing was started or changed, although it was.

`download_alternatives` lists other releases for the same title and what it left
out and why. Its `note` warns when file names cannot be compared.

`replace_download` puts the release the user chose in place of the old download.
Streamline has an endpoint for this, but it picks the release by itself and
blocklists the old one, so it is not used. Instead the new release is started,
looked up in the queue, and only then is the old download cancelled, in the way
above. Other downloads of the title are looked at before anything is started, and again before the old one is removed; if that fails then, the old one is kept (`started_old_kept`).
The release that this call has just started need not show a speed, or hardly any download could be replaced. If it has left the queue already, or is seen to have finished at once and
the names are not known to differ, the old one is kept. `status` is:

| Status | Meaning |
| --- | --- |
| `replaced` | both steps are done; `client_removal` and `note` say what became of the old torrent, and whether common files could not be ruled out |
| `started_old_kept` | the new one was started, the old one was not cancelled; `note` says why |
| `started_old_gone` | the new one was started, the old one had left the queue without this call: it ended, another call cancelled or replaced it, or its title was deleted. If it was replaced twice, two new releases may be running |
| `started_old_unknown` | the new one was started; whether the old one was cancelled, or its torrent deleted, is not known |
| `unconfirmed` | it is not known whether the new one was started; the old one was left as it was |

An error means that nothing was started and the old download runs on.
`NOT_REPLACEABLE` comes before any change, for:

- what Streamline does not let be replaced, files that were uploaded by hand, and a download
  without a torrent;
- anything but a movie or a single episode. A second season pack would be filed
  under one episode while the first is running;
- a download beside another one of the title that has finished, see above. Beside one that is not seen to be unfinished, or whose import has failed, nothing is started either, without that word, as another try can succeed;
- a title that already has a file. A release started by hand would not be
  imported beside it.

What Streamline's API leaves open:

- **Whether downloads of different episodes share files is not known** with Transmission, qBittorrent and Deluge, as Streamline names the files of its built-in client only. If two torrents write into the same folder and have a file
  in common, removing one deletes that file for the other too, also when that one has finished. The answer can only warn, see above.
- The episodes in the name of a release are found in the usual forms with a season and an episode number. Rarer ones, such as `S02E07+08`, `S02E07,08` or `S02E07v2-E08`, count as the first episode only, and then there is just the warning. The other way round, a short number right
  after a dash counts as an episode, so `S02E07-5.1` is refused beside a finished S02E05: that one can go once the other has been imported. A torrent that holds more than its name says is not seen.
- Between the proof and the removal, a moment later, another program can resume the torrent. If it finishes in that
  moment, its files are deleted. Another download of the title that writes to the same files can finish in that moment as well, and loses them. Streamline has no removal under a condition. Files in the
  library are not touched in any case.
- A torrent of the same title that Streamline has no download for is not seen: one that somebody put into the client by hand, also if Streamline proposes to import it, or one whose entry was deleted from the history.
  If it has files of the same name, they are deleted too.
- qBittorrent shows a torrent that waits in its own queue as paused. Such a download can be refused, because it does not
  run when it is resumed. It is then paused and no longer waiting, and the answer says so: resume it, and cancel it once it shows as downloading.
- Streamline shows a torrent whose files are being checked as downloading. If a client checks a finished torrent just when it is cancelled, for a reason of its own, it can look unfinished.
- It does not mark a torrent that it could not read, so `download_queue` and `download_status` can show an old status and progress.
- Two torrents with the same name on disk share their files, and removing one
  takes the other's. That is refused unless the other one is seen to be unfinished, see above. The one exception is the release that a replacement has just started: if it finishes within these
  seconds and Streamline cannot read it at that moment, and it has the file names of the old one, what it loaded is deleted, and it has to be started again. Nothing that was there before the call is lost by that. Streamline shows those names for its built-in client only.
  There the old download is kept in that case. With Transmission, qBittorrent or
  Deluge nobody can tell: releases with the same title are left out, the user is
  warned before the choice, and `replaced` comes with a `note`. Keeping the old
  download would not help, as cancelling it later removes the same files. If the
  new download then fails, start it again.
- A finished torrent that its client is just checking again, before Streamline has
  imported it, can look unfinished. The built-in client says that it is checking, unless the torrent is paused; the others do not tell. Cancelled in that moment, it would be
  removed with its files. This follows from the source and was not seen.
- After a replacement Streamline shows the movie as `wanted` until the import. Its
  automatic searches skip a title that has a download running.
- A replacement counts as picked by hand: Streamline does not replace it by itself
  when it stalls.

## Security model

- **No rights of its own.** Every call to Streamline carries the caller's API key, and Streamline decides. A request without a valid key gets `401`, also for the list of tools, also when loopback is a trusted network.
- **Keys are not kept.** A key that a client sends is never stored, logged or returned. A key pasted while signing in is stored encrypted under a key made from the current token, which only the client has. Codes, tokens and one-time links are stored as SHA-256 only.
- **Sign-in** requires PKCE (S256) and sends codes only to the published callback addresses of ChatGPT and Claude, to programs on the person's own computer, and to addresses that you add as `oauth_callbacks`. Access tokens last 15 minutes. Refresh tokens work once; a late second use ends the connection.
- **Ending a connection** takes effect at once: Disconnect on `/extensions/mcp/account/`, or delete the API key in Streamline.
- **[Two switches](#switch-writing-on) for changes**, and neither can be flipped with an API key.
- **Sandboxed.** The module has no folder and no database view, and reaches only the servers under `hosts`.
- **Cards** load nothing but film posters from `image.tmdb.org`, and hold no rule of their own: the server checks every press again.

What it cannot protect you from:

- **The chat sees what the tools answer**: titles, your queue, release names. That data goes to the company that runs the chat.
- **A model can misread you or be misled** by text such as a release name. The switches and the choice of a release limit what comes of it; `confirm: true` is set by the model and is no proof that a person agreed.
- With `auth.mode: trusted-network` and `trusted_role: admin`, every program on that network can set the user's switch. Then leave `writes` off.

To report a vulnerability, see [SECURITY.md](../../SECURITY.md). Do not open a public issue for it.

## What it stores

A release search stores each offered release for ten minutes in the extension's
own SQLite database: a random ID, the SHA-256 of the caller's key, what the
release is for, and the release as Streamline returned it, including its sealed
link. A choice works once, only for the same key and the matching tool. A key
keeps its latest 60 or so, about four searches; older ones stop working. At most
512 are kept for all keys together; beyond that a search is refused. A choice
from `download_alternatives` works only for that download. The extension also
stores the IDs of the users who may write, and the poster addresses of the last 500 films
that title searches found, without who searched. A key that a client sends is never stored, logged or returned, and sealed
links and Streamline's own error texts never reach the client or the log, apart from the few words that name the
role a request needs.

With sign-in on it also stores, for each connection: the account's ID, the client's
name and address, what was allowed and when. Codes, tokens and one-time links are
stored as SHA-256 only. The pasted API key is stored encrypted under a key made from
the current token, which only the client has: a copy of the database does not give
the API key away. The running extension does see it with every request. The
server's log shows the addresses of one-time links; they work once and for ten
minutes. Expired rows are deleted.

## Operations

**State.** Everything is in the extension's own SQLite database, `<data_dir>/extensions/mcp/data.db`: who may make changes, connections, release choices of the last ten minutes, and the poster addresses of the last 500 films found. See [What it stores](#what-it-stores).

**Backups.** Without `data.db`, users connect again and an administrator sets their switches again. Nothing in the library is lost.

**Disabling.** `enabled: false`, or Settings → Extensions. `/extensions/mcp` then answers `404`, also to connected chats. Connections go on when you enable it again, as long as their tokens have not run out.

**Logs.** Failures are in Streamline's log as `MCP tool failed`, with the tool and a short reason, without keys and without Streamline's raw error text.

## Upgrading

1. Read the release notes and [CHANGELOG.md](../../CHANGELOG.md).
2. Replace `source` and `sha256` in the configuration file and restart Streamline.
3. Approve again if Streamline asks for it.
4. Let each chat read the tools again, or disconnect and connect: chats keep the old texts and cards.

Set a new setting only after the new version is in place: the extension does not start with a setting that it does not know.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| The extension is `failed` | Settings → Extensions shows the reason. Often `api` is missing in `hosts`, a setting is misspelled, or a file in `secret_files` is empty |
| `/extensions/mcp` answers `404` | The extension must be approved and `running` |
| `/extensions/mcp` answers a redirect or Streamline's login page instead of JSON | The extension is still `starting`, for example right after a restart of Streamline or its approval. Wait until **Settings → Extensions** shows `running`, then connect |
| Opening the address in a browser shows an error | That is right: it takes `POST` requests of MCP clients only |
| `401` with an API key | The key has expired or was deleted, or two different keys were sent |
| `502` and "it could not be checked whose API key this is" | `api` must be the port on which Streamline itself listens, not the one that a proxy or a container publishes, and nothing else may answer there, such as a login page |
| The queue works, but a title search fails (`movie search failed, check TMDB configuration` or `series search failed`) | Streamline's own TMDB or TVDB key is missing or wrong: Settings → Metadata, then restart. Streamline's log has the reason |
| `WRITES_OFF`, or tools are missing | [Both switches](#switch-writing-on), and whether the connection was allowed to read only. Then reconnect |
| ChatGPT or Claude cannot start signing in | `public_url` is exactly the address in the browser, without a path. The proxy answers `404` under `/.well-known/`. `chatgpt.com:443` or `claude.ai:443` is in `hosts` |
| Signing in works, then Claude says "Server not responding" | A free `trycloudflare.com` quick tunnel: in December 2026 these answered `403` to Claude's program (user agent `Claude-User`). Use another tunnel or a domain of your own. Look for other rules that block bots, too: `Claude-User` must get through |
| One HTTP `400` at the start of each session | Normal: the client tries a newer protocol version first and then goes on |
| HTTP `500` without a text | Streamline stops an extension after 30 seconds, often because of slow indexers. After a start, look at the queue before you try again |
| The chat shows old cards or tools | Reconnect: chats keep them |

## What may surprise

1. Films need a TMDB ID and series a TVDB ID. Series are identified by `tvdb_id` only.
2. `add_movie_to_library` takes two calls to Streamline, add and then turn monitoring off, so
   the movie is monitored for a moment. If the second is not confirmed, the
   movie itself is read, and the answer is an error saying that it was added and IS, or may be, monitored. If the first is refused or
   not clearly answered, the answer says what the library has, and that it is not known who added it, as the library is not read before. A movie that is there keeps its settings. `add_series_to_library` does the same,
   with the preset `none`.
3. Nothing above the [size limit](#size-limit) is started, 10 GB unless a setting says otherwise,
   and no release of unknown size.
4. Releases an indexer files only under Prowlarr category 8000 (Other) are not
   searched.
5. Streamline does not say which download a start created. The extension looks
   for it afterwards in the queue and the history, among those that were created before
   Streamline answered the start. If it is not certain, the
   answer has a `note` and no `download_id`. For an episode or a season Streamline tells the time of
   its answer in whole seconds only: a later download of the same release is still taken for the
   right one if the right one was removed and the other started within that same second.
6. `download_status` never says that a title is ready to play: `get_playback_status` does, with
   settings of the extension, not with the media servers of Streamline. In `download_status`,
   `jellyfin` is `unknown` (not checked) for an imported title; for TV too, or `not_applicable`
   when no Jellyfin is set up.
7. `get_series_details` lists seasons and episodes only for a series in the
   library. For others it gives `season_count` and `episode_count`.
8. A release whose indexer gave no number of seeders has no `seeders`. A 0 is a reported zero.
9. A release choice belongs to the API key that searched for it, lasts ten minutes and works once.

A list that could not be read completely is an error, never an empty result.

## Limits

- Streamline stops an extension request after 30 seconds and answers HTTP 500
  with no explanation. A release search with slow indexers can run into this.
  After such a stop during a start, check the queue before trying again.
- A start that has already spent 12 seconds on its checks is not dispatched. The
  choice is used up by then, so search again.
- An extension cannot give up on a request. If Jellyfin takes one and never answers, the
  whole call ends that way after 30 seconds. After two such calls, further checks of the same
  account answer `unknown` at once until five minutes after the first. Somebody who presses Stop during
  a check looks the same to the extension, so one lost call stops nothing, and no account can stop
  the checks of another; a check that gets its answer clears all of this. A Jellyfin that
  refuses the connection or answers with an error is `unknown` at once.
- Jellyfin has no search by provider ID, so each check reads its list of movies or series,
  500 at a time, and stops after 20 seconds in all.
- Streamline runs at most four requests of an extension at a time. The others
  wait, even a `ping`, and that wait does not count towards the 30 seconds: a
  few slow release searches hold up every client.
- Streamline serves the same queue for two seconds. If it was read just before a
  start, or before `download_status` is asked for an unknown ID, the extension
  waits for a new one. Streamline gives extensions no real sleep, so each such
  wait keeps one CPU core busy for up to about two seconds.
- Streamline counts failed keys by address, and all clients of the extension
  share its loopback address. After about 20 wrong keys a further one is
  answered with 429 instead of 401; accepted keys are not affected. With
  loopback in the server's `trusted_proxies` each client counts for itself.
- Finding a title by ID means reading the library, 100 titles per request. If
  that takes longer than 20 seconds, the tool gives an error.
- Pausing, resuming, cancelling and replacing need an administrator's key.
- Cancelling reads the whole download history first, for other downloads of the title. If that takes longer than 20 seconds, nothing is cancelled or replaced.
- Cancelling waits in the same way for one new queue, or for two when the download was paused, did not stop at once or is not the only one of its title, a replacement for up to
  four, so they take some two to seven seconds, and nine and the time of the start. When Streamline or the client is so slow that the
  proof might not fit into the 30 seconds, the download is not cancelled, and a replacement keeps the old one.
- When Streamline stops a change after 30 seconds, the steps that were still to come are missing,
  and nobody says so:
  - a start may have happened, and its choice is used up: check the queue;
  - a download may have been cancelled, when its client took too long to remove the torrent: it is then no longer in the queue;
  - a cancelled download may be left paused and not removed, or one that was paused may be left running: check the queue, and cancel, pause or resume it;
  - after a replacement both downloads may be running, or the old one is left paused: check the queue;
  - a title that was added may still be monitored, so that Streamline may download it by itself: turn
    monitoring off in Streamline. Adding it again does not, since a title that is there keeps its settings.
- Tried by hand with made-up releases only. Version 0.5.0, in the real ChatGPT on 27 December 2026: starting, pausing, resuming and removing a
  download in the card of a film. An earlier build, in the real ChatGPT and Claude on 26 December 2026: all cards, cancelling and replacing, adding an
  exact match at once, and showing one card instead of two. All else, with everything that is new in 0.5.1, was tested in the stand and in Chromium only. The check in Jellyfin was tested against
  an imitation, not with a real Jellyfin, and cancelling against an imitation of Transmission and with Streamline's built-in client, not with a real
  Transmission, qBittorrent or Deluge. Without the proxy rule the TypeScript SDK fails.
- The key is pasted into the browser's own sign-in window. A browser inside an app
  may not have one: connect from an ordinary browser on a computer.
- Changing `public_url` stops all connections. They are deleted as soon as anybody
  signs in, renews or opens the Disconnect page under the new address; if the old one
  comes back before that, they go on. Switching `oauth` off stops them; switched on
  again within 30 days they go on.
- A connection made while changes were off, by a chat that asked only for reading,
  stays read-only: disconnect it and connect again.
- Changing the password in Streamline deletes the account's keys, and so ends its
  connections.
- With `auth.mode: trusted-network` Streamline may let a person in without an
  account. Such a visitor cannot connect anything.
- There is no check of the `Origin` header: a browser does not send the key by
  itself, so a foreign page cannot use it.
