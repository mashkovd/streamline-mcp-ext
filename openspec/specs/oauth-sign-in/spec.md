# oauth-sign-in Specification

## Purpose

Sign-in for clients that cannot send a fixed key, above all ChatGPT and Claude on the web. The
extension is then a small OAuth 2.1 server. Streamline signs the person in, and the connection holds
one of that person's own API keys, because Streamline gives an extension no right to act for
somebody.

## Requirements

### Requirement: Off by default
Sign-in SHALL exist only with the setting `oauth: true`. API keys SHALL work the same with it and
without it.

#### Scenario: Sign-in is off
- **WHEN** `oauth` is not set
- **THEN** the addresses of the sign-in answer 404, the account page too, for whoever is signed in to Streamline
- **AND** no tool mentions a way to sign in

#### Scenario: Sign-in is switched off again
- **WHEN** `oauth` is taken away while there are connections
- **THEN** none of them works
- **AND** those that have not expired go on if it is switched on again

#### Scenario: An API key while sign-in is on
- **WHEN** a client sends an API key
- **THEN** it works as without sign-in

#### Scenario: A token and a key in one request
- **WHEN** a request carries an access token and an `X-API-Key` header
- **THEN** the answer is 401, and the connection stays

### Requirement: Clients can find the sign-in
The server SHALL publish its OAuth documents below its own address and point to them in every 401
that the MCP address itself gives. All addresses in them SHALL come from the setting `public_url`
and never from the request.

#### Scenario: A call without a valid credential
- **WHEN** sign-in is on and a request has no credential, or a dead one
- **THEN** the 401 carries `WWW-Authenticate` with `resource_metadata`
- **AND** for a `tools/call` with an id the same pointer is inside the result, where ChatGPT looks for it

#### Scenario: A forged host
- **WHEN** a request names another `Host`
- **THEN** the pointer still has the address of `public_url`

### Requirement: Codes go only to known places
The server SHALL send a person back only to the published callback addresses of ChatGPT and Claude,
to an `http` address on the person's own computer or to an address in `oauth_callbacks`, and only if
the client has listed it.

#### Scenario: A foreign address
- **WHEN** a client asks for any other address, even one that it listed itself
- **THEN** the person sees a page that refuses it and is sent nowhere

#### Scenario: An address of the settings
- **WHEN** `oauth_callbacks` has the address that a client listed and asks for
- **THEN** it is accepted, and one that differs in any letter, its port, path or query is refused

#### Scenario: A program on one's own computer
- **WHEN** a local client listed a loopback address and asks for the same one with another port
- **THEN** it is accepted, and the page warns that this is a program on this computer

### Requirement: Clients describe themselves
The server SHALL know a client by the `https` address of its description, read from a host that is
listed under `hosts`. Registration by the client itself SHALL be off unless `oauth_registration` is
true, and bounded then.

#### Scenario: A description that does not fit
- **WHEN** the document is missing, redirected, larger than 64 KB, names another client or is on a host that is not listed
- **THEN** the person sees why this assistant cannot connect and is sent nowhere

#### Scenario: Registration is off
- **WHEN** a client tries to register and `oauth_registration` is not true
- **THEN** the answer is 404, and the documents announce no such address

#### Scenario: A registration that asks too much
- **WHEN** it is larger than 4 KB, has no return address or more than five, or one that codes may not go to
- **THEN** the answer is 400 and nothing is stored

#### Scenario: A flood of registrations
- **WHEN** more than 20 clients come within ten minutes, or 200 are stored and none can go
- **THEN** newcomers get 429
- **AND** only clients without a connection that nobody used for a day make room

### Requirement: The person decides in the browser
The server SHALL connect a client only after a person who is signed in to Streamline in a browser
has agreed on a page that shows who asks, the whole return address and what the connection may do.

#### Scenario: A name that is made up
- **WHEN** the name of a client holds markup, or the client registered itself
- **THEN** the name is shown as plain text without invisible characters
- **AND** for a client that registered itself the page says that the name is only its own claim

#### Scenario: Changes are off at the moment
- **WHEN** a client asks for changes while a switch keeps them off
- **THEN** the page says that the connection could make them without asking again once they are on

#### Scenario: Reading only
- **WHEN** the person chooses to allow reading only, or the client asked for no more
- **THEN** the connection has the scope `streamline:read` alone, also after it is renewed

