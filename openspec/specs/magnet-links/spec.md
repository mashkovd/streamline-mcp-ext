# magnet-links Specification

## Purpose
Adding a magnet link that the caller has to the built-in torrent client of Streamline.

## Requirements

### Requirement: Off until turned on
The tool `add_magnet` SHALL be listed and work only with the setting `magnet_links: true`, and like every writing tool only with
both switches on.

#### Scenario: The setting is left out
- **WHEN** a client calls `add_magnet`
- **THEN** it is refused with a text that begins with `MAGNETS_OFF`, and the tool is not in the list of tools

### Requirement: A magnet link is added
`add_magnet` SHALL add the magnet link of one torrent to Streamline's built-in client when `confirm` is true, and say that no size
limit and no title goes with it. Streamline decides who may: an administrator.

#### Scenario: The torrent is there already
- **WHEN** the client has a torrent with the hash of the link
- **THEN** the answer is `already_there` and nothing is sent to be added

#### Scenario: No built-in client
- **WHEN** Streamline has no built-in torrent client
- **THEN** the answer begins with `NO_BUILTIN_CLIENT` and says what to do with another client

#### Scenario: It is not known what happened
- **WHEN** the answer to the add cannot be read and the torrent is not seen in the client
- **THEN** the answer says that it is not known whether it was added, and it is not sent again
