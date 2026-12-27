# mcp-transport Specification

## Purpose

How an MCP client talks to the extension: one address, one JSON answer for each message, and no
session. What a request must carry to be let in is in `streamline-access`.

## Requirements

### Requirement: One stateless address
The server SHALL answer MCP messages sent with `POST` to the root of its address, each request
with one plain JSON answer. It SHALL keep no session and offer no event stream.

#### Scenario: Another method
- **WHEN** a client sends `GET` or `DELETE` to the address with an API key, or while sign-in is off
- **THEN** the answer is 405 with `Allow: POST`

#### Scenario: Another method without a credential while sign-in is on
- **WHEN** sign-in is on and a `GET` or `DELETE` carries no credential
- **THEN** the answer is 401 with the pointer that starts a sign-in, not 405

#### Scenario: Another path
- **WHEN** a client sends a message below the address, where nothing is served
- **THEN** the answer is 404

### Requirement: Protocol versions
The server SHALL speak the MCP revisions 2025-11-25 and 2025-06-18 and claim no other.

#### Scenario: A version it speaks
- **WHEN** `initialize` asks for 2025-06-18
- **THEN** the answer names 2025-06-18

#### Scenario: A version it does not speak
- **WHEN** `initialize` asks for any other version
- **THEN** the answer offers 2025-11-25

#### Scenario: A client that tries a newer revision first
- **WHEN** a message other than `initialize` has an `MCP-Protocol-Version` header with a version that is not spoken here, such as 2026-07-28
- **THEN** the answer is HTTP 400 with the JSON-RPC error -32600 and the versions there are
- **AND** it has no error code of the newer revision, so that the client goes on to `initialize`

### Requirement: JSON-RPC messages
The server SHALL follow JSON-RPC 2.0 for single messages and SHALL refuse batches.

#### Scenario: A notification
- **WHEN** a message has a method but no id
- **THEN** the answer is 202 without a body
- **AND** nothing is carried out, also if the method is `tools/call`

#### Scenario: A message that cannot be read
- **WHEN** the body is not JSON
- **THEN** the answer is HTTP 400 with the error -32700

#### Scenario: A batch
- **WHEN** the body is an array of messages
- **THEN** the answer is HTTP 400 with the error -32600, and none of them is carried out

#### Scenario: A method that does not exist here
- **WHEN** a request names a method other than `initialize`, `ping`, `tools/list`, `tools/call`, `resources/list` and `resources/read`
- **THEN** the answer is the error -32601

### Requirement: Failures of tools are results
A tool that fails SHALL answer with a tool result marked `isError` and a short text that the model
can read. Only a call that names no tool of this server, or whose `params` cannot be read, SHALL be
a JSON-RPC error.

#### Scenario: Unknown tool
- **WHEN** a client calls a tool that does not exist
- **THEN** the answer is the JSON-RPC error -32602

#### Scenario: Wrong arguments
- **WHEN** a permitted call lacks a required argument, or has an unknown one, one of a wrong type or one out of range
- **THEN** the result is an error that says which argument is wrong or what to give
- **AND** apart from the check of the key nothing is sent to Streamline

### Requirement: Answers for programs and for models
A successful tool call SHALL carry its data as `structuredContent` and as JSON text, so that a
client without cards misses nothing it needs. Each tool SHALL state whether it only reads and
whether it reaches beyond Streamline; one that does not only read SHALL also state whether it is
destructive.

#### Scenario: A client that reads only text
- **WHEN** a tool succeeds
- **THEN** the first text of the answer is the data as JSON
- **AND** only the title, year and poster above a list of releases may be in `structuredContent` alone
