package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	soon    = "2026-12-25T12:00:01Z"
	client  = "POST /download-clients/tr/test"
	pause   = "POST /activity/queue/4/pause"
	hist    = "GET /activity/history?limit=200"
	blocked = "GET /activity/blocklist?page=1&limit=100"
	nothing = `200 {"items":[],"total":0}`
	clients = "GET /download-clients"

	external = `200 [{"name":"other","client_type":"builtin"},{"name":"tr","client_type":"transmission"}]`
	// Refusals in Streamline's own words.
	gone404 = `404 {"message":"ent: download_record not found"}`
	held409 = `409 {"message":"download is held; resolve it via POST /downloads/{id}/resolve"}`
)

// shell is what Streamline sends with 200 for a request that it does not know.
const shell = "200 <!doctype html>\n<html lang=\"en\"><head><title>Streamline</title></head><body><div id=\"app\"></div></body></html>"

// entry is a row of the queue. One that is downloading and has begun has a speed: it was just read.
func entry(id int, title, status string, progress float64) string {
	if status == "downloading" && progress > 0 {
		return strings.Replace(unread(id, title, status, progress), `"progress"`, `"download_speed":900,"progress"`, 1)
	}
	return unread(id, title, status, progress)
}

// unread is the row of a torrent that Streamline could not read: what was so once, without a speed.
func unread(id int, title, status string, progress float64) string {
	return fmt.Sprintf(`{"id":%d,"title":%q,"status":%q,"progress":%g,"created_at":"2026-12-25T12:00:00Z","can_replace":true,"download_client":"tr","torrent_hash":"h%d","movie":{"id":7,"title":"Film"}}`,
		id, title, status, progress, id)
}

func queued200(items ...string) string {
	return fmt.Sprintf(`200 {"items":[%s],"refreshed_at":%q}`, strings.Join(items, ","), soon)
}

