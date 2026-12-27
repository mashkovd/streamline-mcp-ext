package main

import (
	"encoding/json"
	"errors"
	"fmt"
	neturl "net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

const sealed = "slr1.SEALED-LINK"

type call struct {
	method, path, body string
	headers            map[string][]string
}

// fakeHost answers REST calls from a table of "METHOD /path" to responses,
// given out in order, the last one repeatedly.
type fakeHost struct {
	t       *testing.T
	answers map[string][]string // "200 {...}", or "" for no answer
	calls   []call
	store   map[string]choice
	expires map[string]time.Time
	clock   time.Time
	logged  []string
	dates   []string                                 // the Date of every answer, by default the clock's
	live    func(method, path string) (string, bool) // answers before the table does, see cancel_test.go
	pass    func(time.Duration)                      // lets time go by, or nil to only move the clock

	settings     map[string]json.RawMessage
	allowed      map[uint32]bool // users whose switch is on
	brokenSwitch bool

	secrets  map[string]string
	jelly    func(neturl.Values) string // Jellyfin's /Items, in the form of answers
	asked    []call                     // what it was asked
	checking map[uint32][]time.Time
	posters  map[uint32]string
}

func newFake(t *testing.T, answers map[string][]string) *fakeHost {
	if answers["GET /auth/me"] == nil {
		answers["GET /auth/me"] = []string{`200 {"id":5}`}
	}
	if answers["GET /movies/7"] == nil { // what a release search reads for its card
		answers["GET /movies/7"] = []string{"500 {}"}
	}
	if answers[hist] == nil { // what a removal looks at for other downloads of the title
		answers[hist] = []string{nothing}
	}
	return &fakeHost{
		settings: map[string]json.RawMessage{"api": json.RawMessage(`"127.0.0.1:8080"`), "writes": json.RawMessage("true")},
		allowed:  map[uint32]bool{5: true},
		t:        t, answers: answers, store: map[string]choice{}, expires: map[string]time.Time{},
		clock: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC),
	}
}

func (f *fakeHost) offer(c choice, now time.Time) (bool, error) {
	if len(f.store) >= maxChoices {
		return false, nil
	}
	f.store[c.id], f.expires[c.id] = c, now.Add(choiceLifetime)
	return true, nil
}

func (f *fakeHost) take(id, keyHash, kind string, now time.Time) (*choice, error) {
	c, ok := f.store[id]
	if !ok || c.keyHash != keyHash || c.kind != kind || !now.Before(f.expires[id]) {
		return nil, nil
	}
	delete(f.store, id)
	return &c, nil
}

func (f *fakeHost) writer(user uint32) (bool, error) {
	if f.brokenSwitch {
		return false, errors.New("secret disk failure")
	}
	return f.allowed[user], nil
}

func (f *fakeHost) setWriter(user uint32, on bool) error {
	if f.brokenSwitch {
		return errors.New("secret disk failure")
	}
	f.allowed[user] = on
	return nil
}

func (f *fakeHost) fetch(method, url string, headers map[string][]string, body []byte) (int, map[string][]string, []byte, error) {
	if query, ok := strings.CutPrefix(url, "http://127.0.0.1:8096/Items?"); ok && f.jelly != nil {
		f.asked = append(f.asked, call{method, query, string(body), headers})
		q, _ := neturl.ParseQuery(query)
		if f.jelly(q) == "" {
			return 0, nil, nil, errors.New("connection to http://secret-address failed")
		}
		var status int
		answer := f.jelly(q)
		fmt.Sscan(answer[:3], &status)
		return status, nil, []byte(answer[4:]), nil
	}
	path, ok := strings.CutPrefix(url, "http://127.0.0.1:8080/api/v1")
	if !ok {
		f.t.Fatalf("call outside the API: %s", url)
	}
	f.calls = append(f.calls, call{method, path, string(body), headers})
	queue := f.answers[method+" "+path]
	if f.live != nil {
		if answer, ok := f.live(method, path); ok {
			queue = []string{answer}
		}
	}
	if len(queue) == 0 {
		f.t.Errorf("unexpected call %s %s", method, path)
		return 500, nil, nil, nil
	}
	if len(queue) > 1 {
		f.answers[method+" "+path] = queue[1:]
	}
	if queue[0] == "" {
		return 0, nil, nil, errors.New("connection to http://secret-address failed")
	}
	var status int
	fmt.Sscan(queue[0][:3], &status)
	dates := f.dates
	if dates == nil {
		dates = []string{f.clock.Format("Mon, 02 Jan 2006 15:04:05 GMT")}
	}
	return status, map[string][]string{"Date": dates}, []byte(queue[0][4:]), nil
}

