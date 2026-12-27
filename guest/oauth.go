package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Sign-in for clients that cannot send a fixed key: an OAuth 2.1 authorization
// server inside the extension, off by default (the setting "oauth").
//
// Streamline signs the person in (the "/account" mount), but gives an extension
// no right to act for them, so a connection holds one of the person's own API
// keys. Codes, tokens and one-time links are stored as SHA-256 only. The key is
// stored sealed under a key made from the code or token itself, so that the
// database alone opens nothing.
const (
	accessPrefix = "slat_"
	scopeRead    = "streamline:read"
	scopeWrite   = "streamline:write"

	accountMount = "/account"

	accessTTL  = 15 * time.Minute
	refreshTTL = 30 * 24 * time.Hour
	codeTTL    = time.Minute
	stepTTL    = 10 * time.Minute
	// How long a repeated refresh gets the same answer again, and how long the
	// access token before it still works.
	refreshGrace = time.Minute
	// Streamline also refuses a key when it cannot read its own table of keys, so
	// only a second refusal after this time ends a connection.
	refusedAgain = time.Minute

	maxSteps    = 20 // open one-time links of one person
	maxKeyTries = 5
	maxState    = 4 << 10 // bytes: a link is stored with it

	maxRegistration = 4 << 10 // bytes of one request
	maxClients      = 200
	newClients      = 20 // in each registrationTime
	registrationTTL = 10 * time.Minute
	recentClient    = 24 * time.Hour
	maxDocument     = 64 << 10
)

// connection is what an access token stands for.
type connection struct {
	issuer   string
	user     uint32
	readOnly bool
}

type oauth struct {
	*server
	r      httpRequest
	issuer string // the address of the MCP server itself, without a final slash
	exec   func(statement string, args ...any) (int64, error)
	query  func(statement string, args ...any) ([][]any, error)
}

type answer struct {
	status  int
	headers map[string][]string
	body    []byte
}

func boolSetting(settings map[string]json.RawMessage, name string) (bool, error) {
	switch raw, given := settings[name]; {
	case !given, string(raw) == "false":
		return false, nil
	case string(raw) == "true":
		return true, nil
	}
	return false, fmt.Errorf("the extension setting %q must be true or false", name)
}

func isLoopback(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// publicURL is the address people reach Streamline at. It comes from the
// settings only: an address taken from a request could be anybody's.
func publicURL(settings map[string]json.RawMessage) (string, error) {
	bad := errors.New(`the extension setting "public_url" must be the address of Streamline as its users see it, such as "https://media.example": https (http only for this computer itself), no path`)
	var s string
	if json.Unmarshal(settings["public_url"], &s) != nil {
		return "", bad
	}
	u, err := url.Parse(strings.TrimRight(s, "/"))
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		u.Scheme != "https" && (u.Scheme != "http" || !isLoopback(u.Hostname())) {
		return "", bad
	}
	host := strings.ToLower(u.Host)
	if u.Scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	}
	return u.Scheme + "://" + host, nil
}

// checkOAuth runs before the extension starts.
func checkOAuth(settings map[string]json.RawMessage) error {
	on, err := boolSetting(settings, "oauth")
	if err != nil {
		return err
	}
	open, err := boolSetting(settings, "oauth_registration")
	if err != nil {
		return err
	}
	if open && !on {
		return errors.New(`the extension setting "oauth_registration" needs "oauth: true"`)
	}
	if _, err := furtherCallbacks(settings); err != nil {
		return err
	}
	if _, given := settings[callbacksSetting]; given && !on {
		return errors.New(`the extension setting "oauth_callbacks" needs "oauth: true"`)
	}
	if _, given := settings["public_url"]; on || given {
		_, err = publicURL(settings)
	}
	return err
}

func oauthOn(settings map[string]json.RawMessage) bool {
	on, err := boolSetting(settings, "oauth")
	return err == nil && on
}

// serve answers every request from outside while sign-in is on.
func (o *oauth) serve(basePath string) answer {
	public, err := publicURL(o.r.Settings)
	if err != nil {
		return oauthError(500, "server_error", err.Error())
	}
	o.issuer = public + basePath
	if o.r.Mount != accountMount && strings.Trim(o.r.Path, "/") == "" {
		return o.mcp()
	}
	if o.schema() != nil {
		return noDatabase
	}
	if o.r.Mount == accountMount {
		return o.account()
	}
	if a, ok := o.public(); ok {
		return a
	}
	status, headers, body := refuse(404, "there is nothing at this path")
	return answer{status, headers, body}
}

