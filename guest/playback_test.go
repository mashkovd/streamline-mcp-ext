package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

const (
	filmFile = "/movies/Film (2014)/film.mkv"
	seenFile = "/media/films/Film (2014)/film.mkv"
	showFile = "/series/Show/S01E02.mkv"
)

func (f *fakeHost) withJellyfin(jelly func(url.Values) string) *fakeHost {
	f.settings["jellyfin"] = json.RawMessage(`"127.0.0.1:8096"`)
	f.settings["jellyfin_paths"] = json.RawMessage(`[{"from":"/movies/","to":"/media/films"}]`)
	f.secrets, f.jelly = map[string]string{"jellyfin": "jelly-secret"}, jelly
	return f
}

func items(total int, rows ...string) string {
	return fmt.Sprintf(`200 {"Items":[%s],"TotalRecordCount":%d}`, strings.Join(rows, ","), total)
}

func source(path string) string {
	return fmt.Sprintf(`{"Id":"s1","Path":%q,"Protocol":"File","SupportsDirectPlay":false,"SupportsDirectStream":false,"SupportsTranscoding":true}`, path)
}

func detail(id, kind string, sources ...string) string {
	return items(1, fmt.Sprintf(`{"Id":%q,"Type":%q,"MediaSources":[%s]}`, id, kind, strings.Join(sources, ",")))
}

const (
	aliens    = `{"Id":"aa","Name":"Film","Type":"Movie","ProviderIds":{"Tmdb":"500","Imdb":"50"}}`
	ourFilm   = `{"Id":"bb","Name":"Other name","Type":"Movie","ProviderIds":{"tmdb":"50"}}`
	ourShow   = `{"Id":"cc","Type":"Series","ProviderIds":{"Tvdb":"60"}}`
	fileOf    = `200 {"id":7,"title":"Film","tmdb_id":50,"media_files":[{"path":"` + filmFile + `"}]}`
	fileless  = `200 {"id":7,"title":"Film","tmdb_id":50}`
	noQueue   = `200 {"items":[],"refreshed_at":"2026-12-25T12:00:00Z"}`
	noHistory = `200 {"items":[],"total":0}`
)

// films is a Jellyfin with these films, whose sources are what detail gives.
func films(list, detail string) func(url.Values) string {
	return func(q url.Values) string {
		if q.Get("Ids") != "" {
			return detail
		}
		return list
	}
}

