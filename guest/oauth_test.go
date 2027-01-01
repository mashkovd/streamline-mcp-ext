package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// The flow itself needs the extension's database: stand/test.py runs it in a
// real Streamline.

func parsedSettings(t *testing.T, s string) map[string]json.RawMessage {
	t.Helper()
	var out map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPublicURL(t *testing.T) {
	for given, want := range map[string]string{
		`"https://media.example"`: "https://media.example", `"https://media.example/"`: "https://media.example", `"https://Media.Example:443//"`: "https://media.example",
		`"https://media.example:8443"`: "https://media.example:8443", `"http://127.0.0.1:8080"`: "http://127.0.0.1:8080", `"http://localhost:8080/"`: "http://localhost:8080",
		`"http://[::1]:8080"`:    "http://[::1]:8080",
		`"http://media.example"`: "", `"http://192.168.1.5:8080"`: "", `"http://127.0.0.1.evil.test"`: "", `"media.example"`: "", `"https://media.example/sub"`: "",
		`"https://u@media.example"`: "", `"https://media.example?x"`: "", `"https://media.example?"`: "", `"https://media.example#x"`: "", `"https://"`: "", `"ftp://media.example"`: "", `5`: "", `null`: "",
	} {
		got, err := publicURL(map[string]json.RawMessage{"public_url": json.RawMessage(given)})
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%s: got %q %v, want %q", given, got, err, want)
		}
	}
	if _, err := publicURL(nil); err == nil {
		t.Error("no public_url was accepted")
	}
}

func TestSignInSettings(t *testing.T) {
	for given, want := range map[string]string{
		`{}`:               "",
		`{"oauth":false}`:  "",
		`{"oauth":true}`:   "public_url",
		`{"oauth":"true"}`: `"oauth" must be true or false`,
		`{"oauth":true,"public_url":"https://a.example/"}`:                              "",
		`{"oauth":true,"public_url":"http://a.example"}`:                                "https",
		`{"public_url":"http://a.example"}`:                                             "https",
		`{"oauth":true,"public_url":"https://a.example","oauth_registration":true}`:     "",
		`{"oauth":true,"public_url":"https://a.example","oauth_registration":1}`:        "must be true or false",
		`{"public_url":"https://a.example","oauth_registration":true}`:                  "needs",
		`{"oauth":true,"public_url":"https://a.example","cimd_test_map":{"a":"b"}}`:     "unknown extension setting",
		`{"oauth":true,"public_url":"https://a.example","redirect_hosts":["evil.com"]}`: "unknown extension setting",
	} {
		s := parsedSettings(t, given)
		s["api"] = json.RawMessage(`"127.0.0.1:8080"`)
		err := checkSettings(s, nil, []string{"127.0.0.1:8080"})
		if (err == nil) != (want == "") {
			t.Errorf("%s: %v", given, err)
		} else if err != nil {
			has(t, err.Error(), want)
		}
	}
}