func (o *oauth) schema() error {
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS oauth_clients (id TEXT PRIMARY KEY, name TEXT NOT NULL, redirects TEXT NOT NULL, created_ms INTEGER NOT NULL, used_ms INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS oauth_steps (hash TEXT PRIMARY KEY, stage TEXT NOT NULL, user_id INTEGER NOT NULL, request TEXT NOT NULL,
			tries INTEGER NOT NULL, expires_ms INTEGER NOT NULL)`,
		// refused_ms: when a refresh first found the key refused, 0 while it is not.
		`CREATE TABLE IF NOT EXISTS oauth_grants (id TEXT PRIMARY KEY, user_id INTEGER NOT NULL, client_id TEXT NOT NULL, client_name TEXT NOT NULL,
			resource TEXT NOT NULL, scope TEXT NOT NULL, created_ms INTEGER NOT NULL, refused_ms INTEGER NOT NULL)`,
		// used_ms: when a code or refresh token was exchanged, 0 before. seed makes its successors.
		`CREATE TABLE IF NOT EXISTS oauth_tokens (hash TEXT PRIMARY KEY, kind TEXT NOT NULL, grant_id TEXT NOT NULL, used_ms INTEGER NOT NULL,
			seed TEXT NOT NULL, expires_ms INTEGER NOT NULL, sealed TEXT NOT NULL, request TEXT NOT NULL)`,
	} {
		if _, err := o.exec(statement); err != nil {
			return err
		}
	}
	return nil
}

// change runs f in one transaction, after clearing what has expired or was made
// under another public_url. A grant and
// its first token are one change, or another request's cleaning would take the
// grant away between the two. f must not call the network.
func (o *oauth) change(f func() error) error {
	if _, err := o.exec(`BEGIN IMMEDIATE`); err != nil {
		return err
	}
	now := o.now().UnixMilli()
	_, err := o.exec(`DELETE FROM oauth_steps WHERE expires_ms < ?`, now)
	if err == nil {
		_, err = o.exec(`DELETE FROM oauth_tokens WHERE expires_ms < ?`, now)
	}
	if err == nil {
		_, err = o.exec(`DELETE FROM oauth_tokens WHERE grant_id IN (SELECT id FROM oauth_grants WHERE resource <> ?)`, o.issuer)
	}
	if err == nil {
		_, err = o.exec(`UPDATE oauth_tokens SET seed = '' WHERE used_ms > 0 AND used_ms < ? AND seed <> ''`, now-refreshGrace.Milliseconds())
	}
	if err == nil {
		_, err = o.exec(`DELETE FROM oauth_grants WHERE id NOT IN (SELECT grant_id FROM oauth_tokens)`)
	}
	if err == nil {
		err = f()
	}
	if err == nil {
		_, err = o.exec(`COMMIT`)
	}
	if err != nil {
		_, _ = o.exec(`ROLLBACK`)
	}
	return err
}

func (o *oauth) drop(grant string) error {
	return o.change(func() error {
		_, err := o.exec(`UPDATE oauth_clients SET used_ms = ? WHERE id = (SELECT client_id FROM oauth_grants WHERE id = ?)`, o.now().UnixMilli(), grant)
		if err == nil {
			_, err = o.exec(`DELETE FROM oauth_tokens WHERE grant_id = ?`, grant)
		}
		if err == nil {
			_, err = o.exec(`DELETE FROM oauth_grants WHERE id = ?`, grant)
		}
		return err
	})
}

// --- secrets ---

func randomSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails: it ends the program instead
	return base64.RawURLEncoding.EncodeToString(b)
}

func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func mac(secret, text string) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(text))
	return m.Sum(nil)
}

func sealer(secret string) cipher.AEAD {
	block, err := aes.NewCipher(mac(secret, "streamline-mcp seal"))
	if err != nil {
		panic(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return gcm
}

func seal(secret, key string) string {
	if key == "" {
		return ""
	}
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	return base64.RawStdEncoding.EncodeToString(sealer(secret).Seal(nonce, nonce, []byte(key), nil))
}

func unseal(secret, sealed string) (string, error) {
	b, err := base64.RawStdEncoding.DecodeString(sealed)
	if err != nil || len(b) < 12 {
		return "", errors.New("the sealed key is damaged")
	}
	key, err := sealer(secret).Open(nil, b[:12], b[12:], nil)
	return string(key), err
}

// successors are the tokens that a code or refresh token is exchanged for. They
// follow from it and a random seed in the database, so a repeated request can be
// given the same ones, and neither half alone is of any use.
func successors(secret, seed string) (access, refresh string) {
	derive := func(kind string) string { return base64.RawURLEncoding.EncodeToString(mac(secret, kind+" "+seed)) }
	return accessPrefix + derive("access"), "slrt_" + derive("refresh")
}

// --- answers ---

func jsonAnswer(status int, v any) answer {
	b, err := json.Marshal(v)
	if err != nil {
		return answer{status: 500}
	}
	return answer{status, map[string][]string{"Content-Type": {"application/json"}, "Pragma": {"no-cache"}}, b}
}

func oauthError(status int, code, text string) answer {
	return jsonAnswer(status, map[string]string{"error": code, "error_description": text})
}

func redirect(to string) answer {
	return answer{status: 302, headers: map[string][]string{"Location": {to}}}
}

// page is all an extension can show: Streamline lets it hold no script and no form.
func page(status int, title, body string) answer {
	return answer{status, map[string][]string{"Content-Type": {"text/html; charset=utf-8"}}, []byte(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + html.EscapeString(title) + `</title>
<style>:root{color-scheme:light dark}body{font:16px/1.5 system-ui,sans-serif;max-width:36rem;margin:2rem auto;padding:0 1rem}h1{font-size:1.4rem}h2{font-size:1.05rem;margin-top:1.6rem}code{overflow-wrap:anywhere}li{margin:.3rem 0}a.b{display:inline-block;padding:.6rem 1.2rem;margin:.6rem .6rem 0 0;border:1px solid;border-radius:.5rem;text-decoration:none}</style></head><body>
<h1>` + html.EscapeString(title) + `</h1>
` + body + `</body></html>`)}
}

var noDatabase = oauthError(503, "server_error", "the database does not answer")

var tryLater = page(503, "Try again later", "<p>Nothing was changed.</p>")

// challenge is the WWW-Authenticate value that sends a client to sign in.
func challenge(issuer, scope, code, text string) string {
	v := `Bearer resource_metadata="` + issuer + `/.well-known/oauth-protected-resource", scope="` + scope + `"`
	if code != "" {
		v += `, error="` + code + `", error_description="` + text + `"`
	}
	return v
}

// unauthorized is a 401 with the pointer that starts a sign-in. ChatGPT also
// wants the pointer inside the result of a tool call.
func (o *oauth) unauthorized(code, text string) answer {
	all := scopeRead + " " + scopeWrite
	status, headers, body := refuse(401, text)
	var msg rpcMessage
	if json.Unmarshal(o.r.Body, &msg) == nil && msg.Method != nil && *msg.Method == "tools/call" && len(msg.ID) > 0 && validID(msg.ID) {
		_, _, body = reply(401, msg.ID, map[string]any{
			"isError": true, "content": []any{textContent(text)},
			"_meta": map[string]any{"mcp/www_authenticate": []string{challenge(o.issuer, all, "invalid_token", text)}},
		}, nil)
	}
	headers["WWW-Authenticate"] = []string{challenge(o.issuer, all, code, text)}
	return answer{status, headers, body}
}

// --- the MCP endpoint ---

func (o *oauth) mcp() answer {
	r, token := o.r, ""
	for _, v := range header(r.Headers, "Authorization") {
		scheme, t, _ := strings.Cut(strings.TrimSpace(v), " ")
		if t = strings.TrimSpace(t); strings.EqualFold(scheme, "Bearer") && strings.HasPrefix(t, accessPrefix) {
			token = t
		}
	}
	if token == "" { // an API key: as without sign-in, and without its tables
		if _, err := callerKey(r.Headers); err != nil {
			return o.unauthorized("", err.Error())
		}
		status, headers, body := o.server.serve(r)
		if status == 401 {
			return o.unauthorized("invalid_token", "Streamline does not accept this API key")
		}
		return answer{status, headers, body}
	}
	if len(header(r.Headers, "X-API-Key")) > 0 {
		return o.unauthorized("", "the request carries an access token and an API key: send one")
	}
	if o.schema() != nil {
		return noDatabase
	}
	rows, err := o.query(`SELECT t.sealed, g.user_id, g.scope FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id
		WHERE t.hash = ? AND t.kind = 'access' AND t.expires_ms >= ? AND g.resource = ?`, digest(token), o.now().UnixMilli(), o.issuer)
	if err != nil {
		return noDatabase
	}
	if len(rows) != 1 {
		return o.unauthorized("invalid_token", "this connection has ended: connect again")
	}
	r.Conn = &connection{issuer: o.issuer, user: uint32(rows[0][1].(float64)), readOnly: !slices.Contains(strings.Fields(rows[0][2].(string)), scopeWrite)}
	key, err := o.heldKey(token, rows[0][0].(string), r.Conn.user)
	status, headers, body := 401, map[string][]string(nil), []byte(nil)
	if err == nil {
		r.Headers = map[string][]string{}
		for name, values := range o.r.Headers {
			if !strings.EqualFold(name, "Authorization") {
				r.Headers[name] = values
			}
		}
		r.Headers["Authorization"] = []string{"Bearer " + key}
		status, headers, body = o.server.serve(r)
	}
	// The key was deleted in Streamline, or is now somebody else's. Whether that
	// ends the connection is decided when the client refreshes, which it does now.
	if status == 401 {
		return o.unauthorized("invalid_token", "Streamline does not accept the API key of this connection: if this stays so, connect again")
	}
	return answer{status, headers, body}
}

// secretName is how an administrator can give one account's key to the
// extension in secret_files, so that this person has nothing to paste.
func secretName(user uint32) string { return fmt.Sprintf("key-%d", user) }

// heldKey is the Streamline key behind a code or token.
func (o *oauth) heldKey(secret, sealed string, user uint32) (string, error) {
	if sealed != "" {
		return unseal(secret, sealed)
	}
	if key := o.r.Secrets[secretName(user)]; key != "" {
		return key, nil
	}
	return "", errors.New("the administrator has taken the key away")
}

// keyOwner asks Streamline whose key this is: 0 when it is nobody's. An error
// means that it did not say.
func (o *oauth) keyOwner(key string) (uint32, error) {
	base, err := apiBase(o.r.Settings["api"])
	if err != nil {
		return 0, err
	}
	h := &host{server: o.server, base: base, key: key, clientIP: o.r.ClientIP, started: o.now()}
	err = h.whoami()
	if failed(err, 401, "") {
		return 0, nil
	}
	return h.user, err
}

// --- public endpoints below the MCP address ---

func (o *oauth) public() (answer, bool) {
	path, method := strings.TrimSuffix(o.r.Path, "/"), o.r.Method
	get := method == "GET" || method == "HEAD"
	switch {
	case get && path == "/.well-known/oauth-protected-resource":
		return jsonAnswer(200, map[string]any{
			"resource": o.issuer, "authorization_servers": []string{o.issuer}, "resource_name": "Streamline",
			"scopes_supported": []string{scopeRead, scopeWrite}, "bearer_methods_supported": []string{"header"},
		}), true
	case get && (path == "/.well-known/openid-configuration" || path == "/.well-known/oauth-authorization-server"):
		return jsonAnswer(200, o.metadata()), true
	case get && path == "/jwks":
		return jsonAnswer(200, map[string]any{"keys": []any{}}), true
	case method == "POST" && path == "/register" && o.registrationOpen():
		return o.register(), true
	case method == "POST" && path == "/token":
		return o.token(), true
	case method == "POST" && path == "/revoke":
		return o.revoke(), true
	case method == "GET" && strings.HasPrefix(path, "/key/"):
		return o.askKey(strings.TrimPrefix(path, "/key/")), true
	}
	return answer{}, false
}

func (o *oauth) registrationOpen() bool {
	open, err := boolSetting(o.r.Settings, "oauth_registration")
	return err == nil && open
}

func (o *oauth) metadata() map[string]any {
	m := map[string]any{
		"issuer":                                         o.issuer,
		"authorization_endpoint":                         o.issuer + accountMount + "/authorize",
		"token_endpoint":                                 o.issuer + "/token",
		"revocation_endpoint":                            o.issuer + "/revoke",
		"scopes_supported":                               []string{scopeRead, scopeWrite},
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"code_challenge_methods_supported":               []string{"S256"},
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
		// Below an issuer with a path, clients look for an OpenID document only,
		// and demand these fields of one. No ID token is ever issued.
		"jwks_uri":                              o.issuer + "/jwks",
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
	}
	if o.registrationOpen() {
		m["registration_endpoint"] = o.issuer + "/register"
	}
	return m
}

// --- clients ---

type oauthClient struct {
	ID        string   `json:"client_id"`
	Name      string   `json:"client_name"`
	Redirects []string `json:"redirect_uris"`
}

var chatGPTCallback = regexp.MustCompile(`^https://chatgpt\.com/connector/oauth/[A-Za-z0-9_-]{1,128}$`)

const (
	callbacksSetting = "oauth_callbacks"
	maxCallbacks     = 10
)

// furtherCallbacks are the addresses that whoever runs Streamline adds to the
// published ones, such as that of a gateway in front of several MCP servers.
// Each is one whole address: a pattern would let codes go to pages nobody meant.
func furtherCallbacks(settings map[string]json.RawMessage) ([]string, error) {
	raw, given := settings[callbacksSetting]
	if !given {
		return nil, nil
	}
	bad := errors.New(`the extension setting "oauth_callbacks" must be a list of at most 10 whole https addresses, such as "https://gateway.example/callback": with a path, without "*", "#" and a user name`)
	var list []string
	if json.Unmarshal(raw, &list) != nil || list == nil || len(list) > maxCallbacks {
		return nil, bad
	}
	for _, address := range list {
		u, err := url.Parse(address)
		if err != nil || !plainAddress(address) || !strings.HasPrefix(address, "https://") || u.Hostname() == "" || u.User != nil || len(u.Path) < 2 || strings.ContainsAny(address, "*#") {
			return nil, bad
		}
	}
	return list, nil
}

// plainAddress refuses what browsers and url.Parse may read differently.
func plainAddress(address string) bool {
	return len(address) <= 512 && !strings.ContainsFunc(address, func(r rune) bool { return r <= ' ' || r > '~' || r == '\\' })
}

// callbackAllowed limits where a code can ever be sent, whatever a client says
// about itself: the published addresses of ChatGPT and Claude, programs on the
// person's own computer, and the further addresses of the settings, letter by letter.
func callbackAllowed(address string, further []string) bool {
	switch {
	case address == "https://chatgpt.com/connector_platform_oauth_redirect", address == "https://claude.ai/api/mcp/auth_callback",
		chatGPTCallback.MatchString(address), slices.Contains(further, address):
		return true
	case !plainAddress(address):
		return false
	}
	u, err := url.Parse(address)
	return err == nil && strings.HasPrefix(address, "http://") && isLoopback(u.Hostname()) && u.User == nil && !strings.Contains(address, "#")
}

// sameCallback compares exactly, but for the port of a program on this computer,
// which gets another one each time it starts.
func sameCallback(registered, asked string) bool {
	a, err1 := url.Parse(registered)
	b, err2 := url.Parse(asked)
	if err1 != nil || err2 != nil {
		return false
	}
	if a.Scheme == "http" && isLoopback(a.Hostname()) && a.Hostname() == b.Hostname() {
		a.Host = b.Host
		return a.String() == b.String()
	}
	return registered == asked
}

func cleanName(name string) string {
	runes := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, name)))
	if len(runes) == 0 {
		return "An unnamed assistant"
	}
	return string(runes[:min(len(runes), 80)])
}