// The store of the module does this in SQL, which only the stand can run.
func (f *fakeHost) begin(user uint32, now time.Time) (bool, error) {
	if f.brokenSwitch {
		return false, errors.New("secret disk failure")
	}
	var old []time.Time
	for _, at := range f.checking[user] {
		if age := now.Sub(at); age >= jellyfinSlow && age < jellyfinPause {
			old = append(old, at)
		}
	}
	if len(old) > 0 && slices.MaxFunc(old, time.Time.Compare).Sub(slices.MinFunc(old, time.Time.Compare)) >= jellyfinSlow {
		return false, nil
	}
	if f.checking == nil {
		f.checking = map[uint32][]time.Time{}
	}
	f.checking[user] = append(f.checking[user], now)
	return true, nil
}

func (f *fakeHost) end() error { f.checking = nil; return nil }

func (f *fakeHost) keepPosters(found map[uint32]string, _ time.Time) error {
	if f.brokenSwitch {
		return errors.New("secret disk failure")
	}
	f.posters = found
	return nil
}

func (f *fakeHost) poster(tmdb uint32) (string, error) { return f.posters[tmdb], nil }

func (f *fakeHost) server() *server {
	return &server{
		fetch: f.fetch, choices: f, writers: f, checks: f, posters: f, now: func() time.Time { return f.clock },
		sleep: func(d time.Duration) {
			if f.pass != nil {
				f.pass(d)
			} else {
				f.clock = f.clock.Add(d)
			}
		},
		log: func(tool, problem string) { f.logged = append(f.logged, problem) },
	}
}

func (f *fakeHost) post(body string, headers map[string][]string) (int, map[string]any) {
	if headers == nil {
		headers = map[string][]string{"X-Api-Key": {"key-1"}}
	}
	status, _, raw := f.server().serve(httpRequest{
		Method: "POST", Path: "/", Headers: headers, Body: []byte(body), ClientIP: "192.0.2.7",
		Settings: f.settings, Secrets: f.secrets,
	})
	var out map[string]any
	if len(raw) > 0 && json.Unmarshal(raw, &out) != nil {
		f.t.Fatalf("answer is not JSON: %s", raw)
	}
	if strings.Contains(string(raw), sealed) || strings.Contains(string(raw), "secret-") || strings.Contains(string(raw), "-secret") || strings.Contains(string(raw), "secret disk") || strings.Contains(string(raw), "key-1") {
		f.t.Errorf("the answer leaks: %s", raw)
	}
	return status, out
}

// tool runs a tool and returns its structured value, or its error text.
func (f *fakeHost) tool(name, arguments string) (map[string]any, string) {
	f.t.Helper()
	_, out := f.post(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, arguments), nil)
	result, _ := out["result"].(map[string]any)
	if result == nil {
		f.t.Fatalf("no result: %v", out)
	}
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if result["isError"] == true {
		return nil, text
	}
	return result["structuredContent"].(map[string]any), ""
}

// sent lists the requests whose path ends so.
func (f *fakeHost) sent(end string) (all []call) {
	for _, c := range f.calls {
		if strings.HasSuffix(c.path, end) {
			all = append(all, c)
		}
	}
	return all
}

func (f *fakeHost) called(method, path string) bool {
	return slices.ContainsFunc(f.calls, func(c call) bool { return c.method == method && c.path == path })
}

func has(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("got %q, want it to contain %q", got, want)
	}
}