func (f *fakeHost) names() []string {
	f.t.Helper()
	_, out := f.post(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, nil)
	var names []string
	for _, tool := range out["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	return names
}

func TestWritesNeedBothSwitches(t *testing.T) {
	read := []string{"download_queue", "download_status", "get_playback_status", "get_series_details", "search_movie_titles", "search_series_titles"}
	for name, tc := range map[string]struct {
		writes, me string
		allowed    bool
		broken     bool
		why        []string // none: writing is on
	}{
		"both on":            {"true", `200 {"id":5}`, true, false, nil},
		"nothing set":        {"", `200 {"id":5}`, false, false, []string{"whole server", "Settings, Users"}},
		"server off":         {"false", `200 {"id":5}`, true, false, []string{"writes: true"}},
		"user off":           {"true", `200 {"id":5}`, false, false, []string{"an administrator can turn on"}},
		"another user is on": {"true", `200 {"id":6}`, true, false, []string{"an administrator can turn on"}},
		"switch unreadable":  {"true", `200 {"id":5}`, true, true, []string{"could not be read"}},
		"setting no boolean": {`"true"`, `200 {"id":5}`, true, false, []string{"must be true or false"}},
	} {
		f := newFake(t, map[string][]string{"GET /auth/me": {tc.me}})
		f.allowed, f.brokenSwitch = map[uint32]bool{5: tc.allowed}, tc.broken
		delete(f.settings, "writes")
		if tc.writes != "" {
			f.settings["writes"] = json.RawMessage(tc.writes)
		}
		if tc.why == nil {
			if n := f.names(); len(n) != 16 {
				t.Errorf("%s: lists %v", name, n)
			}
			continue
		}
		if n := f.names(); !slices.Equal(n, read) {
			t.Errorf("%s: lists %v", name, n)
		}
		f.calls = nil
		for tool := range toolHandlers {
			if readTools[tool] {
				continue
			}
			_, problem := f.tool(tool, `{"id":4,"confirm":true,"action":"pause"}`)
			has(t, problem, "WRITES_OFF: ")
			for _, why := range tc.why {
				has(t, problem, why)
			}
		}
		for _, c := range f.calls {
			if c.path != "/auth/me" {
				t.Errorf("%s: %s %s was sent", name, c.method, c.path)
			}
		}
	}
}

func TestSettingsCheck(t *testing.T) {
	hosts := []string{"127.0.0.1:8080"}
	for given, want := range map[string]string{
		`{"api":"127.0.0.1:8080"}`:                                       "",
		`{"api":"127.0.0.1:8080","writes":true}`:                         "",
		`{"api":"127.0.0.1:8080","writes":false}`:                        "",
		`{"api":"127.0.0.1:8080","writes":"true"}`:                       "must be true or false",
		`{"api":"127.0.0.1:8080","writes":1}`:                            "must be true or false",
		`{"api":"127.0.0.1:8080","writes":null}`:                         "must be true or false",
		`{"api":"127.0.0.1:8080","write":true}`:                          "unknown extension setting",
		`{"api":"127.0.0.1:8080","max_release_gb":1}`:                    "",
		`{"api":"127.0.0.1:8080","max_release_gb":10}`:                   "",
		`{"api":"127.0.0.1:8080","max_release_gb":25}`:                   "",
		`{"api":"127.0.0.1:8080","max_release_gb":1000}`:                 "",
		`{"api":"127.0.0.1:8080","max_release_gb":1001}`:                 `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":10000}`:                `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":10000000000}`:          `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":1e30}`:                 `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":99999999999999999999}`: `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":0}`:                    `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":-1}`:                   `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":12.5}`:                 `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":"20"}`:                 `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":"20 GB"}`:              `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":"off"}`:                `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":false}`:                `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":true}`:                 `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":null}`:                 `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":[20]}`:                 `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8080","max_release_gb":{}}`:                   `"max_release_gb" must be a whole number from 1 to 1000`,
		`{"api":"127.0.0.1:8081"}`:                                       `"hosts"`,
		`{}`:                                                             `"api" must be`,
	} {
		var settings map[string]json.RawMessage
		if err := json.Unmarshal([]byte(given), &settings); err != nil {
			t.Fatal(err)
		}
		status, body := newFake(t, map[string][]string{}).server().internal(httpRequest{Method: "POST", Path: "/hooks/settings", Settings: settings, Hosts: hosts})
		if (status == 204) != (want == "") {
			t.Errorf("%s: status %d", given, status)
		}
		has(t, string(body), want)
	}
}

func TestSettingsCard(t *testing.T) {
	f := newFake(t, map[string][]string{})
	f.allowed = map[uint32]bool{}
	ask := func(method, body string, user uint32) (int, string) {
		status, out := f.server().internal(httpRequest{Method: method, Path: "/cards/mcp", Body: []byte(body), User: user})
		return status, string(out)
	}
	if status, out := ask("GET", "", 5); status != 200 || out != `{"values":{"allow_changes":false}}` {
		t.Errorf("a new user: %d %s", status, out)
	}
	if status, _ := ask("PUT", `{"values":{"allow_changes":true}}`, 5); status != 204 || !f.allowed[5] || f.allowed[6] {
		t.Errorf("switching on: %d %v", status, f.allowed)
	}
	if status, _ := ask("PUT", `{"values":{}}`, 5); status != 204 || !f.allowed[5] {
		t.Errorf("a field left out must stay: %d %v", status, f.allowed)
	}
	for _, bad := range []string{`{"values":{"allow_changes":"yes"}}`, `{"values":{"allow_changes":null}}`, `x`} {
		if status, _ := ask("PUT", bad, 6); status != 400 || f.allowed[6] {
			t.Errorf("%s: %d", bad, status)
		}
	}
	if status, _ := ask("PUT", `{"values":{"allow_changes":false}}`, 5); status != 204 || f.allowed[5] {
		t.Errorf("switching off: %d %v", status, f.allowed)
	}
	if status, _ := ask("GET", "", 0); status != 404 {
		t.Errorf("without a user: %d", status)
	}
	f.brokenSwitch = true
	for _, method := range []string{"GET", "PUT"} {
		if status, _ := ask(method, `{"values":{"allow_changes":true}}`, 5); status != 500 {
			t.Errorf("%s with a broken store: %d", method, status)
		}
	}
}

func TestCancel(t *testing.T) {
	running, gone := queued200(entry(4, "Old", "downloading", .5)), queued200()
	stopped := queued200(entry(4, "Old", "paused", .5))
	done := `200 {"items":[{"id":4,"title":"Old","status":"%s","updated_at":"2026-12-25T12:00:00Z","movie":{"id":7}}],"total":1}`
	imported := fmt.Sprintf(done, "completed")
	at := func(status string, progress float64) string { return queued200(entry(4, "Old", status, progress)) }
	const left = "or its title was deleted from the library. In that case its torrent may still be in the download client"
	for name, tc := range map[string]struct {
		queue                  []string
		pause, cancel, history string
		want                   string // "" for cancelled
		steps                  string // what was sent: pause, resume, DELETE
	}{
		"running":                       {[]string{running, stopped}, "204 ", "204 ", "", "", "pause DELETE"},
		"stalled":                       {[]string{at("stalled", 0), stopped}, "204 ", "204 ", "", "", "pause DELETE"},
		"in error, moving":              {[]string{at("error", .5), at("error", .6)}, "204 ", "204 ", "", "", "pause DELETE"},
		"an error after it":             {[]string{running, at("error", .5)}, "204 ", "204 ", "", "", "pause DELETE"},
		"stops slowly":                  {[]string{running, running, stopped}, "204 ", "204 ", "", "", "pause DELETE"},
		"complete":                      {[]string{at("downloading", 1)}, "", "", "", "NOT_CANCELLABLE: it has finished", ""},
		"importing":                     {[]string{at("importing", 1)}, "", "", "", "NOT_CANCELLABLE: it has finished", ""},
		"held":                          {[]string{at("held", 1)}, "", "", "", "NOT_CANCELLABLE: it has finished", ""},
		"new state":                     {[]string{at("sleeping", 0)}, "", "", "", "NOT_CANCELLABLE: its state is not known", ""},
		"imported":                      {[]string{gone}, "", "", imported, "NOT_CANCELLABLE: it is already finished", ""},
		"failed":                        {[]string{gone}, "", "", fmt.Sprintf(done, "failed"), "NOT_CANCELLABLE: it has already ended", ""},
		"repeated":                      {[]string{gone}, "", "", nothing, "cancelled already or never existed", ""},
		"history unreadable":            {[]string{gone}, "", "", "500 {}", "history could not be read", ""},
		"queue unreadable":              {[]string{"500 {}"}, "", "", "", "could not read the download queue", ""},
		"member":                        {[]string{running}, `403 {"message":"admin role required"}`, "", "", "admin role required", "pause"},
		"client silent":                 {[]string{running}, "500 {}", "", "", "could not stop it", "pause resume"},
		"stop unconfirmed":              {[]string{running}, "204 ", "", "", "could not show that it read", "pause resume"},
		"complete when read":            {[]string{running, at("downloading", 1)}, "204 ", "", "", "NOT_CANCELLABLE: it has finished", "pause resume"},
		"complete and stopped":          {[]string{running, at("paused", 1)}, "204 ", "", "", "NOT_CANCELLABLE: it has finished", "pause resume"},
		"blind when stopped":            {[]string{running, "500 {}"}, "204 ", "", "", "could not read the download queue", "pause resume"},
		"a page, but stopped":           {[]string{running, stopped}, "200 <html>", "204 ", "", "", "pause DELETE"},
		"a page for a stop":             {[]string{running}, "200 <html>", "", "", "could not show that it read", "pause resume"},
		"a page, still there":           {[]string{running, stopped}, "204 ", "200 <html>", "", "still in the queue", "pause DELETE resume"},
		"a page, but gone":              {[]string{running, stopped, gone}, "204 ", "200 <html>", nothing, "", "pause DELETE"},
		"a page, then blind":            {[]string{running, stopped, "500 {}"}, "204 ", "200 {}", "", "it is not known whether", "pause DELETE resume"},
		"held at last":                  {[]string{running, stopped}, "204 ", held409, "", "NOT_CANCELLABLE", "pause DELETE resume"},
		"gone when stopped":             {[]string{running, gone}, "204 ", "", nothing, left, "pause"},
		"ended when stopped":            {[]string{running, gone}, "204 ", "", imported, "NOT_CANCELLABLE: it is already finished", "pause resume"},
		"removed by another":            {[]string{running, stopped, gone}, "204 ", gone404, nothing, "", "pause DELETE"},
		"gone before stopping":          {[]string{running, gone}, gone404, "", nothing, left, "pause"},
		"404, but running":              {[]string{running}, gone404, "", nothing, "could not show that it read", "pause resume"},
		"redirect to a stop":            {[]string{running}, "302 ", "", "", "could not show that it read", "pause resume"},
		"other 404, stopped":            {[]string{running, stopped}, "404 <html>", "204 ", "", "", "pause DELETE"},
		"other 404, running":            {[]string{running}, "404 <html>", "", nothing, "could not show that it read", "pause resume"},
		"redirect, but gone":            {[]string{running, stopped, gone}, "204 ", "302 ", nothing, "", "pause DELETE"},
		"redirect, still there":         {[]string{running, stopped}, "204 ", "307 ", "", "still in the queue", "pause DELETE resume"},
		"other 403, but gone":           {[]string{running, stopped, gone}, "204 ", "403 <html>", nothing, "", "pause DELETE"},
		"unknown words, stopped":        {[]string{running, stopped}, `403 {"message":"policy denied"}`, "204 ", "", "", "pause DELETE"},
		"unknown words, running":        {[]string{running}, `403 {"message":"policy denied"}`, "", "", "could not show that it read", "pause resume"},
		"unknown words, but gone":       {[]string{running, stopped, gone}, "204 ", `403 {"message":"policy denied"}`, nothing, "", "pause DELETE"},
		"unknown words, there":          {[]string{running, stopped}, "204 ", `409 {"message":"policy denied"}`, "", "still in the queue", "pause DELETE resume"},
		"lost, but done":                {[]string{running, stopped, gone}, "204 ", "", nothing, "", "pause DELETE"},
		"500, but done":                 {[]string{running, stopped, gone}, "204 ", "500 {}", nothing, "", "pause DELETE"},
		"lost, still there":             {[]string{running, stopped}, "204 ", "", "", "still in the queue", "pause DELETE resume"},
		"lost, imported":                {[]string{running, stopped, gone}, "204 ", "", imported, "NOT_CANCELLABLE: it ended", "pause DELETE resume"},
		"lost, queue blind":             {[]string{running, stopped, "500 {}"}, "204 ", "", "", "it is not known whether", "pause DELETE resume"},
		"lost, imported, title deleted": {[]string{running, stopped, gone}, "204 ", "", strings.Replace(imported, `"id":7`, `"id":0`, 1), "NOT_CANCELLABLE: it ended", "pause DELETE resume"},
		"lost, there, title deleted":    {[]string{running, stopped, strings.Replace(stopped, `"id":7`, `"id":0`, 1)}, "204 ", "", nothing, "still in the queue", "pause DELETE resume"},
		"lost, title deleted":           {[]string{running, stopped, gone}, "204 ", "", nothing, left, "pause DELETE"},
		"404, title deleted":            {[]string{running, stopped, gone}, "204 ", gone404, nothing, left, "pause DELETE"},
		"lost, history blind":           {[]string{running, stopped, gone}, "204 ", "", "500 {}", "it is not known whether", "pause DELETE resume"},
	} {
		for _, resume := range []string{"204 ", "500 {}", gone404, "200 <html>", "404 <html>", `403 {"message":"policy denied"}`} {
			f := newFake(t, map[string][]string{"GET /activity/queue": slices.Clone(tc.queue), pause: {tc.pause}, "POST /activity/queue/4/resume": {resume}, clients: {external}, "DELETE /activity/queue/4": {tc.cancel}, "GET /movies/7": {`200 {"id":7}`}})
			// One look at the history for others before the stop, and one before the removal.
			for _, step := range []string{"pause", "DELETE"} {
				if strings.Contains(tc.steps, step) {
					f.answers[hist] = append([]string{nothing}, f.answers[hist]...)
				}
			}
			if tc.history != "" {
				f.answers[hist][len(f.answers[hist])-1] = tc.history
			}
			if strings.HasSuffix(name, ", title deleted") {
				f.answers["GET /movies/7"] = []string{`404 {"message":"movie 7 not found"}`}
			}
			out, problem := f.tool("cancel_download", `{"id":4,"confirm":true}`)
			has(t, problem, tc.want)
			if tc.want == "" && (problem != "" || out["status"] != "cancelled" || out["id"] != 4.0 || out["client_removal"] != "not_confirmed" || !strings.Contains(out["note"].(string), "does not say whether that happened")) {
				t.Errorf("%s: got %v %q", name, out, problem)
			}
			if got := f.changes(); got != tc.steps {
				t.Errorf("%s: sent %q, want %q", name, got, tc.steps)
			}
			// Once it was stopped, it is not true any more that nothing was changed.
			if tc.steps != "" && tc.steps != "pause" && strings.Contains(problem, "nothing was changed") {
				t.Errorf("%s: %q", name, problem)
			}
			left := strings.HasSuffix(tc.steps, "resume") && resume != "204 " && resume != gone404
			if strings.Contains(problem, "left paused") != left {
				t.Errorf("%s, resume %s: %q", name, resume, problem)
			}
		}
	}
	f := newFake(t, map[string][]string{})
	if _, problem := f.tool("cancel_download", `{"id":4,"confirm":false}`); problem == "" || len(f.calls) != 1 {
		t.Error("cancelled without confirmation")
	}
}

// Removing a torrent with its files can take those of another one.
func TestCancelBesideAnother(t *testing.T) {
	tv := func(id int, status, scope string, season, episode int) string {
		return strings.Replace(entry(id, "Show", status, .5), `"movie":{"id":7,"title":"Film"}`,
			fmt.Sprintf(`"movie":{"id":0},"episode":{"series_id":3,"season":%d,"episode":%d,"scope":%q}`, season, episode, scope), 1)
	}
	film := func(status string) string { return entry(4, "Old", status, .5) }
	one := func(status string) string { return tv(4, status, "episode", 1, 2) }
	named := `200 {"items":[{"hash":"h4","name":"n"},{"hash":"h8","name":"%s"}]}`
	const unchecked, same = "unknown", "same"
	for name, tc := range map[string]struct {
		own      func(status string) string
		other    string
		torrents string // "" when the names must not matter
		shared   string
	}{
		"same film":          {film, entry(8, "New", "downloading", .1), `404 {"message":"x"}`, unchecked},
		"names unreadable":   {film, entry(8, "New", "downloading", .1), "500 {}", unchecked},
		"other names":        {film, entry(8, "New", "downloading", .1), fmt.Sprintf(named, "m"), ""},
		"same names":         {film, entry(8, "New", "downloading", .1), fmt.Sprintf(named, "n"), same},
		"one name missing":   {film, entry(8, "New", "downloading", .1), fmt.Sprintf(named, ""), unchecked},
		"another film":       {film, strings.Replace(entry(8, "New", "downloading", .1), `"id":7`, `"id":9`, 1), "", ""},
		"same episode":       {one, tv(8, "downloading", "episode", 1, 2), `404 {"message":"x"}`, unchecked},
		"its season":         {one, tv(8, "downloading", "season", 1, 0), `404 {"message":"x"}`, unchecked},
		"its series":         {one, tv(8, "downloading", "series", 0, 0), `404 {"message":"x"}`, unchecked},
		"scope not told":     {one, tv(8, "downloading", "", 1, 3), `404 {"message":"x"}`, unchecked},
		"another episode":    {one, tv(8, "downloading", "episode", 1, 3), "", "season"},
		"another season":     {one, tv(8, "downloading", "season", 2, 0), "", ""},
		"not read by itself": {film, unread(8, "New", "downloading", .1), fmt.Sprintf(named, "m"), ""},
	} {
		answers := map[string][]string{"GET /activity/queue": {queued200(tc.own("downloading"), tc.other), queued200(tc.own("paused"), tc.other)},
			pause: {"204 "}, "DELETE /activity/queue/4": {"204 "}, clients: {external}}
		if tc.torrents != "" {
			answers["GET /torrents"] = []string{tc.torrents}
		}
		out, problem := newFake(t, answers).tool("cancel_download", `{"id":4,"confirm":true}`)
		shared, _ := out["shared_files"].(string)
		note, _ := out["note"].(string)
		if problem != "" || out["status"] != "cancelled" || shared != tc.shared || strings.Contains(note, "Another download of this title") != (tc.shared == unchecked || tc.shared == same) {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
	}
}

// A finished download is not put at risk, whatever becomes of the one that is cancelled.
func TestCancelBesideAFinishedOne(t *testing.T) {
	named := `200 {"items":[{"hash":"h4","name":"n"},{"hash":"h8","name":"%s"}]}`
	const none = `404 {"message":"no builtin download client configured"}`
	run := func(after string, torrents string, others ...string) (map[string]any, string, *fakeHost) {
		before, later := entry(4, "Old", "downloading", .1), entry(4, "Old", after, .1)
		var queues []string
		for i, other := range others {
			queues = append(queues, queued200([]string{before, later}[min(i, 1)], other))
		}
		f := newFake(t, map[string][]string{"GET /activity/queue": queues, pause: {"204 "}, "POST /activity/queue/4/resume": {"204 "}, "DELETE /activity/queue/4": {"204 "},
			clients: {external}, "GET /torrents": {torrents}})
		out, problem := f.tool("cancel_download", `{"id":4,"confirm":true}`)
		return out, problem, f
	}
	runs := entry(8, "Twin", "downloading", .5)
	for _, other := range []string{entry(8, "Twin", "downloading", 1), entry(8, "Twin", "paused", 1), entry(8, "Twin", "importing", 1), entry(8, "Twin", "held", 1)} {
		for _, torrents := range []string{none, "500 {}", fmt.Sprintf(named, "n"), fmt.Sprintf(named, "")} {
			if _, problem, f := run("paused", torrents, other, other); !strings.HasPrefix(problem, "NOT_CANCELLABLE: another download of this title has finished") || f.changes() != "" {
				t.Errorf("%s, %s: %q, sent %q", other, torrents, problem, f.changes())
			}
		}
		if out, problem, _ := run("paused", fmt.Sprintf(named, "m"), other, other); out["status"] != "cancelled" {
			t.Errorf("other names: %q", problem)
		}
	}
	// It finishes while this one is being stopped.
	if _, problem, f := run("paused", none, runs, entry(8, "Twin", "downloading", 1)); !strings.HasPrefix(problem, "NOT_CANCELLABLE: another") || f.changes() != "pause resume" {
		t.Errorf("%q, sent %q", problem, f.changes())
	}
	// What the queue may only repeat is no proof that the other one is unfinished: it may have finished before this call.
	for _, other := range []string{unread(8, "Twin", "downloading", .5), unread(8, "Twin", "downloading", 0), entry(8, "Twin", "stalled", .5), entry(8, "Twin", "paused", .5), entry(8, "Twin", "error", .5),
		entry(8, "Twin", "new state", .5), strings.Replace(unread(8, "Twin", "downloading", .5), `"progress"`, `"download_speed":0,"eta":7,"progress"`, 1), strings.Replace(entry(8, "Twin", "downloading", .5), "downloading", "paused", 1)} {
		for _, torrents := range []string{none, "500 {}", fmt.Sprintf(named, "n"), fmt.Sprintf(named, "")} {
			if _, problem, f := run("paused", torrents, other, other); !strings.HasPrefix(problem, "the download was not cancelled: Streamline does not show for certain that another download of this title (id 8) is unfinished.") || f.changes() != "" {
				t.Errorf("%s, %s: %q, sent %q", other, torrents, problem, f.changes())
			}
		}
		if out, problem, _ := run("paused", fmt.Sprintf(named, "m"), other, other); out["status"] != "cancelled" {
			t.Errorf("other names: %q", problem)
		}
		// It could be read before the stop, and not after it. A rising progress does not count: a check of its files does that too.
		if _, problem, f := run("paused", none, runs, strings.Replace(other, ".5", ".6", 1)); !strings.Contains(problem, "does not show for certain") || f.changes() != "pause resume" {
			t.Errorf("%s at last: %q, sent %q", other, problem, f.changes())
		}
	}
	// One that has finished is told of before one that is not known.
	if _, problem, _ := run("paused", none, unread(9, "Third", "downloading", .5)+","+entry(8, "Twin", "held", 1)); !strings.HasPrefix(problem, "NOT_CANCELLABLE: another") {
		t.Errorf("got %q", problem)
	}
	if out, problem, _ := run("paused", none, runs, runs); out["shared_files"] != "unknown" {
		t.Errorf("got %v %q", out, problem)
	}
}

// past is a download as the history has it.
func past(id int, status, more string) string {
	return fmt.Sprintf(`{"id":%d,"title":"Twin","status":%q,"updated_at":"2026-12-20T12:00:00Z","download_client":"tr","torrent_hash":"h%d","movie":{"id":7,"title":"Film"}%s}`, id, status, id, more)
}

func history200(items ...string) string {
	return fmt.Sprintf(`200 {"items":[%s],"total":%d}`, strings.Join(items, ","), len(items))
}

// Another download of the title can have left the queue and still have its files: a failed import
// leaves them where they are, and an imported one goes on being shared.
func TestCancelBesideOneThatHasLeft(t *testing.T) {
	const (
		none, imported = `404 {"message":"no builtin download client configured"}`, `,"imported_at":"2026-12-20T12:00:00Z"`
		failed         = "the download was not cancelled: another download of this title (id 8) has failed, and its files may still be there."
		left           = "the download was not cancelled: another download of this title (id 8) left the queue during this call"
		noHistory      = "the download was not cancelled: the download history could not be read"
	)
	named := func(name, more string) string {
		return fmt.Sprintf(`200 {"items":[{"hash":"h4","name":"n"},{"hash":"h8","name":%q%s}]}`, name, more)
	}
	late := func(s string) string { return strings.Replace(s, "2026-12-20T12", "2026-12-25T12", 1) }
	twin, own := entry(8, "Twin", "downloading", .5), strings.Replace(external, "transmission", "builtin", 1)
	for name, tc := range map[string]struct {
		with     bool // it is in the queue at the first look
		history  []string
		torrents string
		clients  string
		want     string // "" for cancelled
		shared   string
		steps    string
	}{
		"failed, not told more":     {false, []string{history200(past(8, "failed", ""))}, none, "", failed, "", ""},
		"failed, files there":       {false, []string{history200(past(8, "failed", `,"retryable":true`))}, none, "", failed, "", ""},
		"failed, no files":          {false, []string{history200(past(8, "failed", `,"retryable":false`))}, none, "", "", "", "pause DELETE"},
		"failed, stalled":           {false, []string{history200(past(8, "failed", `,"retryable":false,"blocked_reason":"stalled"`))}, none, "", "", "", "pause DELETE"},
		"failed, blocked by hand":   {false, []string{history200(past(8, "failed", `,"retryable":false,"blocked_reason":"by_hand"`))}, none, "", failed, "", ""},
		"rejected, 4.2.0":           {false, []string{history200(past(8, "failed", `,"failure_reason":"rejected by user (re-grab)"`))}, none, "", "", "", "pause DELETE"},
		"other reason, 4.2.0":       {false, []string{history200(past(8, "failed", `,"failure_reason":"permission denied"`))}, none, "", failed, "", ""},
		"files there, other words":  {false, []string{history200(past(8, "failed", `,"retryable":true,"failure_reason":"rejected by user"`))}, none, "", failed, "", ""},
		"failed, apart":             {false, []string{history200(past(8, "failed", ""))}, named("m", ""), "", "", "", "pause DELETE"},
		"failed, same name":         {false, []string{history200(past(8, "failed", ""))}, named("n", `,"status":"seeding","progress":1,"size":9`), "", failed, "", ""},
		"failed, seen unfinished":   {false, []string{history200(past(8, "failed", ""))}, named("n", `,"status":"paused","progress":0.5,"size":9`), "", "", "", "pause DELETE"},
		"failed, names unread":      {false, []string{history200(past(8, "failed", ""))}, "500 {}", "", failed, "", ""},
		"uploaded and failed":       {false, []string{history200(past(8, "failed", `,"uploaded":true`))}, none, "", "", "", "pause DELETE"},
		"another film":              {false, []string{history200(strings.Replace(past(8, "failed", ""), `"id":7`, `"id":9`, 1))}, none, "", "", "", "pause DELETE"},
		"imported":                  {false, []string{history200(past(8, "completed", imported))}, none, "", "", "imported", "pause DELETE"},
		"imported, apart":           {false, []string{history200(past(8, "completed", imported))}, named("m", ""), "", "", "", "pause DELETE"},
		"imported, names unread":    {false, []string{history200(past(8, "completed", imported))}, "500 {}", "", "", "imported", "pause DELETE"},
		"imported, not said when":   {false, []string{history200(past(8, "completed", ""))}, none, "", failed, "", ""},
		"imported, client's own":    {false, []string{history200(past(8, "completed", imported))}, named("n", ""), own, "", "imported", "pause DELETE"},
		"imported, no torrent":      {false, []string{history200(past(8, "completed", imported))}, `200 {"items":[{"hash":"h4","name":"n"}]}`, own, "", "", "pause DELETE"},
		"on the second page":        {false, []string{`200 {"items":[` + past(6, "completed", imported) + `],"next_cursor":"c","total":2}`}, none, "", failed, "", ""},
		"unreadable":                {false, []string{"500 {}"}, none, "", noHistory, "", ""},
		"no list":                   {false, []string{"200 {}"}, none, "", noHistory, "", ""},
		"unreadable at last":        {false, []string{nothing, "500 {}"}, none, "", noHistory, "", "pause resume"},
		"leaves, fails":             {true, []string{nothing, history200(late(past(8, "failed", "")))}, none, "", failed, "", "pause resume"},
		"leaves, is imported":       {true, []string{nothing, history200(late(past(8, "completed", imported)))}, none, "", "", "imported", "pause DELETE"},
		"leaves without a trace":    {true, []string{nothing}, none, "", left, "", "pause resume"},
		"just now, first look":      {true, []string{history200(late(past(8, "failed", "")))}, none, "", failed, "", ""},
		"just now, last look":       {true, []string{nothing, history200(late(past(8, "failed", "")))}, none, "", failed, "", "pause resume"},
		"just now imported":         {true, []string{nothing, history200(late(past(8, "completed", imported)))}, none, "", "", "imported", "pause DELETE"},
		"begins and fails meantime": {false, []string{nothing, history200(late(past(8, "failed", "")), past(6, "failed", ""))}, none, "", failed, "", "pause resume"},
	} {
		first, last := queued200(entry(4, "Old", "downloading", .5)), queued200(entry(4, "Old", "paused", .5))
		if tc.with {
			first = queued200(entry(4, "Old", "downloading", .5), twin)
		}
		if strings.HasPrefix(name, "just now, ") {
			last = queued200(entry(4, "Old", "paused", .5), twin)
		}
		if name == "just now imported" {
			last = queued200(entry(4, "Old", "paused", .5), entry(8, "Twin", "importing", 1))
		}
		f := newFake(t, map[string][]string{"GET /activity/queue": {first, last}, pause: {"204 "}, "POST /activity/queue/4/resume": {"204 "}, "DELETE /activity/queue/4": {"204 "},
			clients: {cmp.Or(tc.clients, external)}, "GET /torrents": {tc.torrents}, hist: tc.history, "GET /activity/history?cursor=c&limit=200": {`200 {"items":[` + past(8, "failed", "") + `],"total":2}`},
			"GET /torrents/h4": {`200 {"hash":"h4","status":"downloading","progress":0.5,"size":9,"files":[{}]}`, `200 {"hash":"h4","status":"paused","progress":0.5,"size":9,"files":[{}]}`}})
		out, problem := f.tool("cancel_download", `{"id":4,"confirm":true}`)
		has(t, problem, tc.want)
		shared, _ := out["shared_files"].(string)
		note, _ := out["note"].(string)
		if (tc.want == "") != (out["status"] == "cancelled") || shared != tc.shared || strings.Contains(note, "was imported before") != (shared == "imported") || strings.Contains(note, "is in the queue") || f.changes() != tc.steps {
			t.Errorf("%s: got %v %q, sent %q", name, out, problem, f.changes())
		}
	}
}

// The same for a replacement: the look before the start, and the one before the removal.
func TestReplaceBesideOneThatHasLeft(t *testing.T) {
	old, fresh, twin := entry(4, "Film.Old", "downloading", .5), entry(8, "Film New", "downloading", 0), entry(9, "Film Twin", "downloading", .5)
	stopped := entry(4, "Film.Old", "paused", .5)
	late := func(id int, status string) string {
		return history200(strings.Replace(past(id, status, `,"imported_at":"2026-12-25T12:00:00Z"`), "2026-12-20", "2026-12-25", 1))
	}
	for name, tc := range map[string]struct {
		queue   []string // of replace_download
		history []string
		want    string // "" when nothing is started
		says    string
		shared  any
	}{
		"failed before":            {[]string{queued200(old)}, []string{history200(past(9, "failed", ""))}, "", "nothing was changed: another download of this title (id 9) has failed", nil},
		"history unreadable":       {[]string{queued200(old)}, []string{"500 {}"}, "", "nothing was changed: the download history could not be read", nil},
		"imported before":          {[]string{queued200(old), queued200(old, fresh), queued200(stopped, fresh)}, []string{history200(past(9, "completed", `,"imported_at":"2026-12-20T12:00:00Z"`)), nothing}, "replaced", "the other one loses its files as well|was imported before", "unknown"},
		"fails after the start":    {[]string{queued200(old, twin), queued200(old, fresh)}, []string{nothing, late(9, "failed")}, "started_old_kept", "(id 9) has failed", nil},
		"fails at last":            {[]string{queued200(old, twin), queued200(old, fresh, twin), queued200(stopped, fresh)}, []string{nothing, nothing, nothing, late(9, "failed")}, "started_old_kept", "(id 9) has failed", nil},
		"gone after the start":     {[]string{queued200(old, twin), queued200(old, fresh)}, []string{nothing}, "started_old_kept", "(id 9) left the queue during this call", nil},
		"the new one fails":        {[]string{queued200(old), queued200(old, fresh), queued200(stopped)}, []string{nothing, nothing, nothing, late(8, "failed")}, "started_old_kept", "the new one is no longer in the queue", nil},
		"the new one just failed":  {[]string{queued200(old), queued200(old, fresh), queued200(stopped, fresh)}, []string{nothing, nothing, nothing, late(8, "failed")}, "started_old_kept", "the new one is no longer in the queue", nil},
		"the new one vanishes":     {[]string{queued200(old), queued200(old, fresh), queued200(stopped)}, []string{nothing}, "started_old_kept", "the new one is no longer in the queue", nil},
		"tried again, then unread": {[]string{queued200(old), queued200(old, fresh), queued200(stopped, fresh, unread(9, "Film Twin", "downloading", .5))}, []string{history200(past(9, "completed", `,"imported_at":"2026-12-20T12:00:00Z"`)), nothing}, "started_old_kept", "another download of this title (id 9) is unfinished", nil},
		"tried again, then runs":   {[]string{queued200(old), queued200(old, fresh), queued200(stopped, fresh, twin)}, []string{history200(past(9, "completed", `,"imported_at":"2026-12-20T12:00:00Z"`)), nothing}, "replaced", "is in the queue", "unknown"},
		"the new one is done":      {[]string{queued200(old), queued200(old, fresh), queued200(stopped)}, []string{nothing, nothing, nothing, late(8, "completed")}, "started_old_kept", "the new one is no longer in the queue", nil},
	} {
		f := alternatives(t, map[string][]string{"POST /movies/7/grab": {accepted}, "DELETE /activity/queue/4": {"204 "}})
		out, _ := f.tool("download_alternatives", `{"id":4}`)
		id := out["releases"].([]any)[0].(map[string]any)["id"]
		f.answers["GET /activity/queue"], f.answers[hist] = tc.queue, tc.history
		out, problem := f.tool("replace_download", fmt.Sprintf(`{"id":4,"choice_id":%q,"confirm":true}`, id))
		note, _ := out["note"].(string)
		for _, says := range strings.Split(tc.says, "|") {
			has(t, problem+note, says)
		}
		if also := fmt.Sprint(out["also_shared"]); (also == "[imported]") != strings.Contains(note, "was imported before") {
			t.Errorf("%s: also_shared %s beside %q", name, also, note)
		}
		if status, _ := out["status"].(string); status != tc.want || out["shared_files"] != tc.shared || f.called("POST", "/movies/7/grab") != (tc.want != "") || f.called("DELETE", "/activity/queue/4") != (tc.want == "replaced") ||
			tc.want == "" && len(f.store) != 1 {
			t.Errorf("%s: got %v %q, sent %q", name, out, problem, f.changes())
		}
	}
}

// One that runs and one that was imported before are two risks, and both are told.
func TestCancelTellsAllRisks(t *testing.T) {
	twin := entry(8, "Twin", "downloading", .5)
	f := newFake(t, map[string][]string{"GET /activity/queue": {queued200(entry(4, "Old", "downloading", .5), twin), queued200(entry(4, "Old", "paused", .5), twin)}, pause: {"204 "}, "DELETE /activity/queue/4": {"204 "},
		clients: {external}, "GET /torrents": {`404 {"message":"x"}`}, hist: {history200(past(9, "completed", `,"imported_at":"2026-12-20T12:00:00Z"`)), nothing}})
	out, problem := f.tool("cancel_download", `{"id":4,"confirm":true}`)
	note, _ := out["note"].(string)
	has(t, note, "Another download of this title is in the queue. It could not be checked")
	has(t, note, "Another download of this title was imported before.")
	if out["shared_files"] != "unknown" || fmt.Sprint(out["also_shared"]) != "[imported]" {
		t.Errorf("got %v %q", out, problem)
	}
}

// Streamline gives one queue for two seconds. One from before the call can still show another
// download that was cancelled or resumed a moment ago.
func TestCancelBesideOneOfAMomentAgo(t *testing.T) {
	old := entry(4, "Old", "downloading", .5)
	for name, then := range map[string]string{"cancelled": queued200(old), "resumed": queued200(old, entry(8, "Twin", "downloading", .5))} {
		f := newFake(t, map[string][]string{"GET /activity/queue": {strings.Replace(queued200(old, entry(8, "Twin", "paused", .5)), soon, "2026-12-25T11:59:59Z", 1), then, strings.Replace(then, "downloading", "paused", 1)},
			pause: {"204 "}, "DELETE /activity/queue/4": {"204 "}, clients: {external}, "GET /torrents": {`404 {"message":"x"}`}})
		if out, problem := f.tool("cancel_download", `{"id":4,"confirm":true}`); problem != "" || (out["shared_files"] == nil) != (name == "cancelled") {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
	}
}

// changes lists what was done to download 4.
func (f *fakeHost) changes() string {
	var steps []string
	for _, c := range f.calls {
		if step, ok := strings.CutPrefix(c.path, "/activity/queue/4"); ok {
			if step == "" {
				step = c.method
			}
			steps = append(steps, strings.TrimPrefix(step, "/"))
		}
	}
	return strings.Join(steps, " ")
}

func found(title, more string) string {
	return fmt.Sprintf(`{"title":%q,"download_url":%q,"size":5,"seeders":3%s}`, title, sealed, more)
}

func alternatives(t *testing.T, change map[string][]string) *fakeHost {
	answers := map[string][]string{
		"GET /activity/queue": {queued200(entry(4, "Film.Old", "downloading", .5))},
		"GET /torrents":       {`404 {"message":"x"}`}, client: {"200 {}"}, clients: {external}, pause: {"204 "}, "POST /activity/queue/4/resume": {"204 "}, hist: {nothing}, blocked: {nothing},
		"GET /movies/7":         {`200 {"id":7}`},
		"POST /movies/7/search": {"200 [" + found("Film New", "") + "]"},
	}
	for k, v := range change {
		answers[k] = v
	}
	return newFake(t, answers)
}

func TestAlternatives(t *testing.T) {
	f := alternatives(t, map[string][]string{
		"GET /activity/queue": {queued200(entry(4, "Film.Old", "downloading", .5), entry(5, "Film Twin", "paused", .5))},
		hist: {`200 {"items":[
			{"id":1,"title":"Film Failed","status":"failed","updated_at":"2026-12-20T00:00:00Z","movie":{"id":7}},
			{"id":2,"title":"Film Done","status":"completed","updated_at":"2026-12-20T00:00:00Z","movie":{"id":7}},
			{"id":3,"title":"Film Foreign","status":"failed","updated_at":"2026-12-20T00:00:00Z","movie":{"id":8}},
			{"id":6,"title":"Film Long Ago","status":"failed","updated_at":"2026-11-01T00:00:00Z","movie":{"id":7}}],"next_cursor":"never read","total":900}`},
		"GET /movies/7": {`200 {"id":7,"title":"Film","original_title":"Film","year":2021}`},
		blocked:         {`200 {"items":[{"id":9,"title":"Film Blocked","status":"failed","movie":{"id":7}}],"total":1}`},
		"POST /movies/7/search": {"200 [" + strings.Join([]string{
			found("film old", ""), found("Film Twin", ""), found("Film-Failed", ""), found("Film Blocked", ""),
			found("Film Marked", `,"blocked_at":"2020-01-01T00:00:00Z"`), found("Film Trailer", ""), found("Film.Teaser.1080p", ""),
			found("Film 1984 1080p", ""), found("Film Dead", `,"no_seeders":true`), found("Film Low", `,"rejected":true`),
			found("Film Done", ""), found("Film Foreign", ""), found("Film Long Ago", ""),
		}, ",") + "]"},
	})
	out, problem := f.tool("download_alternatives", `{"id":4}`)
	if problem != "" {
		t.Fatal(problem)
	}
	var got []string
	for _, r := range out["releases"].([]any) {
		got = append(got, r.(map[string]any)["title"].(string))
	}
	if !slices.Equal(got, []string{"Film Done", "Film Foreign", "Film Long Ago"}) || out["replaceable"] != true || len(f.store) != 3 {
		t.Errorf("offered %v of %v", got, out)
	}
	reasons := map[string]any{}
	for _, e := range out["excluded"].([]any) {
		reasons[e.(map[string]any)["title"].(string)] = e.(map[string]any)["reason"]
	}
	for title, want := range map[string]string{
		"film old": "the current release", "Film Twin": "already in the queue", "Film-Failed": "failed in the last 30 days",
		"Film Blocked": "blocklisted", "Film Marked": "blocklisted", "Film Trailer": "a trailer or sample",
		"Film.Teaser.1080p": "a trailer or sample", "Film 1984 1080p": "names another year", "Film Dead": "no seeders", "Film Low": "refused by the quality profile",
	} {
		if reasons[title] != want {
			t.Errorf("%s: excluded as %v, want %s", title, reasons[title], want)
		}
	}
	note, _ := out["note"].(string)
	has(t, note, "does not say which files")
	named := alternatives(t, map[string][]string{"GET /torrents": {`200 {"items":[{"hash":"h4","name":"n"}]}`}})
	if out, problem := named.tool("download_alternatives", `{"id":4}`); problem != "" || out["note"] != nil {
		t.Errorf("a known name needs no warning: %v %q", out, problem)
	}
	if out["excluded_count"] != 10.0 {
		t.Errorf("count %v", out["excluded_count"])
	}
	for _, c := range f.calls {
		if c.method == "DELETE" || strings.HasSuffix(c.path, "/grab") {
			t.Errorf("%s %s", c.method, c.path)
		}
	}
	for _, broken := range []string{hist, blocked, "POST /movies/7/search", "GET /movies/7"} {
		for _, answer := range []string{"500 {}", "200 {}", ""} {
			if out, problem := alternatives(t, map[string][]string{broken: {answer}}).tool("download_alternatives", `{"id":4}`); problem == "" {
				t.Errorf("%s -> %q: got %v", broken, answer, out)
			}
		}
	}
}

func TestSeriesNamedTrailer(t *testing.T) {
	if !notTheFilm.MatchString("Trailer Park Boys") || notTheFilm.MatchString("Example.S01") {
		t.Error("the word is matched wrongly")
	}
}

// Streamline 4.2.0 offers a film's namesake of another year without a word.
func TestOtherYear(t *testing.T) {
	runner := work{Name: "Blade Runner 2049", Original: "Blade Runner 2049", Year: 2017}
	dune, shows := work{Name: "Dune", Year: 2021}, work{Name: "Shogun", Year: 2024}
	for _, tc := range []struct {
		work    work
		release string
		series  bool
		want    bool
	}{
		{dune, "Dune 1984 1080p", false, true}, {dune, "Dune (1984) 1080p", false, true}, {dune, "Dune.2021.1080p", false, false},
		{dune, "Dune 2020 1080p", false, false}, {dune, "Dune 2019 1080p", false, true}, {dune, "Dune 1080p", false, false},
		{dune, "1984 1080p", false, false}, {work{Name: "Dune"}, "Dune 1984", false, false},
		{runner, "Blade Runner 2049 1080p", false, false}, {runner, "Blade Runner 2049 2017 1080p", false, false}, {runner, "Blade Runner 1982 1080p", false, true},
		{work{Name: "Zwei", Original: "Zwei 1999", Year: 2021}, "Zwei 1999", false, false},
		{shows, "Shogun 1980 S01E02 1080p", true, true}, {shows, "Shogun.2024.S01E02.1080p", true, false}, {shows, "Shogun 1980 1x02", true, true},
		{shows, "Shogun S01E02 1969 1080p", true, false}, {shows, "Shogun 1980 04 12 1080p", true, false},
	} {
		if got := tc.work.otherYear(tc.release, tc.series); got != tc.want {
			t.Errorf("%q for %v: %t", tc.release, tc.work, got)
		}
	}
}

// untold is a queue without can_replace, as a new Streamline has it for no and an old one always.
func untold(items ...string) string {
	return strings.ReplaceAll(queued200(items...), `"can_replace":true,`, "")
}

const asked = "GET /activity/blocklist?page=1&limit=1"

// Streamline 4.2.0 tells neither can_replace nor which releases are blocked.
func TestReplaceOnOldStreamline(t *testing.T) {
	old, fresh := entry(4, "Film.Old", "downloading", .5), entry(8, "Film New", "downloading", 0)
	start := untold(old)
	f := alternatives(t, map[string][]string{
		"GET /activity/queue":      {start, start, start, untold(old, fresh), untold(entry(4, "Film.Old", "paused", .5), fresh)},
		"POST /movies/7/grab":      {accepted},
		"DELETE /activity/queue/4": {"204 "}, asked: {shell}, blocked: {shell},
		client: {"200 "}, // newer versions answer with a JSON object
	})
	out, problem := f.tool("download_alternatives", `{"id":4}`)
	if note, _ := out["blocklist_note"].(string); problem != "" || !strings.Contains(note, "does not tell which releases are blocked") {
		t.Fatalf("got %v %q", out, problem)
	}
	id := out["releases"].([]any)[0].(map[string]any)["id"]
	if out, problem = f.tool("replace_download", fmt.Sprintf(`{"id":4,"choice_id":%q,"confirm":true}`, id)); problem != "" || out["status"] != "replaced" || out["download_id"] != 8.0 {
		t.Errorf("got %v %q", out, problem)
	}
	if out, _ := alternatives(t, nil).tool("download_alternatives", `{"id":4}`); out["blocklist_note"] != nil {
		t.Errorf("noted although the blocklist was read: %v", out)
	}
	// The page in place of a later part of the list is no sign of an old version.
	f = alternatives(t, map[string][]string{blocked: {`200 {"items":[{"id":9,"title":"x"}],"total":101}`}, "GET /activity/blocklist?page=2&limit=100": {shell}})
	_, problem = f.tool("download_alternatives", `{"id":4}`)
	has(t, problem, "could not read the blocklist")
}

// An unknown request is answered with 200 and a page. That is never a change that was made, and in answer to a change
// that every version knows also no proof that nothing was done: something in between can send such a page.
func TestUnknownRequestIsNoSuccess(t *testing.T) {
	f := newFake(t, map[string][]string{pause: {shell}, "GET /activity/queue": {queued200(entry(4, "Film.Old", "downloading", .5))}})
	_, problem := f.tool("control_download", `{"id":4,"action":"pause"}`)
	has(t, problem, "it is not known whether the download was paused")
	// The queue and the history decide.
	halted, start := queued200(entry(4, "Film.Old", "paused", .5)), queued200(entry(4, "Film.Old", "downloading", .5))
	for want, tc := range map[string]map[string][]string{
		"cancelled":          {pause: {shell}, "DELETE /activity/queue/4": {shell}, "GET /activity/queue": {start, halted, queued200()}},
		"still in the queue": {pause: {"204 "}, "DELETE /activity/queue/4": {shell}, "GET /activity/queue": {start, halted}},
		"could not show that it read the torrent after the stop": {pause: {shell}},
	} {
		f = alternatives(t, tc)
		out, problem := f.tool("cancel_download", `{"id":4,"confirm":true}`)
		if problem == "" {
			problem = fmt.Sprint(out["status"])
		}
		has(t, problem, want)
	}
	f = newFake(t, map[string][]string{"POST /movies": {shell}, "GET /movies?page=1&limit=100": {`200 {"items":[{"id":7,"tmdb_id":50,"monitored":true}],"total":1}`}})
	_, problem = f.tool("add_movie_to_library", `{"tmdb_id":50,"confirm":true}`)
	has(t, problem, "the movie is in the library with library ID 7 and IS monitored")
	// Where something is only read, the page means an old Streamline, or a wrong address of it.
	f = newFake(t, map[string][]string{"GET /activity/queue": {shell}})
	_, problem = f.tool("download_queue", `{}`)
	has(t, problem, "could not read the download queue: this version of Streamline cannot do this, a newer one is needed")
	f = newFake(t, map[string][]string{"GET /auth/me": {shell}})
	if status, out := f.post(`{"jsonrpc":"2.0","id":1,"method":"ping"}`, nil); status != 502 || !strings.Contains(fmt.Sprint(out), "a newer one is needed") {
		t.Errorf("got %d %v", status, out)
	}
}

func TestReplaceTargets(t *testing.T) {
	episodeEntry := func(scope string) string {
		return strings.Replace(entry(4, "Show Old", "downloading", .5), `"movie":{"id":7,"title":"Film"}`,
			`"movie":{"id":0},"episode":{"show_title":"Show","series_id":3,"season":1,"episode":2,"scope":"`+scope+`"}`, 1)
	}
	series := `200 {"id":3,"tvdb_id":60,"seasons":[{"number":1,"episodes":[{"id":12,"number":2,"has_file":%s}]}]}`
	series = strings.Replace(series, `"tvdb_id":60`, `"tvdb_id":60,"title":"Show","year":2024`, 1)
	list := `200 {"items":[` + found("Show New", "") + "," + found("Show 1980 S01E02", "") + `]}`
	for name, tc := range map[string]struct {
		change map[string][]string
		search string
		note   string // offered without ids
		want   string // refused
	}{
		"movie with a file": {map[string][]string{"GET /movies/7": {`200 {"id":7,"media_files":[{"id":1}]}`}}, "/movies/7/search", "already has a file", ""},
		"episode":           {map[string][]string{"GET /activity/queue": {queued200(episodeEntry("episode"))}, "GET /series/3": {fmt.Sprintf(series, "false")}}, "/series/3/episodes/12/search", "", ""},
		"episode with file": {map[string][]string{"GET /activity/queue": {queued200(episodeEntry("episode"))}, "GET /series/3": {fmt.Sprintf(series, "true")}}, "/series/3/episodes/12/search", "already has a file", ""},
		"file not told":     {map[string][]string{"GET /activity/queue": {queued200(episodeEntry("episode"))}, "GET /series/3": {fmt.Sprintf(series, "null")}}, "", "", "could not read the series"},
		"season":            {map[string][]string{"GET /activity/queue": {queued200(episodeEntry("season"))}, "GET /series/3": {fmt.Sprintf(series, "false")}}, "/series/3/seasons/1/search", "season pack", ""},
		"whole series":      {map[string][]string{"GET /activity/queue": {queued200(episodeEntry("series"))}}, "", "", "NOT_REPLACEABLE"},
		"scope not told":    {map[string][]string{"GET /activity/queue": {queued200(episodeEntry(""))}}, "", "", "NOT_REPLACEABLE: Streamline does not say whether"},
		"not replaceable":   {map[string][]string{"GET /activity/queue": {untold(entry(4, "a", "downloading", 0))}, asked: {nothing}}, "", "", "NOT_REPLACEABLE: Streamline does not let"},
		"no torrent":        {map[string][]string{"GET /activity/queue": {queued200(strings.Replace(entry(4, "a", "downloading", 0), `"h4"`, `""`, 1))}}, "", "", "NOT_REPLACEABLE: Streamline names no torrent"},
		"uploaded":          {map[string][]string{"GET /activity/queue": {untold(strings.Replace(entry(4, "a", "downloading", 0), `"id":4`, `"id":4,"uploaded":true`, 1))}}, "", "", "NOT_REPLACEABLE: its files were uploaded"},
		"4.2.0, movie":      {map[string][]string{"GET /activity/queue": {untold(entry(4, "Film.Old", "downloading", 0))}, asked: {shell}, blocked: {shell}}, "/movies/7/search", "", ""},
		"4.2.0, episode":    {map[string][]string{"GET /activity/queue": {untold(episodeEntry("episode"))}, "GET /series/3": {fmt.Sprintf(series, "false")}, asked: {shell}, blocked: {shell}}, "/series/3/episodes/12/search", "", ""},
		"4.2.0, season":     {map[string][]string{"GET /activity/queue": {untold(episodeEntry("season"))}, "GET /series/3": {fmt.Sprintf(series, "false")}, asked: {shell}, blocked: {shell}}, "/series/3/seasons/1/search", "season pack", ""},
		"4.2.0, series":     {map[string][]string{"GET /activity/queue": {untold(episodeEntry("series"))}, asked: {shell}}, "", "", "NOT_REPLACEABLE: only the download"},
		"4.2.0, an album":   {map[string][]string{"GET /activity/queue": {untold(strings.Replace(entry(4, "a", "downloading", 0), `"id":7`, `"id":0`, 1))}, asked: {shell}, hist: {nothing}}, "", "", "neither in the queue nor in the history"},
		"no answer":         {map[string][]string{"GET /activity/queue": {untold(entry(4, "a", "downloading", 0))}, asked: {""}}, "", "", "could not be found out"},
		"404":               {map[string][]string{"GET /activity/queue": {untold(entry(4, "a", "downloading", 0))}, asked: {`404 {"message":"x"}`}}, "", "", "could not be found out"},
		"a proxy's page":    {map[string][]string{"GET /activity/queue": {untold(entry(4, "a", "downloading", 0))}, asked: {"200 <!doctype html><title>Sign in</title>"}}, "", "", "could not be found out"},
		"no list in it":     {map[string][]string{"GET /activity/queue": {untold(entry(4, "a", "downloading", 0))}, asked: {"200 {}"}}, "", "", "could not be found out"},
		"held":              {map[string][]string{"GET /activity/queue": {queued200(entry(4, "a", "held", 1))}}, "", "", "NOT_REPLACEABLE"},
	} {
		if tc.search != "" && !strings.HasPrefix(tc.search, "/movies") {
			tc.change["POST "+tc.search] = []string{list}
		}
		f := alternatives(t, tc.change)
		out, problem := f.tool("download_alternatives", `{"id":4}`)
		has(t, problem, tc.want)
		if tc.want != "" {
			if out != nil {
				t.Errorf("%s: got %v", name, out)
			}
			continue
		}
		if problem != "" || !f.called("POST", tc.search) || (out["replaceable"] == true) != (tc.note == "") {
			t.Fatalf("%s: got %v %q", name, out, problem)
		}
		if series := !strings.HasPrefix(tc.search, "/movies"); (out["excluded_count"] == 1.0) != series || len(out["releases"].([]any)) != 1 {
			t.Errorf("%s: a show of another year is offered: %v", name, out)
		}
		note, _ := out["note"].(string)
		has(t, note, tc.note)
		if (tc.note == "") != strings.Contains(note, "does not say which files") {
			t.Errorf("%s: note %q", name, note)
		}
		if id := out["releases"].([]any)[0].(map[string]any)["id"]; (id == nil) != (tc.note != "") || (len(f.store) == 0) != (tc.note != "") {
			t.Errorf("%s: id %v, %d stored", name, id, len(f.store))
		}
		if tc.note != "" {
			_, problem := f.tool("replace_download", `{"id":4,"choice_id":"x","confirm":true}`)
			has(t, problem, "NOT_REPLACEABLE: ")
		}
	}
}

func TestReplace(t *testing.T) {
	old, fresh := entry(4, "Film.Old", "downloading", .5), entry(8, "Film New", "downloading", 0)
	stopped := entry(4, "Film.Old", "paused", .5)
	third, blind := entry(9, "Film Third", "downloading", .5), unread(9, "Film Third", "downloading", .5)
	start, both, halt, only := queued200(old), queued200(old, fresh), queued200(stopped, fresh), queued200(fresh)
	for name, tc := range map[string]struct {
		queue             []string // after the first two reads of download_alternatives
		grab              string
		torrents, cancel  string
		want, note, error string
		sent              bool // the old one's cancellation
	}{
		"replaced":               {[]string{start, both, halt}, accepted, `404 {"message":"x"}`, "204 ", "replaced", "could not be checked", "", true},
		"other name missing":     {[]string{start, both, halt}, accepted, `200 {"items":[{"hash":"h4","name":"n"},{"hash":"h8","name":""}]}`, "204 ", "replaced", "could not be checked", "", true},
		"another one's name":     {[]string{start, queued200(old, fresh, third)}, accepted, `200 {"items":[{"hash":"h4","name":"n"},{"hash":"h8","name":"m"},{"hash":"h9","name":"N"}]}`, "", "started_old_kept", "same name", "", false},
		"replaced twice":         {[]string{start, both, halt, only}, accepted, `404 {"message":"x"}`, gone404, "started_old_gone", "replaced twice", "", true},
		"twice, a moment later":  {[]string{start, both, halt, only}, accepted, `404 {"message":"x"}`, `404 {"message":"delete download record: ent: download_record not found"}`, "started_old_gone", "replaced twice", "", true},
		"gone when stopped":      {[]string{start, both, only}, accepted, `404 {"message":"x"}`, "", "started_old_gone", "title was deleted from the library. In that case its torrent may still be", "", false},
		"grab refused":           {[]string{start}, `422 {"code":"grab_rejected","message":"this search result has expired; search again to grab it"}`, "", "", "", "", "old download was left as it was", false},
		"grab refused by others": {[]string{start}, `422 {"code":"grab_rejected","message":"x"}`, "", "", "unconfirmed", "not known whether the chosen release was started", "", false},
		"a page for the grab":    {[]string{start}, shell, "", "", "unconfirmed", "not known whether the chosen release was started", "", false},
		"grab 403":               {[]string{start}, `403 {"message":"member role required"}`, "", "", "", "", "old download was left as it was", false},
		"grab lost":              {[]string{start}, "", "", "", "unconfirmed", "not known whether", "", false},
		"grab 500":               {[]string{start}, "500 {}", "", "", "unconfirmed", "not known whether", "", false},
		"grab redirected":        {[]string{start}, "302 ", "", "", "unconfirmed", "not known whether", "", false},
		"grab 403 of others":     {[]string{start}, "403 <html>", "", "", "unconfirmed", "not known whether", "", false},
		"grab a page":            {[]string{start}, "200 <html>", "", "", "unconfirmed", "not known whether", "", false},
		"grab other JSON":        {[]string{start}, `200 {"ok":true}`, "", "", "unconfirmed", "not known whether", "", false},
		"new one not seen":       {[]string{start, start}, accepted, "", "", "started_old_kept", "could not be found", "", false},
		"queue blind":            {[]string{start, "500 {}"}, accepted, "", "", "started_old_kept", "could not be found", "", false},
		"new one in error":       {[]string{start, queued200(old, entry(8, "Film New", "error", 0))}, accepted, "", "", "started_old_kept", "reports an error", "", false},
		"old one finished":       {[]string{start, queued200(entry(4, "Film.Old", "importing", 1), fresh)}, accepted, "", "", "started_old_kept", "being imported", "", false},
		"old one gone":           {[]string{start, only}, accepted, "", "", "started_old_gone", "left the queue in the meantime", "", false},
		"same name on disk":      {[]string{start, both}, accepted, `200 {"items":[{"hash":"H4","name":"n"},{"hash":"h8","name":"n"}]}`, "", "started_old_kept", "same name", "", false},
		"same name at last":      {[]string{start, both, halt}, accepted, `404 {"message":"x"}|200 {"items":[{"hash":"h4","name":"n"},{"hash":"h8","name":"n"}]}`, "", "started_old_kept", "same name", "", false},
		"other name on disk":     {[]string{start, both, halt}, accepted, `200 {"items":[{"hash":"h4","name":"n"},{"hash":"h8","name":"m"}]}`, "204 ", "replaced", "does not say whether that happened", "", true},
		"new one done unseen":    {[]string{start, both, queued200(stopped, unread(8, "Film New", "downloading", 0))}, accepted, `404 {"message":"x"}`, "204 ", "replaced", "could not be checked", "", true},
		"new one done":           {[]string{start, both, queued200(stopped, entry(8, "Film New", "downloading", 1))}, accepted, `404 {"message":"x"}`, "", "started_old_kept", "the new one has finished already", "", false},
		"new one importing":      {[]string{start, queued200(old, entry(8, "Film New", "importing", 1))}, accepted, `404 {"message":"x"}`, "", "started_old_kept", "the new one has finished already", "", false},
		"new one done, apart":    {[]string{start, both, queued200(stopped, entry(8, "Film New", "downloading", 1))}, accepted, `200 {"items":[{"hash":"h4","name":"n"},{"hash":"h8","name":"m"}]}`, "204 ", "replaced", "does not say whether", "", true},
		"a third, running":       {[]string{queued200(old, third), queued200(old, fresh, third), queued200(stopped, fresh, third)}, accepted, `404 {"message":"x"}`, "204 ", "replaced", "could not be checked", "", true},
		"a third, unread then":   {[]string{queued200(old, third), queued200(old, fresh, blind)}, accepted, `404 {"message":"x"}`, "", "started_old_kept", "another download of this title (id 9) is unfinished", "", false},
		"a third, unread last":   {[]string{queued200(old, third), queued200(old, fresh, third), queued200(stopped, fresh, blind)}, accepted, `404 {"message":"x"}`, "", "started_old_kept", "another download of this title (id 9) is unfinished", "", false},
		"a third, unread":        {[]string{queued200(old, blind)}, accepted, `404 {"message":"x"}`, "", "", "", "nothing was changed: Streamline does not show for certain that another download of this title (id 9)", false},
		"names not readable":     {[]string{start, both}, accepted, "500 {}", "", "started_old_kept", "could not be read", "", false},
		"cancel refused":         {[]string{start, both, halt}, accepted, `404 {"message":"x"}`, held409, "started_old_kept", "held for an import", "", true},
		"cancel 403":             {[]string{start, both, halt}, accepted, `404 {"message":"x"}`, `403 {"message":"admin role required"}`, "started_old_kept", "admin role required", "", true},
		"cancel, new words":      {[]string{start, both, halt, only}, accepted, `404 {"message":"x"}`, `403 {"message":"policy denied"}`, "replaced", "could not be checked", "", true},
		"grab, new words":        {[]string{start}, `403 {"message":"policy denied"}`, "", "", "unconfirmed", "not known whether", "", false},
		"cancel redirected":      {[]string{start, both, halt, only}, accepted, `404 {"message":"x"}`, "302 ", "replaced", "could not be checked", "", true},
		"torrents 404 other":     {[]string{start, both}, accepted, "404 <html>", "", "started_old_kept", "could not be read", "", false},
		"cancel lost, done":      {[]string{start, both, halt, only}, accepted, `404 {"message":"x"}`, "", "replaced", "could not be checked", "", true},
		"cancel lost, blind":     {[]string{start, both, halt, "500 {}"}, accepted, `404 {"message":"x"}`, "", "started_old_unknown", "not known whether", "", true},
		"cancel lost, there":     {[]string{start, both, halt, halt}, accepted, `404 {"message":"x"}`, "", "started_old_unknown", "still in the queue", "", true},
		"finished unseen":        {[]string{start, both, queued200(entry(4, "Film.Old", "downloading", 1), fresh)}, accepted, `404 {"message":"x"}`, "", "started_old_kept", "it has finished", "", false},
		"stop unconfirmed":       {[]string{start, both}, accepted, `404 {"message":"x"}`, "", "started_old_kept", "could not show that it read", "", false},
		"cancel 500, there":      {[]string{start, both, halt, halt}, accepted, `404 {"message":"x"}`, "500 {}", "started_old_unknown", "may be deleted already", "", true},
	} {
		f := alternatives(t, map[string][]string{
			"GET /activity/queue":      append([]string{start, start}, tc.queue...),
			"POST /movies/7/grab":      {tc.grab},
			"GET /torrents":            append([]string{`404 {"message":"x"}`}, strings.Split(tc.torrents, "|")...),
			"DELETE /activity/queue/4": {tc.cancel},
		})
		out, _ := f.tool("download_alternatives", `{"id":4}`)
		id := out["releases"].([]any)[0].(map[string]any)["id"]
		args := fmt.Sprintf(`{"id":4,"choice_id":%q,"confirm":true}`, id)
		out, problem := f.tool("replace_download", args)
		has(t, problem, tc.error)
		note, _ := out["note"].(string)
		has(t, note, tc.note)
		if tc.error == "" && (problem != "" || out["status"] != tc.want || (tc.note == "") != (note == "")) {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
		if tc.want == "replaced" && out["download_id"] != 8.0 {
			t.Errorf("%s: got %v", name, out)
		}
		if f.called("DELETE", "/activity/queue/4") != tc.sent {
			t.Errorf("%s: cancel sent is %t", name, !tc.sent)
		}
		for i, c := range f.calls {
			if (c.method == "DELETE" || strings.HasSuffix(c.path, "/pause")) && !slices.ContainsFunc(f.calls[:i], func(c call) bool { return c.path == "/movies/7/grab" }) {
				t.Errorf("%s: cancelled before the start", name)
			}
		}
	}
}

func TestReplaceAsksFirst(t *testing.T) {
	const silent = "did not reach the download client"
	for _, tc := range [][3]string{
		{client, `403 {"message":"admin role required"}`, "admin role required"}, {client, `422 {"message":"x"}`, silent}, {client, "200 <html>", silent}, {client, "", silent},
		// Without the kind of the client nothing could prove later that the old one is unfinished.
		{clients, "500 {}", "nothing was changed: Streamline failed to handle"}, {clients, "200 []", "does not list its download client"},
	} {
		f := alternatives(t, map[string][]string{tc[0]: {tc[1]}})
		out, _ := f.tool("download_alternatives", `{"id":4}`)
		id := out["releases"].([]any)[0].(map[string]any)["id"]
		_, problem := f.tool("replace_download", fmt.Sprintf(`{"id":4,"choice_id":%q,"confirm":true}`, id))
		has(t, problem, tc[2])
		if len(f.store) != 1 || f.called("POST", "/movies/7/grab") || f.changes() != "" {
			t.Errorf("%s: something was done", tc[1])
		}
	}
}

// The old download could not be removed beside a finished one, so nothing is started.
func TestReplaceBesideAFinishedOne(t *testing.T) {
	f := alternatives(t, nil)
	out, _ := f.tool("download_alternatives", `{"id":4}`)
	id := out["releases"].([]any)[0].(map[string]any)["id"]
	f.answers["GET /activity/queue"] = []string{queued200(entry(4, "Film.Old", "downloading", .5), entry(5, "Film Twin", "held", 1))}
	_, problem := f.tool("replace_download", fmt.Sprintf(`{"id":4,"choice_id":%q,"confirm":true}`, id))
	if !strings.HasPrefix(problem, "NOT_REPLACEABLE: another download of this title has finished") || len(f.store) != 1 || f.called("POST", "/movies/7/grab") || f.changes() != "" {
		t.Errorf("got %q", problem)
	}
}

func TestReplaceChoice(t *testing.T) {
	setup := func() (*fakeHost, string) {
		f := alternatives(t, map[string][]string{
			"GET /activity/queue": {queued200(entry(4, "Film.Old", "downloading", .5), entry(5, "Film Twin", "downloading", .5))},
		})
		out, _ := f.tool("download_alternatives", `{"id":4}`)
		return f, out["releases"].([]any)[0].(map[string]any)["id"].(string)
	}
	f, id := setup()
	for name, try := range map[string][2]string{
		"another download": {"replace_download", `{"id":5,"choice_id":"` + id + `","confirm":true}`},
		"no confirmation":  {"replace_download", `{"id":4,"choice_id":"` + id + `","confirm":false}`},
		"plain start":      {"start_movie_download", `{"choice_id":"` + id + `","confirm":true}`},
	} {
		if out, problem := f.tool(try[0], try[1]); problem == "" {
			t.Errorf("%s: got %v", name, out)
		}
	}
	if len(f.store) != 1 {
		t.Error("a refused use spent the choice")
	}
	f.allowed[5] = false
	_, problem := f.tool("replace_download", `{"id":4,"choice_id":"`+id+`","confirm":true}`)
	has(t, problem, "WRITES_OFF")
	if len(f.store) != 1 || f.called("POST", "/movies/7/grab") {
		t.Error("used while writing was off")
	}
	f.allowed[5] = true
	f.answers["GET /activity/queue"] = []string{queued200(strings.Replace(entry(4, "Film.Old", "downloading", .5), `"movie":{"id":7`, `"movie":{"id":8`, 1))}
	f.answers["GET /movies/8"] = []string{`200 {"id":8}`}
	_, problem = f.tool("replace_download", `{"id":4,"choice_id":"`+id+`","confirm":true}`)
	has(t, problem, "title has changed")
}