func (o *oauth) client(id string) (oauthClient, error) {
	var c oauthClient
	if strings.HasPrefix(id, "https://") {
		u, err := url.Parse(id)
		if err != nil || u.Hostname() == "" || u.Port() != "" || u.User != nil || u.RawQuery != "" || strings.Contains(id, "#") || len(u.Path) < 2 || len(id) > 512 {
			return c, errors.New("Its address is not valid.")
		}
		u.Host += ":443" // Streamline compares the hosts list with the address as written
		status, _, body, err := o.fetch("GET", u.String(), map[string][]string{"Accept": {"application/json"}}, nil)
		if err != nil {
			return c, fmt.Errorf("Its description at %s could not be read. Whoever runs Streamline must list %s under \"hosts\" of this extension.", id, u.Host)
		}
		if status != 200 || len(body) > maxDocument || json.Unmarshal(body, &c) != nil || c.ID != id || len(c.Redirects) == 0 {
			return c, fmt.Errorf("The document at %s does not describe it.", id)
		}
		c.Name = cleanName(c.Name)
		return c, nil
	}
	rows, err := o.query(`SELECT name, redirects FROM oauth_clients WHERE id = ?`, id)
	if err != nil {
		return c, errors.New("The database does not answer. Try again later.")
	}
	if len(rows) != 1 {
		return c, errors.New("It is not registered here.")
	}
	c.ID, c.Name = id, rows[0][0].(string)
	return c, json.Unmarshal([]byte(rows[0][1].(string)), &c.Redirects)
}