#### Scenario: The person refuses
- **WHEN** the person presses Refuse
- **THEN** the client gets `access_denied` and no connection is made

#### Scenario: Not a person in a browser
- **WHEN** the page is asked for with an API key, or by somebody whom Streamline let in without an account
- **THEN** no client can be connected

#### Scenario: A link in other hands
- **WHEN** another account opens a link of the page, or the same one is opened twice or after ten minutes
- **THEN** it is refused as expired

### Requirement: Protected exchange
The server SHALL require PKCE with S256, name itself with `iss` in every answer it sends back
through the browser, and return the client's `state` unchanged.

#### Scenario: No PKCE
- **WHEN** a client asks without S256
- **THEN** it is sent back with `invalid_request`

#### Scenario: A code with the wrong proof
- **WHEN** a code comes with another verifier, client or return address than it was made for
- **THEN** the answer is `invalid_grant`

#### Scenario: A token for another server
- **WHEN** a client names another address than this server's as `resource`, when it asks for a code or for tokens
- **THEN** the answer is `invalid_target`, and nothing is issued

#### Scenario: A very long state
- **WHEN** `state` is longer than 4 KB
- **THEN** the request is refused and nothing is stored

### Requirement: A connection acts with the person's own key
A connection SHALL use an API key that belongs to the account that agreed: one that the
administrator put into `secret_files` for this account, or one that the person pastes into the
browser's own sign-in window. The server SHALL check that ownership when it connects, on every call
and on every renewal.

#### Scenario: The key is in a file
- **WHEN** `secret_files` has `key-` with the number of the account
- **THEN** the person has nothing to paste

#### Scenario: A pasted key that is wrong or somebody else's
- **WHEN** the person pastes such a key
- **THEN** the window asks again, and after five wrong keys the sign-in has to start anew

#### Scenario: The file now holds the key of another account
- **WHEN** a call comes over a connection made before
- **THEN** the answer is 401, and the call does not get the rights of that other account
- **AND** the next renewal ends the connection

#### Scenario: The administrator takes the key away
- **WHEN** the file is no longer in `secret_files`
- **THEN** a call gets 401, and the next renewal ends the connection

### Requirement: Short tokens that are renewed
An access token SHALL last 15 minutes. A refresh token SHALL last 30 days and be replaced each time
it is used. The access token before SHALL work for at most one more minute, so that a call under way
is not cut off.

#### Scenario: The answer to a renewal was lost
- **WHEN** a client repeats a renewal within a minute and the new refresh token is unused
- **THEN** it gets the very same tokens again, also when several repeat it at once

#### Scenario: A copied refresh token
- **WHEN** a used refresh token comes back within its 30 days, but after that minute or after its successor was used
- **THEN** the whole connection ends, for the thief and for the owner

#### Scenario: A code used twice
- **WHEN** an exchanged code comes again within the one minute that a code lasts
- **THEN** the connection made from it ends

#### Scenario: A code that comes too late
- **WHEN** a code comes after its minute, exchanged before or not
- **THEN** the answer is `invalid_grant`, and a connection made from it goes on, because a code without its proof opened nothing

### Requirement: An unclear answer ends no connection
The server SHALL end a connection because of a refused key only when a renewal is refused again a
minute or more after the first refusal, with no accepted renewal between. Streamline also refuses
good keys while it cannot read its own database.

#### Scenario: The key was deleted in Streamline
- **WHEN** the person deletes the key of a connection
- **THEN** no call works from then on
- **AND** the first renewal is told to come again, and one a minute later ends the connection

#### Scenario: Streamline does not answer
- **WHEN** Streamline gives no clear answer about the key
- **THEN** a call gets 502, or the 403 or 429 that Streamline gave, a renewal gets 503, and the connection stays

### Requirement: The person can end a connection
The server SHALL list a person's own connections on the account page, with what each may do, and end
one at once when the person presses Disconnect or the client revokes one of its tokens.

#### Scenario: Disconnect
- **WHEN** the person presses Disconnect beside a connection
- **THEN** its tokens stop working and the person's other connections go on

#### Scenario: Somebody else's connection
- **WHEN** another account opens the page or uses the link
- **THEN** it neither sees nor ends the connection

#### Scenario: The public address changes
- **WHEN** `public_url` is changed
- **THEN** connections made under the old address do not work under the new one
