# Contributing

Bug reports and small, focused pull requests are the most useful things you can send.

## Before you write code

- **Bug fix**: open a pull request. Link the issue if there is one.
- **New tool or feature**: start with a proposal, see [Changing what it does](#changing-what-it-does), or with an issue if the
  idea is still open.
- **A change Streamline has to make** (its API, the SDK, how extensions are served) belongs in
  [Streamline](https://github.com/DataHearth/streamline).

## The loop

```sh
git clone https://github.com/mashkovd/streamline-mcp-ext.git
cd streamline-mcp-ext
./build.sh                                   # mcp.wasm; prints its absolute path
(cd guest && gofmt -l . && go vet . && GOOS=wasip1 GOARCH=wasm go vet . && go test ./...)
git clone https://github.com/DataHearth/streamline ../streamline
sh stand/releases.sh ../streamline v4.2.0 v4.3.0 main
```

CI runs the same, and the cards in Chromium, on the oldest and the newest release. It leaves these long tests out when only texts change; [tools/only-texts.sh](tools/only-texts.sh) says what counts as text. The examples in the guide do not: the stand starts Streamline with them. The newest source is tested once a week, or when the workflow is started by hand. A release runs all but the newest source.

**Requirements:** Go (it fetches the version in [`guest/go.mod`](guest/go.mod) by itself) and node for the tests of the cards. The stand also needs Python 3 and a checkout of Streamline.

`stand/releases.sh` builds each named Streamline and tests `mcp.wasm` in it, with fake titles, a fake indexer, torrent client and Jellyfin, all on loopback. A full run takes about 25 minutes for each version; `STAND_ONLY="cancel neighbour"` runs only the scenarios that it names. Run it against the oldest supported release, the newest one **and** the newest source: a field that only the source has passes every test there and fails for everybody else.

The cards in Chromium, and the official TypeScript SDK. This needs a server with Streamline's web interface in it, so build that in the checkout first (`task build:js build:css` there):

```sh
(cd stand && npm ci && npx playwright-core install chromium)
python3 -I stand/build-server.py ../streamline /tmp/stand-server v4.2.0
export STAND_SERVER=/tmp/stand-server STAND_WASM=$PWD/mcp.wasm
export CHROMIUM=$(cd stand && node -p "require('playwright-core').chromium.executablePath()")
node stand/browser.mjs
node stand/client.mjs 404
node stand/pictures.mjs docs/pictures        # the pictures of the README, light and dark
```

**SDK.** `github.com/datahearth/streamline/extensions/sdk` has no tagged release, so `go.mod` pins it to a commit.

## Layout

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
├── tools/          release notes, reproducible build, repository name, what CI may leave out
└── REPOSITORY      where this repository lives, see tools/set-repository.sh
```

## Changing what it does

[openspec/specs](openspec/specs) says what the extension does, one file for each capability, in the format of
[OpenSpec](https://github.com/Fission-AI/OpenSpec). A bug fix that brings the code back to its spec needs no more than
a test. If behaviour changes, start with a proposal: a folder `openspec/changes/<name>/` with `proposal.md`, `tasks.md`
and, under `specs/<capability>/spec.md`, only the requirements that are added, changed or removed. Open it as a draft
pull request, so that we agree on the behaviour before there is much code to discard; the code follows in the same
pull request. When it is ready, `npx @fission-ai/openspec@2.4.2 archive <name>` moves the proposal to
`openspec/changes/archive/` and brings the specs up to date. You can write all of it by hand; no assistant is needed.
CI runs the same check as this (needs node 22.20 or newer; `OPENSPEC_TELEMETRY=0` turns the tool's usage statistics off):

```sh
OPENSPEC_TELEMETRY=0 npx @fission-ai/openspec@2.4.2 validate --all --strict
```

## Rules of the code

- [openspec/specs](openspec/specs) says what the extension does, [docs/design.md](docs/design.md) why it is built so.
  Change them together with the code.
- The guest imports the Streamline SDK and Go's standard library, nothing else.
- `guest/main.go` is the only file that needs WebAssembly. Everything else is tested on the host.
- "Could not read" is never "not there": a failed or partial answer of Streamline is an error.
- A new tool counts as one that makes changes until it is in the list of reading tools.
- It must work on the oldest supported Streamline release, not only on its newest source.
- A test for a bug must fail without the fix.
- No film artwork in this repository. `stand/pictures.mjs` makes the pictures.

## AI-assisted contributions

This extension was written with heavy AI assistance, so you need not hide that you used it. The rule is
the one of Streamline: **you are the author, the model is a tool.** Read and understand every line, run the
tests yourself, check that the functions and fields exist, and say in one line of the pull request what you
used. Large diffs that their sender cannot explain, and reports without a reproduction, are closed.

## Commits and pull requests

[Conventional Commits](https://www.conventionalcommits.org/): `type(scope): message`, the scope is optional.
One topic a pull request.

## Releasing

Tags have a `v` prefix (`vX.Y.Z`), like those of Streamline and its other extensions. Versions follow [Semantic Versioning](https://semver.org).

1. In a pull request, set `version` in [`guest/mcp.go`](guest/mcp.go) and make the heading in [CHANGELOG.md](CHANGELOG.md) `## [X.Y.Z] - YYYY-MM-DD`. A section that still says `Unreleased` is not released.
2. After the merge, tag that commit `vX.Y.Z` and push the tag.

The [release workflow](.github/workflows/release.yaml) then runs all of CI, checks that the tag, `version`, the changelog and `REPOSITORY` agree, builds `mcp.wasm` twice in different folders and compares the two, writes `mcp.wasm.sha256`, puts both files and `THIRD_PARTY_NOTICES` into a draft release with a ready-to-paste entry in the notes, downloads them again and compares them, and only then publishes. A tag whose commit is not on `main` is refused.

To check a release yourself, run `./build.sh` at its tag and compare the SHA-256.

## License

Contributions are licensed under [GPL-3.0-or-later](LICENSE), like the project.