func TestCallbacks(t *testing.T) {
	for address, want := range map[string]bool{
		"https://chatgpt.com/connector_platform_oauth_redirect": true, "https://claude.ai/api/mcp/auth_callback": true, "https://chatgpt.com/connector/oauth/aB3_-9": true,
		"http://127.0.0.1:1234/cb": true, "http://localhost/callback": true, "http://[::1]:9/cb?x=1": true,
		"https://chatgpt.com/connector_platform_oauth_redirect?next=x": false, "https://chatgpt.com/connector_platform_oauth_redirect/": false, "https://CHATGPT.com/connector_platform_oauth_redirect": false,
		"https://chatgpt.com/connector/oauth/": false, "https://chatgpt.com/connector/oauth/a/b": false, "https://chatgpt.com/connector/oauth/a%2Fb": false, "https://chatgpt.com/connector/oauth/..": false,
		"https://chatgpt.com/x": false, "https://claude.ai/x": false, "https://claude.com/api/mcp/auth_callback": false, "https://claude.ai.evil.test/api/mcp/auth_callback": false,
		"http://chatgpt.com/connector_platform_oauth_redirect": false, "https://127.0.0.1/cb": false, "http://127.0.0.1.evil.test/cb": false, "http://localhost@evil.test/": false,
		"http://a@localhost/": false, "http://localhost/#x": false, "http://localhost/#": false, "http://localhost\\@evil.test/": false, "http://localhost/ x": false, "http://192.168.0.1/": false,
		"http://localhost/" + strings.Repeat("a", 512): false, "myapp://cb": false, "": false, "HTTP://127.0.0.1:1234/cb": false, "Http://localhost/callback": false,
	} {
		if got := callbackAllowed(address, nil); got != want {
			t.Errorf("%s: %t", address, got)
		}
	}
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"http://localhost/callback", "http://localhost:3118/callback", true}, {"http://127.0.0.1:1/cb", "http://127.0.0.1:2/cb", true},
		{"http://127.0.0.1/cb", "http://localhost/cb", false}, {"http://127.0.0.1/cb", "http://127.0.0.1/cb2", false}, {"http://127.0.0.1/cb", "http://127.0.0.1/cb?x=1", false},
		{"http://127.0.0.1/cb", "https://127.0.0.1/cb", false}, {"https://claude.ai/a", "https://claude.ai/a", true}, {"https://claude.ai/a", "https://claude.ai:443/a", false},
	} {
		if got := sameCallback(tc.a, tc.b); got != tc.want {
			t.Errorf("%s and %s: %t", tc.a, tc.b, got)
		}
	}
}

func TestFurtherCallbackSetting(t *testing.T) {
	const bad = `"oauth_callbacks" must be a list`
	for given, want := range map[string]string{
		`[]`:                          "",
		`["https://gate.example/cb"]`: "",
		`["https://gate.example/cb","https://b.example:8443/a?b"]`: "",
		`"https://gate.example/cb"`:                                bad,
		`null`:                                                     bad,
		`[1]`:                                                      bad,
		`[null]`:                                                   bad,
		`[""]`:                                                     bad,
		`["http://gate.example/cb"]`:                               bad,
		`["HTTPS://gate.example/cb"]`:                              bad,
		`["https://gate.example"]`:                                 bad,
		`["https://gate.example/"]`:                                bad,
		`["https:///cb"]`:                                          bad,
		`["https://*.example/cb"]`:                                 bad,
		`["https://gate.example/*"]`:                               bad,
		`["https://gate.example/cb#x"]`:                            bad,
		`["https://u@gate.example/cb"]`:                            bad,
		`["https://gate.example\\\\evil.test/cb"]`:                 bad,
		`["https://gate.example/c b"]`:                             bad,
		`["https://gate.example/` + strings.Repeat("a", 512) + `"]`:                           bad,
		`[` + strings.TrimSuffix(strings.Repeat(`"https://gate.example/cb",`, 11), ",") + `]`: bad,
	} {
		for _, on := range []bool{true, false} {
			s := parsedSettings(t, fmt.Sprintf(`{"oauth":%t,"public_url":"https://a.example","api":"127.0.0.1:8080","oauth_callbacks":%s}`, on, given))
			want := want
			if !on && want == "" {
				want = `"oauth_callbacks" needs`
			}
			err := checkSettings(s, nil, []string{"127.0.0.1:8080"})
			if (err == nil) != (want == "") {
				t.Errorf("oauth %t, %s: %v", on, given, err)
			} else if err != nil {
				has(t, err.Error(), want)
			}
		}
	}
}