var errTooMany = errors.New("too many registrations")

// register is open to anyone who can reach the server, so it is off by default
// and bounded in every way. When it is full, a newcomer is refused: nobody can
// push out a client that is in use or registered lately.
func (o *oauth) register() answer {
	var c oauthClient
	if len(o.r.Body) > maxRegistration || json.Unmarshal(o.r.Body, &c) != nil || len(c.Redirects) == 0 || len(c.Redirects) > 5 {
		return oauthError(400, "invalid_client_metadata", "send one to five redirect_uris, at most 4 KB in all")
	}
	further, err := furtherCallbacks(o.r.Settings)
	if err != nil {
		return oauthError(500, "server_error", err.Error())
	}
	for _, address := range c.Redirects {
		if !callbackAllowed(address, further) {
			return oauthError(400, "invalid_redirect_uri", "this server does not send codes to that address")
		}
	}
	c.ID, c.Name = "client-"+randomSecret(), cleanName(c.Name)
	redirects, _ := json.Marshal(c.Redirects)
	now := o.now()
	err = o.change(func() error {
		// With the table full, the clients nobody used for a day go first.
		if _, err := o.exec(`DELETE FROM oauth_clients WHERE (SELECT count(*) FROM oauth_clients) >= ? AND used_ms < ?
			AND id NOT IN (SELECT client_id FROM oauth_grants)`, maxClients, now.Add(-recentClient).UnixMilli()); err != nil {
			return err
		}
		n, err := o.exec(`INSERT INTO oauth_clients (id, name, redirects, created_ms, used_ms) SELECT ?, ?, ?, ?, ?
			WHERE (SELECT count(*) FROM oauth_clients) < ? AND (SELECT count(*) FROM oauth_clients WHERE created_ms > ?) < ?`,
			c.ID, c.Name, string(redirects), now.UnixMilli(), now.UnixMilli(), maxClients, now.Add(-registrationTTL).UnixMilli(), newClients)
		if err == nil && n != 1 {
			err = errTooMany
		}
		return err
	})
	if errors.Is(err, errTooMany) {
		a := oauthError(429, "temporarily_unavailable", "too many registrations: try again later")
		a.headers["Retry-After"] = []string{"600"}
		return a
	} else if err != nil {
		return oauthError(503, "server_error", "the client was not registered")
	}
	return jsonAnswer(201, map[string]any{
		"client_id": c.ID, "client_id_issued_at": now.Unix(), "client_name": c.Name, "redirect_uris": c.Redirects,
		"token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"},
	})
}

