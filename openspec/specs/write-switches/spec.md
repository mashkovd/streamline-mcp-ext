# write-switches Specification

## Purpose

Who may change anything through a chat. The extension is read-only until two decisions allow more,
one for the server and one for each user. Streamline's own roles and key scopes apply on top of
them.

## Requirements

### Requirement: Two switches, both off
The server SHALL allow changes only while the setting `writes` is true and the switch "Allow changes
through MCP" of the caller's account is on. Both SHALL be off until somebody sets them.

#### Scenario: A new installation
- **WHEN** nothing about changes was configured
- **THEN** every account can only read, administrators too

#### Scenario: One of the two is on
- **WHEN** only the setting or only the user's switch is on
- **THEN** changes are refused, and the text names only what is missing, who can switch it on and where

#### Scenario: The user's switch is flipped
- **WHEN** an administrator changes the switch in Streamline's web interface
- **THEN** it counts from the next call on, for all keys and connections of that user and for nobody else

### Requirement: No client can let itself in
The user's switch SHALL be changed only through Streamline's own settings page. The server SHALL
offer no tool and no address with which a client could change it.

#### Scenario: A client calls the internal address
- **WHEN** a client sends a request to the address that Streamline uses for the switch
- **THEN** the answer is 404 and nothing changes

#### Scenario: An API key
- **WHEN** somebody tries to flip the switch with an API key, even an administrator's
- **THEN** Streamline refuses it

#### Scenario: A network that Streamline trusts as administrator
- **WHEN** Streamline runs with `auth.mode: trusted-network` and `trusted_role: admin`
- **THEN** any program in that network can set the user's switch, and only the setting `writes` protects

### Requirement: What is not known counts as off
The server SHALL refuse changes when it cannot read a switch, and say that this is the reason.
Without knowing whose key it is it serves nothing at all, see `streamline-access`.

#### Scenario: The store cannot be read
- **WHEN** reading the user's switch fails
- **THEN** changes are refused with the words that it could not be read, not that it is off

### Requirement: New tools are writing tools
Only the tools on the server's list of reading tools SHALL work while changes are off:
`search_movie_titles`, `search_series_titles`, `get_series_details`, `download_queue`,
`download_status` and `get_playback_status`. Every other tool SHALL need both switches.

#### Scenario: A search for releases
- **WHEN** changes are off and a client searches for releases
- **THEN** it is refused, because a search stores choices and costs every indexer a request
- **AND** in the list of tools it is all the same marked as only reading, because it changes nothing that a person has

### Requirement: Switched off means nothing happens
While changes are off the server SHALL leave the writing tools out of the list of tools and refuse
direct calls with a text that begins with `WRITES_OFF`.

#### Scenario: A direct call
- **WHEN** a client calls a writing tool all the same
- **THEN** it is refused, and only the check of the key was sent to Streamline
- **AND** a release choice made before is not used up

#### Scenario: Cards are told
- **WHEN** a tool answers, whether it reads or writes
- **THEN** `_meta["streamline/off"]` says which of `server`, `account`, `connection` and `unknown` keep changes off, and is empty when they are on

### Requirement: A connection for reading stays one
A connection that the person allowed to read only SHALL NOT make changes, whatever its key and the
two switches say.

#### Scenario: A full key behind a reading connection
- **WHEN** such a connection calls a writing tool
- **THEN** it is refused, told to disconnect and connect again, and pointed to the missing scope

### Requirement: Steps that matter are confirmed in the call
The tools that add a title or start, cancel or replace a download SHALL do nothing unless the call
has `confirm: true`. The model sets this value, so it guards against a slip and does not prove that
a person agreed. Pausing and resuming SHALL need no `confirm`, because both can be undone.

#### Scenario: Not confirmed
- **WHEN** such a call has `confirm: false` or none
- **THEN** nothing is changed, and a release choice named in it still works