// Only the very address of the setting is let in, at the registration and at the
// sign-in, and there only for a client that listed it, too.
func TestFurtherCallbacks(t *testing.T) {
	const gate = "https://gate.example/servers-callback"
	for address, want := range map[string]bool{
		gate: true, gate + "/": false, gate + "?x=1": false, gate + "/../x": false, "https://gate.example/": false, "https://gate.example:443/servers-callback": false,
		"https://GATE.example/servers-callback": false, "https://a.gate.example/servers-callback": false, "https://gate.example.evil.test/servers-callback": false,
		"http://gate.example/servers-callback": false, "https://claude.ai/api/mcp/auth_callback": true, "http://localhost/callback": true,
	} {
		if got := callbackAllowed(address, []string{gate}); got != want {
			t.Errorf("%q: %v", address, got)
		}
	}
	for _, tc := range []struct {
		setting, listed string
		registered      bool // the registration gets past the check of its addresses
		consent         int
	}{
		{`{}`, gate, false, 400},
		{`{"oauth_callbacks":[]}`, gate, false, 400},
		{`{"oauth_callbacks":["https://other.example/cb"]}`, gate, false, 400},
		{`{"oauth_callbacks":["` + gate + `"]}`, gate, true, 200},
		{`{"oauth_callbacks":["` + gate + `"]}`, "http://localhost/callback", true, 400},
	} {
		o := &oauth{
			server: &server{now: time.Now, writers: &fakeHost{}, fetch: func(string, string, map[string][]string, []byte) (int, map[string][]string, []byte, error) {
				return 200, nil, fmt.Appendf(nil, `{"client_id":"https://c.test/x.json","client_name":"C","redirect_uris":[%q]}`, tc.listed), nil
			}},
			issuer: "https://a.example/extensions/mcp",
			exec:   func(string, ...any) (int64, error) { return 1, nil },
			query:  func(string, ...any) ([][]any, error) { return nil, nil },
		}
		o.r.Settings = parsedSettings(t, tc.setting)
		o.r.Body = fmt.Appendf(nil, `{"redirect_uris":[%q]}`, tc.listed)
		if got := o.register(); (got.status == 201) != tc.registered {
			t.Errorf("%s, listed %s: registration answers %d", tc.setting, tc.listed, got.status)
		}
		o.r.Query = url.Values{"client_id": {"https://c.test/x.json"}, "redirect_uri": {gate}, "response_type": {"code"},
			"code_challenge_method": {"S256"}, "code_challenge": {strings.Repeat("a", 43)}}.Encode()
		if got := o.authorize(); got.status != tc.consent {
			t.Errorf("%s, listed %s: sign-in answers %d", tc.setting, tc.listed, got.status)
		}
	}
}

func TestSecrets(t *testing.T) {
	sealedKey := seal("token", "key-1")
	if key, err := unseal("token", sealedKey); err != nil || key != "key-1" {
		t.Errorf("got %q %v", key, err)
	}
	if key, err := unseal("other", sealedKey); err == nil || key != "" {
		t.Errorf("another token opened it: %q", key)
	}
	if sealedKey == seal("token", "key-1") || strings.Contains(sealedKey, "key-1") {
		t.Error("the seal shows something")
	}
	a, r := successors("secret", "seed")
	a2, r2 := successors("secret", "seed")
	b, s := successors("secret", "seed2")
	c, u := successors("secret2", "seed")
	if a != a2 || r != r2 {
		t.Error("a repeat gives other tokens")
	}
	all := []string{a, r, b, s, c, u, strings.TrimPrefix(a, accessPrefix), strings.TrimPrefix(r, "slrt_")}
	if slices.Sort(all); len(slices.Compact(all)) != 8 {
		t.Error("two tokens are the same")
	}
}

