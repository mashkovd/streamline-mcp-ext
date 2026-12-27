# streamline-access Specification

## Purpose

Whose rights a call has, and how the extension deals with Streamline's REST API: the caller's own
key, the check of the account behind it, and answers that fail or make no sense. Keys apart, people
can also sign in, see `oauth-sign-in`.

## Requirements

### Requirement: Every message needs a key
The server SHALL refuse a message without a usable Streamline API key and SHALL NOT call Streamline
for it. The key comes as `X-API-Key` or as `Authorization: Bearer`. This matters most where
Streamline trusts its own network and would give a request without a key a role.

#### Scenario: No key
- **WHEN** a message has no key, an empty one, or another kind of `Authorization` only
- **THEN** the answer is 401, also for `initialize` and `tools/list`
- **AND** Streamline receives no request, also if it trusts loopback

#### Scenario: Two different keys
- **WHEN** both headers are there with different keys
- **THEN** the answer is 401
- **AND** the same key in both is accepted

### Requirement: The key is checked each time
The server SHALL ask Streamline whose key it is before it looks at the message, so that a dead key
is seen when a client connects and not at its first tool.

#### Scenario: Streamline refuses the key
- **WHEN** Streamline answers 401, 403 or 429 to that question
- **THEN** the client gets the same status, whatever the method is

#### Scenario: Streamline does not answer
- **WHEN** no answer comes, or any other error, also a 401 or 403 that is not Streamline's own but, for example, a proxy's
- **THEN** the client gets 502, and it is not told that its key is wrong

#### Scenario: A success that names no account
- **WHEN** the answer has a status of success, but no account in it or cannot be read, such as the page of a proxy
- **THEN** the client gets 502 and the text that it could not be checked whose key this is
- **AND** nothing is served, not even `initialize` or the list of tools

### Requirement: Streamline decides what is allowed
The server SHALL send the caller's own key, as `X-API-Key` only, with every request to Streamline
and to no other server, and leave roles and scopes to Streamline. It SHALL pass on the address of the
caller as Streamline saw it.

#### Scenario: The role is too low
- **WHEN** Streamline refuses because of the role of the account
- **THEN** the tool says that the role is too low, and which one is needed if Streamline told it

#### Scenario: The key may only read
- **WHEN** Streamline refuses because the key is read-only
- **THEN** the tool says so, and that a full-scope key is needed

#### Scenario: A client claims another address
- **WHEN** a client sends `X-Forwarded-For` itself
- **THEN** Streamline still gets the address that it has seen

### Requirement: What could not be read is not reported as absent
The server SHALL give an error when an answer of Streamline that the result depends on fails, is
incomplete or cannot be read. It SHALL NOT turn that into an empty list or "not found".

#### Scenario: A broken answer
- **WHEN** Streamline answers a question that the result depends on with an error, with something that is not the expected JSON, or not at all
- **THEN** the tool reports an error, or says that this part is not known

#### Scenario: A change that is answered with something else
- **WHEN** a change gets a status of success, but not the answer that Streamline gives to it, or a redirect, or a refusal that is not in Streamline's form
- **THEN** the tool calls it neither done nor refused, but not known, or finds out by the queue and the history
- **AND** the change is not sent a second time

#### Scenario: A change that is refused in unknown words
- **WHEN** a change gets a refusal in Streamline's form, JSON with a message, but not in words that Streamline 4.2.0 or 4.3.0 is known to use for this very request, such as a role that it does not have or does not ask for here
- **THEN** it counts as not known, because something in between may have refused after it let the request through
- **AND** so does a code that Streamline has, such as `grab_rejected`, with a message that it does not have for this request, or with the title of another release
- **AND** so does "authentication required", which Streamline says only to a request without a key and any gateway can say

#### Scenario: Something the result can do without
- **WHEN** only the name or poster of the film above its releases cannot be read
- **THEN** the releases are given, and the name or poster is left out

#### Scenario: A list in several pages
- **WHEN** a later page fails, or fewer rows arrive than the list has
- **THEN** the tool reports an error instead of the part it has read

#### Scenario: A list too long for the time there is
- **WHEN** reading has taken 20 of the 30 seconds that Streamline gives a request
- **THEN** no further page is asked for, and the tool says that the list is too long

### Requirement: A call that takes too long has no answer
Streamline ends a call after 30 seconds with HTTP 500 and no text. The extension cannot prevent
that, say anything after it, or finish the steps that were still to come. The server SHALL NOT make
up for them in a later call by itself.

#### Scenario: Cut off during a start
- **WHEN** Streamline answers a start so late that it ends the call
- **THEN** the client gets HTTP 500 without a result, the download may have been started, and the ID is used up

#### Scenario: Cut off during a cancellation or a replacement
- **WHEN** Streamline ends the call after the download was stopped and before it was removed
- **THEN** the client gets HTTP 500 without a result, and the download can be left paused until somebody resumes or cancels it
- **AND** after a replacement the new download may be in the queue as well

#### Scenario: Cut off by the removal itself
- **WHEN** the download client takes so long to remove the torrent that Streamline ends the call
- **THEN** the client gets HTTP 500 without a result, although the download may have been cancelled

#### Scenario: Cut off while a title is added
- **WHEN** Streamline ends the call after the title was added and before its monitoring was turned off
- **THEN** the client gets HTTP 500 without a result, and the title is in the library and monitored, so Streamline may download it by itself

### Requirement: Older versions of Streamline
The server SHALL work with Streamline 4.2.0 and newer, find out by itself what that version can
tell, and say in the answer what it cannot.

#### Scenario: A request that this version does not know
- **WHEN** Streamline answers a request with 200 and the page of its web interface, as it does for unknown addresses
- **THEN** it counts as "a newer version is needed" when something was read, and never as a success

#### Scenario: That page in answer to a change
- **WHEN** a start, a pause, a resume, a cancellation or an add is answered with it, or with a page that has its marks
- **THEN** the change counts as not known, since every supported version knows these requests and something in between may have sent the page after it let the request through

#### Scenario: Another page in place of an answer
- **WHEN** an HTML page comes that is not Streamline's own, such as the login page of a proxy
- **THEN** it counts as an answer that could not be read, not as an old version
