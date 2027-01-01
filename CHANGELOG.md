# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org).

## [0.6.0] - 2027-01-01

### Added

- `add_magnet`: adds a magnet link that you have to Streamline's built-in torrent client, for an administrator. It is off unless
  `magnet_links: true` is set, as the size limit cannot be kept for a magnet link. The download is not linked to a title and
  `download_queue` does not list it.

## [0.5.2] - 2026-12-27

### Added

- `oauth_callbacks` in the extension's settings: further `https` addresses that sign-in may send codes to, for a gateway in front of
  several MCP servers or another client on the web. Each is one whole address, compared letter by letter. Without the setting nothing changes:
  only ChatGPT, Claude and programs on one's own computer.

## [0.5.1] - 2026-12-27

### Fixed

- Cancelling or replacing beside a download of another episode of the series. A release whose name has several episodes, such as `S02E07E08`,
  `S02E07-E08` or `S02E07-08`, counts as a download of each of them, also over the end of a season: `S01E12-S02E02` is compared with a pack of either season. In Streamline's built-in client, which tells the names on disk, all downloads of the
  series are compared. In both cases nothing is removed beside one that has finished or is not seen to be unfinished, as with one title.
  With Transmission, qBittorrent and Deluge nobody can tell whether two episodes share a file: the download is cancelled, and the answer
  (`shared_files` is `season`) and the card say what another one may have lost. ([#1](https://github.com/mashkovd/streamline-mcp-ext/issues/1))
- The card of a film can no longer take a later download of the same release for its own. A download that was created after Streamline answered the
  start is not the one that was started, so no `download_id` is given and the card offers no Pause, Resume and Remove. The same check keeps the old download
  in a replacement. ([#2](https://github.com/mashkovd/streamline-mcp-ext/issues/2))
- "Nothing was started", "nothing was changed" and "the download was not cancelled" are said only after a refusal in the words that Streamline has for that request. Its code `grab_rejected`
  alone no longer counts, and neither does its code for a missing quality profile, nor a page that looks like that of Streamline. After these the outcome is told as not known, or the queue, the history or the library decide.
  ([#3](https://github.com/mashkovd/streamline-mcp-ext/issues/3))
- Cancelling or replacing a download tells all risks for other downloads: that of one in the queue, such as the new one of a replacement, and that of one that was imported before.
  `also_shared` has what `shared_files` has no room for. ([#4](https://github.com/mashkovd/streamline-mcp-ext/issues/4))
- The cards show Pause, Resume, Replace and Remove only to accounts whose role allows them, and not until the first refusal. ([#4](https://github.com/mashkovd/streamline-mcp-ext/issues/4))

## [0.5.0] - 2026-12-27

First public release.

### Added

- MCP server at `/extensions/mcp` with sixteen tools: search titles, add them, search releases, start
  the chosen one, follow, pause, cancel and replace downloads.
- API keys in a header, and signing in (OAuth 2.1) for ChatGPT, Claude and programs on one's own computer.
- Changes are off until they are switched on for the server and for each user.
- A size limit for releases: 10 GB, or what `max_release_gb` in the extension's settings says (1 to 1000).
- Cards for titles, releases and downloads in chats that support MCP Apps, in English and Russian.
- The card that starts a download can pause, resume and remove it, with the same question before a removal as the card of downloads.
- `size_bytes` in `download_queue` and `download_status`, and the size in the cards.
- The original title under a film's title if it differs.
- A second start of a release that is loading already is told calmly, with the download that runs. A season pack that is started again for other
  episodes on Streamline 4.3.0 joins that download instead, and the card says so.
- A card whose connection has ended drops its data and buttons and says to connect again.
- `get_playback_status`: whether Jellyfin has the file that Streamline registered.
- Works with Streamline 4.2.0 and newer, tested with 4.2.0 and 4.3.0.
- An answer that is not Streamline's own, such as a proxy's page, redirect or refusal, never counts as a change that was made
  or as one that was refused. After an unclear add the library tells what is there.
- A download is removed only after a proof that it is unfinished, because Streamline's queue repeats the last state of a torrent that
  it cannot read. One that is paused runs for about two seconds for that, except in Streamline's built-in client. One in an error is never started for it.
- Nothing is removed beside another download of the same film or episode that has finished, or that is not proved to be unfinished by a speed in the queue or by
  Streamline's built-in client, unless their files are known to have different names. One that has left the queue counts too: beside one whose import
  failed nothing is removed, and beside one that was imported the answer says that its torrent may have lost the files that it shares.
- A title that is in the library after a refused or unclear add is told as such, and never as added before or as unchanged. A refusal counts only in the words that
  Streamline has for that very request.
- `client_removal` says what became of the torrent and its files, since Streamline confirms a cancellation also when its
  download client did not remove them.
- Films and series only: downloads of music and books are counted and never named, paused or cancelled.

### Tested by hand

- With made-up releases. This code, in the real ChatGPT: starting, pausing, resuming and removing a download in the card of a film. An earlier
  build, in the real ChatGPT and Claude: all cards, cancelling and replacing, adding an exact match at once and showing one card instead of two.
  The rest of this release was tested in the stand and in Chromium.
- Not tried: the check in Jellyfin with a real Jellyfin, and cancelling with a real Transmission, qBittorrent or Deluge.

### Known issues

- Downloads of different episodes are not compared: if two torrents share a folder and a file, cancelling or replacing one deletes that file for the other too.
- The card of a film can act on another download if, while its start is being answered, somebody removes the new download and starts the same release again.
- Behind a proxy that answers a change that went through with something that looks like Streamline's own refusal, "nothing was started" or "nothing was changed" can be wrong.
- A replacement beside an imported download gives the general note about shared files. Pause and Remove are shown to people who are not administrators until the first try.

The [README](https://github.com/mashkovd/streamline-mcp-ext/blob/v0.5.0/README.md#known-issues-in-050) says more.
