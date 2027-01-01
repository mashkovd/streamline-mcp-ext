## MODIFIED Requirements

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