func TestPlaybackOfAMovie(t *testing.T) {
	list, good := items(2, aliens, ourFilm), detail("bb", "Movie", source(seenFile))
	waiting := func(items ...string) string {
		return `200 {"items":[` + strings.Join(items, ",") + `],"refreshed_at":"2026-12-25T12:00:00Z"}`
	}
	queueEntry := func(status string, progress float64, movie int) string {
		return fmt.Sprintf(`{"id":4,"title":"x","status":%q,"progress":%g,"movie":{"id":%d}}`, status, progress, movie)
	}
	for name, tc := range map[string]struct {
		movie, queue string
		jelly        func(url.Values) string
		want         string // status reason downloaded imported in_jellyfin playable_source
	}{
		"ready":                        {fileOf, "", films(list, good), "ready server_ready yes yes yes yes"},
		"no source of ours":            {fileOf, "", films(list, detail("bb", "Movie", source("/media/films/Film (2014)/old.mkv"))), "unknown other_file yes yes yes unknown"},
		"path is not mapped":           {strings.Replace(fileOf, "/movies/", "/movies2/", 1), "", films(list, good), "unknown other_file yes yes yes unknown"},
		"one of two sources":           {fileOf, "", films(list, detail("bb", "Movie", source("/x"), source(seenFile))), "ready server_ready yes yes yes yes"},
		"virtual item":                 {fileOf, "", films(list, detail("bb", "Movie")), "not_ready no_source yes yes yes no"},
		"nothing plays it":             {fileOf, "", films(list, strings.Replace(good, `"SupportsTranscoding":true`, `"SupportsTranscoding":false`, 1)), "not_ready no_source yes yes yes no"},
		"a stream, not a file":         {fileOf, "", films(list, strings.Replace(good, `"File"`, `"Http"`, 1)), "not_ready no_source yes yes yes no"},
		"same title, other ID":         {fileOf, "", films(items(1, aliens), good), "not_ready not_in_jellyfin yes yes no no"},
		"empty library":                {fileOf, "", films(items(0), good), "not_ready not_in_jellyfin yes yes no no"},
		"list cut short":               {fileOf, "", films(items(3, aliens), good), "unknown jellyfin_unreadable yes yes unknown unknown"},
		"no total":                     {fileOf, "", films(`200 {"Items":[]}`, good), "unknown jellyfin_unreadable yes yes unknown unknown"},
		"no items":                     {fileOf, "", films(`200 {"TotalRecordCount":0}`, good), "unknown jellyfin_unreadable yes yes unknown unknown"},
		"filter by type ignored":       {fileOf, "", films(items(1, ourShow), good), "unknown jellyfin_unreadable yes yes unknown unknown"},
		"no JSON":                      {fileOf, "", films("200 <html>", good), "unknown jellyfin_unreadable yes yes unknown unknown"},
		"a redirect":                   {fileOf, "", films("302 ", good), "unknown jellyfin_unreadable yes yes unknown unknown"},
		"unreachable":                  {fileOf, "", films("", good), "unknown jellyfin_unanswered yes yes unknown unknown"},
		"error":                        {fileOf, "", films("503 {}", good), "unknown jellyfin_unanswered yes yes unknown unknown"},
		"key refused":                  {fileOf, "", films("401 {}", good), "unknown jellyfin_refused yes yes unknown unknown"},
		"sources fail":                 {fileOf, "", films(list, "500 {}"), "unknown jellyfin_unanswered yes yes unknown unknown"},
		"sources of nothing":           {fileOf, "", films(list, items(0)), "unknown jellyfin_unreadable yes yes unknown unknown"},
		"sources left out":             {fileOf, "", films(list, items(1, `{"Id":"bb","Type":"Movie"}`)), "unknown jellyfin_unreadable yes yes unknown unknown"},
		"sources of another":           {fileOf, "", films(list, detail("aa", "Movie", source(seenFile))), "unknown jellyfin_unreadable yes yes unknown unknown"},
		"path hidden":                  {`200 {"id":7,"tmdb_id":50,"media_files":[{"id":1}]}`, "", nil, "unknown path_hidden yes yes not_checked not_checked"},
		"no provider ID":               {strings.Replace(fileOf, `"tmdb_id":50,`, "", 1), "", nil, "unknown no_provider_id yes yes unknown unknown"},
		"missing from disk":            {strings.Replace(fileOf, `mkv"`, `mkv","missing_from_disk":true`, 1), "", nil, "not_ready file_missing unknown no not_checked not_checked"},
		"downloading":                  {fileless, waiting(queueEntry("downloading", .5, 7)), nil, "not_ready downloading no no not_checked not_checked"},
		"finished, not imported":       {fileless, waiting(queueEntry("downloading", 1, 7)), nil, "not_ready importing yes no not_checked not_checked"},
		"held":                         {fileless, waiting(queueEntry("held", 0, 7)), nil, "not_ready importing yes no not_checked not_checked"},
		"another title is downloading": {fileless, waiting(queueEntry("downloading", .5, 8)), nil, "not_ready not_downloaded no no not_checked not_checked"},
		"queue unreadable":             {fileless, "500 {}", nil, "unknown queue_unreadable unknown no not_checked not_checked"},
	} {
		f := newFake(t, map[string][]string{"GET /movies/7": {tc.movie}, "GET /activity/queue": {tc.queue}}).withJellyfin(tc.jelly)
		f.answers["GET /activity/history?limit=200"] = []string{noHistory}
		if tc.jelly == nil {
			f.withJellyfin(func(url.Values) string { t.Errorf("%s: Jellyfin was asked", name); return "" })
		}
		out, problem := f.tool("get_playback_status", `{"movie_id":7}`)
		if got := fmt.Sprint(out["status"], " ", out["reason"], " ", out["downloaded"], " ", out["imported"], " ", out["in_jellyfin"], " ", out["playable_source"]); got != tc.want || problem != "" {
			t.Errorf("%s: got %s %q", name, got, problem)
		}
		if out["explanation"] != explanations[out["reason"].(string)] || out["explanation"] == "" || out["movie_id"] != 7.0 {
			t.Errorf("%s: got %v", name, out)
		}
		text, _ := json.Marshal(out)
		if s := string(text) + strings.Join(f.logged, ""); strings.Contains(s, "mkv") || strings.Contains(s, "8096") || strings.Contains(s, "jelly-secret") {
			t.Errorf("%s: a path, an address or the key is in %s", name, s)
		}
		for _, c := range f.asked {
			if c.method != "GET" || c.headers["X-API-Key"] != nil || c.headers["Authorization"][0] != `MediaBrowser Token="jelly-secret"` {
				t.Errorf("%s: asked %v", name, c)
			}
		}
		for _, c := range f.calls {
			if strings.Contains(fmt.Sprint(c.headers), "jelly-secret") {
				t.Errorf("%s: Streamline got Jellyfin's key", name)
			}
		}
		if len(f.checking) != 0 {
			t.Errorf("%s: a mark was left behind", name)
		}
	}
	if _, problem := newFake(t, map[string][]string{"GET /movies/7": {`404 {"message":"x"}`}}).tool("get_playback_status", `{"movie_id":7}`); !strings.Contains(problem, "could not read the movie") {
		t.Errorf("got %q", problem)
	}
}

