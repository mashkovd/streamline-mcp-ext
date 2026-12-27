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
./build.sh
(cd guest && gofmt -l . && go vet . && GOOS=wasip1 GOARCH=wasm go vet . && go test ./...)
sh stand/releases.sh ../streamline v4.2.0 v4.3.0 main
```

[Development](README.md#development) explains what each needs. CI runs the same, and the cards in Chromium.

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

## License

Contributions are licensed under [GPL-3.0-or-later](LICENSE), like the project.
