# cards Specification

## Purpose

Two pages that a chat with MCP Apps can show in place of text: one for titles and releases, one for
downloads. They call the same tools as the chat, with the same checks. A chat without cards has the
same data as text.

## Requirements

### Requirement: Two cards
The server SHALL offer one card for the title and release searches and one for `download_queue` and
`download_status`, and link each of these six tools to its card. No other tool SHALL have a card.

#### Scenario: A new version of a card
- **WHEN** the page or its description changes
- **THEN** its address changes too, so that a chat does not go on with a page it has kept
- **AND** a request for an earlier address of the card gets the present page, because a chat keeps
  its list of tools until somebody refreshes it
- **AND** a request for any other address gets the error -32002

### Requirement: Self-contained pages
A card SHALL be one page that opens no connection and loads nothing from outside, except film
posters from `https://image.tmdb.org` in the card of titles. It SHALL show texts from outside only
as text, and have at most 60,000 bytes.

#### Scenario: A title with markup in it
- **WHEN** a title contains HTML
- **THEN** the card shows the characters and does not interpret them

### Requirement: Posters
The server SHALL pass on a poster address only if it is `https` on exactly `image.tmdb.org`. It
SHALL remember the posters that film searches found, so that a list of releases can show the film
without another search.

#### Scenario: A poster from elsewhere
- **WHEN** Streamline gives an address on another host, as it does for series, whose pictures come from TVDB
- **THEN** it is left out

#### Scenario: No poster, or one that does not load
- **WHEN** a film has none, or loading fails
- **THEN** the card shows a plain, quiet surface in its place

#### Scenario: The film above its releases cannot be read
- **WHEN** releases were found but title or poster of the film could not be read
- **THEN** the releases are given without them

### Requirement: No second card
The server SHALL ask the model not to repeat what a card shows: in its instructions, in a second
text of every successful answer that has a card, and in the description of the card. The second text
SHALL also say to give the data as text if no card is shown, because the server cannot see that.
Whether the model follows this is not enforced.

#### Scenario: A tool with a card
- **WHEN** `download_queue` succeeds
- **THEN** the answer has the data as its first text and this request as its second

#### Scenario: A tool without a card
- **WHEN** `get_playback_status` succeeds
- **THEN** the answer has no such second text

### Requirement: The exact title first
The card of titles SHALL put the one title that the server marked as exact first and fold the others
behind a button. It SHALL compare no names itself.

#### Scenario: No title is marked
- **WHEN** the answer marks none
- **THEN** all titles are shown in their order, and none is folded

### Requirement: Nothing changes without a press
Showing, refreshing and choosing SHALL change nothing. A change SHALL need a press of its button,
and removing a download a second one. "Show releases" for a film that is not in the library also
adds it, and the row SHALL say so before the press.

#### Scenario: Remove
- **WHEN** the person presses Remove
- **THEN** the card says what the client is told to delete and asks, and nothing is sent until the second press

#### Scenario: Removed or replaced
- **WHEN** the answer says that the download has left the queue
- **THEN** the card says that it was removed from the queue and, from `client_removal` and `shared_files`, what is known of its files
- **AND** a value that it does not know, or none, counts as not confirmed

#### Scenario: Nothing to show
- **WHEN** the queue has no download of a film or a series
- **THEN** the card says that there are none of films or series, and not that nothing is downloading

#### Scenario: Replace
- **WHEN** the person presses Replace
- **THEN** other releases are listed, and nothing starts until one is chosen and its button pressed

### Requirement: The started download in the card of titles
After a start in the card of titles, the card SHALL show that download and offer Pause, Resume and
Remove for it, with the same question before a removal and the same words about its result as the
card of downloads. It SHALL offer them only if the answer to its own start named the ID of the
download.

#### Scenario: Pause and remove
- **WHEN** the person presses Pause, or Remove and then "Yes, remove", after a start in this card
- **THEN** the download with the ID that the start gave is paused, or cancelled
- **AND** after a confirmed removal the card says so, no longer says that it was started, and offers no change

#### Scenario: The ID is not known
- **WHEN** the start gave no ID, its outcome is not known, or only a download of the same name is found
- **THEN** the queue or that download is shown without these buttons, since it may be another one

#### Scenario: A second start is refused
- **WHEN** the choice was used already or the download client has the release, and the queue has a download of that name
- **THEN** the card says calmly that this press started nothing and shows that download
- **AND** if the client has it and the queue does not list it or cannot be read, the card says only that the client has the release

#### Scenario: It has left both lists
- **WHEN** the server says that the download is neither in the queue nor in the history
- **THEN** the card says that its state is unknown, and not that it was removed

#### Scenario: A season pack joins a running download
- **WHEN** a season pack was started and the answer names no ID
- **THEN** the card shows the whole queue and says that a pack that was loading already takes in the new episodes

### Requirement: What another download may have lost
After a removal or a replacement the card SHALL say what the answer says of the files of other downloads, also when that is
more than one thing, and each thing once.

#### Scenario: Another episode of the season
- **WHEN** the answer has `season` in `shared_files` or in `also_shared`
- **THEN** the card says that another download of the film or series may have lost files