// A download that ended has left the queue, so only the history tells it from one
// that never was.
func TestPlaybackLooksIntoTheHistory(t *testing.T) {
	past := func(status, more, of string) string {
		return fmt.Sprintf(`{"id":4,"title":"x","status":%q,"failure_reason":"import /secret/dir: disk full"%s,%s}`, status, more, of)
	}
	pages := func(total int, items ...string) string {
		return fmt.Sprintf(`200 {"items":[%s],"total":%d}`, strings.Join(items, ","), total)
	}
	film, other := `"movie":{"id":7}`, `"movie":{"id":8}`
	of := func(scope string, episode int) string {
		return fmt.Sprintf(`"movie":{"id":0},"episode":{"series_id":3,"season":1,"episode":%d,"scope":%q}`, episode, scope)
	}
	old, running := `200 {"items":[],"refreshed_at":"2026-12-25T11:59:59Z"}`, `200 {"items":[{"id":5,"status":"downloading","progress":0.1,"movie":{"id":7}}],"refreshed_at":"2026-12-25T12:00:01Z"}`
	for name, tc := range map[string]struct {
		episode bool
		history string
		queue   []string
		want    string // status reason downloaded imported
	}{
		"import failed":              {false, pages(1, past("failed", `,"retryable":true`, film)), nil, "not_ready import_failed yes no"},
		"download failed":            {false, pages(1, past("failed", `,"retryable":false`, film)), nil, "not_ready download_failed unknown no"},
		"imported, file removed":     {false, pages(1, past("completed", "", film)), nil, "not_ready file_not_registered yes no"},
		"failed, not told how":       {false, pages(1, past("failed", "", film)), nil, "not_ready download_or_import_failed unknown no"},
		"the last one counts":        {false, pages(3, past("failed", "", other), past("failed", `,"retryable":true`, film), past("completed", "", film)), nil, "not_ready import_failed yes no"},
		"of another title":           {false, pages(1, past("failed", `,"retryable":true`, other)), nil, "not_ready not_downloaded no no"},
		"unreadable":                 {false, "500 {}", nil, "unknown history_unreadable unknown no"},
		"cut short":                  {false, pages(2, past("failed", "", other)), nil, "unknown history_unreadable unknown no"},
		"a state we do not know":     {false, pages(1, past("resting", "", film)), nil, "unknown history_unreadable unknown no"},
		"the queue was an old one":   {false, noHistory, []string{old, running}, "not_ready downloading no no"},
		"no newer queue":             {false, noHistory, []string{old, "500 {}"}, "unknown queue_unreadable unknown no"},
		"import of the episode":      {true, pages(1, past("failed", `,"retryable":true`, of("episode", 2))), nil, "not_ready import_failed yes no"},
		"import of its neighbour":    {true, pages(1, past("failed", `,"retryable":true`, of("episode", 1))), nil, "not_ready not_downloaded no no"},
		"import of a pack":           {true, pages(1, past("failed", `,"retryable":true`, of("season", 1))), nil, "not_ready import_failed unknown no"},
		"a pack without the episode": {true, pages(1, past("completed", "", of("season", 1))), nil, "not_ready file_not_registered unknown no"},
	} {
		if tc.queue == nil {
			tc.queue = []string{noQueue}
		}
		f := newFake(t, map[string][]string{"GET /movies/7": {fileless}, "GET /activity/queue": tc.queue, "GET /activity/history?limit=200": {tc.history},
			"GET /series/3": {`200 {"id":3,"tvdb_id":60,"seasons":[{"number":1,"episodes":[{"id":12,"number":2,"has_file":false}]}]}`}})
		f.withJellyfin(func(url.Values) string { t.Errorf("%s: Jellyfin was asked", name); return "" })
		args := `{"movie_id":7}`
		if tc.episode {
			args = `{"series_id":3,"season":1,"episode":2}`
		}
		out, problem := f.tool("get_playback_status", args)
		if got := fmt.Sprint(out["status"], " ", out["reason"], " ", out["downloaded"], " ", out["imported"]); got != tc.want || problem != "" {
			t.Errorf("%s: got %s %q", name, got, problem)
		}
		if text := fmt.Sprint(out, f.logged); strings.Contains(text, "secret") {
			t.Errorf("%s: Streamline's own words are in %s", name, text)
		}
	}
	// Imported between the reading of the title and that of the history.
	f := newFake(t, map[string][]string{"GET /movies/7": {fileless, fileOf}, "GET /activity/queue": {noQueue}, "GET /activity/history?limit=200": {pages(1, past("completed", "", film))}}).
		withJellyfin(films(items(1, ourFilm), detail("bb", "Movie", source(seenFile))))
	if out, problem := f.tool("get_playback_status", `{"movie_id":7}`); out["status"] != "ready" {
		t.Errorf("imported meanwhile: got %v %q", out, problem)
	}
}