// --- the person's part: Streamline has signed them in ---

type authRequest struct {
	Client, Name, Redirect, State, Challenge, Scope string
}

// back sends the person to the client, always with iss, so that the client can
// tell this server from another one.
func (o *oauth) back(q authRequest, kv ...string) answer {
	u, err := url.Parse(q.Redirect)
	if err != nil {
		return page(400, "This link is not valid", "")
	}
	v := u.Query()
	for i := 0; i < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	if q.State != "" {
		v.Set("state", q.State)
	}
	v.Set("iss", o.issuer)
	u.RawQuery = v.Encode()
	return redirect(u.String())
}

func (o *oauth) account() answer {
	switch {
	case o.r.Method != "GET":
		return answer{status: 405, headers: map[string][]string{"Allow": {"GET"}}}
	case o.r.Account == 0:
		return page(403, "Sign in with an account", "<p>Streamline let you in without an account (trusted network, or sign-in is off). An assistant can only be connected to an account of your own.</p>")
	case o.r.AccountKey:
		// Or a read-only key could get at a full one that the administrator holds.
		return page(403, "Use a browser", "<p>An API key cannot connect an assistant.</p>")
	}
	path := strings.TrimSuffix(o.r.Path, "/")
	verb, id, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	switch verb {
	case "":
		return o.connections()
	case "authorize":
		return o.authorize()
	case "allow", "read", "refuse":
		return o.decide(verb, id)
	case "disconnect":
		return o.disconnect(id)
	}
	return page(404, "Nothing here", "")
}

const keyHelp = `<li>In another tab, open Streamline, <strong>Account settings, API keys</strong>, and create a key. Name it after the assistant. Access: <strong>Full access</strong> if it may make changes, <strong>Read only</strong> if it may only look. When the key expires, so does the connection.</li>
<li>Copy the key. Streamline shows it once.</li>
<li>Come back here and choose below. Your browser then opens a small sign-in window: type anything as the user name and paste the key as the <strong>password</strong>.</li>`

func (o *oauth) authorize() answer {
	v, err := url.ParseQuery(o.r.Query)
	for _, values := range v {
		if len(values) != 1 {
			err = errors.New("a parameter is given twice")
		}
	}
	if len(v.Get("state")) > maxState {
		err = errors.New("the state is too long")
	}
	if err != nil {
		return page(400, "This link is not valid", "")
	}
	const cannot = "This assistant cannot connect"
	c, err := o.client(v.Get("client_id"))
	if err != nil {
		return page(400, cannot, "<p>"+html.EscapeString(err.Error())+"</p>")
	}
	to := v.Get("redirect_uri")
	further, err := furtherCallbacks(o.r.Settings)
	if err != nil {
		return page(500, cannot, "<p>"+html.EscapeString(err.Error())+"</p>")
	}
	if !callbackAllowed(to, further) || !slices.ContainsFunc(c.Redirects, func(r string) bool { return sameCallback(r, to) }) {
		return page(400, cannot, "<p>It wants the answer sent to an address that is not its own, or that this server does not send to.</p>")
	}
	asked := strings.Fields(v.Get("scope"))
	q := authRequest{Client: c.ID, Name: c.Name, Redirect: to, State: v.Get("state"), Challenge: v.Get("code_challenge"), Scope: scopeRead}
	if slices.Contains(asked, scopeWrite) || !slices.Contains(asked, scopeRead) {
		q.Scope += " " + scopeWrite
	}
	switch {
	case v.Get("response_type") != "code":
		return o.back(q, "error", "unsupported_response_type")
	case v.Get("code_challenge_method") != "S256" || len(q.Challenge) != 43:
		return o.back(q, "error", "invalid_request", "error_description", "PKCE with S256 is required")
	case v.Has("resource") && !o.isResource(v.Get("resource")):
		return o.back(q, "error", "invalid_target")
	}
	link, err := o.step("consent", q)
	if err != nil {
		return tryLater
	}
	return page(200, "Connect "+c.Name+"?", o.consent(c, q, link))
}

func (o *oauth) isResource(s string) bool { return strings.TrimSuffix(s, "/") == o.issuer }

