// Command mcp is a Streamline extension that serves the media tools over the
// Model Context Protocol. This file is the protocol: HTTP, credentials and
// JSON-RPC.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	version = "0.5.2"

	codeParse          = -32700
	codeInvalidRequest = -32600
	codeNoMethod       = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
	codeNoResource     = -32002
)

// protocolVersions are the revisions this server speaks, newest first.
// 2025-03-26 is left out because it obliges a server to take batches.
var protocolVersions = []string{"2025-11-25", "2025-06-18"}

// main is never run: the module is a reactor with two exports.
func main() {}

type httpRequest struct {
	Method, Path, Query, Mount string
	Headers                    map[string][]string
	Body                       []byte
	ClientIP                   string
	Settings                   map[string]json.RawMessage
	Secrets                    map[string]string
	Hosts                      []string // only for the settings hook
	User                       uint32   // only for the settings card: whose it is

	// Only for the mount where Streamline has signed the person in.
	Account     uint32
	AccountRole string
	AccountKey  bool // with an API key, not in a browser
	// Conn is the connection behind an access token, nil for an API key.
	Conn *connection
}

// server is what one request needs from the outside, so tests can stand in
// for the WebAssembly host.
type server struct {
	fetch   func(method, url string, headers map[string][]string, body []byte) (int, map[string][]string, []byte, error)
	choices choiceStore
	writers writerStore
	checks  checkStore
	posters posterStore
	now     func() time.Time
	sleep   func(time.Duration)
	log     func(tool, problem string)
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type rpcMessage struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  *string         `json:"method"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

func (s *server) serve(r httpRequest) (int, map[string][]string, []byte) {
	if r.Path != "" && r.Path != "/" {
		return refuse(404, "there is nothing at this path")
	}
	if r.Method != "POST" {
		status, headers, body := refuse(405, "this MCP server is stateless: use POST")
		headers["Allow"] = []string{"POST"}
		return status, headers, body
	}
	key, err := callerKey(r.Headers)
	if err != nil {
		return refuse(401, err.Error())
	}
	base, err := apiBase(r.Settings["api"])
	if err != nil {
		return refuse(500, err.Error())
	}
	limit, err := releaseLimit(r.Settings)
	if err != nil {
		return refuse(500, err.Error())
	}
	hash := sha256.Sum256([]byte(key))
	h := &host{
		server: s, base: base, key: key, keyHash: hex.EncodeToString(hash[:]),
		clientIP: r.ClientIP, started: s.now(), settings: r.Settings, secrets: r.Secrets, conn: r.Conn, limit: limit,
	}
	// Without a readable account it is not known whether the key was accepted at all, so
	// nothing is served, not even the list of tools.
	switch err := h.whoami(); {
	case err != nil && connectStatus(err) == 502:
		return refuse(502, because("it could not be checked whose API key this is", err).Error())
	case err != nil:
		return refuse(connectStatus(err), explain(err))
	case h.conn != nil && h.user != h.conn.user:
		return refuse(401, "the API key of this connection belongs to another account")
	}

	var msg rpcMessage
	body := strings.TrimSpace(string(r.Body))
	switch {
	case !json.Valid([]byte(body)):
		return reply(400, nil, nil, &rpcError{Code: codeParse, Message: "Parse error"})
	case strings.HasPrefix(body, "["):
		return reply(400, nil, nil, &rpcError{Code: codeInvalidRequest, Message: "Batches are not supported"})
	case json.Unmarshal([]byte(body), &msg) != nil || msg.Version != "2.0" || !validID(msg.ID):
		return reply(400, nil, nil, &rpcError{Code: codeInvalidRequest, Message: "Invalid Request"})
	case msg.Method == nil && msg.Result == nil && msg.Error == nil:
		return reply(400, msg.ID, nil, &rpcError{Code: codeInvalidRequest, Message: "Invalid Request"})
	}
	if v := header(r.Headers, "MCP-Protocol-Version"); len(v) > 0 &&
		(msg.Method == nil || *msg.Method != "initialize") && !slices.Contains(protocolVersions, strings.TrimSpace(v[0])) {
		return reply(400, msg.ID, nil, &rpcError{
			Code:    codeInvalidRequest,
			Message: "Unsupported MCP-Protocol-Version; this server speaks " + strings.Join(protocolVersions, ", "),
		})
	}
	// A notification, or a client's answer to a request we never send.
	if msg.Method == nil || msg.ID == nil {
		return 202, nil, nil
	}
	result, rpcErr := h.dispatch(*msg.Method, msg.Params)
	return reply(200, msg.ID, result, rpcErr)
}

func (h *host) dispatch(method string, raw json.RawMessage) (any, *rpcError) {
	var p struct {
		ProtocolVersion string          `json:"protocolVersion"`
		Name            string          `json:"name"`
		Arguments       json.RawMessage `json:"arguments"`
		URI             string          `json:"uri"`
	}
	if raw != nil && (raw[0] != '{' || json.Unmarshal(raw, &p) != nil) {
		return nil, &rpcError{Code: codeInvalidParams, Message: "Invalid params"}
	}
	switch method {
	case "initialize":
		if p.ProtocolVersion == "" {
			return nil, &rpcError{Code: codeInvalidParams, Message: "protocolVersion is required"}
		}
		chosen := protocolVersions[0]
		if slices.Contains(protocolVersions, p.ProtocolVersion) {
			chosen = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": chosen,
			"capabilities":    map[string]any{"tools": struct{}{}, "resources": struct{}{}},
			"serverInfo":      map[string]any{"name": "streamline-media", "version": version},
			"instructions":    h.instructions(),
		}, nil
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		tools, err := h.listedTools()
		if err != nil {
			return nil, &rpcError{Code: codeInternal, Message: "Internal error"}
		}
		return map[string]any{"tools": tools}, nil
	case "tools/call":
		return h.callTool(p.Name, p.Arguments)
	case "resources/list":
		return map[string]any{"resources": cardList()}, nil
	case "resources/read":
		card := readCard(p.URI)
		if card == nil {
			return nil, &rpcError{Code: codeNoResource, Message: "Resource not found", Data: map[string]any{"uri": p.URI}}
		}
		return map[string]any{"contents": []any{card}}, nil
	}
	return nil, &rpcError{Code: codeNoMethod, Message: "Method not found"}
}

func (h *host) callTool(name string, raw json.RawMessage) (any, *rpcError) {
	run, ok := toolHandlers[name]
	if !ok {
		return nil, &rpcError{Code: codeInvalidParams, Message: "Unknown tool: " + name}
	}
	var args args
	var value any
	var err error
	off := h.writesOff()
	// Not for the model: the cards show no buttons for what is switched off.
	meta := map[string]any{"streamline/off": codes(off), "streamline/jellyfin": h.jellyfin() != nil, "streamline/control": h.mayControl()}
	if !readTools[name] {
		if err = refusal(off); err != nil && slices.ContainsFunc(off, func(s switchOff) bool { return s.code == "connection" }) {
			meta["mcp/www_authenticate"] = []string{challenge(h.conn.issuer, scopeRead+" "+scopeWrite, "insufficient_scope", "this connection may only read")}
		}
	}
	if err == nil {
		args, err = parseArgs(name, raw)
	}
	if err == nil {
		value, err = run(h, args)
	}
	if err != nil {
		h.log(name, err.Error())
		return map[string]any{"isError": true, "content": []any{textContent(err.Error())}, "_meta": meta}, nil
	}
	full := value
	if v, ok := value.(headed); ok {
		value, full = v.data, v.whole()
	}
	text, err := json.Marshal(value)
	structured, err2 := json.Marshal(full)
	if err != nil || err2 != nil {
		return nil, &rpcError{Code: codeInternal, Message: "Internal error"}
	}
	content := []any{textContent(string(text))}
	if slices.Contains(cardTools, name) {
		hint := textContent(seenHint)
		hint["annotations"] = map[string]any{"audience": []string{"assistant"}}
		content = append(content, hint)
	}
	return map[string]any{"content": content, "structuredContent": json.RawMessage(structured), "_meta": meta}, nil
}

func textContent(text string) map[string]any { return map[string]any{"type": "text", "text": text} }

// validID accepts no id (a notification), a string or a number. MCP forbids null.
func validID(id json.RawMessage) bool {
	return len(id) == 0 || id[0] == '"' || id[0] == '-' || id[0] >= '0' && id[0] <= '9'
}

func reply(status int, id json.RawMessage, result any, e *rpcError) (int, map[string][]string, []byte) {
	out := map[string]any{"jsonrpc": "2.0", "id": id}
	if e != nil {
		out["error"] = e
	} else {
		out["result"] = result
	}
	body, err := json.Marshal(out)
	if err != nil {
		status, body = 500, []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"Internal error"}}`)
	}
	return status, map[string][]string{"Content-Type": {"application/json"}}, body
}

