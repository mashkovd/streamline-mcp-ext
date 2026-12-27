package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// standIn behaves as Streamline does with one torrent of an external client: it gives one queue
// for two seconds, and what it cannot read it repeats without a word (refreshQueue in its
// internal/download/manager.go). Time goes by as the requests take it.
type standIn struct {
	f *fakeHost

	status   string // in the client: downloading, paused, error; "" when the torrent is gone
	progress float64
	sticky   string // the status that a stop and a start do not change
	blind    bool   // the client's torrents cannot be read
	down     bool   // the client answers nothing
	polled   bool   // somebody else reads the queue all the time
	other    string // another download in the queue

	removed  bool // the record is gone
	deleted  []string
	shown    string  // the last queue: status and progress
	at       float64 // of the last queue
	taken    time.Time
	on       map[string]func() // runs after a request, by its last word
	takes    map[string]time.Duration
	commands []string
}

func newStandIn(t *testing.T, status string) *standIn {
	s := &standIn{status: status, progress: .5, on: map[string]func(){}, takes: map[string]time.Duration{}}
	s.f = newFake(t, map[string][]string{hist: {nothing}, clients: {external}, "GET /torrents": {`404 {"message":"no builtin download client configured"}`}})
	s.f.clock = s.f.clock.Add(time.Hour)
	s.f.live, s.f.pass = s.answer, s.wait
	s.look() // Streamline has seen it before
	return s
}

func (s *standIn) wait(d time.Duration) {
	for ; d > 0; d -= 100 * time.Millisecond {
		s.f.clock = s.f.clock.Add(min(d, 100*time.Millisecond))
		if s.polled {
			s.look()
		}
	}
}

func (s *standIn) look() {
	if s.f.clock.Sub(s.taken) < 2*time.Second {
		return
	}
	s.taken = s.f.clock
	switch {
	case s.blind || s.down: // the last one again
	case s.status == "":
		s.shown, s.at = "downloading", 0
	default:
		s.shown, s.at = s.status, s.progress
	}
}

func (s *standIn) order(status string) string {
	if s.down {
		return `500 {"message":"internal error"}`
	}
	if s.status != "" {
		s.status = status
	}
	if s.sticky != "" {
		s.status = s.sticky
	}
	return "204 "
}

func (s *standIn) answer(method, path string) (string, bool) {
	word := path[strings.LastIndexByte(path, '/')+1:]
	if method == "DELETE" {
		word = "remove"
	}
	answer, known := "", true
	defer func() { s.wait(max(s.takes[word], 10*time.Millisecond)) }()
	switch word {
	case "queue":
		s.look()
		var items []string
		if !s.removed {
			items = append(items, entry(4, "Old", s.shown, s.at))
		}
		if s.other != "" {
			items = append(items, s.other)
		}
		answer = fmt.Sprintf(`200 {"items":[%s],"refreshed_at":%q}`, strings.Join(items, ","), s.taken.Format(time.RFC3339Nano))
	case "pause":
		answer = s.order("paused")
	case "resume":
		answer = s.order("downloading")
	case "remove":
		if !s.down && s.status != "" {
			s.deleted = append(s.deleted, fmt.Sprint(s.progress))
			s.status = ""
		}
		s.removed, answer = true, "204 "
	default:
		known = false
	}
	if slices.Contains([]string{"pause", "resume", "remove"}, word) {
		s.commands = append(s.commands, word)
	}
	if f := s.on[word]; f != nil {
		f()
	}
	return answer, known
}

func (s *standIn) finish() { s.status, s.progress = "downloading", 1 }

