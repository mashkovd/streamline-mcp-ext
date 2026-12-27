# titles Specification

## Purpose

Finding a film or a series and putting it into the library. The rule behind it: a title that exactly
matches what the person asked for may be added at once, since adding downloads nothing, and in every
other case the person is asked.

## Requirements

### Requirement: Searching films
The server SHALL search films by title and optional year through Streamline and give each one its
TMDB ID, at most 15 of them. A film that is in the library SHALL also have its `movie_id`.

#### Scenario: Nothing found
- **WHEN** Streamline finds no film
- **THEN** the list is empty

#### Scenario: The search or the library cannot be read
- **WHEN** the search fails, or Streamline says that a film is in the library but the library cannot be read
- **THEN** the tool gives an error, not a list without that film's `movie_id`

### Requirement: Searching series
The server SHALL search series by title, narrow them by the year if one is given, and identify each
one by its TVDB ID. A series in the library SHALL also have its `series_id`.

#### Scenario: A year out of range
- **WHEN** a film or a series is searched with a year above 9999 or below 0
- **THEN** the arguments are refused, and nothing is searched

#### Scenario: A year that no result has
- **WHEN** a year is given and none of the series is of that year
- **THEN** the list is empty

### Requirement: One exact match at most
The server SHALL mark a result with `exact_match` and put it first when it alone has the title that
was asked for, and the year if one was given. Case, accents, spaces and punctuation do not count;
raised digits, fractions and signs such as `+` or `#` do. For films the original title counts as
well.

#### Scenario: Two films of one name
- **WHEN** "dune" is searched without a year and both Dune (1984) and Dune (2021) are found
- **THEN** neither is marked

#### Scenario: The year decides
- **WHEN** "dune" is searched with the year 2021
- **THEN** Dune (2021) is marked and comes first

#### Scenario: A namesake with a remark
- **WHEN** "House of Cards" finds "House of Cards" and "House of Cards (US)"
- **THEN** neither is marked, since either may be meant

#### Scenario: A namesake that differs in a sign
- **WHEN** a search finds two titles that differ only in a sign such as `+`
- **THEN** neither is marked, also if one of them is exactly what was typed

#### Scenario: Only the one with a remark
- **WHEN** "House of Cards" finds only "House of Cards (US)"
- **THEN** it is not marked, because it is near and not exact

#### Scenario: A namesake whose year is not known
- **WHEN** a year is given and another title of the same name has no year
- **THEN** neither is marked, although a series without a year is left out of the list

#### Scenario: A namesake further down
- **WHEN** a second film of that name is behind the 15 that are shown
- **THEN** it still counts, and neither is marked

### Requirement: The model is told when to add and when to ask
With changes on, the server SHALL tell the model, in its instructions and in the texts of the search
and add tools, to add the one exact title at once when the person wants it, to ask when several fit
or none is exact, and to add nothing when the person only asks a question. The server cannot see the
conversation, so whether the model follows this is not enforced.

#### Scenario: A search alone
- **WHEN** a title is searched, also with an exact match
- **THEN** the library is unchanged, because only the add tools add

### Requirement: Adding a film
The server SHALL add a film by its TMDB ID and then turn its monitoring off, so that Streamline
downloads nothing by itself. It SHALL say `monitored: false` only when Streamline confirmed it, in its
answer or in the film itself, read afterwards. A call that Streamline ends after 30 seconds can leave
the film monitored, see `streamline-access`.

#### Scenario: A new film
- **WHEN** a film that is not in the library is added
- **THEN** it is in the library, not monitored, and the answer has its `movie_id`

#### Scenario: A film that is there already
- **WHEN** the film is in the library
- **THEN** the answer has its `movie_id` and its settings stay as they are, monitored or not

#### Scenario: Monitoring is not confirmed to be off
- **WHEN** the film was added, the second step fails or is not confirmed, and the film itself shows that it is monitored
- **THEN** the tool gives an error saying that the film was added and IS monitored
- **AND** if the film cannot be read either, the error says that it may be monitored

### Requirement: An add without a clear answer
After an add that was refused or not clearly answered the server SHALL look the title up in the library
by its TMDB or TVDB ID and tell what is there. It SHALL turn monitoring off only for a title that this
call is known to have added. As the library is not read before the add, it SHALL say of a title that is
there neither that nothing was changed nor that it was there already, but that it is not known who added it.

#### Scenario: The answer to adding is lost
- **WHEN** Streamline does not answer whether it added the film, or something else answers in its place, also with a refusal in words that Streamline is not known to use
- **THEN** the library decides what is said: the film is there and IS monitored, and it is not certain that this call added it; or it is there and not monitored, which is what was asked for, with a `note` that says the same
- **AND** its monitoring stays as it is, because the film may have been there before the call
- **AND** nothing says that nothing was changed

#### Scenario: Not in the library after an unclear answer
- **WHEN** the library does not have the film, or cannot be read
- **THEN** the tool says that it is not known whether the film was added, and to check before trying again

#### Scenario: Streamline itself refuses
- **WHEN** Streamline refuses in words that it is known to use, such as for the role of the account
- **THEN** the tool says why, and that nothing was changed if the library does not have the film

#### Scenario: Refused, but there
- **WHEN** an add is refused, in whatever words, and the library has the title
- **THEN** the tool says that it is there, whether it is monitored, why the add was refused, and that it is not certain whether this call added it

#### Scenario: Streamline says that it is there
- **WHEN** Streamline answers an add with its refusal for a title that exists, and the library has it
- **THEN** the answer has its ID, whether it is monitored, and a `note` that Streamline said so and that it is not known who added it

### Requirement: Adding a series
The server SHALL add a series by its TVDB ID only, with no season or episode monitored, and turn the
monitoring of the series off, with the same honesty as for a film.

#### Scenario: A new series
- **WHEN** a series is added
- **THEN** neither the series nor any season or episode of it is monitored

### Requirement: Looking into a series
The server SHALL list the seasons of a series in the library with their number of episodes, or the
episodes of one season, 40 entries at a time.

#### Scenario: A series that is not in the library
- **WHEN** its details are asked for
- **THEN** the answer has the number of seasons and episodes, if known, and says that they can be listed once it is in the library
- **AND** the series is not added
