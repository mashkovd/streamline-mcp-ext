# configuration Specification

## Purpose

What an administrator sets for the extension in Streamline's configuration file, what the extension
asks to be granted, and how a mistake is noticed before anybody relies on it.

## Requirements

### Requirement: Mistakes keep it from starting
The extension SHALL check its settings before it starts, and refuse to start with a reason that
names the setting. It SHALL NOT start with a feature that is switched on but
not fully configured.

#### Scenario: A misspelled setting
- **WHEN** there is a setting that the extension does not know
- **THEN** it does not start, and the reason names that setting and lists the ones there are

#### Scenario: A value of another type
- **WHEN** `writes`, `oauth` or `oauth_registration` is anything but true or false
- **THEN** it does not start

### Requirement: The address of Streamline
The setting `api` SHALL be the `host:port` of Streamline's own API, without scheme or path, and the
same value SHALL be under `hosts`.

#### Scenario: Not allowed to reach it
- **WHEN** `api` is missing, malformed or not under `hosts`
- **THEN** the extension does not start, and the reason says so

### Requirement: The size limit
The setting `max_release_gb` SHALL be the size of the largest release that may be offered or
started, a whole number from 1 to 1000 in GB of 1,000,000,000 bytes, and 10 when it is left out.
There SHALL be no value for "no limit", and no tool, card or switch of a user that changes it. It SHALL NOT hold for a magnet link, which names no size; those are
added only with the setting `magnet_links: true`.

#### Scenario: Anything else
- **WHEN** the value is 0, negative, above 1000, a fraction, a text such as `"25"` or `off`, or empty
- **THEN** the extension does not start, and the reason names the setting and the range

#### Scenario: A chat asks for more
- **WHEN** a client adds `max_release_gb` to the arguments of a tool
- **THEN** the call is refused as having an unknown argument, and the limit stays

### Requirement: Settings of the sign-in
`oauth: true` SHALL need `public_url`, the address of Streamline as people use it: `https` without a
path, or `http` for this computer only. `oauth_registration` and `oauth_callbacks` SHALL need `oauth`.
`oauth_callbacks` SHALL be a list of at most ten whole `https` addresses, and empty when left out.

#### Scenario: A public address without https
- **WHEN** `public_url` is an `http` address of another computer
- **THEN** the extension does not start

#### Scenario: A pattern in place of an address
- **WHEN** an entry of `oauth_callbacks` has `*`, `#`, a user name, no path or another scheme than `https`
- **THEN** the extension does not start, and the reason names the setting

#### Scenario: A final slash
- **WHEN** `public_url` ends with a slash
- **THEN** it is accepted, and the slash is ignored

### Requirement: Settings of the check in Jellyfin
`jellyfin` SHALL be the `host:port` of Jellyfin or its `http` or `https` address. It SHALL need a
Jellyfin API key as `jellyfin` in `secret_files`, and its host with the port under `hosts`.
`jellyfin_paths` SHALL need `jellyfin`; of its pairs the first whose folder holds the file decides,
and without a fitting pair both programs are taken to see the same path.

#### Scenario: Half a configuration
- **WHEN** the key or the host is missing
- **THEN** the extension does not start, and the reason says what is missing

### Requirement: Few rights are asked for
The manifest SHALL ask for the service `http`, one mount that checks credentials itself, one mount
behind Streamline's sign-in, the check of the settings and one settings card for each user. It SHALL
ask for no view of the database and no folder.

#### Scenario: Approving the extension
- **WHEN** an administrator reviews what the extension asks for
- **THEN** there is nothing beyond these, and it can reach only the servers under `hosts`
