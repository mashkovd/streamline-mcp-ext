<div align="center">

# streamline-mcp-ext

**Your [Streamline](https://github.com/DataHearth/streamline) library, in a chat with ChatGPT, Claude or another MCP client.**

An MCP server, shipped as a sandboxed WebAssembly extension.

[![CI](https://github.com/mashkovd/streamline-mcp-ext/actions/workflows/ci.yaml/badge.svg)](https://github.com/mashkovd/streamline-mcp-ext/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/mashkovd/streamline-mcp-ext?sort=semver)](https://github.com/mashkovd/streamline-mcp-ext/releases/latest)
[![Go](https://img.shields.io/github/go-mod/go-version/mashkovd/streamline-mcp-ext?filename=guest%2Fgo.mod)](guest/go.mod)
[![License: GPL-3.0](https://img.shields.io/github/license/mashkovd/streamline-mcp-ext)](LICENSE)

[Quick start](#quick-start) · [Permissions](#permissions) · [Sign-in](#sign-in-for-chatgpt-and-claude) · [Changes](#allowing-changes) · [Security](#security-model) · [Troubleshooting](#troubleshooting) · [Development](#development) · [User guide](docs/wiki/MCP.md)

</div>

---

Streamline loads `mcp.wasm` and serves it at `/extensions/mcp`. An MCP client that connects there can search titles, look at the download queue and tell whether a title is ready to watch. If you allow it, the client can also add titles, search releases, start the release you pick, and pause, cancel or replace a download.

This is a community extension. It is not an official part of Streamline, and it is not made or endorsed by OpenAI, Anthropic, Jellyfin or TMDB.

| Titles | Releases | Downloads |
| --- | --- | --- |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/titles-dark.webp"><img alt="A card with three films, the exact one first" src="docs/pictures/titles-light.webp" width="270"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/releases-dark.webp"><img alt="A card with releases, their quality, size and seeds" src="docs/pictures/releases-light.webp" width="270"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/downloads-dark.webp"><img alt="A card with three downloads: one running, one paused, one failed" src="docs/pictures/downloads-light.webp" width="270"></picture> |

The pictures come from the test stand. The titles are made up and the posters are drawn placeholders.

## Contents

- [Features](#features)
- [Compatibility](#compatibility)
- [Quick start](#quick-start)
- [Permissions](#permissions)
- [Sign-in for ChatGPT and Claude](#sign-in-for-chatgpt-and-claude)
- [Allowing changes](#allowing-changes)
- [Size limit](#size-limit)
- [Tools](#tools)
- [Security model](#security-model)
- [Operations](#operations)
- [Upgrading](#upgrading)
- [Troubleshooting](#troubleshooting)
- [Limitations](#limitations)
- [Development](#development)
- [Releasing](#releasing)
- [Contributing](#contributing)
- [Streamline repositories](#streamline-repositories)
- [How it was written](#how-it-was-written)
- [License](#license)

## Features

- **Sixteen tools** for films and series: search, add, releases, start, queue, pause, cancel, replace, status.
- **Read-only until you say otherwise.** Changes need a switch in the configuration file and one for each user.
- **You pick the release.** The tools tell the model to ask, a start needs the ID of a listed release and `confirm: true`, and that ID works once and for ten minutes.
- **Two ways to connect**: a Streamline API key in a header, or signing in through Streamline (OAuth 2.1), which ChatGPT and Claude on the web use.
- **Cards** in chats that support MCP Apps: titles, releases and downloads with buttons, in English and Russian. The card that starts a download can also pause, resume and remove it. Other clients get the same data as text.
- **Ready to watch or not**: with a Jellyfin set up, `get_playback_status` tells whether Jellyfin has the very file that Streamline registered.
- **"Not known" is said.** A list that could not be read is an error, never an empty list.

## Compatibility

| streamline-mcp-ext | Streamline | Extension contract | Served at |
| --- | --- | --- | --- |
| current | **4.2.0** or newer, tested with 4.2.0 and 4.3.0 | 2 | `/extensions/mcp` |

The same `mcp.wasm` serves all of them. CI tests the oldest and the newest release, with the cards in Chromium and the TypeScript SDK, and the newest source without these two. A few answers are less exact on 4.2.0, see [Versions of Streamline](docs/wiki/MCP.md#versions-of-streamline). Streamline 4.0 and 4.1 load the extension but are not supported.

It speaks MCP over Streamable HTTP, protocol versions 2025-11-25 and 2025-06-18.

## Quick start

Streamline itself must be able to find titles: it needs a TMDB key for films and a TVDB key for series (**Settings → Metadata**, then a restart). If adding a film in its web UI works, this is done.

This gives a read-only connection with an API key. For ChatGPT and Claude on the web, do this first and then [set up sign-in](#sign-in-for-chatgpt-and-claude).

**1. Declare the extension** in Streamline's configuration file. The [release notes](https://github.com/mashkovd/streamline-mcp-ext/releases/latest) print the `source` and `sha256` lines; the checksum is also in `mcp.wasm.sha256`.

```yaml
extensions:
  - name: mcp
    source: https://github.com/mashkovd/streamline-mcp-ext/releases/download/vX.Y.Z/mcp.wasm
    sha256: <the release's SHA-256>
    enabled: true
    hosts: ["127.0.0.1:8080"]
    settings: {api: "127.0.0.1:8080"}
```

Or build it yourself, also when there is no release yet. This needs Go only:

```sh
git clone https://github.com/mashkovd/streamline-mcp-ext.git
cd streamline-mcp-ext
./build.sh                                   # prints the absolute path of mcp.wasm
```

Then `source` is that absolute path, as Streamline sees it, and `sha256` can be left out:

```yaml
    source: /path/to/streamline-mcp-ext/mcp.wasm
```

In a container, mount the file and write its path inside the container.

`api` is the address at which Streamline reaches itself: `127.0.0.1` and its own `server.port`, also in a container. `hosts` must hold the same value. These two lines can only be written in the file, so adding the extension in the web UI alone is not enough.

**2. Restart Streamline and approve the extension** in **Settings → Extensions**, or with `POST /api/v1/extensions/mcp/approve`. Until then it is in `needs approval` and runs nothing. Connect only once it shows `running`: while it is `starting`, Streamline answers with its login page.

**3. Create an API key** in Streamline under Account settings, API keys. **Read only** is enough for now.

**4. Add the server** to your MCP client:

| Field | Value |
| --- | --- |
| Transport | Streamable HTTP |
| URL | `https://<your-streamline>/extensions/mcp/` (with the final slash) |
| Header | `Authorization: Bearer <key>` or `X-API-Key: <key>` |

Ask for the download queue. An answer, even an empty queue, means that the connection works. Then search for a film: that also needs the TMDB key.

## Permissions

The manifest asks for the following, and nothing else.

| Asks for | Why |
| --- | --- |
| The `/` mount (all of `/extensions/mcp`), checking credentials itself | MCP clients send an API key or an access token, not a Streamline session |
| The `/account` mount, with Streamline's own sign-in | The page on which a person allows or ends a connection. It answers `404` while sign-in is off |
| `http` | To call Streamline's REST API with the caller's key and, if you set them up, Jellyfin and the pages on which ChatGPT and Claude describe themselves. It reaches only what you list under `hosts` |
| One settings card (`mcp`) | The switch with which an administrator lets a user make changes |

It asks for **no view of the database, no folder and no `ffmpeg`**. Everything it knows about your library comes from the REST API, with the rights of the key that asks.

What to list under `hosts`:

| Host | When |
| --- | --- |
| `127.0.0.1:8080` | always: the same value as `settings.api` |
| `chatgpt.com:443`, `claude.ai:443` | with sign-in, for the client that you use |
| your Jellyfin, with its port | with the check in Jellyfin |

## Sign-in for ChatGPT and Claude

ChatGPT cannot send a fixed key, and Claude on the web prefers to sign in. For them the extension is an OAuth server of its own, off by default. Streamline must be reachable over HTTPS at a public name, because both call it from their own servers.

1. Create an API key for the account that the chat acts for, and put it alone into a file that only Streamline can read.
2. Add to the entry (the lines that are there stay; add to them):

   ```text
   hosts: ["127.0.0.1:8080", "chatgpt.com:443", "claude.ai:443"]
   secret_files: {key-1: "/path/to/the.key"}     # 1 is the number of the account
   settings:
     api: "127.0.0.1:8080"
     oauth: true
     public_url: "https://media.example"
   ```

3. Let your reverse proxy answer `404` for `/.well-known/`, or some clients stop at Streamline's login page. For nginx: `location /.well-known/ { return 404; }`. Leave out what something else there needs, such as `acme-challenge`.
4. Restart Streamline.
5. In the chat, add a connector with your own server address `https://media.example/extensions/mcp` (no final slash) and OAuth. The page that opens is Streamline's sign-in, then one question: reading and changes, reading only, or refuse.

Without a key in a file, the person pastes one into the browser's sign-in window. That and everything else is in the [guide](docs/wiki/MCP.md#sign-in-for-chatgpt-and-claude).

## Allowing changes

Changes need **both** switches, and both are off by default:

1. **For the server**: `writes: true` under `settings`, then a restart. Only whoever edits the configuration file can set it.
2. **For the user**: **Settings → Users → the user → Extensions → "Allow changes through MCP"**. Only an administrator can set it, in the web UI, and it works from the next call on.

On top of that, Streamline's roles and key scopes still apply, and a connection that was allowed to read only stays read-only. While changes are off, the tools that need them are not listed, and a direct call answers `WRITES_OFF` and says who can switch what on. Many clients read the list of tools once, so reconnect after a change. More in the [guide](docs/wiki/MCP.md#switch-writing-on).

## Size limit

No release above 10 GB is offered or started. To change that, add `max_release_gb` to the entry's `settings`, beside what is there, and restart Streamline:

```yaml
    settings: {api: "127.0.0.1:8080", max_release_gb: 25}
```

It takes a whole number from 1 to 1000, in GB of 1,000,000,000 bytes, and holds for one release: a film, an episode or a whole season. There is no value for "no limit". Only whoever edits the configuration file can change it, never a chat. When a release is left out or refused for its size, the answer and the card name the limit in force and this setting. It does not hold back what is started in Streamline itself, by hand or by its automatic searches.

**It does not look at the free space on your disk.** Streamline has a check of its own for that (`download.space_check`, on by default). More in the [guide](docs/wiki/MCP.md#size-limit).

## Tools

| Always there | Only with changes allowed | Also needs an administrator's key |
| --- | --- | --- |
| `search_movie_titles`, `search_series_titles`, `get_series_details`, `download_queue`, `download_status`, `get_playback_status` | `add_movie_to_library`, `add_series_to_library`, `search_movie_releases`, `search_series_releases`, `download_alternatives`, `start_movie_download`, `start_series_download` | `control_download` (pause, resume), `cancel_download`, `replace_download` |

Release searches count as changes: they store choices and cost every indexer a request, and Streamline refuses them to a read-only key too.

An exact title that you ask for is added to the library without a further question, unmonitored; adding downloads nothing. These are two steps, because Streamline adds every title monitored: add it, then switch its monitoring off. If the second is not confirmed, the answer says that the title is, or may be, monitored. A download starts only after a release was picked.

## Security model

- **No rights of its own.** Every call to Streamline carries the caller's API key, and Streamline decides. A request without a valid key gets `401`, also for the list of tools, also when loopback is a trusted network.
- **Keys are not kept.** A key that a client sends is never stored, logged or returned. A key pasted while signing in is stored encrypted under a key made from the current token, which only the client has. Codes, tokens and one-time links are stored as SHA-256 only.
- **Sign-in** requires PKCE (S256) and sends codes only to the published callback addresses of ChatGPT and Claude and to programs on the person's own computer. Access tokens last 15 minutes. Refresh tokens work once; a late second use ends the connection.
- **Ending a connection** takes effect at once: Disconnect on `/extensions/mcp/account/`, or delete the API key in Streamline.
- **Two switches for changes**, and neither can be flipped with an API key.
- **Sandboxed.** The module has no folder and no database view, and reaches only the servers under `hosts`.
- **Cards** load nothing but film posters from `image.tmdb.org`, and hold no rule of their own: the server checks every press again.

What it cannot protect you from:

- **The chat sees what the tools answer**: titles, your queue, release names. That data goes to the company that runs the chat.
- **A model can misread you or be misled** by text such as a release name. The switches and the choice of a release limit what comes of it; `confirm: true` is set by the model and is no proof that a person agreed.
- With `auth.mode: trusted-network` and `trusted_role: admin`, every program on that network can set the user's switch. Then leave `writes` off.

To report a vulnerability, see [SECURITY.md](SECURITY.md). Do not open a public issue for it.

## Operations

**State.** Everything is in the extension's own SQLite database, `<data_dir>/extensions/mcp/data.db`: who may make changes, connections, release choices of the last ten minutes, and the poster addresses of the last 500 films found. See [What it stores](docs/wiki/MCP.md#what-it-stores).

**Backups.** Without `data.db`, users connect again and an administrator sets their switches again. Nothing in the library is lost.

**Disabling.** `enabled: false`, or Settings → Extensions. `/extensions/mcp` then answers `404`, also to connected chats. Connections go on when you enable it again, as long as their tokens have not run out.

**Logs.** Failures are in Streamline's log as `MCP tool failed`, with the tool and a short reason, without keys and without Streamline's raw error text.

## Upgrading

1. Read the release notes and [CHANGELOG.md](CHANGELOG.md).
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
| `WRITES_OFF`, or tools are missing | [Both switches](#allowing-changes), and whether the connection was allowed to read only. Then reconnect |
| ChatGPT or Claude cannot start signing in | `public_url` is exactly the address in the browser, without a path. The proxy answers `404` under `/.well-known/`. `chatgpt.com:443` or `claude.ai:443` is in `hosts` |
| Signing in works, then Claude says "Server not responding" | A free `trycloudflare.com` quick tunnel: in December 2026 these answered `403` to Claude's program (user agent `Claude-User`). Use another tunnel or a domain of your own. Look for other rules that block bots, too: `Claude-User` must get through |
| One HTTP `400` at the start of each session | Normal: the client tries a newer protocol version first and then goes on |
| HTTP `500` without a text | Streamline stops an extension after 30 seconds, often because of slow indexers. After a start, look at the queue before you try again |
| The chat shows old cards or tools | Reconnect: chats keep them |

## Limitations

- Films and series only: no music, no books. Their downloads are only counted, without their titles, and cannot be paused or cancelled here.
- With Transmission, qBittorrent and Deluge a download that is paused runs for about two seconds when it is cancelled: only that proves that it is unfinished. What cannot be proved is not cancelled, such as most downloads whose error stays.
- Nothing is cancelled or replaced beside another download of the same film or episode that has finished, that is not seen to be unfinished (paused, stalled or not readable), or whose import has failed. Only a speed in the queue shows that one is unfinished, except in the built-in client, which can be asked. If two of them get no data, one has to be removed in the download client or in Streamline's web UI.
- With these clients it cannot be told whether they really deleted the torrent and its files. The answer says so in `client_removal`.
- Nothing above the [size limit](#size-limit) is started, nor a release whose size is not known.
- Films need a TMDB ID and series a TVDB ID.
- Pausing, cancelling and replacing need an administrator's key.
- Only films and single episodes can be replaced, not season packs.
- With Transmission, qBittorrent or Deluge it cannot be told whether two releases write to files of the same name. The answers say so before you choose.
- Streamline runs at most four requests of an extension at a time, so slow release searches hold up other clients.
- Tried by hand with made-up releases only. The code of this release, in the real ChatGPT on 27 December 2026: starting, pausing, resuming and removing a download in the card of a film. An earlier build, in the real ChatGPT and Claude on 26 December 2026: all cards, cancelling and replacing, adding an exact match at once, and showing one card instead of two. The rest of this release was tested in the stand and in Chromium. The check in Jellyfin was tested against an imitation, not with a real Jellyfin, and cancelling against an imitation of Transmission and with Streamline's built-in client, not with a real Transmission, qBittorrent or Deluge.

The [guide](docs/wiki/MCP.md#limits) has the rest.

### Known issues in 0.5.0

Found in the last review before the release and seen in the stand. In the first two a download can lose files that it has loaded; do not cancel or replace anything in these cases.

- **Downloads of different episodes are not compared.** If two torrents of one series write into the same folder and have a file in common, cancelling or replacing one deletes that file for the other too, also when the other has finished, and no answer warns of it. On Streamline 4.3.0 this was seen with a small extra file such as `Season.nfo`; on 4.2.0 also with a video that holds two episodes, when two different torrents of it are loaded, one for each episode. A season pack is compared with every episode of its season.
- **The card of a film can take another download for its own.** That needs somebody who, while the start is being answered, removes the new download and starts the very same release again. Pause, Resume and Remove in the card then act on that second one.
- **"Nothing was started" or "nothing was changed" can be wrong behind a proxy** that lets a change through and then answers with a page that looks like Streamline's own, or with Streamline's refusal code `grab_rejected`. Look at the queue before you try again.
- A replacement beside a download that was imported before gives the general note about shared files, not the one about the imported download.
- Pause and Remove are shown to somebody who is not an administrator until the first try. Streamline refuses it and nothing is changed.

## Development

**Requirements:** Go (it fetches the version in [`guest/go.mod`](guest/go.mod) by itself) and node for the tests of the cards. The stand also needs Python 3 and a checkout of Streamline.

```sh
./build.sh                                   # mcp.wasm
(cd guest && go vet . && go test ./...)      # the logic, against a fake Streamline
(cd guest && GOOS=wasip1 GOARCH=wasm go vet .)

git clone https://github.com/DataHearth/streamline ../streamline
sh stand/releases.sh ../streamline v4.2.0 v4.3.0 main
```

`stand/releases.sh` builds each named Streamline and tests `mcp.wasm` in it, with fake titles, a fake indexer, torrent client and Jellyfin, all on loopback. A full run takes about 25 minutes for each version; `STAND_ONLY="cancel neighbour"` runs only the scenarios that it names. Run it against the oldest supported release, the newest one **and** the newest source: a field that only the source has passes every test there and fails for everybody else.

The cards in Chromium, and the official TypeScript SDK. This needs a server with Streamline's web interface in it, so build that in the checkout first (`task build:js build:css` there):

```sh
(cd stand && npm ci && npx playwright-core install chromium)
python3 -I stand/build-server.py ../streamline /tmp/stand-server v4.2.0
export STAND_SERVER=/tmp/stand-server STAND_WASM=$PWD/mcp.wasm
export CHROMIUM=$(cd stand && node -p "require('playwright-core').chromium.executablePath()")
node stand/browser.mjs
node stand/client.mjs 404
node stand/pictures.mjs docs/pictures        # the pictures above, light and dark
```

**SDK.** `github.com/datahearth/streamline/extensions/sdk` has no tagged release, so `go.mod` pins it to a commit. The guest imports nothing else outside Go's standard library.

### Layout

```text
.
├── build.sh        builds mcp.wasm, the same bytes everywhere
├── guest/          the extension
│   ├── main.go     manifest and the only code that needs WebAssembly
│   ├── mcp.go      protocol, credentials
│   ├── oauth.go    sign-in
│   ├── writes.go   switches, settings
│   ├── tools.json  the tools as clients see them
│   ├── *.html, card_*   the cards
│   ├── cancel.go   the proof before a download is removed
│   └── *.go        movies, series, releases, queue, playback
├── stand/          end-to-end tests in a real Streamline
├── docs/wiki/      user guide
├── docs/design.md  why it is built so
├── openspec/       what it does: one spec for each capability, and proposals
├── tools/          release notes, reproducible build, repository name
└── REPOSITORY      where this repository lives, see tools/set-repository.sh
```

## Releasing

Tags have a `v` prefix (`vX.Y.Z`), like those of Streamline and its other extensions. Versions follow [Semantic Versioning](https://semver.org).

1. In a pull request, set `version` in [`guest/mcp.go`](guest/mcp.go) and make the heading in [CHANGELOG.md](CHANGELOG.md) `## [X.Y.Z] - YYYY-MM-DD`. A section that still says `Unreleased` is not released.
2. After the merge, tag that commit `vX.Y.Z` and push the tag.

The [release workflow](.github/workflows/release.yaml) then runs all of CI, checks that the tag, `version`, the changelog and `REPOSITORY` agree, builds `mcp.wasm` twice in different folders and compares the two, writes `mcp.wasm.sha256`, puts both files and `THIRD_PARTY_NOTICES` into a draft release with a ready-to-paste entry in the notes, downloads them again and compares them, and only then publishes. A tag whose commit is not on `main` is refused.

To check a release yourself, run `./build.sh` at its tag and compare the SHA-256.

## Contributing

Bug reports and small pull requests are welcome, see [CONTRIBUTING.md](CONTRIBUTING.md). What the extension does is written down in
[openspec/specs](openspec/specs); a change of behaviour starts with a proposal there.

## Streamline repositories

| Repository | What it is |
| --- | --- |
| [streamline](https://github.com/DataHearth/streamline) | The server: media manager, web UI and extension host |
| [streamline-player](https://github.com/Streamline-HQ/streamline-player) | The player apps (Android TV, desktop, web) and the HLS streaming engine |
| [streamline-player-ext](https://github.com/Streamline-HQ/streamline-player-ext) | The `player` extension: the API the player apps talk to |
| [streamline-opds-ext](https://github.com/Streamline-HQ/streamline-opds-ext) | OPDS 1.2 catalog for e-reader apps |
| [streamline-subsonic-ext](https://github.com/Streamline-HQ/streamline-subsonic-ext) | Subsonic / OpenSubsonic server for music apps |
| [streamline-mcp-ext](https://github.com/mashkovd/streamline-mcp-ext) | **This one, a community extension**: MCP server for ChatGPT, Claude and other clients. Not maintained by the Streamline project |

## How it was written

The code, the tests and these texts were written with heavy AI assistance (Claude Code), directed by one person. The names and arguments of twelve tools come from an MCP server that the same person first built into a fork of Streamline. The extension was developed in a private repository, so its history starts here with one commit.

## License

[GPL-3.0-or-later](LICENSE), as Streamline and its extension SDK. `mcp.wasm` also contains code under BSD licences, see [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES). ChatGPT, Claude, Jellyfin, TMDB and other names belong to their owners and are used only to say what the extension works with. Film posters are loaded from TMDB by the chat that shows a card; this product uses TMDB but is not endorsed or certified by TMDB.
