# Security Policy

## Supported versions

Only the latest release gets fixes. Upgrade before reporting.

## Reporting a vulnerability

**Do not open a public issue.** Use GitHub's private vulnerability reporting:
[Report a vulnerability](https://github.com/mashkovd/streamline-mcp-ext/security/advisories/new).

Please include:

- the version of the extension and of Streamline;
- what an attacker can do, and from where: without a key, with a read-only key, as another user;
- steps to reproduce, with keys and tokens removed.

This is a spare-time project without an on-call rotation. Reports are read and answered as time allows;
there is no guaranteed response time and no bug bounty. Please leave time for a fix before you publish.

## Scope

In scope, on a correctly configured Streamline:

- an answer of `/extensions/mcp` to a request without a valid key or token;
- a change made while one of the two switches is off, or over a connection that may only read;
- one user acting with another user's key, connection or release choice;
- a code or token sent to an address that is not allowed, or one that works after it should not;
- an API key, token or sealed download link in a log, an answer, or readable in the database;
- a call to a server that is not under `hosts`, or a key sent to the wrong server;
- a published `mcp.wasm` that does not match its checksum or this source.

Out of scope:

- vulnerabilities in Streamline itself, its sandbox or its API: report those to
  [Streamline](https://github.com/DataHearth/streamline/security/advisories/new);
- vulnerabilities in ChatGPT, Claude, Jellyfin or another client;
- a model that calls a tool the user has switched on although the user did not want it. The two switches
  are there for this; ideas for better limits are welcome as an issue;
- API keys sent over plain HTTP across a network: put Streamline behind TLS;
- output of a scanner or an agent without a demonstrated way to exploit it.