// refuse answers a request that never got as far as JSON-RPC.
func refuse(status int, message string) (int, map[string][]string, []byte) {
	status, headers, body := reply(status, nil, nil, &rpcError{Code: codeInvalidRequest, Message: message})
	if status == 401 {
		headers["WWW-Authenticate"] = []string{"Bearer"}
	}
	return status, headers, body
}

func header(headers map[string][]string, name string) []string {
	var out []string
	for k, v := range headers {
		if strings.EqualFold(k, name) {
			out = append(out, v...)
		}
	}
	return out
}

// callerKey finds the caller's own API key. Without one the host must not be
// called at all: this extension may sit on a trusted network, where a request
// without a credential gets a role of its own.
func callerKey(headers map[string][]string) (string, error) {
	keys := header(headers, "X-API-Key")
	for _, v := range header(headers, "Authorization") {
		if scheme, token, ok := strings.Cut(strings.TrimSpace(v), " "); ok && strings.EqualFold(scheme, "Bearer") {
			keys = append(keys, token)
		}
	}
	key := ""
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if key != "" && k != key {
			return "", errors.New("the request carries two different API keys: send one")
		}
		key = k
	}
	if key == "" {
		return "", errors.New("send your Streamline API key as X-API-Key or Authorization: Bearer")
	}
	if strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "", errors.New("the API key is malformed")
	}
	return key, nil
}

func apiBase(raw json.RawMessage) (string, error) {
	bad := errors.New(`the extension setting "api" must be the host:port of Streamline's own API, for example "127.0.0.1:8080"`)
	var addr string
	if len(raw) == 0 || json.Unmarshal(raw, &addr) != nil {
		return "", bad
	}
	u, err := url.Parse("http://" + addr)
	if err != nil || u.Host != addr || u.Hostname() == "" || u.Port() == "" {
		return "", bad
	}
	return "http://" + addr + "/api/v1", nil
}