func TestCredentials(t *testing.T) {
	for name, tc := range map[string]struct {
		headers map[string][]string
		status  int
	}{
		"none":             {map[string][]string{}, 401},
		"empty":            {map[string][]string{"X-Api-Key": {" "}, "Authorization": {"Bearer "}}, 401},
		"basic":            {map[string][]string{"Authorization": {"Basic abc"}}, 401},
		"two different":    {map[string][]string{"X-Api-Key": {"a"}, "Authorization": {"Bearer b"}}, 401},
		"repeated header":  {map[string][]string{"X-Api-Key": {"a", "b"}}, 401},
		"control char":     {map[string][]string{"X-Api-Key": {"a\nX: y"}}, 401},
		"both the same":    {map[string][]string{"x-api-key": {"a"}, "authorization": {"bearer a"}}, 200},
		"bearer":           {map[string][]string{"Authorization": {"Bearer a"}}, 200},
		"bearer and basic": {map[string][]string{"X-Api-Key": {"a"}, "Authorization": {"Basic b"}}, 200},
	} {
		f := newFake(t, map[string][]string{})
		status, _ := f.post(`{"jsonrpc":"2.0","id":1,"method":"ping"}`, tc.headers)
		if status != tc.status {
			t.Errorf("%s: status %d, want %d", name, status, tc.status)
		}
		if tc.status == 401 && len(f.calls) != 0 {
			t.Errorf("%s: the host was called without a usable key", name)
		}
		if tc.status == 200 {
			c := f.calls[0]
			if len(c.headers["X-API-Key"]) != 1 || c.headers["X-API-Key"][0] != "a" || c.headers["Authorization"] != nil ||
				c.headers["X-Forwarded-For"][0] != "192.0.2.7" {
				t.Errorf("%s: wrong headers %v", name, c.headers)
			}
		}
	}
}

// The answers tell the cards whether the role may change downloads, from what is read of the key anyway.
func TestAnswersTellTheRole(t *testing.T) {
	for me, want := range map[string]bool{`{"id":5,"role":"admin"}`: true, `{"id":5,"role":"member"}`: false, `{"id":5,"role":"request_only"}`: false, `{"id":5}`: true, `{"id":5,"role":"new"}`: true} {
		f := newFake(t, map[string][]string{"GET /auth/me": {"200 " + me}, "GET /activity/queue": {queued200()}})
		for _, tool := range []string{"download_queue", "get_series_details"} { // the second one fails
			_, out := f.post(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+tool+`","arguments":{}}}`, nil)
			if got := out["result"].(map[string]any)["_meta"].(map[string]any)["streamline/control"]; got != want {
				t.Errorf("%s, %s: got %v", me, tool, got)
			}
		}
		if len(f.calls) != 3 {
			t.Errorf("%s: %d requests", me, len(f.calls))
		}
	}
}

func TestKeyIsCheckedForEveryMethod(t *testing.T) {
	for answer, want := range map[string]int{"401 invalid API key": 401, `403 {"message":"admin role required"}`: 502, `403 {"message":"member role required"}`: 502, "403 this API key is read-only": 403, `403 {"message":"operation is not authorized"}`: 502, `401 {"message":"authentication required"}`: 502, `401 {"message":"invalid API key"}`: 502, `403 {"message":"x"}`: 502, `401 {"message":"policy denied"}`: 502, "429 too many failed attempts": 429, "500 {}": 502, "302 ": 502, "401 <html>": 502, "403 no": 502, "429 slow": 502, "": 502, "200 {}": 502, "200 <html>": 502, `200 {"id":"x"}`: 502} {
		for _, method := range []string{"initialize", "tools/list", "ping", "tools/call"} {
			f := newFake(t, map[string][]string{"GET /auth/me": {answer}})
			status, out := f.post(`{"jsonrpc":"2.0","id":1,"method":"`+method+`"}`, nil)
			if status != want || out["result"] != nil {
				t.Errorf("%s after %q: status %d, want %d: %v", method, answer, status, want, out)
			}
			if said := strings.Contains(fmt.Sprint(out["error"]), "could not be checked whose API key"); said != (want == 502) {
				t.Errorf("%s after %q: %v", method, answer, out["error"])
			}
		}
	}
}