func (o *oauth) consent(c oauthClient, q authRequest, link string) string {
	var b strings.Builder
	who := "It registered itself, so the name above is only what it says about itself."
	if strings.HasPrefix(c.ID, "https://") {
		who = "It is described at <code>" + html.EscapeString(c.ID) + "</code>."
	}
	fmt.Fprintf(&b, `<p>%s The answer goes to<br><code id="address">%s</code></p>`, who, html.EscapeString(q.Redirect))
	if strings.HasPrefix(q.Redirect, "http://") {
		b.WriteString("<p><strong>That is a program on this computer. Go on only if you have just started it yourself.</strong></p>")
	}
	fmt.Fprintf(&b, `<h2>What it may do as you (account %d, %s)</h2><ul id="may"><li>Search films and series, and see which of them are in your library and in the download queue.</li>`,
		o.r.Account, html.EscapeString(o.r.AccountRole))
	write := strings.Contains(q.Scope, scopeWrite)
	if write {
		b.WriteString(`<li>With <strong>Allow reading and changes</strong> also: add titles, search releases, and start, pause, resume, cancel and replace downloads, as far as your role in Streamline goes.`)
		h := &host{server: o.server, settings: o.r.Settings, user: o.r.Account}
		if off := h.writesOff(); len(off) > 0 {
			b.WriteString(` <strong id="off">Changes are switched off at the moment</strong>, so it can only read. If they are switched on later, this connection can make them without asking here again.`)
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ul>")
	if o.r.Secrets[secretName(o.r.Account)] != "" {
		b.WriteString("<p>Your administrator has set up an API key for your account. There is nothing to paste.</p>")
	} else {
		b.WriteString("<h2>What you need: an API key</h2><ol>" + keyHelp + "</ol><p>The browser may remember the key until you close it, so do not do this on a shared computer.</p>")
	}
	if write {
		fmt.Fprintf(&b, `<a class="b" id="allow" href="%s%s/allow/%s">Allow reading and changes</a>`, html.EscapeString(o.issuer), accountMount, link)
	}
	fmt.Fprintf(&b, `<a class="b" id="read" href="%s%s/read/%s">Allow reading only</a><a class="b" id="refuse" href="%s%s/refuse/%s">Refuse</a>`,
		html.EscapeString(o.issuer), accountMount, link, html.EscapeString(o.issuer), accountMount, link)
	fmt.Fprintf(&b, `<p>To end the connection later, open <code>%s%s/</code> and press Disconnect, or delete the key in Streamline.</p>`, html.EscapeString(o.issuer), accountMount)
	return b.String()
}

// step stores a one-time link for the person who is signed in.
func (o *oauth) step(stage string, q authRequest) (string, error) {
	id := randomSecret()
	request, _ := json.Marshal(q)
	return id, o.change(func() error {
		_, err := o.exec(`DELETE FROM oauth_steps WHERE user_id = ? AND hash NOT IN (
			SELECT hash FROM oauth_steps WHERE user_id = ? ORDER BY expires_ms DESC LIMIT ?)`, o.r.Account, o.r.Account, maxSteps-1)
		if err == nil {
			_, err = o.exec(`INSERT INTO oauth_steps (hash, stage, user_id, request, tries, expires_ms) VALUES (?, ?, ?, ?, 0, ?)`,
				digest(id), stage, o.r.Account, string(request), o.now().Add(stepTTL).UnixMilli())
		}
		if err == nil {
			_, err = o.exec(`UPDATE oauth_clients SET used_ms = ? WHERE id = ?`, o.now().UnixMilli(), q.Client)
		}
		return err
	})
}

// take spends a one-time link: it works once, for the person it was shown to.
func (o *oauth) take(stage, id string, user uint32) (q authRequest, ok bool) {
	rows, err := o.query(`DELETE FROM oauth_steps WHERE hash = ? AND stage = ? AND user_id = ? AND expires_ms >= ? RETURNING request`,
		digest(id), stage, user, o.now().UnixMilli())
	return q, err == nil && len(rows) == 1 && json.Unmarshal([]byte(rows[0][0].(string)), &q) == nil
}

var linkExpired = page(400, "This link has expired", "<p>Start again from the assistant.</p>")

func (o *oauth) decide(verb, id string) answer {
	q, ok := o.take("consent", id, o.r.Account)
	switch {
	case !ok:
		return linkExpired
	case verb == "refuse":
		return o.back(q, "error", "access_denied")
	case verb == "read":
		q.Scope = scopeRead
	case !strings.Contains(q.Scope, scopeWrite):
		return linkExpired
	}
	if key := o.r.Secrets[secretName(o.r.Account)]; key != "" {
		if owner, err := o.keyOwner(key); err != nil {
			return tryLater
		} else if owner != o.r.Account {
			return page(502, "The API key set up for you does not work", "<p>Ask your administrator.</p>")
		}
		return o.issueCode(q, o.r.Account, "")
	}
	ticket, err := o.step("key", q)
	if err != nil {
		return tryLater
	}
	return redirect(o.issuer + "/key/" + ticket)
}

// askKey uses the browser's own sign-in window, the only field there is for a
// page without a form.
func (o *oauth) askKey(ticket string) answer {
	rows, err := o.query(`SELECT user_id FROM oauth_steps WHERE hash = ? AND stage = 'key' AND expires_ms >= ?`, digest(ticket), o.now().UnixMilli())
	if err != nil {
		return tryLater
	}
	if len(rows) != 1 {
		return linkExpired
	}
	user, key := uint32(rows[0][0].(float64)), ""
	for _, v := range header(o.r.Headers, "Authorization") {
		if scheme, pair, _ := strings.Cut(strings.TrimSpace(v), " "); strings.EqualFold(scheme, "Basic") {
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(pair))
			_, key, _ = strings.Cut(string(raw), ":")
		}
	}
	key = strings.TrimSpace(key)
	if key != "" && !strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		n, err := o.exec(`UPDATE oauth_steps SET tries = tries + 1 WHERE hash = ? AND tries < ?`, digest(ticket), maxKeyTries)
		if err != nil {
			return tryLater
		}
		if n != 1 {
			o.take("key", ticket, user)
			return page(400, "Too many wrong keys", "<p>Start again from the assistant.</p>")
		}
		// The key must belong to the account that agreed, not only be valid.
		owner, err := o.keyOwner(key)
		if err != nil {
			return page(503, "Streamline did not check the key", "<p>Reload this page in a minute.</p>")
		}
		if owner == user {
			q, ok := o.take("key", ticket, user)
			if !ok {
				return linkExpired
			}
			return o.issueCode(q, user, key)
		}
	}
	a := page(401, "Paste a Streamline API key", "<p>No key, or not one of the account you signed in with. Reload this page and your browser asks again.</p><ol>"+keyHelp+
		"</ol><p>If no window opens, this browser cannot do it: connect from an ordinary browser on a computer.</p>")
	a.headers["WWW-Authenticate"] = []string{`Basic realm="Streamline API key as the password", charset="UTF-8"`}
	return a
}

