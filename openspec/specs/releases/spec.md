# releases Specification

## Purpose

Searching releases of a title in the library and starting the one that was chosen. A start needs an
ID from a list that this same key was given shortly before, so nothing can be started that was not
offered, and nothing above a size limit that only the administrator sets (`configuration`).

## Requirements

### Requirement: Only releases that can be started are offered
The server SHALL offer at most 15 releases, and none that the quality profile refuses, that is
larger than the size limit or whose size is not known. A release of exactly the limit SHALL be let
through.

#### Scenario: Nothing fits
- **WHEN** releases are found but none of them qualifies
- **THEN** the list is empty

#### Scenario: Something was left out for its size alone
- **WHEN** releases that the profile allows are over the limit or of unknown size
- **THEN** `left_out_by_size` has the limit in force, the number of each kind and, if some are over the limit, who can change it and with which setting
- **AND** releases after the fifteenth option are counted too

#### Scenario: The indexers do not answer
- **WHEN** no indexer could be asked
- **THEN** the tool gives an error and says that it is not known whether there are releases

#### Scenario: The number of seeders is not known
- **WHEN** an indexer gave no number
- **THEN** `seeders` is left out, while a reported zero is given as 0

### Requirement: Series are searched by season or episode
The server SHALL search releases for a season, or for one episode, only while an episode there has
aired and is still wanted by Streamline.

#### Scenario: Nothing wanted there
- **WHEN** the episodes are not aired, not known, already in the library or downloading
- **THEN** the tool gives an error that says so, and no indexer is asked

### Requirement: A choice is personal, short and works once
Each offered release SHALL have a random ID that starts it once, within ten minutes, only with the
API key that searched and only through the tool that it was offered for.

#### Scenario: Another key
- **WHEN** another key uses the ID, even one of the same account
- **THEN** nothing is started, and the ID still works for its owner

#### Scenario: Several starts at once
- **WHEN** the same ID is sent several times at the same moment
- **THEN** at most one download starts

#### Scenario: Too old or used
- **WHEN** the ID has expired or was used
- **THEN** nothing is started, and the tool says to search again

### Requirement: Nothing larger than the limit starts
The server SHALL send a release back to Streamline exactly as the search returned it. For a series
it SHALL first read the list of files in the release and refuse it when they are over the limit
together or their size cannot be established. For a film the advertised size counts. The free space
on the disk is not looked at here; Streamline can refuse a start for it.

#### Scenario: A pack that is larger than it says
- **WHEN** the files of a season pack are over the limit although the advertised size is not
- **THEN** nothing is started, and the text names the limit and the setting that changes it

#### Scenario: The limit was lowered after the search
- **WHEN** a release is started that was offered under a higher limit and is over the present one
- **THEN** nothing is started, and the ID is used up

#### Scenario: No list of files
- **WHEN** the list cannot be read, is empty or lacks a size
- **THEN** nothing is started

#### Scenario: The episodes have changed since the search
- **WHEN** the wanted episodes of the season are not the ones that the search was for
- **THEN** nothing is started, and the tool says to search again

### Requirement: An unclear start is told as unclear
The server SHALL NOT repeat a start by itself. Without a clear answer of Streamline it SHALL say
that the start is unconfirmed and to look at the queue first. It can say so only within the 30
seconds that Streamline gives a call, see `streamline-access`.

#### Scenario: The answer is lost
- **WHEN** Streamline does not answer the start, answers with a server error, or something else answers in its place, such as a proxy with a page, a redirect or a refusal of its own
- **THEN** the tool gives an error saying that the start is unconfirmed and to check the queue, and the ID is used up

#### Scenario: Streamline refuses a season pack
- **WHEN** Streamline refuses the start of a season for lack of space, a full client, an unusable name or no wanted file, with "grab pack: " in front of its reason
- **THEN** the answer says that nothing was started, as for a film or an episode

#### Scenario: Too little time left
- **WHEN** 12 seconds of the call have passed before the start is sent
- **THEN** it is not sent, the tool says that the download was not started, and the ID is used up

### Requirement: The download is named only when it is certain
Streamline does not say which download a start has made. The server SHALL look for it in the queue
and the history and give `download_id` only when exactly one new record fits. A record that was created after Streamline
answered the start SHALL NOT fit. When the answer has only a date in whole seconds, as for a season or an episode, a record of
that same second fits. When it has none, no record fits.

#### Scenario: Started again by somebody else
- **WHEN** the new download is removed and the same release is started again before the answer to the first start arrives
- **THEN** the answer says that the download was started and leaves `download_id` out, so that the card offers no change of the other one
- **AND** a replacement keeps the old download

#### Scenario: Two downloads of one name
- **WHEN** more than one new record fits, or one of the lists cannot be read
- **THEN** the answer says that the download was started, leaves `download_id` out and points to the queue