func TestProtocol(t *testing.T) {
	for body, want := range map[string]struct {
		status, code int
	}{
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`:               {200, 0},
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`: {202, 0},
		`{"jsonrpc":"2.0","id":5,"result":{}}`:                   {202, 0},
		`{"jsonrpc":"2.0","id":1,"method":"server/discover"}`:    {200, codeNoMethod},
		`{"jsonrpc":"2.0","id":1,"method":"prompts/list"}`:       {200, codeNoMethod},
		`{bad`: {400, codeParse},
		``:     {400, codeParse},
		`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`: {400, codeInvalidRequest},
		`null`: {400, codeInvalidRequest},
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`:                                                      {400, codeInvalidRequest},
		`{"id":1,"method":"ping"}`:                                                                         {400, codeInvalidRequest},
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":[]}`:                                       {200, codeInvalidParams},
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope"}}`:                          {200, codeInvalidParams},
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`:                                                   {200, codeInvalidParams},
		`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"ui://other"}}`:                 {200, codeNoResource},
		`{"jsonrpc":"2.0","id":"x","method":"resources/read","params":{"uri":"` + titlesCard().uri + `"}}`: {200, 0},
	} {
		status, out := newFake(t, map[string][]string{}).post(body, nil)
		code := 0
		if e, ok := out["error"].(map[string]any); ok {
			code = int(e["code"].(float64))
		}
		if status != want.status || code != want.code {
			t.Errorf("%s: got %d %d, want %+v", body, status, code, want)
		}
	}
}

func TestVersionNegotiation(t *testing.T) {
	for asked, want := range map[string]string{"2025-06-18": "2025-06-18", "2025-11-25": "2025-11-25", "2025-03-26": "2025-11-25", "2099-01-01": "2025-11-25"} {
		_, out := newFake(t, map[string][]string{}).post(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+asked+`"}}`, nil)
		if got := out["result"].(map[string]any)["protocolVersion"]; got != want {
			t.Errorf("asked %s: got %v, want %s", asked, got, want)
		}
	}
	for v, want := range map[string]int{"2025-06-18": 200, "2026-07-28": 400} {
		status, _ := newFake(t, map[string][]string{}).post(`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
			map[string][]string{"X-Api-Key": {"k"}, "Mcp-Protocol-Version": {v}})
		if status != want {
			t.Errorf("header %s: got %d, want %d", v, status, want)
		}
	}
}

// Newer clients first try the revision without a handshake (2026-07-28). For a
// server that only has the older ones the specification wants HTTP 400 without one
// of the new error codes: that is what sends such a client on to initialize.
func TestProbeOfTheNewerRevision(t *testing.T) {
	probe := `{"jsonrpc":"2.0","id":"discover-1","method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
	status, out := newFake(t, map[string][]string{}).post(probe, map[string][]string{"X-Api-Key": {"k"}, "Mcp-Protocol-Version": {"2026-07-28"}, "Mcp-Method": {"server/discover"}})
	e, _ := out["error"].(map[string]any)
	if status != 400 || out["id"] != "discover-1" || e == nil {
		t.Fatalf("got %d %v", status, out)
	}
	if code := e["code"].(float64); code <= -32020 && code >= -32099 {
		t.Errorf("%v would make this a server of the newer revision", code)
	}
	has(t, e["message"].(string), "2025-11-25")
	// The same without the header is an unknown method, also no new error.
	if status, out := newFake(t, map[string][]string{}).post(probe, nil); status != 200 || out["error"].(map[string]any)["code"] != -32601.0 {
		t.Errorf("got %d %v", status, out)
	}
	if slices.Contains(protocolVersions, "2026-07-28") {
		t.Error("the newer revision is claimed")
	}
}

func TestMethodsPathsAndSetting(t *testing.T) {
	f := newFake(t, map[string][]string{})
	for _, tc := range []struct {
		method, path, api string
		want              int
	}{
		{"GET", "/", `"127.0.0.1:8080"`, 405}, {"DELETE", "/", `"127.0.0.1:8080"`, 405}, {"POST", "/x", `"127.0.0.1:8080"`, 404},
		{"POST", "/", ``, 500}, {"POST", "/", `5`, 500}, {"POST", "/", `"127.0.0.1"`, 500}, {"POST", "/", `"u@h:1"`, 500}, {"POST", "/", `"h:1/x"`, 500},
	} {
		status, _, _ := f.server().serve(httpRequest{Method: tc.method, Path: tc.path, Settings: map[string]json.RawMessage{"api": json.RawMessage(tc.api)}, Headers: map[string][]string{"X-API-Key": {"k"}}})
		if status != tc.want {
			t.Errorf("%+v: got %d", tc, status)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("the host was called: %v", f.calls)
	}
}

func TestToolListMatchesHandlers(t *testing.T) {
	var tools []struct{ Name string }
	if err := json.Unmarshal(toolsJSON, &tools); err != nil {
		t.Fatal(err)
	}
	if len(tools) != 16 || len(toolHandlers) != 16 {
		t.Fatalf("%d tools, %d handlers", len(tools), len(toolHandlers))
	}
	for _, tool := range tools {
		if toolHandlers[tool.Name] == nil {
			t.Errorf("%s has no handler", tool.Name)
		}
	}
}

func TestArguments(t *testing.T) {
	for raw, want := range map[string]string{
		`{"season":1}`:                        "series_id is required",
		`{"series_id":1,"season":1,"x":1}`:    "unknown argument",
		`{"series_id":0,"season":1}`:          "from 1 to",
		`{"series_id":1.5,"season":1}`:        "whole number",
		`{"series_id":4294967296,"season":1}`: "from 1 to",
		`{"series_id":"1","season":1}`:        "of type integer",
		`{"series_id":1,"season":null}`:       "of type integer",
		`[1]`:                                 "must be an object",
	} {
		_, err := parseArgs("search_series_releases", json.RawMessage(raw))
		if err == nil {
			t.Errorf("%s was accepted", raw)
			continue
		}
		has(t, err.Error(), want)
	}
	a, err := parseArgs("search_series_releases", json.RawMessage(`{"series_id":4294967295,"season":2.0}`))
	if err != nil || a.id("series_id") != 4294967295 || a.small("season") != 2 {
		t.Errorf("got %v %v", a, err)
	}
}

func TestLongArgumentNameIsCutShort(t *testing.T) {
	f := newFake(t, map[string][]string{})
	_, problem := f.tool("download_queue", `{"`+strings.Repeat("x", 100_000)+`":1}`)
	has(t, problem, "unknown argument")
	if len(problem) > 200 || len(f.logged) != 1 || len(f.logged[0]) > 200 {
		t.Errorf("%d bytes answered, %d logged", len(problem), len(f.logged[0]))
	}
}

// The model hears that a card may be there already; the data stay in the text.
func TestCardAnswersSayNotToRepeatThem(t *testing.T) {
	answers := map[string][]string{"GET /activity/queue": {`200 {"items":[],"refreshed_at":"2026-12-25T12:00:00Z"}`}, "GET /movies/7": {fileOf}}
	for name, want := range map[string]int{`download_queue","arguments":{}`: 2, `get_playback_status","arguments":{"movie_id":7}`: 1, `download_queue","arguments":{"x":1}`: 1} {
		_, out := newFake(t, answers).post(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`}}`, nil)
		result := out["result"].(map[string]any)
		content := result["content"].([]any)
		if len(content) != want {
			t.Fatalf("%s: %v", name, content)
		}
		if want == 2 {
			var data map[string]any
			if json.Unmarshal([]byte(content[0].(map[string]any)["text"].(string)), &data) != nil || data["refreshed_at"] == nil || content[1].(map[string]any)["text"] != seenHint {
				t.Errorf("got %v", content)
			}
		}
	}
}