### Requirement: Refusals are said in the words of the card
A card SHALL say that nothing was changed only when the answer says so. A refusal beside another
download of the title SHALL be said in a short text in the language of the card, with the ID of the
other one if it is known, and without the names of tools.

#### Scenario: A refused add that may have been made
- **WHEN** the server says that the film was refused but the library could not be read, or that the film is there and it is not certain who added it
- **THEN** the card says that it is not known whether the film was added, whatever reason the answer names, and keeps its buttons

#### Scenario: Another download of the title stands in the way
- **WHEN** a removal or a replacement is refused because of it
- **THEN** the card names it by its ID and says what can be done, in English or Russian

### Requirement: What a card shows of a title and of a download
A card SHALL show the size of a download that is in the queue, or say that it is unknown. The card of
titles SHALL show the original title of a film under its title if the two differ.

#### Scenario: Streamline does not know the size
- **WHEN** the answer has no size for a running or paused download
- **THEN** the card says "unknown" and not zero

### Requirement: The access has ended
When the answer to a call of the card says that the connection has ended, the card SHALL remove all
data and buttons, say to connect again, and send nothing more. If the call was a change, it SHALL say
that nothing was changed only when the refusal is the server's own, which checks the access before
anything else, and otherwise that this is not known.

#### Scenario: Disconnected while a card is open
- **WHEN** the connection is ended and the card reads the queue again
- **THEN** only the words about the ended access stay

#### Scenario: A stored answer
- **WHEN** the chat delivers an answer that says so, which may be an old one
- **THEN** the card asks once by itself, and only the answer to that decides

#### Scenario: Another server's refusal
- **WHEN** a tool of a connection that works reports a 401 of something else
- **THEN** the card keeps its data and says that it could not refresh

### Requirement: A change is sent once
A card SHALL send each change once and never repeat one by itself. It SHALL call a change done or
not done only when the answer or the queue read after it says so, and otherwise say that this is not
known.

#### Scenario: Two quick presses
- **WHEN** a button is pressed twice
- **THEN** one change is sent

#### Scenario: The answer is lost
- **WHEN** no answer comes to the start of a download
- **THEN** the card says that it is not known whether it started, shows the queue and does not offer the start again

#### Scenario: A list that is too old
- **WHEN** a list of releases is older than nine minutes
- **THEN** its button is off, and the card says to refresh the list

### Requirement: Buttons follow what is allowed
A card SHALL show no button for changes while the server reports that they are off, or after a
refusal because of the role, and say the reason instead. It SHALL show no Pause, Resume, Replace and Remove when the answer
says that the role of the account does not allow them; the card of downloads SHALL then say who can. The server SHALL check every press all the
same.

#### Scenario: Changes are off
- **WHEN** the answer names a switch that is off
- **THEN** the card shows the data, the reason and what can be done about it

#### Scenario: A member
- **WHEN** a member opens the card of downloads, or starts a film in the card of titles
- **THEN** the download is shown without buttons that change it, and nothing has to be pressed to find that out

#### Scenario: Only a refusal can tell
- **WHEN** the key of an administrator may only read, or the answer does not tell what the role allows
- **THEN** the buttons are there until Streamline refuses the first press, and nothing is changed by it

#### Scenario: The chat lets a card call no tools
- **WHEN** the chat offers no calls to tools
- **THEN** the card shows the data without the buttons that need them

### Requirement: What the size limit left out
A list of releases in a card SHALL say below it how many were left out for their size. Only if a
release was over the limit SHALL it name the limit in force and the setting that changes it.

#### Scenario: Only releases of unknown size
- **WHEN** releases were left out because their size is not known, and none because of the limit
- **THEN** the card says how many, and does not send the person to a setting that would not help

### Requirement: Limited refreshing
The card of downloads SHALL refresh itself while something is running, for at most 15 minutes after
it was opened or last used. The card of titles SHALL not refresh by itself until it has sent the
start of a download.

#### Scenario: The chat adds a film that an older card lists
- **WHEN** the chat adds the film after the card was drawn
- **THEN** the card still says that it is not in the library until the person refreshes it
- **AND** its button "Show releases" works and leaves the settings of the film as they are

#### Scenario: Refreshing fails
- **WHEN** the queue cannot be read
- **THEN** the card keeps what it has and says that it may be out of date

### Requirement: The check in Jellyfin
Where a Jellyfin is configured, a card SHALL offer the check for films in the library and for
finished downloads. The card of downloads SHALL also ask by itself once for what has arrived and
again when the person refreshes, one title at a time. Only the status `ready` SHALL be shown as
ready.

#### Scenario: No clear answer
- **WHEN** the check fails or gives a status that the card does not know
- **THEN** the card says that it is not known

### Requirement: Readable in the chat around it
The cards SHALL be in Russian when the chat's language is Russian and in English otherwise, follow
the light or dark theme that the chat names, and have no background of their own.

#### Scenario: A narrow chat
- **WHEN** a card is 340 pixels wide
- **THEN** nothing is wider than the card, and texts keep a contrast of at least 4.5:1 on the backgrounds under test
