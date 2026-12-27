# storage-and-privacy Specification

## Purpose

What the extension keeps, for how long, and what never leaves it. Everything it keeps is in its own
SQLite database; without that file people connect again and an administrator sets the switches
again, and the library loses nothing.

## Requirements

### Requirement: Keys of callers are not kept
The server SHALL NOT store, log or return an API key that a client sends. A key that a person pastes
to sign in is kept as the next requirement says. To tie a release choice
to its key it SHALL store only the key's SHA-256.

#### Scenario: After any use
- **WHEN** the answers, the server's log and the database are searched for the keys that were used
- **THEN** none of them is found

### Requirement: A copy of the database opens nothing
The server SHALL store codes, tokens and one-time links of a sign-in as SHA-256 only. A pasted API
key SHALL be stored encrypted under a key made from the current code or token, which only the client
has. A key from `secret_files` SHALL NOT be copied into the database.

#### Scenario: A key that the administrator holds
- **WHEN** a connection uses a key from `secret_files`
- **THEN** its rows in the database hold no key, not even an encrypted one

### Requirement: Bounded storage
The server SHALL keep no more than 512 release choices in all and 60 for one key, the posters of 500
films, 20 open sign-in links for each account and 200 registered clients.

#### Scenario: One key searches a lot
- **WHEN** a key makes more than 60 choices
- **THEN** its own oldest ones stop working, and those of other keys stay

#### Scenario: The table of choices is full
- **WHEN** a search would go beyond 512
- **THEN** it is refused with the advice to try again in ten minutes, and never gives a shorter list

### Requirement: What has expired goes
The server SHALL NOT accept an expired choice, link, code or token, and SHALL delete the rows when
it next stores something of the same kind. It has no work of its own between requests, so expired
rows can stay until then.

#### Scenario: An expired choice
- **WHEN** a search stores new choices after an older one has expired
- **THEN** the expired row is deleted

### Requirement: Answers and logs tell reasons, not internals
The server SHALL log a failed tool with its name and a short reason. Neither the log nor the answer
of a tool SHALL contain keys, tokens, sealed download links, file paths or Streamline's error texts.
The one exception is the short sentence that names the role a request needs.

#### Scenario: Streamline fails with a long error
- **WHEN** the body of an error holds addresses or other internals
- **THEN** the tool gives a short text of its own instead

#### Scenario: Streamline's own log of requests
- **WHEN** a person opens a one-time link of the sign-in
- **THEN** the address, which Streamline's own log may show, is of no use once it was spent or ten minutes have passed

#### Scenario: A release search
- **WHEN** releases are offered
- **THEN** no option holds a link, and the sealed link stays in the database until the choice is used or its row is deleted

### Requirement: A failing store is not hidden
The server SHALL refuse what depends on its store when the store fails, and go on with what does
not.

#### Scenario: Choices cannot be stored
- **WHEN** a search finds releases but cannot store them
- **THEN** the tool gives an error, not a list whose IDs do not work

#### Scenario: Posters cannot be stored
- **WHEN** a film search cannot store the posters
- **THEN** the search gives its result all the same