// A connection is one person's: a key that is now somebody else's, or whose
// owner Streamline does not tell, is not used.
func TestConnectionNeedsItsOwnKey(t *testing.T) {
	for me, want := range map[string]int{`200 {"id":5}`: 200, `200 {"id":6}`: 401, `200 {}`: 502, `200 x`: 502, `401 invalid API key`: 401, `401 no`: 502, `500 {}`: 502, "": 502} {
		f := newFake(t, map[string][]string{"GET /auth/me": {me}})
		status, _, _ := f.server().serve(httpRequest{Method: "POST", Path: "/", Headers: map[string][]string{"Authorization": {"Bearer key-1"}},
			Body: []byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`), Settings: f.settings, Conn: &connection{user: 5}})
		if status != want {
			t.Errorf("%q: status %d, want %d", me, status, want)
		}
	}
}

func TestReadOnlyConnection(t *testing.T) {
	f := newFake(t, map[string][]string{})
	f.settings["oauth"], f.settings["public_url"] = json.RawMessage("true"), json.RawMessage(`"https://a.example"`)
	ask := func(readOnly bool, body string) map[string]any {
		_, _, raw := f.server().serve(httpRequest{Method: "POST", Path: "/", Headers: map[string][]string{"Authorization": {"Bearer key-1"}}, Body: []byte(body),
			Settings: f.settings, Conn: &connection{issuer: "https://a.example/extensions/mcp", user: 5, readOnly: readOnly}})
		var out struct{ Result map[string]any }
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out.Result
	}
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	if n, all := len(ask(true, list)["tools"].([]any)), len(ask(false, list)["tools"].([]any)); n != len(readTools) || all != len(toolHandlers)-1 { // add_magnet is off
		t.Errorf("listed %d and %d tools", n, all)
	}
	for name := range toolHandlers {
		if readTools[name] {
			continue
		}
		result := ask(true, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`"}}`)
		meta, _ := json.Marshal(result["_meta"])
		if result["isError"] != true {
			t.Errorf("%s was not refused", name)
		}
		has(t, string(meta), "insufficient_scope")
		has(t, string(meta), `"streamline/off":["connection"]`)
	}
	for _, c := range f.calls {
		if c.path != "/auth/me" {
			t.Errorf("%s was sent", c.path)
		}
	}
}

func TestClientDocument(t *testing.T) {
	for answer, want := range map[string]bool{
		`{"client_id":"https://c.test/x.json","client_name":"C","redirect_uris":["http://localhost/cb"]}`: true,
		`{"client_id":"https://c.test/y.json","redirect_uris":["http://localhost/cb"]}`:                   false,
		`{"client_id":"https://c.test/x.json","redirect_uris":[]}`:                                        false,
		`<html>`: false,
	} {
		var asked string
		o := &oauth{server: &server{fetch: func(_, url string, headers map[string][]string, _ []byte) (int, map[string][]string, []byte, error) {
			asked = url
			if len(headers) != 1 {
				t.Errorf("sent %v", headers)
			}
			return 200, nil, []byte(answer), nil
		}}}
		if _, err := o.client("https://c.test/x.json"); (err == nil) != want || asked != "https://c.test:443/x.json" {
			t.Errorf("%s: %v, asked %s", answer, err, asked)
		}
	}
	o := &oauth{server: &server{fetch: func(_, url string, _ map[string][]string, _ []byte) (int, map[string][]string, []byte, error) {
		t.Errorf("asked %s", url)
		return 0, nil, nil, nil
	}}}
	for _, id := range []string{"https://c.test", "https://c.test/", "https://c.test:8443/x", "https://u@c.test/x", "https://c.test/x?y", "https://c.test/x#y", "https:///x"} {
		if _, err := o.client(id); err == nil {
			t.Errorf("%s was accepted", id)
		}
	}
	if got := cleanName("  A\u202e\u0000<b>" + strings.Repeat("ж", 100)); len([]rune(got)) != 80 || strings.ContainsAny(got, "\u202e\u0000") || !strings.HasPrefix(got, "A<b>") {
		t.Errorf("name %q", got)
	}
}

func TestAccountPagesNeedABrowserSession(t *testing.T) {
	for _, r := range []httpRequest{{Method: "GET", Path: "/authorize"}, {Method: "GET", Path: "/authorize", Account: 5, AccountKey: true}, {Method: "POST", Path: "/authorize", Account: 5}} {
		o := &oauth{r: r} // no database: a request that got further would crash
		if a := o.account(); a.status != 403 && a.status != 405 {
			t.Errorf("%+v: status %d", r, a.status)
		}
	}
}

// Only a key that Streamline itself calls invalid may end a connection.
func TestAnotherServers401IsNoVerdictOnAKey(t *testing.T) {
	for answer, verdict := range map[string]bool{"401 invalid API key": true, "401 <html>": false, "401 ": false, "302 ": false, `401 {"message":"authentication required"}`: false, `401 {"message":"invalid API key"}`: false} {
		f := newFake(t, map[string][]string{"GET /auth/me": {answer}})
		o := &oauth{server: f.server(), r: httpRequest{Settings: f.settings}}
		if owner, err := o.keyOwner("key-1"); owner != 0 || (err == nil) != verdict {
			t.Errorf("%q: got %d %v", answer, owner, err)
		}
	}
}
