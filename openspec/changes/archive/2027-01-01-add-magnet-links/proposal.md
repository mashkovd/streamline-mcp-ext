## Why
Somebody who has a magnet link can add it only in Streamline's web interface or in the torrent client.

## What Changes
- A tool `add_magnet` hands the link to Streamline's built-in torrent client (`POST /torrents`).
- A setting `magnet_links`, off when left out, turns it on, because the size limit cannot be kept for a magnet link.

It works on Streamline 4.2.0 and 4.3.0. Nothing new is stored or logged. The link is sent to Streamline only; the answer has its hash.

## Capabilities

### New Capabilities
- `magnet-links`: adding a magnet link that the caller has.

### Modified Capabilities
- `configuration`: the size limit is said to hold for releases, not for magnet links.
