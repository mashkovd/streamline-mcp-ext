<div align="center">

# streamline-mcp-ext

**Your [Streamline](https://github.com/DataHearth/streamline) library, in a chat with ChatGPT, Claude or another MCP client.**

An MCP server, shipped as a sandboxed WebAssembly extension.

[![CI](https://github.com/mashkovd/streamline-mcp-ext/actions/workflows/ci.yaml/badge.svg)](https://github.com/mashkovd/streamline-mcp-ext/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/mashkovd/streamline-mcp-ext?sort=semver)](https://github.com/mashkovd/streamline-mcp-ext/releases/latest)
[![Go](https://img.shields.io/github/go-mod/go-version/mashkovd/streamline-mcp-ext?filename=guest%2Fgo.mod)](guest/go.mod)
[![License: GPL-3.0](https://img.shields.io/github/license/mashkovd/streamline-mcp-ext)](LICENSE)

[Quick start](#quick-start) · [Permissions](#permissions) · [Sign-in](#sign-in-for-chatgpt-and-claude) · [Changes](#allowing-changes) · [Security](#security) · [Limitations](#limitations) · [Troubleshooting](docs/wiki/MCP.md#troubleshooting) · [User guide](docs/wiki/MCP.md)

</div>

---

Streamline loads `mcp.wasm` and serves it at `/extensions/mcp`. An MCP client that connects there can search titles, look at the download queue and tell whether a title is ready to watch. If you allow it, the client can also add titles, search releases, start the release you pick, and pause, cancel or replace a download.

This is a community extension. It is not an official part of Streamline, and it is not made or endorsed by OpenAI, Anthropic, Jellyfin or TMDB.

| Titles | Releases | Downloads |
| --- | --- | --- |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/titles-dark.webp"><img alt="A card with three films, the exact one first" src="docs/pictures/titles-light.webp" width="270"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/releases-dark.webp"><img alt="A card with releases, their quality, size and seeds" src="docs/pictures/releases-light.webp" width="270"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/downloads-dark.webp"><img alt="A card with three downloads: one running, one paused, one failed" src="docs/pictures/downloads-light.webp" width="270"></picture> |

The pictures come from the test stand. The titles are made up and the posters are drawn placeholders.

## Features

- **Sixteen tools** for films and series: search, add, releases, start, queue, pause, cancel, replace, status.
- **Read-only until you say otherwise**, and nothing downloads before a release was picked.
- **Two ways to connect**: a Streamline API key in a header, or signing in through Streamline (OAuth 2.1), which ChatGPT and Claude on the web use.
- **Cards** in chats that support MCP Apps, in English and Russian. Other clients get the same data as text.
- **Ready to watch or not**: it can ask your Jellyfin whether the file is there.
- **A size limit**: no release above 10 GB is offered or started, unless you [set another limit](docs/wiki/MCP.md#size-limit). It does not look at the free space on your disk.

The [user guide](docs/wiki/MCP.md) has every setting, tool and answer.

## Quick start

You need Streamline **4.2.0 or newer** (extension contract 2; tested with 4.2.0 and 4.3.0, see [Versions of Streamline](docs/wiki/MCP.md#versions-of-streamline)). It must be able to find titles itself: if adding a film in its web UI works, its TMDB and TVDB keys are set.

This gives a read-only connection with an API key. For ChatGPT and Claude on the web, do this first and then [set up sign-in](#sign-in-for-chatgpt-and-claude).

**1. Declare the extension** in Streamline's configuration file. The [release notes](https://github.com/mashkovd/streamline-mcp-ext/releases/latest) print the `source` and `sha256` lines.

```yaml
extensions:
  - name: mcp
    source: https://github.com/mashkovd/streamline-mcp-ext/releases/download/vX.Y.Z/mcp.wasm
    sha256: <the release's SHA-256>
    enabled: true
    hosts: ["127.0.0.1:8080"]
    settings: {api: "127.0.0.1:8080"}
```

`api` is the address at which Streamline reaches itself: `127.0.0.1` and its own `server.port`, also in a container. `hosts` must hold the same value. These two lines can only be written in the file, so adding the extension in the web UI alone is not enough.

If you [built it yourself](#development), `source` is the absolute path of `mcp.wasm`, as Streamline sees it, and `sha256` can be left out.

**2. Restart Streamline and approve the extension** in **Settings → Extensions**, or with `POST /api/v1/extensions/mcp/approve`. Connect only once it shows `running`: until then Streamline answers with its login page or `404`.

**3. Create an API key** in Streamline under Account settings, API keys. **Read only** is enough for now.

**4. Add the server** to your MCP client:

| Field | Value |
| --- | --- |
| Transport | Streamable HTTP |
| URL | `https://<your-streamline>/extensions/mcp/` (with the final slash) |
| Header | `Authorization: Bearer <key>` or `X-API-Key: <key>` |

Ask for the download queue. An answer, even an empty queue, means that the connection works. If not, see [Troubleshooting](docs/wiki/MCP.md#troubleshooting).

## Permissions

| Asks for | Why |
| --- | --- |
| The `/` mount (all of `/extensions/mcp`), checking credentials itself | MCP clients send an API key or an access token, not a Streamline session |
| The `/account` mount, with Streamline's own sign-in | The page on which a person allows or ends a connection. It answers `404` while sign-in is off |
| `http` | To call Streamline's REST API with the caller's key and, if you set them up, Jellyfin and the pages on which ChatGPT and Claude describe themselves. It reaches only what you list under `hosts` |
| One settings card (`mcp`) | The switch with which an administrator lets a user make changes |

It asks for **no view of the database, no folder and no `ffmpeg`**. Everything it knows about your library comes from the REST API, with the rights of the key that asks.

## Sign-in for ChatGPT and Claude

ChatGPT cannot send a fixed key, and Claude on the web prefers to sign in. For them the extension is an OAuth server of its own, off by default. Streamline must be reachable over HTTPS at a public name, and it takes a few more settings and one rule in your reverse proxy: the [guide](docs/wiki/MCP.md#sign-in-for-chatgpt-and-claude) goes through them.

## Allowing changes

Changes need **both** switches, and both are off by default:

1. **For the server**: `writes: true` under `settings`, then a restart.
2. **For the user**: **Settings → Users → the user → Extensions → "Allow changes through MCP"**. Only an administrator can set it, in the web UI.

Without them a chat can search titles and read the queue. With them it can also add titles, search releases and start one. Pausing, cancelling and replacing need an administrator's key as well. Reconnect after a change: many clients read the list of tools once.

`magnet_links: true` adds a tool that hands a magnet link of yours to Streamline's built-in torrent client, for an administrator. **The size limit does not hold for it**, see [magnet links](docs/wiki/MCP.md#magnet-links).

An exact title that you ask for is added without a further question, unmonitored; adding downloads nothing. The [guide](docs/wiki/MCP.md#switch-writing-on) lists the tools.

## Security

It has no rights of its own: every call carries the caller's API key, and Streamline decides. A key that a client sends is never stored or logged; one that is pasted while signing in is stored encrypted. The [security model](docs/wiki/MCP.md#security-model) has the details. What it cannot protect you from:

- **The chat sees what the tools answer**: titles, your queue, release names. That goes to the company that runs the chat.
- **A model can misread you or be misled** by text such as a release name. The switches and the choice of a release limit what comes of it; `confirm: true` is set by the model and is no proof that a person agreed.
- With `auth.mode: trusted-network` and `trusted_role: admin`, every program on that network can set the user's switch. Then leave `writes` off.

To report a vulnerability, see [SECURITY.md](SECURITY.md). Do not open a public issue for it.

## Limitations

- Films and series only: no music, no books.
- Cancelling deletes the files of a download. With Transmission, qBittorrent and Deluge it is not known whether downloads of **different episodes** share files, so another one can lose a file. The answer and the card warn if another episode of the season is in the queue or its import has failed.
- **Tried by hand with made-up releases only**: version 0.5.0 in the real ChatGPT, and an earlier build in the real ChatGPT and Claude, in December 2026. All else, with everything that is new in 0.5.1, was tested in the stand and in Chromium only. The check in Jellyfin and cancelling were not tested with a real Jellyfin, Transmission, qBittorrent or Deluge.

The guide has the rest: [cancel and replace](docs/wiki/MCP.md#cancel-and-replace), [what may surprise](docs/wiki/MCP.md#what-may-surprise) and [limits](docs/wiki/MCP.md#limits).

## Development

This needs Go only:

```sh
git clone https://github.com/mashkovd/streamline-mcp-ext.git
cd streamline-mcp-ext
./build.sh                                   # prints the absolute path of mcp.wasm
```

[CONTRIBUTING.md](CONTRIBUTING.md) has the tests, the layout, the rules of the code and how a release is made. Bug reports and small pull requests are welcome. What the extension does is written down in [openspec/specs](openspec/specs), and why it is built so in [docs/design.md](docs/design.md).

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
