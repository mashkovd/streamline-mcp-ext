# playback-check Specification

## Purpose

"Downloaded" is not "ready to watch". `get_playback_status` follows a movie or one episode from the
download to a file that Jellyfin can play, and tells the steps apart. It is off until a Jellyfin is
configured, and it only reads.

## Requirements

### Requirement: Steps are told apart
The server SHALL report for one movie, or for one episode by series, season and number, whether it
is downloaded, imported, listed by Jellyfin and playable there, with a `status`, a `reason` code, a
sentence and the time of the check. A step that was not observed SHALL be `unknown` or
`not_checked`, never "no".

#### Scenario: Still downloading
- **WHEN** a Jellyfin is set up, the title has no file yet and a download of it is running
- **THEN** the status is `not_ready` with the reason `downloading`, and Jellyfin is not asked

#### Scenario: Not one title
- **WHEN** the call names neither exactly one movie nor a series with season and episode
- **THEN** the tool gives an error that says what to give

### Requirement: Ready means the very same file
The status SHALL be `ready` only when Jellyfin lists the title under exactly its provider ID (TMDB
for a movie, TVDB with season and number for an episode) with a playable file whose path is the one
that Streamline registered, after the configured path mapping. Names SHALL never count.

#### Scenario: Ready
- **WHEN** all of this holds
- **THEN** the status is `ready`, and the text says that this does not prove that a certain device or Jellyfin user can play it

#### Scenario: Another title of the same name
- **WHEN** Jellyfin has only a title of that name with another ID
- **THEN** the status is `not_ready` with the reason `not_in_jellyfin`

#### Scenario: Another file
- **WHEN** Jellyfin lists the title with other files only
- **THEN** the status is `unknown` with the reason `other_file`, since the path mapping may be wrong

### Requirement: Why there is no file
For a title without a file the server SHALL read the queue and then the history, and tell what
became of the last download. It SHALL NOT repeat Streamline's own reason, which can hold paths.

#### Scenario: Never downloaded
- **WHEN** the queue and the whole history were read and hold no download of it
- **THEN** the reason is `not_downloaded`

#### Scenario: The history cannot be read to its end
- **WHEN** no download was found up to there
- **THEN** the status is `unknown` with the reason `history_unreadable`

#### Scenario: A failed download on Streamline 4.2.0
- **WHEN** the last download failed and Streamline does not tell whether its import can be repeated
- **THEN** the reason is `download_or_import_failed`, not a guess between the two

### Requirement: Jellyfin that cannot be observed is unknown
The server SHALL answer `unknown` when Jellyfin does not answer, refuses the key or gives a list
that is incomplete, changed while it was read or holds what was not asked for.

#### Scenario: Jellyfin is down
- **WHEN** the connection is refused or Jellyfin reports a server error
- **THEN** the status is `unknown` with the reason `jellyfin_unanswered`, and the steps before it are still told

#### Scenario: A list cut short
- **WHEN** fewer entries arrive than Jellyfin's own total
- **THEN** the status is `unknown` and not `not_in_jellyfin`

### Requirement: A silent Jellyfin is left alone for a while
A Jellyfin that takes a request and never answers ends the whole call. After two such calls of one
account, both without an answer for 8 seconds and begun at least 8 seconds apart, the server SHALL
NOT ask Jellyfin for that account until five minutes after the first of them.

#### Scenario: The third check
- **WHEN** two checks of an account got no answer
- **THEN** its next one is answered at once with `unknown` and the reason `jellyfin_waiting`

#### Scenario: One call that its client left
- **WHEN** a single check was given up
- **THEN** later checks go on as before

#### Scenario: Jellyfin answers again
- **WHEN** a check of any account comes to an end, whether Jellyfin gave a list, an error or no connection
- **THEN** all accounts may ask again

### Requirement: Jellyfin is only read, and gives nothing away
The server SHALL send Jellyfin nothing but `GET` requests for its list of items, with Jellyfin's own
key, which goes nowhere else. No file path, address or key SHALL be in an answer or in the log.

#### Scenario: Streamline hides the path
- **WHEN** Streamline does not show the account where the file is
- **THEN** the status is `unknown` with the reason `path_hidden`

### Requirement: Without a Jellyfin the rest is still told
The tool SHALL always be listed, also while changes are off. Without a configured Jellyfin its
status SHALL be `not_configured`, with how to switch it on, and the steps in Streamline SHALL still
be told.

#### Scenario: Not configured
- **WHEN** an imported movie is checked and no Jellyfin is set up
- **THEN** `imported` is `yes`, `in_jellyfin` is `not_checked` and the status is `not_configured`