// issueCode makes the connection and its code, both or neither.
func (o *oauth) issueCode(q authRequest, user uint32, key string) answer {
	grant, code, now := randomSecret(), randomSecret(), o.now()
	request, _ := json.Marshal(q)
	err := o.change(func() error {
		_, err := o.exec(`INSERT INTO oauth_grants (id, user_id, client_id, client_name, resource, scope, created_ms, refused_ms) VALUES (?, ?, ?, ?, ?, ?, ?, 0)`,
			grant, user, q.Client, q.Name, o.issuer, q.Scope, now.UnixMilli())
		if err == nil {
			err = o.store(code, "code", grant, codeTTL, key, string(request))
		}
		return err
	})
	if err != nil {
		return o.back(q, "error", "server_error")
	}
	return o.back(q, "code", code)
}

func (o *oauth) store(secret, kind, grant string, ttl time.Duration, key, request string) error {
	_, err := o.exec(`INSERT INTO oauth_tokens (hash, kind, grant_id, used_ms, seed, expires_ms, sealed, request) VALUES (?, ?, ?, 0, '', ?, ?, ?)`,
		digest(secret), kind, grant, o.now().Add(ttl).UnixMilli(), seal(secret, key), request)
	return err
}

// --- tokens ---

type storedToken struct {
	grant, seed, sealed, request, client, scope string
	used                                        time.Time // zero while it is unused
	refused                                     time.Time // zero while the key is not
	user                                        uint32
}

func (o *oauth) lookUp(secret, kind string) (*storedToken, error) {
	rows, err := o.query(`SELECT t.grant_id, t.seed, t.sealed, t.request, g.client_id, g.scope, t.used_ms, g.user_id, g.refused_ms
		FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id
		WHERE t.hash = ? AND t.kind = ? AND t.expires_ms >= ? AND g.resource = ?`, digest(secret), kind, o.now().UnixMilli(), o.issuer)
	if err != nil || len(rows) != 1 {
		return nil, err
	}
	r := rows[0]
	t := &storedToken{r[0].(string), r[1].(string), r[2].(string), r[3].(string), r[4].(string), r[5].(string), time.Time{}, time.Time{}, uint32(r[7].(float64))}
	if ms := int64(r[6].(float64)); ms != 0 {
		t.used = time.UnixMilli(ms)
	}
	if ms := int64(r[8].(float64)); ms != 0 {
		t.refused = time.UnixMilli(ms)
	}
	return t, nil
}

func (o *oauth) token() answer {
	v, err := url.ParseQuery(string(o.r.Body))
	if err != nil {
		return oauthError(400, "invalid_request", "the body is not a form")
	}
	kind, secret := "code", v.Get("code")
	switch v.Get("grant_type") {
	case "authorization_code":
	case "refresh_token":
		kind, secret = "refresh", v.Get("refresh_token")
	default:
		return oauthError(400, "unsupported_grant_type", "use authorization_code or refresh_token")
	}
	bad := oauthError(400, "invalid_grant", "the code or token is not valid: connect again")
	unavailable := oauthError(503, "temporarily_unavailable", "nothing was changed: try again")
	end := func(grant string) answer {
		if o.drop(grant) != nil {
			return unavailable
		}
		return bad
	}
	t, err := o.lookUp(secret, kind)
	switch {
	case err != nil:
		return unavailable
	case t == nil || t.client != v.Get("client_id"):
		return bad
	case v.Has("resource") && !o.isResource(v.Get("resource")):
		return oauthError(400, "invalid_target", "this server issues tokens for itself only")
	case kind == "code" && !t.used.IsZero(): // somebody else has it too
		return end(t.grant)
	case kind == "code":
		var q authRequest
		sum := sha256.Sum256([]byte(v.Get("code_verifier")))
		if json.Unmarshal([]byte(t.request), &q) != nil || q.Redirect != v.Get("redirect_uri") ||
			subtle.ConstantTimeCompare([]byte(q.Challenge), []byte(base64.RawURLEncoding.EncodeToString(sum[:]))) != 1 {
			return bad
		}
	case !t.used.IsZero():
		return o.repeated(secret, t, bad, unavailable, end)
	}
	key, err := o.heldKey(secret, t.sealed, t.user)
	if err != nil {
		return end(t.grant)
	}
	if owner, err := o.keyOwner(key); err != nil {
		return unavailable
	} else if owner == 0 && (t.refused.IsZero() || o.now().Sub(t.refused) < refusedAgain) {
		_ = o.change(func() error { // not noted: the next refusal is the first one
			_, err := o.exec(`UPDATE oauth_grants SET refused_ms = ? WHERE id = ? AND refused_ms = 0`, o.now().UnixMilli(), t.grant)
			return err
		})
		return unavailable
	} else if owner != t.user {
		return end(t.grant)
	}
	if t.sealed == "" {
		key = "" // the administrator holds it, so it is not copied into the database
	}
	seed, now, first := randomSecret(), o.now(), false
	access, refresh := successors(secret, seed)
	err = o.change(func() error {
		n, err := o.exec(`UPDATE oauth_tokens SET used_ms = ?, seed = ?, sealed = '' WHERE hash = ? AND used_ms = 0`, now.UnixMilli(), seed, digest(secret))
		if err != nil || n != 1 {
			return err
		}
		first = true
		if _, err = o.exec(`UPDATE oauth_grants SET refused_ms = 0 WHERE id = ? AND refused_ms <> 0`, t.grant); err != nil {
			return err
		}
		// A call that is under way may still carry the access token before this one.
		if _, err = o.exec(`UPDATE oauth_tokens SET expires_ms = min(expires_ms, ?) WHERE grant_id = ? AND kind = 'access'`, now.Add(refreshGrace).UnixMilli(), t.grant); err != nil {
			return err
		}
		if err = o.store(access, "access", t.grant, accessTTL, key, ""); err != nil {
			return err
		}
		return o.store(refresh, "refresh", t.grant, refreshTTL, key, "")
	})
	if err != nil {
		return unavailable
	}
	if !first { // the same request came twice at once, and the other one was faster
		if t, err = o.lookUp(secret, kind); err != nil {
			return unavailable
		} else if t == nil {
			return bad
		} else if kind == "code" {
			return end(t.grant)
		}
		return o.repeated(secret, t, bad, unavailable, end)
	}
	return issued(access, refresh, t.scope, accessTTL)
}