// Jellyfin has no filter by provider ID, so the title may be on a later page.
func TestJellyfinLibraryIsReadWhole(t *testing.T) {
	total := jellyfinPage + 1
	page := func(from, count int) []string {
		var rows []string
		for i := range count {
			rows = append(rows, fmt.Sprintf(`{"Id":"x%d","Type":"Movie","ProviderIds":{"Tmdb":"%d"}}`, from+i, 1000+from+i))
		}
		return rows
	}
	for name, tc := range map[string]struct {
		second, want string
	}{
		"on the second page": {items(total, ourFilm), "server_ready"},
		"nowhere":            {items(total, page(jellyfinPage, 1)...), "not_in_jellyfin"},
		"a row came twice":   {items(total, page(0, 1)...), "jellyfin_unreadable"},
		"the total changed":  {items(total-1, page(jellyfinPage, 1)...), "jellyfin_unreadable"},
		"second page empty":  {items(total), "jellyfin_unreadable"},
		"one was removed":    {items(total - 1), "jellyfin_unreadable"},
		"second page fails":  {"500 {}", "jellyfin_unanswered"},
	} {
		f := newFake(t, map[string][]string{"GET /movies/7": {fileOf}}).withJellyfin(func(q url.Values) string {
			switch {
			case q.Get("Ids") != "":
				return detail("bb", "Movie", source(seenFile))
			case q.Get("StartIndex") == "0":
				return items(total, page(0, jellyfinPage)...)
			}
			return tc.second
		})
		if out, problem := f.tool("get_playback_status", `{"movie_id":7}`); out["reason"] != tc.want {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
	}
}

func TestPlaybackOfAnEpisode(t *testing.T) {
	show := `200 {"id":3,"tvdb_id":60,"seasons":[{"number":1,"episodes":[{"id":11,"number":1,"has_file":false},{"id":12,"number":2,"has_file":true,"path":"` + showFile + `"},{"id":13,"number":3}]}]}`
	episode := func(id, series string, season, from, to int) string {
		return fmt.Sprintf(`{"Id":%q,"Type":"Episode","SeriesId":%q,"ParentIndexNumber":%d,"IndexNumber":%d,"IndexNumberEnd":%d}`, id, series, season, from, to)
	}
	jelly := func(episodes string) func(url.Values) string {
		return func(q url.Values) string {
			switch {
			case q.Get("Ids") != "":
				return detail(q.Get("Ids"), "Episode", source(showFile))
			case q.Get("IncludeItemTypes") == "Series":
				return items(2, `{"Id":"zz","Type":"Series","ProviderIds":{"Tmdb":"60"}}`, ourShow)
			case q.Get("ParentId") != "cc" || q.Get("ParentIndexNumber") != "1":
				t.Errorf("asked for %v", q)
			}
			return episodes
		}
	}
	for name, tc := range map[string]struct{ args, episodes, want string }{
		"ready":                    {`2`, items(1, episode("e2", "cc", 1, 2, 2)), "server_ready"},
		"in a file with two":       {`2`, items(1, episode("e1", "cc", 1, 1, 2)), "server_ready"},
		"another season":           {`2`, items(1, episode("e2", "cc", 2, 2, 2)), "not_in_jellyfin"},
		"another episode":          {`2`, items(1, episode("e2", "cc", 1, 3, 3)), "not_in_jellyfin"},
		"another series":           {`2`, items(1, episode("e2", "dd", 1, 2, 2)), "not_in_jellyfin"},
		"episodes not all read":    {`2`, items(9, episode("e1", "cc", 1, 1, 1)), "jellyfin_unreadable"},
		"a pack is being fetched":  {`1`, "", "downloading"},
		"whether it has a file is": {`3`, "", ""},
		"unknown to Streamline":    {`9`, "", ""},
	} {
		f := newFake(t, map[string][]string{"GET /series/3": {show},
			"GET /activity/queue": {`200 {"items":[{"id":1,"progress":0.2,"status":"downloading","episode":{"series_id":3,"season":1,"episode":5,"scope":"season"}}],"refreshed_at":"2026-12-25T12:00:00Z"}`}}).withJellyfin(jelly(tc.episodes))
		out, problem := f.tool("get_playback_status", `{"series_id":3,"season":1,"episode":`+tc.args+`}`)
		if tc.want == "" && problem == "" || tc.want != "" && out["reason"] != tc.want {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
	}
	for _, r := range []struct {
		record string
		covers bool
	}{{`{"series_id":3,"season":1,"episode":2,"scope":"episode"}`, true}, {`{"series_id":3,"season":1,"episode":1,"scope":"episode"}`, false}, {`{"series_id":3,"season":2,"episode":2,"scope":"season"}`, false},
		{`{"series_id":3,"season":2,"episode":2,"scope":"series"}`, true}, {`{"series_id":3,"season":1,"episode":1}`, true}, {`{"series_id":4,"season":1,"episode":2}`, false}} {
		var one record
		if err := json.Unmarshal([]byte(`{"episode":`+r.record+`}`), &one); err != nil || one.covers(target{Series: 3, Season: 1, Episode: 2}) != r.covers {
			t.Errorf("%s: %v", r.record, err)
		}
	}
}

func TestPlaybackArguments(t *testing.T) {
	for _, args := range []string{`{}`, `{"series_id":3}`, `{"series_id":3,"season":1}`, `{"series_id":3,"episode":1}`, `{"movie_id":7,"season":1}`, `{"movie_id":7,"series_id":3,"season":1,"episode":1}`, `{"season":1,"episode":1}`} {
		f := newFake(t, map[string][]string{})
		if _, problem := f.tool("get_playback_status", args); !strings.Contains(problem, "give either movie_id") {
			t.Errorf("%s: got %q", args, problem)
		}
	}
}

func TestPlaybackNotConfigured(t *testing.T) {
	f := newFake(t, map[string][]string{"GET /movies/7": {fileOf}})
	f.settings["writes"] = json.RawMessage("false")
	out, problem := f.tool("get_playback_status", `{"movie_id":7}`)
	if out["status"] != "not_configured" || out["imported"] != "yes" || out["in_jellyfin"] != "not_checked" || !strings.Contains(out["explanation"].(string), `"secret_files"`) {
		t.Errorf("got %v %q", out, problem)
	}
	f = newFake(t, map[string][]string{"GET /movies/7": {fileless}, "GET /activity/queue": {noQueue}, "GET /activity/history?limit=200": {noHistory}})
	if out, problem := f.tool("get_playback_status", `{"movie_id":7}`); out["status"] != "not_configured" || out["downloaded"] != "no" || out["imported"] != "no" {
		t.Errorf("no file: got %v %q", out, problem)
	}
	f = newFake(t, map[string][]string{"GET /movies/7": {fileOf}})
	for on, f := range map[bool]*fakeHost{false: f, true: newFake(t, map[string][]string{"GET /movies/7": {fileOf}}).withJellyfin(films("500 ", ""))} {
		_, answer := f.post(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_playback_status","arguments":{"movie_id":7}}}`, nil)
		if got := answer["result"].(map[string]any)["_meta"].(map[string]any)["streamline/jellyfin"]; got != on {
			t.Errorf("the cards are told %v, not %t", got, on)
		}
	}
}

// A call that ends while it waits for Jellyfin leaves its mark: Jellyfin is silent, or
// the caller went away. One mark proves nothing, two keep their own account away.
func TestSilentJellyfinIsLeftAlone(t *testing.T) {
	f := newFake(t, map[string][]string{"GET /movies/7": {fileOf}}).withJellyfin(films(items(1, ourFilm), detail("bb", "Movie", source(seenFile))))
	begun := f.clock
	ago := func(all ...time.Duration) (marks []time.Time) {
		for _, d := range all {
			marks = append(marks, begun.Add(-d))
		}
		return marks
	}
	const s = time.Second
	for name, tc := range map[string]struct {
		mine, others []time.Time
		want         string
	}{
		"still running":           {ago(s), nil, "server_ready"},
		"one stopped":             {ago(20 * s), nil, "server_ready"},
		"several stopped at once": {ago(25*s, 24*s, 20*s), nil, "server_ready"},
		"the second may yet end":  {ago(20*s, 7*s), nil, "server_ready"},
		"two silent":              {ago(20*s, 8*s), nil, "jellyfin_waiting"},
		"two silent some time":    {ago(290*s, 200*s), nil, "jellyfin_waiting"},
		"the pause is over":       {ago(300*s, 200*s), nil, "server_ready"},
		"those of another":        {nil, ago(100*s, 50*s), "server_ready"},
		"one each":                {ago(100 * s), ago(50 * s), "server_ready"},
	} {
		f.checking, f.asked = map[uint32][]time.Time{5: tc.mine, 6: tc.others}, nil
		out, _ := f.tool("get_playback_status", `{"movie_id":7}`)
		if asked := len(f.asked) != 0; out["reason"] != tc.want || asked != (tc.want == "server_ready") {
			t.Errorf("%s: %v, asked %t", name, out["reason"], asked)
		}
		// An answer clears all doubts, those of the others too.
		if left := len(f.checking); (left == 0) != (tc.want == "server_ready") {
			t.Errorf("%s: %d accounts have marks", name, left)
		}
	}
	ask := func() any { out, _ := f.tool("get_playback_status", `{"movie_id":7}`); return out["reason"] }
	f.brokenSwitch, f.asked = true, nil
	if got := ask(); got != "store_failed" || len(f.asked) != 0 {
		t.Errorf("without a mark: %v, %d calls", got, len(f.asked))
	}
	// Too little time left.
	f = newFake(t, map[string][]string{"GET /movies/7": {fileOf}}).withJellyfin(nil)
	h := &host{server: f.server(), base: "http://127.0.0.1:8080/api/v1", settings: f.settings, secrets: f.secrets, started: f.clock.Add(-readBudget - time.Second)}
	if p, err := h.playback(target{Movie: 7}); err != nil || p.verdict != jellyTooSlow {
		t.Errorf("got %v %v", p, err)
	}
}

// A Jellyfin that never answers must not cost the answer of Streamline.
func TestStatusOfAnImportedDownload(t *testing.T) {
	history := func(of string) string {
		return `200 {"items":[{"id":4,"title":"a","status":"completed","imported_at":"2026-12-25T11:00:00Z",` + of + `}],"total":1}`
	}
	noFilm := `"movie":{"id":0},"episode":{"series_id":3,"season":1,"episode":2,"scope":"%s"}`
	for name, tc := range map[string]struct {
		of   string
		on   bool
		want string // jellyfin, reason, movie_id, series_id, episode
	}{
		"off, movie":     {`"movie":{"id":7}`, false, "unknown <nil> 7 <nil> <nil>"},
		"off, episode":   {fmt.Sprintf(noFilm, "episode"), false, "not_applicable <nil> <nil> 3 2"},
		"movie":          {`"movie":{"id":7}`, true, "unknown not_asked 7 <nil> <nil>"},
		"episode":        {fmt.Sprintf(noFilm, "episode"), true, "unknown not_asked <nil> 3 2"},
		"a season":       {fmt.Sprintf(noFilm, "season"), true, "unknown <nil> <nil> 3 <nil>"},
		"not said which": {strings.Replace(noFilm, `,"scope":"%s"`, "", 1), true, "unknown <nil> <nil> 3 <nil>"},
	} {
		f := newFake(t, map[string][]string{"GET /activity/queue": {`200 {"items":[],"refreshed_at":"2026-12-25T12:00:00Z"}`}, "GET /activity/history?limit=200": {history(tc.of)}})
		if tc.on {
			f.withJellyfin(func(url.Values) string { t.Errorf("%s: Jellyfin was asked", name); return "" })
		}
		out, problem := f.tool("download_status", `{"download_id":4}`)
		p, _ := out["playback"].(map[string]any)
		if got := fmt.Sprint(out["jellyfin"], " ", p["reason"], " ", out["movie_id"], " ", out["series_id"], " ", out["episode"]); got != tc.want {
			t.Errorf("%s: got %s %q", name, got, problem)
		}
	}
}

func TestJellyfinSettings(t *testing.T) {
	secret := map[string]string{"jellyfin": "k"}
	for given, want := range map[string]string{
		`"jellyfin":"127.0.0.1:8096"`:                            "",
		`"jellyfin":"http://127.0.0.1:8096/"`:                    "",
		`"jellyfin":"https://Jelly.example/base"`:                "",
		`"jellyfin":"jelly.home:8096"`:                           `also be in the entry's "hosts"`,
		`"jellyfin":""`:                                          "must be the host:port",
		`"jellyfin":"127.0.0.1:8096/base"`:                       "must be the host:port",
		`"jellyfin":"ftp://127.0.0.1:8096"`:                      "must be the host:port",
		`"jellyfin":"http://user:pw@127.0.0.1:8096"`:             "must be the host:port",
		`"jellyfin":"http://127.0.0.1:8096?api_key=x"`:           "must be the host:port",
		`"jellyfin":5`:                                           "must be the host:port",
		`"jellyfin_paths":[]`:                                    `needs "jellyfin"`,
		`"jellyfin":"127.0.0.1:8096","jellyfin_paths":{"a":"b"}`: "must be a list",
		`"jellyfin":"127.0.0.1:8096","jellyfin_paths":[{"from":"movies","to":"/x"}]`:        "must be a list",
		`"jellyfin":"127.0.0.1:8096","jellyfin_paths":[{"from":"/movies"}]`:                 "must be a list",
		`"jellyfin":"127.0.0.1:8096","jellyfin_paths":[{"from":"/movies","to":"M:\\Film"}]`: "",
	} {
		err := checkSettings(parsedSettings(t, `{"api":"127.0.0.1:8080",`+given+`}`), secret, []string{"127.0.0.1:8080", "127.0.0.1:8096", "jelly.example:443"})
		if (err == nil) != (want == "") {
			t.Errorf("%s: %v", given, err)
		} else if err != nil {
			has(t, err.Error(), want)
		}
	}
	for _, key := range []string{"", " ", "a b", `a"b`} {
		if err := checkSettings(parsedSettings(t, `{"api":"127.0.0.1:8080","jellyfin":"127.0.0.1:8096"}`), map[string]string{"jellyfin": key}, []string{"127.0.0.1:8080", "127.0.0.1:8096"}); err == nil || !strings.Contains(err.Error(), "secret_files") {
			t.Errorf("key %q: %v", key, err)
		}
	}
}

func TestPathMapping(t *testing.T) {
	j := &jellyfin{paths: []pathMapping{{"/data/movies/", "/m"}, {"/data", `D:\Media\`}, {"/", "/root"}}}
	for given, want := range map[string]string{"/data/movies/a/b.mkv": "/m/a/b.mkv", "/data/movies2/a.mkv": `D:\Media\movies2\a.mkv`, "/x/a.mkv": "/root/x/a.mkv"} {
		if got := j.mapped(given); got != want {
			t.Errorf("%s: %s", given, got)
		}
	}
	if got := (&jellyfin{paths: []pathMapping{{"/data", "/m"}}}).mapped("/database/a"); got != "/database/a" {
		t.Error(got)
	}
}