// A repeated status is no proof that the torrent was read, so nothing is removed by it.
func TestCancelNeedsProof(t *testing.T) {
	const noProof, inError = "could not show that it read the torrent after the stop", "It was not started again, so it may be paused now"
	for name, tc := range map[string]struct {
		status  string
		set     func(s *standIn)
		want    string // "" for cancelled
		steps   string
		removal string
		after   string // the status in the client at the end
	}{
		"running":           {"downloading", nil, "", "pause remove", "not_confirmed", ""},
		"paused":            {"paused", nil, "", "resume pause remove", "not_confirmed", ""},
		"polled by others":  {"downloading", func(s *standIn) { s.polled = true }, "", "pause remove", "not_confirmed", ""},
		"polled and paused": {"paused", func(s *standIn) { s.polled = true }, "", "resume pause remove", "not_confirmed", ""},
		// A client that has lost sight of the files checks them when it is started, and a finished
		// torrent is unfinished for that long.
		"an error that a start turns into a check": {"error", func(s *standIn) {
			s.sticky, s.progress = "error", 0
			s.look()
			s.on["resume"] = func() { s.sticky, s.status, s.progress = "", "downloading", .3 }
		}, inError, "pause", "", "error"},
		"paused, and a start turns into a check": {"paused", func(s *standIn) { s.on["resume"] = func() { s.progress = .3 } }, "checking its files again", "resume pause", "", "paused"},
		"in an error, and has finished":          {"error", func(s *standIn) { s.sticky = "error"; s.on["pause"] = func() { s.progress = 1 } }, inError, "pause", "", "error"},
		"loses its files when stopped":           {"downloading", func(s *standIn) { s.on["pause"] = func() { s.sticky, s.status, s.progress = "error", "error", 0 } }, inError, "pause", "", "error"},
		"an error that a stop ends":              {"error", nil, "", "pause remove", "not_confirmed", ""},
		"an error that moves": {"error", func(s *standIn) { s.sticky = "error"; s.on["pause"] = func() { s.progress = .6 } }, "", "pause remove",
			"not_confirmed", ""},
		"an error that stays":           {"error", func(s *standIn) { s.sticky = "error" }, inError, "pause", "", "error"},
		"an error whose progress falls": {"error", func(s *standIn) { s.sticky = "error"; s.on["pause"] = func() { s.progress = 0 } }, inError, "pause", "", "error"},

		"stale paused, finished": {"paused", func(s *standIn) { s.finish(); s.blind = true }, noProof, "resume pause", "", "paused"},
		"stale error, finished":  {"error", func(s *standIn) { s.finish(); s.blind = true }, inError, "pause", "", "paused"},
		"stale running":          {"downloading", func(s *standIn) { s.finish(); s.blind = true }, noProof, "pause resume", "", "downloading"},
		"blind after the stop":   {"downloading", func(s *standIn) { s.on["pause"] = func() { s.blind = true } }, noProof, "pause resume", "", "downloading"},
		"blind after the start":  {"paused", func(s *standIn) { s.on["resume"] = func() { s.blind = true } }, noProof, "resume pause", "", "paused"},
		"blind after the second stop": {"paused", func(s *standIn) { s.on["pause"] = func() { s.blind = true } }, noProof, "resume pause", "",
			"paused"},
		"finishes when started": {"paused", func(s *standIn) { s.on["resume"] = s.finish }, "NOT_CANCELLABLE: it has finished", "resume", "", "downloading"},
		"finishes after the stop": {"downloading", func(s *standIn) { s.on["pause"] = s.finish }, "NOT_CANCELLABLE: it has finished", "pause resume",
			"", "downloading"},
		"gone from the client": {"downloading", func(s *standIn) { s.status = "" }, noProof, "pause resume", "", ""},
		"gone, was paused":     {"paused", func(s *standIn) { s.status = "" }, "no longer has the torrent", "resume pause", "", ""},
		"client down":          {"downloading", func(s *standIn) { s.down = true }, "could not stop it", "pause resume", "", "downloading"},
		"client down, paused":  {"paused", func(s *standIn) { s.down = true }, "could not start it", "resume pause", "", "paused"},
		"waits in the client's queue": {"paused", func(s *standIn) { s.sticky = "paused" }, "in a queue of its own, this call has paused it: resume it then", "resume pause", "",
			"paused"},

		// Somebody else's reading falls between the first look and a stop that is answered late: it saw
		// a short pause, after which the torrent finished and could not be read any more.
		"a slow stop": {"downloading", func(s *standIn) {
			s.polled, s.takes["pause"] = true, 3*time.Second
			s.on["pause"] = func() {
				if len(s.commands) == 1 {
					s.taken = s.f.clock.Add(-2 * time.Second)
					s.look()
					s.finish()
					s.blind = true
				}
			}
		}, "too slow to stop it", "pause resume", "", "downloading"},

		"down before the removal": {"downloading", func(s *standIn) {
			s.on["queue"] = func() { s.down = len(s.commands) > 0 && s.shown == "paused" }
		}, "", "pause remove", "not_confirmed", "paused"},
		"down, and back after it": {"downloading", func(s *standIn) {
			s.on["queue"] = func() { s.down = len(s.commands) > 0 && s.shown == "paused" }
			s.on["remove"] = func() { s.down = false }
		}, "", "pause remove", "not_confirmed", "paused"},
		"removed, then down": {"downloading", func(s *standIn) { s.on["remove"] = func() { s.down = true } }, "", "pause remove", "not_confirmed", ""},

		"slow client": {"paused", func(s *standIn) {
			for _, word := range []string{"queue", "pause", "resume", "remove"} {
				s.takes[word] = 500 * time.Millisecond
			}
		}, "", "resume pause remove", "not_confirmed", ""},
		"no time for a proof":           {"downloading", func(s *standIn) { s.takes["download-clients"] = 15 * time.Second }, "no time left", "", "", "downloading"},
		"no time for that of a paused":  {"paused", func(s *standIn) { s.takes["download-clients"] = 11 * time.Second }, "no time left", "", "", "paused"},
		"enough time for a running one": {"downloading", func(s *standIn) { s.takes["download-clients"] = 11 * time.Second }, "", "pause remove", "not_confirmed", ""},
		"no time for the removal": {"downloading", func(s *standIn) {
			s.other = entry(8, "New", "downloading", .1) // makes the names be asked for
			s.takes["download-clients"] = 13 * time.Second
			s.on["queue"] = func() {
				if s.shown == "paused" {
					s.takes["queue"] = 5 * time.Second
				}
			}
		}, "no time left", "pause resume", "", "downloading"},
	} {
		s := newStandIn(t, tc.status)
		if tc.set != nil {
			tc.set(s)
		}
		began := s.f.clock
		out, problem := s.f.tool("cancel_download", `{"id":4,"confirm":true}`)
		has(t, problem, tc.want)
		if tc.want == "" && (problem != "" || out["status"] != "cancelled" || out["client_removal"] != tc.removal) {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
		if got := strings.Join(s.commands, " "); got != tc.steps {
			t.Errorf("%s: sent %q, want %q", name, got, tc.steps)
		}
		if slices.Contains(s.deleted, "1") || s.status != tc.after {
			t.Errorf("%s: deleted %v, and the client has it as %q", name, s.deleted, s.status)
		}
		if took := s.f.clock.Sub(began); took > 25*time.Second {
			t.Errorf("%s: took %v", name, took)
		}
	}
}

// Streamline says 204 also when its client did not remove the torrent.
func TestCancelSaysWhatIsLeft(t *testing.T) {
	s := newStandIn(t, "downloading")
	s.on["queue"] = func() { s.down = s.shown == "paused" }
	out, _ := s.f.tool("cancel_download", `{"id":4,"confirm":true}`)
	has(t, fmt.Sprint(out["note"]), "does not say whether that happened")
	for _, word := range []string{"no builtin", "confirmed that", "probably"} {
		if strings.Contains(fmt.Sprint(out["note"]), word) {
			t.Errorf("got %v", out)
		}
	}
	// Without an administrator's key, or without knowing the client, nothing is touched.
	for answer, want := range map[string]string{`403 {"message":"admin role required"}`: "admin role required", "500 {}": "failed to handle", "200 {}": "could not be read",
		"200 []": "does not list its download client", `200 [{"name":"tr","client_type":"new"}]`: "does not know the kind"} {
		s := newStandIn(t, "downloading")
		s.f.answers[clients] = []string{answer}
		_, problem := s.f.tool("cancel_download", `{"id":4,"confirm":true}`)
		has(t, problem, "the download was not cancelled: ")
		has(t, problem, want)
		if len(s.commands) != 0 {
			t.Errorf("%s: sent %v", answer, s.commands)
		}
	}
}

// Streamline's own client can be asked about the torrent itself, before and after.
func TestCancelInBuiltInClient(t *testing.T) {
	const read, list = "GET /torrents/h4", "GET /torrents"
	at := func(status string, progress float64, size int, files string) string {
		return fmt.Sprintf(`200 {"hash":"H4","status":%q,"progress":%g,"size":%d,"files":[%s]}`, status, progress, size, files)
	}
	empty := `200 {"items":[],"pending_removals":[]}`
	runs, halted := at("downloading", .5, 9, "{}"), at("paused", .5, 9, "{}")
	for name, tc := range map[string]struct {
		read    []string
		list    string
		want    string
		steps   string
		removal string
		note    string
	}{
		"running":                {[]string{runs, halted}, empty, "", "pause DELETE", "confirmed", ""},
		"paused":                 {[]string{halted}, empty, "", "pause DELETE", "confirmed", ""},
		"without metadata":       {[]string{at("fetching", 0, 0, ""), at("paused", 0, 0, "")}, empty, "", "pause DELETE", "confirmed", ""},
		"files not deleted":      {[]string{runs, halted}, `200 {"items":[],"pending_removals":[{"hash":"h4","error":"secret-path"}]}`, "", "pause DELETE", "files_pending", "could not be deleted yet"},
		"still there":            {[]string{runs, halted}, `200 {"items":[{"hash":"h4"}],"pending_removals":[]}`, "", "pause DELETE", "still_in_client", "still in the download client"},
		"still being restored":   {[]string{runs, halted}, `200 {"items":[],"pending_removals":[],"restoring":{"done":1,"total":2}}`, "", "pause DELETE", "not_confirmed", "does not say"},
		"list unreadable":        {[]string{runs, halted}, "500 {}", "", "pause DELETE", "not_confirmed", "does not say"},
		"list without removals":  {[]string{runs, halted}, `200 {"items":[]}`, "", "pause DELETE", "not_confirmed", "does not say"},
		"list gone":              {[]string{runs, halted}, `404 {"message":"no builtin download client configured"}`, "", "pause DELETE", "not_confirmed", "does not say"},
		"finished":               {[]string{at("seeding", 1, 9, "{}")}, empty, "NOT_CANCELLABLE: it has finished", "", "", ""},
		"finished and paused":    {[]string{at("paused", 1, 9, "{}")}, empty, "NOT_CANCELLABLE: it has finished", "", "", ""},
		"seeding at 0":           {[]string{at("seeding", 0, 0, "{}")}, empty, "NOT_CANCELLABLE: it has finished", "", "", ""},
		"finishes with the stop": {[]string{runs, at("paused", 1, 9, "{}")}, empty, "NOT_CANCELLABLE: it has finished", "pause resume", "", ""},
		"checking":               {[]string{at("checking", .5, 9, "{}")}, empty, "still checking its files", "", "", ""},
		"does not stop":          {[]string{runs}, empty, "could not show", "pause resume", "", ""},
		"size not worked out":    {[]string{runs, at("paused", 0, 0, "{}")}, empty, "could not show", "pause resume", "", ""},
		"gone":                   {[]string{`404 {"message":"torrent not found"}`}, empty, "its torrent is not in the built-in client", "", "", ""},
		"client off":             {[]string{`404 {"message":"no builtin download client configured"}`}, empty, "could not read its torrent", "", "", ""},
		"blind after the stop":   {[]string{runs, "500 {}"}, empty, "could not read its torrent", "pause resume", "", ""},
		"another torrent":        {[]string{strings.Replace(halted, "H4", "H5", 1)}, empty, "could not read its torrent", "", "", ""},
		"no progress told":       {[]string{`200 {"hash":"h4","status":"paused","size":9,"files":[]}`}, empty, "could not read its torrent", "", "", ""},
	} {
		// The queue goes on telling the same, which proves nothing and is not asked either.
		f := newFake(t, map[string][]string{"GET /activity/queue": {queued200(entry(4, "Old", "downloading", .5))}, pause: {"204 "}, "POST /activity/queue/4/resume": {"204 "},
			"DELETE /activity/queue/4": {"204 "}, clients: {strings.Replace(external, "transmission", "builtin", 1)}, read: tc.read, list: {tc.list}})
		out, problem := f.tool("cancel_download", `{"id":4,"confirm":true}`)
		has(t, problem, tc.want)
		note, _ := out["note"].(string)
		has(t, note, tc.note)
		if tc.want == "" && (problem != "" || out["status"] != "cancelled" || out["client_removal"] != tc.removal || (note == "") != (tc.note == "")) {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
		if got := f.changes(); got != tc.steps {
			t.Errorf("%s: sent %q, want %q", name, got, tc.steps)
		}
	}
}

// Streamline's own client also tells what the other downloads of the title are doing. It is asked
// before the stop and again before the removal, so no speed is needed.
func TestCancelBesideAnotherInBuiltInClient(t *testing.T) {
	const own = `{"hash":"h4","name":"n","status":"paused","progress":0.5,"size":9}`
	list := func(name, status string, progress float64, size int, more string) string {
		return fmt.Sprintf(`200 {"items":[%s,{"hash":"H8","name":%q,"status":%q,"progress":%g,"size":%d}],"pending_removals":[]%s}`, own, name, status, progress, size, more)
	}
	runs := list("n", "downloading", .5, 9, "")
	twin, out := unread(8, "Twin", "downloading", .1), strings.Replace(unread(8, "Twin", "downloading", .1), `"tr"`, `"other"`, 1)
	seen := strings.Replace(out, `"progress"`, `"download_speed":9,"progress"`, 1)
	const unsure, ended = "does not show for certain", "NOT_CANCELLABLE: another download of this title has finished"
	for name, tc := range map[string]struct {
		others []string // in the queue, the last one again and again
		list   []string
		want   string
		steps  string
	}{
		"running":                  {[]string{twin}, []string{runs}, "", "pause DELETE"},
		"stalled":                  {[]string{twin}, []string{list("n", "stalled", .5, 9, "")}, "", "pause DELETE"},
		"paused":                   {[]string{twin}, []string{list("n", "paused", .5, 9, "")}, "", "pause DELETE"},
		"finished":                 {[]string{twin}, []string{list("n", "seeding", 1, 9, "")}, ended, ""},
		"finished and paused":      {[]string{twin}, []string{list("n", "paused", 1, 9, "")}, ended, ""},
		"finished, apart":          {[]string{twin}, []string{list("m", "seeding", 1, 9, "")}, "", "pause DELETE"},
		"finishes meanwhile":       {[]string{twin}, []string{runs, list("n", "seeding", 1, 9, "")}, ended, "pause resume"},
		"unread meanwhile":         {[]string{twin}, []string{runs, "500 {}"}, unsure, "pause resume"},
		"checking":                 {[]string{twin}, []string{list("n", "checking", .5, 9, "")}, unsure, ""},
		"nothing worked out":       {[]string{twin}, []string{list("n", "fetching", 0, 0, "")}, unsure, ""},
		"being restored":           {[]string{twin}, []string{list("n", "paused", .5, 9, `,"restoring":{"done":1,"total":2}`)}, unsure, ""},
		"not in the client":        {[]string{twin}, []string{`200 {"items":[` + own + `],"pending_removals":[]}`}, unsure, ""},
		"unread":                   {[]string{twin}, []string{"500 {}"}, unsure, ""},
		"begun after an old queue": {[]string{"", strings.Replace(twin, "0.1", "1", 1)}, []string{runs}, ended, "pause resume"},
		"elsewhere":                {[]string{seen}, []string{`200 {"items":[` + own + `],"pending_removals":[]}`}, "", "pause DELETE"},
		"elsewhere, unread":        {[]string{out}, []string{`200 {"items":[` + own + `],"pending_removals":[]}`}, unsure, ""},
		"elsewhere, then not":      {[]string{seen, out}, []string{`200 {"items":[` + own + `],"pending_removals":[]}`}, unsure, "pause resume"},
		"elsewhere, then done":     {[]string{seen, strings.Replace(out, "0.1", "1", 1)}, []string{`200 {"items":[` + own + `],"pending_removals":[]}`}, ended, "pause resume"},
	} {
		var queues []string
		for _, o := range tc.others {
			if o == "" { // Streamline has given nothing newer for a while
				queues = append(queues, strings.Replace(queued200(entry(4, "Old", "downloading", .5)), soon, "2026-12-25T11:59:50Z", 1))
				continue
			}
			queues = append(queues, queued200(entry(4, "Old", "downloading", .5), o))
		}
		f := newFake(t, map[string][]string{"GET /activity/queue": queues, pause: {"204 "}, "POST /activity/queue/4/resume": {"204 "}, "DELETE /activity/queue/4": {"204 "},
			clients: {`200 [{"name":"other","client_type":"deluge"},{"name":"tr","client_type":"builtin"}]`}, "GET /torrents": tc.list,
			"GET /torrents/h4": {`200 {"hash":"h4","status":"downloading","progress":0.5,"size":9,"files":[{}]}`, `200 {"hash":"h4","status":"paused","progress":0.5,"size":9,"files":[{}]}`}})
		out, problem := f.tool("cancel_download", `{"id":4,"confirm":true}`)
		has(t, problem, tc.want)
		if (tc.want == "") != (out["status"] == "cancelled") || f.changes() != tc.steps {
			t.Errorf("%s: got %v %q, sent %q", name, out, problem, f.changes())
		}
	}
}

// Films and series only: a book or an album is counted and otherwise answered like an ID that
// does not exist, before anything is changed.
func TestOnlyFilmsAndSeries(t *testing.T) {
	kinds := map[string]string{
		"book":           `"movie":{"id":0,"title":""},"book":{"id":9,"title":"Secret Book"}`,
		"album":          `"movie":{"id":0},"album":{"id":9,"title":"Secret Album"}`,
		"no title known": `"movie":{"id":0}`,
		"nothing at all": `"book":{"id":9}`,
		"empty episode":  `"episode":{"season":1,"episode":2}`,
	}
	const film = `"movie":{"id":7,"title":"Film"}`
	for kind, of := range kinds {
		turned := func(id int, title, status string, progress float64) string {
			return strings.Replace(entry(id, title, status, progress), film, of, 1)
		}
		ended := `200 {"items":[{"id":5,"title":"Secret Old","status":"completed","updated_at":"2026-12-25T11:00:00Z","imported_at":"2026-12-25T11:00:00Z",` + of + `}],"total":1}`
		make := func() *fakeHost {
			return newFake(t, map[string][]string{"GET /activity/queue": {queued200(turned(4, "Secret Title", "downloading", .5), entry(6, "Film", "downloading", .5))}, hist: {ended}, pause: {"204 "}})
		}
		out, problem := make().tool("download_queue", `{}`)
		if rows, _ := out["items"].([]any); problem != "" || len(rows) != 1 || rows[0].(map[string]any)["id"] != 6.0 || out["not_shown"] != 1.0 || strings.Contains(fmt.Sprint(out), "Secret") {
			t.Errorf("%s: got %v %q", kind, out, problem)
		}
		for _, id := range []int{4, 5} { // in the queue, in the history
			for tool, args := range map[string]string{"download_status": `{"download_id":%d}`, "control_download": `{"id":%d,"action":"pause"}`, "cancel_download": `{"id":%d,"confirm":true}`,
				"download_alternatives": `{"id":%d}`, "replace_download": `{"id":%d,"choice_id":"x","confirm":true}`} {
				f := make()
				out, problem := f.tool(tool, fmt.Sprintf(args, id))
				_, unknown := make().tool(tool, fmt.Sprintf(args, 999))
				if out != nil || problem == "" || problem != unknown {
					t.Errorf("%s %d, %s: %v %q, and an unknown ID %q", kind, id, tool, out, problem, unknown)
				}
				for _, c := range f.calls {
					if c.method != "GET" {
						t.Errorf("%s, %s: %s %s", kind, tool, c.method, c.path)
					}
				}
			}
		}
	}
	// An empty list says what it does not list, and says nothing when there is nothing.
	out, _ := newFake(t, map[string][]string{"GET /activity/queue": {queued200(strings.Replace(entry(4, "a", "downloading", 0), film, kinds["book"], 1))}}).tool("download_queue", `{}`)
	has(t, fmt.Sprint(out["note"]), "not of a film or a series")
	out, _ = newFake(t, map[string][]string{"GET /activity/queue": {queued200()}}).tool("download_queue", `{}`)
	if text, _ := json.Marshal(out); out["not_shown"] != nil || out["note"] != nil {
		t.Errorf("got %s", text)
	}
}

// The size is told as Streamline has it, and left out when it has none.
func TestTheSizeOfADownload(t *testing.T) {
	for size, want := range map[string]any{`"size":8000`: 8000.0, `"size":8000,"selected_bytes":300`: 300.0, `"size":8000,"selected_bytes":0`: 8000.0, `"size":0`: nil, `"size":-1`: nil, `"title":"a"`: nil} {
		row := strings.Replace(entry(4, "a", "paused", .5), `"id":4`, `"id":4,`+size, 1)
		f := newFake(t, map[string][]string{"GET /activity/queue": {queued200(row)}})
		list, problem := f.tool("download_queue", `{}`)
		one, problem2 := f.tool("download_status", `{"download_id":4}`)
		if problem+problem2 != "" || list["items"].([]any)[0].(map[string]any)["size_bytes"] != want || one["size_bytes"] != want {
			t.Errorf("%s: %v %v %s%s", size, list, one, problem, problem2)
		}
	}
}