// repeated answers a refresh token that was used before. A client whose answer
// got lost, or two of its processes at once, ask again within moments: they get
// the very same tokens. Later, or once those were used in turn, a second use
// means that somebody else has a copy, and the connection ends for both.
func (o *oauth) repeated(secret string, t *storedToken, bad, unavailable answer, end func(string) answer) answer {
	age := o.now().Sub(t.used)
	if age > refreshGrace || t.seed == "" {
		return end(t.grant)
	}
	access, refresh := successors(secret, t.seed)
	next, err := o.lookUp(refresh, "refresh")
	if err != nil {
		return unavailable
	}
	if next == nil {
		return bad // the connection has just ended
	}
	if !next.used.IsZero() {
		return end(t.grant)
	}
	return issued(access, refresh, t.scope, accessTTL-age)
}

func issued(access, refresh, scope string, ttl time.Duration) answer {
	return jsonAnswer(200, map[string]any{
		"access_token": access, "token_type": "Bearer", "expires_in": int(ttl.Seconds()), "refresh_token": refresh, "scope": scope,
	})
}

// revoke ends the whole connection. As RFC 7009 wants, an unknown token is fine.
func (o *oauth) revoke() answer {
	v, err := url.ParseQuery(string(o.r.Body))
	if err != nil {
		return oauthError(400, "invalid_request", "the body is not a form")
	}
	rows, err := o.query(`SELECT g.id, g.client_id FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id WHERE t.hash = ?`, digest(v.Get("token")))
	switch {
	case err != nil:
		return oauthError(503, "temporarily_unavailable", "nothing was changed: try again")
	case len(rows) != 1:
	case v.Has("client_id") && v.Get("client_id") != rows[0][1].(string):
		return oauthError(400, "invalid_grant", "the token belongs to another client")
	case o.drop(rows[0][0].(string)) != nil:
		return oauthError(503, "temporarily_unavailable", "nothing was changed: try again")
	}
	return answer{status: 200}
}

// --- withdrawal by the person ---

func (o *oauth) connections() answer {
	link, err := o.step("disconnect", authRequest{}) // this also clears what has expired
	if err != nil {
		return tryLater
	}
	rows, err := o.query(`SELECT id, client_name, client_id, scope, created_ms FROM oauth_grants WHERE user_id = ? AND resource = ? ORDER BY created_ms`, o.r.Account, o.issuer)
	if err != nil {
		return tryLater
	}
	if len(rows) == 0 {
		return page(200, "Connected assistants", "<p>No assistant is connected to your account by signing in. One that uses an API key directly is not listed here: delete its key in Streamline.</p>")
	}
	b := "<p>Disconnect takes effect at once. The API key itself stays in Streamline until you delete it there.</p><ul>"
	for _, r := range rows {
		may := "reading only"
		if strings.Contains(r[3].(string), scopeWrite) {
			may = "reading and changes"
		}
		from := ""
		if id := r[2].(string); strings.HasPrefix(id, "https://") {
			from = " (" + id + ")"
		}
		b += fmt.Sprintf(`<li>%s, %s, since %s <a class="b" href="%s%s/disconnect/%s/%s">Disconnect</a></li>`, html.EscapeString(r[1].(string)+from), may,
			time.UnixMilli(int64(r[4].(float64))).UTC().Format("2006-01-02 15:04 UTC"), html.EscapeString(o.issuer), accountMount, link, html.EscapeString(r[0].(string)))
	}
	return page(200, "Connected assistants", b+"</ul>")
}

func (o *oauth) disconnect(path string) answer {
	link, grant, _ := strings.Cut(path, "/")
	if _, ok := o.take("disconnect", link, o.r.Account); !ok {
		return page(400, "This link has expired", "<p>Open the list of connected assistants again.</p>")
	}
	rows, err := o.query(`SELECT 1 FROM oauth_grants WHERE id = ? AND user_id = ?`, grant, o.r.Account)
	if err != nil || len(rows) == 1 && o.drop(grant) != nil {
		return tryLater
	}
	return redirect(o.issuer + accountMount + "/")
}
