package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

const movie = `{"id":7,"title":"Film","tmdb_id":50,"year":2014,"monitored":%t}`

// After an add that was not clearly answered the library tells what is there, by the TMDB ID,
// and the monitoring of a title is only touched when this call is known to have added it.
func TestAddMovie(t *testing.T) {
	const posted, listed, one = "POST /movies", "GET /movies?page=1&limit=100", "GET /movies/7"
	on, off := fmt.Sprintf(movie, true), fmt.Sprintf(movie, false)
	none, watched, there := `200 {"items":[],"total":0}`, `200 {"items":[`+on+`],"total":1}`, `200 {"items":[`+off+`],"total":1}`
	const exists = `409 {"message":"movie already exists: tmdb_id 50"}`
	for name, tc := range map[string]struct {
		post, library, patch, after string
		want                        string // part of the error, "" for success
		monitored                   bool   // of a success
		patched                     bool
	}{
		"new":                       {"201 " + on, "", "200 " + off, "", "", false, true},
		"patch refused":             {"201 " + on, "", "500 {}", "200 " + on, "library ID 7 and IS monitored", false, true},
		"patch no effect":           {"201 " + on, "", "200 " + on, "200 " + on, "IS monitored", false, true},
		"patch unreadable":          {"201 " + on, "", "200 {}", "200 " + on, "IS monitored", false, true},
		"patch lost, but done":      {"201 " + on, "", "", "200 " + off, "", false, true},
		"patch refused, but done":   {"201 " + on, "", `403 {"message":"policy denied"}`, "200 " + off, "", false, true},
		"patch lost, then blind":    {"201 " + on, "", "", "500 {}", "library ID 7 and may be monitored", false, true},
		"patch lost, another film":  {"201 " + on, "", "", `200 {"id":8,"tmdb_id":50,"monitored":false}`, "may be monitored", false, true},
		"lost, not there":           {"", none, "", "", "not known whether the movie was added", false, false},
		"lost, there":               {"", watched, "", "", "library ID 7 and IS monitored", false, false},
		"lost, there before":        {"", there, "", "", "", false, false},
		"lost, then blind":          {"", "500 {}", "", "", "not known whether the movie was added", false, false},
		"empty, there":              {"201 {}", watched, "", "", "IS monitored", false, false},
		"another film, there":       {`201 {"id":8,"tmdb_id":51,"monitored":true}`, watched, "", "", "IS monitored", false, false},
		"unknown words, there":      {`403 {"message":"policy denied"}`, watched, "", "", "Whether this call added it is not certain", false, false},
		"unknown words, not there":  {`403 {"message":"policy denied"}`, none, "", "", "not known whether the movie was added", false, false},
		"unknown words, then blind": {`403 {"message":"policy denied"}`, "500 {}", "", "", "not known whether the movie was added", false, false},
		"unknown words for exists":  {`409 {"message":"policy denied"}`, watched, "", "", "Whether this call added it is not certain", false, false},
		"no profile":                {`422 {"message":"no quality profile configured","code":"no_quality_profile"}`, none, "", "", "default movie quality profile", false, false},
		"no profile, other words":   {`422 {"message":"x","code":"no_quality_profile"}`, none, "", "", "it is not known whether the movie was added", false, false},
		"unknown ID":                {`500 {"message":"internal error"}`, none, "", "", "could not register the movie, and it is not in the library", false, false},
		"failed, but there":         {`500 {"message":"internal error"}`, watched, "", "", "IS monitored", false, false},
		"read-only key":             {"403 this API key is read-only", none, "", "", "nothing was changed, the movie was not registered: this API key is read-only", false, false},
		"read-only key, there":      {"403 this API key is read-only", watched, "", "", "in the library with library ID 7 and IS monitored, so Streamline may download it by itself. Whether this call added it is not certain (this API key is read-only", false, false},
		"read-only key, off":        {"403 this API key is read-only", there, "", "", "in the library with library ID 7 and is not monitored. Whether this call added it is not certain (this API key is read-only", false, false},
		"invented role, there":      {`403 {"message":"editor role required"}`, watched, "", "", "Whether this call added it is not certain", false, false},
		"invented role, not there":  {`403 {"message":"editor role required"}`, none, "", "", "not known whether the movie was added", false, false},
		"another request's role":    {`403 {"message":"admin role required"}`, none, "", "", "not known whether the movie was added", false, false},
		"another request's 409":     {`409 {"message":"download is held; resolve it via POST /downloads/{id}/resolve"}`, watched, "", "", "Whether this call added it is not certain", false, false},
		"role too low, there":       {`403 {"message":"member role required"}`, watched, "", "", "IS monitored, so Streamline may download it by itself. Whether this call added it is not certain", false, false},
		"read-only key, blind":      {"403 this API key is read-only", "500 {}", "", "", "could not be read", false, false},
		"request only":              {`403 {"message":"request-only role cannot add directly; submit a request instead"}`, none, "", "", "not known whether the movie was added", false, false}, // the role is checked first
		"role too low":              {`403 {"message":"member role required"}`, none, "", "", "member role required", false, false},
		"exists":                    {exists, watched, "", "", "", true, false},
		"exists, unlisted":          {exists, none, "", "", "does not list it", false, false},
		"exists, blind":             {exists, "500 {}", "", "", "says that the movie is in the library, but it could not be read", false, false},
	} {
		answers := map[string][]string{posted: {tc.post}, "PATCH /movies/7": {tc.patch}, one: {tc.after}}
		if tc.library != "" {
			answers[listed] = []string{tc.library}
		}
		f := newFake(t, answers)
		out, problem := f.tool("add_movie_to_library", `{"tmdb_id":50,"confirm":true}`)
		if tc.want == "" && (problem != "" || out["monitored"] != tc.monitored || out["movie_id"] != 7.0) {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
		has(t, problem, tc.want)
		// The library was not read before the add, so nobody can say who added what is there now.
		if note, _ := out["note"].(string); (tc.library == watched || tc.library == there) && (strings.Contains(problem+note, "nothing was changed") || strings.Contains(problem+note, "already") ||
			!strings.Contains(problem+note, "Whether this call added it is not certain") && !strings.Contains(note, "Who added it is not known")) {
			t.Errorf("%s: says %q %q", name, problem, note)
		}
		if strings.Contains(problem, "nothing was changed") && (tc.library != none || name != "read-only key" && name != "role too low") {
			t.Errorf("%s: %q", name, problem)
		}
		if f.called("PATCH", "/movies/7") != tc.patched || len(f.sent("/movies")) != 1 {
			t.Errorf("%s: patched is %t, sent %d times", name, !tc.patched, len(f.sent("/movies")))
		}
	}
	f := newFake(t, map[string][]string{})
	if _, problem := f.tool("add_movie_to_library", `{"tmdb_id":50,"confirm":false}`); problem == "" || len(f.calls) != 1 {
		t.Error("added without confirmation")
	}
}

func TestAddSeries(t *testing.T) {
	s := `{"id":3,"title":"Show","tvdb_id":60,"year":2008,"monitored":%t}`
	f := newFake(t, map[string][]string{"POST /series": {"201 " + fmt.Sprintf(s, true)}, "PATCH /series/3": {"200 " + fmt.Sprintf(s, false)}})
	out, problem := f.tool("add_series_to_library", `{"tvdb_id":60,"confirm":true}`)
	if problem != "" || out["monitored"] != false || out["series_id"] != 3.0 || out["tvdb_id"] != 60.0 {
		t.Errorf("got %v %q", out, problem)
	}
	has(t, f.calls[1].body, `"preset":"none"`)
	exists := `409 {"message":"create tv show: ent: constraint failed: constraint failed: UNIQUE constraint failed: tv_shows.tvdb_id (2067)"}`
	f = newFake(t, map[string][]string{"POST /series": {exists}, "GET /series?page=1&limit=100": {`200 {"items":[` + fmt.Sprintf(s, true) + `],"total":1}`}})
	if out, problem = f.tool("add_series_to_library", `{"tvdb_id":60,"confirm":true}`); problem != "" || out["monitored"] != true {
		t.Errorf("an existing series must keep its settings: %v %q", out, problem)
	}
	f = newFake(t, map[string][]string{"POST /series": {`403 {"message":"policy denied"}`}, "GET /series?page=1&limit=100": {`200 {"items":[` + fmt.Sprintf(s, true) + `],"total":1}`}})
	_, problem = f.tool("add_series_to_library", `{"tvdb_id":60,"confirm":true}`)
	has(t, problem, "the series is in the library with library ID 3 and IS monitored")
	for _, refusal := range []string{`403 {"message":"editor role required"}`, `403 {"message":"member role required"}`, `409 {"message":"movie already exists: tmdb_id 60"}`, `404 {"message":"tv show 3 not found"}`} {
		f = newFake(t, map[string][]string{"POST /series": {refusal}, "GET /series?page=1&limit=100": {`200 {"items":[` + fmt.Sprintf(s, true) + `],"total":1}`}})
		out, problem = f.tool("add_series_to_library", `{"tvdb_id":60,"confirm":true}`)
		has(t, problem, "the series is in the library with library ID 3 and IS monitored, so Streamline may download it by itself. Whether this call added it is not certain")
		if out != nil || strings.Contains(problem, "nothing was changed") {
			t.Errorf("%s: got %v %q", refusal, out, problem)
		}
	}
}

func TestLibraryIsReadWholeOrNotAtAll(t *testing.T) {
	lookup := `200 {"items":[{"tvdb_id":60,"title":"Show","year":2008},{"tvdb_id":61,"title":"Show","year":2020}]}`
	var rows []string
	for i := range 100 {
		rows = append(rows, fmt.Sprintf(`{"id":%d,"tvdb_id":%d,"monitored":true}`, i+1, i+1000))
	}
	first := fmt.Sprintf(`200 {"items":[%s],"total":101}`, strings.Join(rows, ","))
	for name, tc := range map[string]struct{ second, want string }{
		"second page":  {`200 {"items":[{"id":500,"tvdb_id":60,"monitored":true}],"total":101}`, ""},
		"page fails":   {"500 {}", "could not check the series library"},
		"page damaged": {`200 {"total":101}`, "could not check the series library"},
		"no items":     {`200 {"total":100}`, "could not check the series library"},
		"page short":   {`200 {"items":[],"total":101}`, "changed while it was being read"},
	} {
		f := newFake(t, map[string][]string{
			"GET /series/lookup?query=show": {lookup}, "GET /series?page=1&limit=100": {first}, "GET /series?page=2&limit=100": {tc.second},
		})
		out, problem := f.tool("search_series_titles", `{"query":" show ","year":2008}`)
		has(t, problem, tc.want)
		if tc.want == "" {
			if rows := out["series"].([]any); len(rows) != 1 || rows[0].(map[string]any)["series_id"] != 500.0 {
				t.Errorf("%s: got %v %q", name, out, problem)
			}
		}
	}
}

func TestSearchMovieTitles(t *testing.T) {
	f := newFake(t, map[string][]string{
		"GET /search/movie?q=film&year=2014": {`200 [{"title":"Film","original_title":"Film","year":2014,"tmdb_id":50,"already_added":true},{"title":"B","tmdb_id":51},{"title":"C","tmdb_id":0}]`},
		"GET /movies?page=1&limit=100":       {"200 " + `{"items":[` + fmt.Sprintf(movie, true) + `],"total":1}`},
	})
	out, problem := f.tool("search_movie_titles", `{"query":"film","year":2014}`)
	if rows, _ := out["movies"].([]any); len(rows) != 2 || rows[0].(map[string]any)["movie_id"] != 7.0 || rows[1].(map[string]any)["movie_id"] != nil {
		t.Errorf("got %v %q", out, problem)
	}
	f = newFake(t, map[string][]string{"GET /search/movie?q=film": {"200 null"}})
	if _, problem := f.tool("search_movie_titles", `{"query":"film"}`); problem == "" {
		t.Error("null was taken for an empty result")
	}
}

// Streamline gives 0 seeders also when the indexer gave no count.
func TestUnknownSeedersAreLeftOut(t *testing.T) {
	f := newFake(t, map[string][]string{"POST /movies/7/search": {`200 [{"title":"a","size":5,"seeders":0},{"title":"b","size":5,"seeders":0,"no_seeders":true},{"title":"c","size":5,"seeders":2}]`}})
	out, problem := f.tool("search_movie_releases", `{"movie_id":7}`)
	var got []any
	for _, r := range out["releases"].([]any) {
		got = append(got, r.(map[string]any)["seeders"])
	}
	if !slices.Equal(got, []any{nil, 0.0, 2.0}) {
		t.Errorf("got %v %q", got, problem)
	}
}

// A clear refusal says that nothing was changed, no answer does not, nor do words that Streamline
// has for another request only.
func TestRefusedChangesSayWhatHappened(t *testing.T) {
	const add, control = "add_movie_to_library", "control_download"
	both := []string{add, control}
	for answer, certain := range map[string][]string{"401 invalid API key": both, "429 too many failed attempts": both, "403 this API key is read-only": both,
		`403 {"message":"member role required"}`: {add}, `403 {"message":"admin role required"}`: {control}, gone404: {control}, held409: nil, `403 {"message":"editor role required"}`: nil, `403 {"message":"request_only role required"}`: nil,
		`403 {"message":"xmember role required"}`: nil, `404 {"message":"movie 7 not found"}`: nil, `404 {"message":"delete download record: ent: download_record not found"}`: nil, `422 {"message":"x","code":"grab_rejected"}`: nil,
		`403 {"message":"x"}`: nil, `404 {"message":"not found"}`: nil, `422 {"message":"x"}`: nil, `413 {"message":"x"}`: nil, `401 {"message":"invalid API key"}`: nil, `401 {"message":"authentication required"}`: nil, `403 {"message":"this API key is read-only"}`: nil,
		`403 {"message":"operation is not authorized"}`: nil, "500 {}": nil, "302 ": nil, "307 ": nil, "408 ": nil, `408 {"message":"x"}`: nil, "401 <html>": nil, "403 {}": nil, "404 <html>": nil, `409 {"error":"x"}`: nil, "422 ": nil, "502 {}": nil, "": nil} {
		f := newFake(t, map[string][]string{"POST /movies": {answer}, "POST /activity/queue/5/pause": {answer}, "GET /movies?page=1&limit=100": {`200 {"items":[],"total":0}`}, "GET /activity/queue": {queued200(entry(5, "a", "downloading", 0))}})
		for tool, args := range map[string]string{add: `{"tmdb_id":50,"confirm":true}`, control: `{"id":5,"action":"pause"}`} {
			_, problem := f.tool(tool, args)
			sure := strings.HasPrefix(problem, "nothing was changed") || problem == "download was not found"
			if answer == held409 && tool == control { // it has words of its own
				sure = problem != "download is held for an import decision"
			}
			if problem == "" || sure != slices.Contains(certain, tool) {
				t.Errorf("%s, %q: %q", tool, answer, problem)
			}
		}
	}
}

// Each change has its own refusals, read off Streamline 4.2.0 and 4.3.0.
func TestKnownRefusals(t *testing.T) {
	const member, admin = `403 member role required`, `403 admin role required`
	const gone, held = "404 ent: download_record not found", "409 download is held; resolve it via POST /downloads/{id}/resolve"
	const film, show = "404 movie 7 not found", "404 tv show 7 not found"
	const have, haveShow = "409 movie already exists: tmdb_id 50", "409 create tv show: ent: constraint failed: UNIQUE constraint failed: tv_shows.tvdb_id (2067)"
	all := []string{member, admin, gone, "404 delete download record: ent: download_record not found", held, film, "404 movie 8 not found", show, "404 tv show 8 not found", have, haveShow, "422 grab_rejected this search result has expired; search again to grab it", "422 no_quality_profile no quality profile configured", "422 grab_rejected x", "422 no_quality_profile x", "422 grab_rejected no quality profile configured",
		"403 editor role required", "403 request_only role required", "403 request-only role cannot add directly; submit a request instead", "409 create movie: ent: constraint failed: x", "404 not found", "400 member role required"}
	for request, want := range map[string][]string{
		"POST /movies": {member, have, "422 no_quality_profile no quality profile configured"}, "POST /series": {member, haveShow, "422 no_quality_profile no quality profile configured"},
		"PATCH /movies/7": {member, film}, "PATCH /series/7": {member, show},
		"POST /movies/7/grab": {member, film, "422 grab_rejected this search result has expired; search again to grab it"}, "POST /series/7/episodes/8/grab": {member, show, "422 grab_rejected this search result has expired; search again to grab it"}, "POST /series/7/seasons/8/grab": {member, show, "422 grab_rejected this search result has expired; search again to grab it"},
		"POST /activity/queue/7/pause": {admin, gone, held}, "POST /activity/queue/7/resume": {admin, gone, held},
		"POST /torrents":           {admin, "404 no builtin download client configured", "422  download client holds its maximum number of torrents"},
		"DELETE /activity/queue/7": {admin, gone, "404 delete download record: ent: download_record not found", held},
		"GET /auth/me":             nil, "POST /movies/7/search": nil, "DELETE /movies/7": nil,
	} {
		method, path, _ := strings.Cut(request, " ")
		for _, refusal := range all {
			var e hostError
			code, words, _ := strings.Cut(refusal, " ")
			fmt.Sscan(code, &e.status)
			if e.status == 422 {
				e.code, e.body, _ = strings.Cut(words, " ")
			} else {
				e.body = words
			}
			if got := e.known(method, path, nil); got != slices.Contains(want, refusal) {
				t.Errorf("%s: %q known is %t", request, refusal, got)
			}
		}
	}
}

// A start is refused only in the words of Streamline 4.2.0 and 4.3.0, and only for the release that was sent.
func TestKnownReasonsOfARefusedStart(t *testing.T) {
	const film, episode, season = "/movies/7/grab", "/series/7/episodes/8/grab", "/series/7/seasons/8/grab"
	const series, all = episode + season, film + episode + season
	sent := json.RawMessage(`{"title":"Film (2014) [1080p] a+b","download_url":"x"}`)
	for words, want := range map[string]string{
		"Film (2014) [1080p] a+b is already in the download client":                                     all,
		"Film 2014 1080p a+b is already in the download client":                                         "",
		"another release is already in the download client":                                             "",
		"this search result has expired; search again to grab it":                                       all,
		"release contains no wanted episode file: Film (2014) [1080p] a+b":                              series,
		"release contains no wanted file: Film (2014) [1080p] a+b":                                      series,
		"release contains no wanted file":                                                               "",
		"download URL does not belong to a configured indexer":                                          all,
		"download URL does not belong to a configured indexer: unparseable URL":                         all,
		`fetch torrent: download URL does not belong to a configured indexer: unsupported scheme "ftp"`: all,
		"fetch torrent: request to https://tracker.invalid/x failed: transport error":                   all,
		"not enough space on the download disk: needs 3.0 GB, 1.0 GB free with 0.0 GB still downloading and 5.0 GB kept in reserve: Film (2014) [1080p] a+b": all,
		"not enough space on the download disk":                             "",
		"add torrent: download client holds its maximum number of torrents": all,
		`add torrent: torrent name cannot be used in the download path: "a" is already the name of another torrent or of other files there`:                             all,
		`add torrent: torrent name cannot be used in the download path: "../a" is not a plain folder name`:                                                              all,
		"grab pack: fetch torrent: request to https://tracker.invalid/x failed: transport error":                                                                        season,
		"grab pack: not enough space on the download disk: needs 3.0 GB, 1.0 GB free with 0.0 GB still downloading and 5.0 GB kept in reserve: Film (2014) [1080p] a+b": season,
		"grab pack: add torrent: download client holds its maximum number of torrents":                                                                                  season,
		`grab pack: add torrent: torrent name cannot be used in the download path: "../a" is not a plain folder name`:                                                   season,
		"grab pack: release contains no wanted file: Film (2014) [1080p] a+b":                                                                                           season,
		"grab pack: release contains no wanted episode file: Film (2014) [1080p] a+b":                                                                                   season,
		"grab pack: release contains no wanted file: another":                                                                                                           "",
		"grab pack: ":              "",
		"grab pack: anything else": "",
		"fetch torrent: request to <redacted url> failed: transport error":   all,
		"fetch torrent: request to one or two words failed: transport error": "",
		"Gateway failed after successful dispatch":                           "",
		"": "",
	} {
		for _, path := range []string{film, episode, season} {
			e := hostError{status: 422, code: "grab_rejected", body: words}
			if got := e.known("POST", path, sent); got != strings.Contains(want, path) {
				t.Errorf("%s: %q known is %t", path, words, got)
			}
			if e.code = ""; e.known("POST", path, sent) {
				t.Errorf("%s: %q is known without its code", path, words)
			}
		}
	}
}

// accepted is what Streamline answers to the start of film 7.
const accepted = `202 {"movie_id":7,"dispatched_at":"2026-12-25T12:00:00Z"}`

func TestMovieReleasesAndDownload(t *testing.T) {
	good := `{"title":"Film 1080p","download_url":"` + sealed + `","size":3000000000,"seeders":9,"indexer":"x","extra":{"kept":1}}`
	results := []string{
		good,
		`{"title":"big","download_url":"` + sealed + `","size":10000000001,"seeders":1}`,
		`{"title":"none","download_url":"` + sealed + `","size":0,"seeders":1}`,
		`{"title":"rejected","download_url":"` + sealed + `","size":5,"seeders":1,"rejected":true}`,
	}
	at := func(s string) string { return "2026-12-25T12:00:0" + s + "Z" }
	rec := func(id int, title, created string) string {
		return fmt.Sprintf(`{"id":%d,"title":%q,"status":"downloading","progress":0,"created_at":%q,"movie":{"id":7}}`, id, title, created)
	}
	queue := func(refreshed string, items ...string) string {
		return fmt.Sprintf(`200 {"items":[%s],"refreshed_at":%q}`, strings.Join(items, ","), refreshed)
	}
	noHistory := `200 {"items":[],"total":0}`
	for name, tc := range map[string]struct {
		grab    string
		queue   []string
		history string
		id      any
		problem string
	}{
		"found":            {accepted, []string{queue(at("1"), rec(4, "Film 1080p", at("0")), rec(5, "Other", at("0")))}, noHistory, 4.0, ""},
		"stale, then new":  {accepted, []string{queue("2026-12-25T11:59:59Z"), queue(at("5"), rec(4, "Film 1080p", at("0")))}, noHistory, 4.0, ""},
		"always stale":     {accepted, []string{queue("2026-12-25T11:59:59Z", rec(4, "Film 1080p", at("0")))}, noHistory, nil, ""},
		"only an old one":  {accepted, []string{queue(at("1"), rec(4, "Film 1080p", "2026-12-25T11:00:00Z"))}, noHistory, nil, ""},
		"two match":        {accepted, []string{queue(at("1"), rec(4, "Film 1080p", at("0")), rec(5, "Film 1080p", at("0")))}, noHistory, nil, ""},
		"queue unreadable": {accepted, []string{"500 {}"}, noHistory, nil, ""},
		"no history":       {accepted, []string{queue(at("1"), rec(4, "Film 1080p", at("0")))}, "500 {}", nil, ""},
		"no space":         {`422 {"code":"grab_rejected","message":"not enough space on the download disk: needs 3.0 GB, 1.0 GB free with 0.0 GB still downloading and 5.0 GB kept in reserve: Film 1080p"}`, nil, "", nil, "not enough space on the download disk; nothing was started"},
		"duplicate":        {`422 {"code":"grab_rejected","message":"Film 1080p is already in the download client"}`, nil, "", nil, "already exists in the download client"},
		"rejected":         {`422 {"code":"grab_rejected","message":"add torrent: download client holds its maximum number of torrents"}`, nil, "", nil, "rejected this release"},
		"another's reason": {`422 {"code":"grab_rejected","message":"secret reason"}`, nil, "", nil, "check the queue"},
		"another release":  {`422 {"code":"grab_rejected","message":"Film 720p is already in the download client"}`, nil, "", nil, "check the queue"},
		"no answer":        {"", nil, "", nil, "dispatch unconfirmed"},
		"a proxy's page":   {"200 <!doctype html><title>Sign in</title>", nil, "", nil, "check the queue"},
		"other JSON":       {`200 {"error":"sign in"}`, nil, "", nil, "check the queue"},
		"another film":     {strings.Replace(accepted, "7", "8", 1), nil, "", nil, "check the queue"},
		"no time":          {`202 {"movie_id":7}`, nil, "", nil, "check the queue"},
		"redirected":       {"302 ", nil, "", nil, "check the queue"},
		"timed out":        {"408 ", nil, "", nil, "check the queue"},
		"another's 403":    {"403 <html>", nil, "", nil, "check the queue"},
		"another's 404":    {"404 <html>", nil, "", nil, "check the queue"},
		"empty":            {"202 ", nil, "", nil, "check the queue"},
		"web interface":    {shell, nil, "", nil, "check the queue"},
		"unknown words":    {`403 {"message":"policy denied"}`, nil, "", nil, "check the queue"},
		"gone":             {`404 {"message":"movie 7 not found"}`, nil, "", nil, "no longer available"},
	} {
		f := newFake(t, map[string][]string{
			"POST /movies/7/search": {"200 [" + strings.Join(results, ",") + "]"}, "POST /movies/7/grab": {tc.grab},
			"GET /activity/queue": tc.queue, "GET /activity/history?limit=200": {tc.history},
		})
		out, problem := f.tool("search_movie_releases", `{"movie_id":7}`)
		options, _ := out["releases"].([]any)
		if len(options) != 1 {
			t.Fatalf("%s: got %v %q", name, out, problem)
		}
		start := fmt.Sprintf(`{"choice_id":%q,"confirm":true}`, options[0].(map[string]any)["id"])
		if _, problem := f.tool("start_series_download", start); problem == "" {
			t.Errorf("%s: a movie choice started a series", name)
		}
		if _, problem := f.tool("start_movie_download", strings.Replace(start, "true", "false", 1)); problem == "" {
			t.Errorf("%s: started without confirmation", name)
		}
		out, problem = f.tool("start_movie_download", start)
		has(t, problem, tc.problem)
		if tc.problem == "" && (problem != "" || out["download_id"] != tc.id || (tc.id == nil) != (out["note"] != nil)) {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
		for _, c := range f.calls {
			if c.path == "/movies/7/grab" && c.body != good {
				t.Errorf("%s: the release was changed: %s", name, c.body)
			}
		}
		if n := len(f.sent("/grab")); n != 1 {
			t.Errorf("%s: %d starts", name, n)
		}
		if _, problem := f.tool("start_movie_download", start); !strings.Contains(problem, "already used") {
			t.Errorf("%s: a choice worked twice: %q", name, problem)
		}
	}
}

// A download that began after the answer to the start is another one, whatever it is called. Somebody can have removed the
// right one in between, and the card would offer to remove the wrong one.
func TestStartedOnlyBeforeTheAnswer(t *testing.T) {
	const date = "Fri, 25 Dec 2026 12:00:0%d GMT"
	at := func(s string) string { return "2026-12-25T12:00:" + s }
	for name, tc := range map[string]struct {
		dispatched string   // for a film
		dates      []string // for an episode, which has no body
		created    []string
		id         any
	}{
		"film":                          {at("03.25Z"), nil, []string{at("03.2Z")}, 10.0},
		"film, to the nanosecond":       {at("03.250000001Z"), nil, []string{at("03.250000001Z")}, 10.0},
		"film, another zone":            {at("03.25Z"), nil, []string{"2026-12-25T14:00:03.2+02:00"}, 10.0},
		"film, later":                   {at("03.25Z"), nil, []string{at("03.250001Z")}, nil},
		"film, later in another zone":   {at("03.25Z"), nil, []string{"2026-12-25T14:00:04+02:00"}, nil},
		"film, one of each":             {at("03.25Z"), nil, []string{at("04Z"), at("03.2Z")}, 11.0},
		"episode":                       {"", []string{fmt.Sprintf(date, 3)}, []string{at("02.9Z")}, 10.0},
		"episode, in the same second":   {"", []string{fmt.Sprintf(date, 3)}, []string{at("03.999Z")}, 10.0},
		"episode, later":                {"", []string{fmt.Sprintf(date, 3)}, []string{at("04Z")}, nil},
		"episode, one of each":          {"", []string{fmt.Sprintf(date, 3)}, []string{at("04Z"), at("03.2Z")}, 11.0},
		"episode, a later date as well": {"", []string{fmt.Sprintf(date, 9), fmt.Sprintf(date, 3)}, []string{at("05Z")}, nil},
		"episode, no date":              {"", []string{}, []string{at("00Z")}, nil},
		"episode, no readable date":     {"", []string{"yesterday"}, []string{at("00Z")}, nil},
	} {
		what, start, args := `"movie":{"id":7}`, "start_movie_download", `{"movie_id":7}`
		if tc.dispatched == "" {
			what, start, args = `"episode":{"series_id":3,"season":1,"episode":2}`, "start_series_download", `{"series_id":3,"season":1,"episode":2}`
		}
		var rows []string
		for i, created := range tc.created {
			rows = append(rows, fmt.Sprintf(`{"id":%d,"title":"A B","status":"downloading","progress":0,"created_at":%q,%s}`, 10+i, created, what))
		}
		f := newFake(t, map[string][]string{
			"POST /movies/7/search": {"200 [" + found("A B", "") + "]"}, "POST /movies/7/grab": {`202 {"movie_id":7,"dispatched_at":"` + tc.dispatched + `"}`},
			"GET /series/3": {"200 " + fmt.Sprintf(showJSON, 60, "wanted")}, "POST /series/3/episodes/12/search": {`200 {"items":[` + found("A B", "") + `]}`},
			"POST /series/3/seasons/1/release-files": {`200 {"files":[{"size":5}]}`}, "POST /series/3/episodes/12/grab": {"202 "},
			"GET /activity/queue": {fmt.Sprintf(`200 {"items":[%s],"refreshed_at":%q}`, strings.Join(rows, ","), at("09Z"))},
		})
		f.dates = tc.dates
		out, problem := f.tool(strings.Replace(strings.Replace(start, "start", "search", 1), "download", "releases", 1), args)
		if problem != "" {
			t.Fatalf("%s: %s", name, problem)
		}
		out, problem = f.tool(start, fmt.Sprintf(`{"choice_id":%q,"confirm":true}`, out["releases"].([]any)[0].(map[string]any)["id"]))
		if problem != "" || out["download_id"] != tc.id || (tc.id == nil) != (out["note"] != nil) || out["dispatched_at"] == nil {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
	}
}

// The card of the releases needs the name of the film. The text and the list do not, so
// a failed read of it costs neither.
func TestReleasesCarryTheirTitle(t *testing.T) {
	const poster = "https://image.tmdb.org/t/p/w185/a.jpg"
	found := `200 [{"title":"a","size":5,"seeders":1}]`
	for name, tc := range map[string]struct {
		read, poster string
		want         map[string]any
	}{
		"all of it":        {"200 " + fmt.Sprintf(movie, false), poster, map[string]any{"title": "Film", "year": 2014.0, "poster_url": poster}},
		"no poster":        {"200 " + fmt.Sprintf(movie, false), "", map[string]any{"title": "Film", "year": 2014.0}},
		"a foreign poster": {"200 " + fmt.Sprintf(movie, false), "https://evil.test/a.jpg", map[string]any{"title": "Film", "year": 2014.0}},
		"no year":          {`200 {"id":7,"title":"Film","tmdb_id":50}`, "", map[string]any{"title": "Film"}},
		"read fails":       {"500 {}", poster, map[string]any{}},
		"no answer":        {"", poster, map[string]any{}},
		"unreadable":       {"200 <html>", poster, map[string]any{}},
		"another film":     {`200 {"id":8,"title":"Other","tmdb_id":50}`, poster, map[string]any{}},
	} {
		f := newFake(t, map[string][]string{"POST /movies/7/search": {found}, "GET /movies/7": {tc.read}})
		f.posters = map[uint32]string{50: tc.poster}
		_, out := f.post(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_movie_releases","arguments":{"movie_id":7}}}`, nil)
		result := out["result"].(map[string]any)
		data, _ := result["structuredContent"].(map[string]any)
		if rows, _ := data["releases"].([]any); len(rows) != 1 {
			t.Fatalf("%s: %v", name, result)
		}
		delete(data, "releases")
		if !maps.Equal(data, tc.want) {
			t.Errorf("%s: got %v", name, data)
		}
		var text map[string]any
		if err := json.Unmarshal([]byte(result["content"].([]any)[0].(map[string]any)["text"].(string)), &text); err != nil || len(text) != 1 || text["releases"] == nil {
			t.Errorf("%s: the text is %v", name, text)
		}
	}
	f := newFake(t, map[string][]string{"GET /series/3": {"200 " + strings.Replace(fmt.Sprintf(showJSON, 60, "wanted"), `"title":"Show"`, `"title":"Show","year":2008`, 1)}, "POST /series/3/seasons/1/search": {`200 {"items":[]}`}})
	if out, problem := f.tool("search_series_releases", `{"series_id":3,"season":1}`); out["series_title"] != "Show" || out["year"] != 2008.0 {
		t.Errorf("got %v %q", out, problem)
	}
}

// Streamline tells a poster in the title search only, so that one keeps it for later.
func TestTitleSearchKeepsPosters(t *testing.T) {
	const poster = "https://image.tmdb.org/t/p/w185/a.jpg"
	answers := map[string][]string{"GET /search/movie?q=film": {`200 [{"title":"Film","tmdb_id":50,"poster_url":"` + poster + `"},{"title":"B","tmdb_id":51,"poster_url":"https://evil.test/a.jpg"},{"title":"C","tmdb_id":52}]`}}
	f := newFake(t, answers)
	if _, problem := f.tool("search_movie_titles", `{"query":"film"}`); problem != "" || !maps.Equal(f.posters, map[uint32]string{50: poster}) {
		t.Errorf("kept %v %q", f.posters, problem)
	}
	f.brokenSwitch = true
	if out, problem := f.tool("search_movie_titles", `{"query":"film"}`); problem != "" || len(out["movies"].([]any)) != 3 {
		t.Errorf("a store that fails spoils the search: %v %q", out, problem)
	}
}

func TestChoiceBelongsToKeyAndExpires(t *testing.T) {
	setup := func() (*fakeHost, string) {
		f := newFake(t, map[string][]string{"POST /movies/7/search": {`200 [{"title":"a","size":5,"seeders":1}]`}})
		out, _ := f.tool("search_movie_releases", `{"movie_id":7}`)
		return f, out["releases"].([]any)[0].(map[string]any)["id"].(string)
	}
	f, id := setup()
	_, out := f.post(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"start_movie_download","arguments":{"choice_id":"`+id+`","confirm":true}}}`,
		map[string][]string{"X-Api-Key": {"key-2"}})
	if out["result"].(map[string]any)["isError"] != true || f.called("POST", "/movies/7/grab") {
		t.Error("another key used the choice")
	}
	f, id = setup()
	f.clock = f.clock.Add(choiceLifetime)
	if _, problem := f.tool("start_movie_download", `{"choice_id":"`+id+`","confirm":true}`); !strings.Contains(problem, "expired") {
		t.Errorf("an expired choice worked: %q", problem)
	}
}

func TestOptionLimits(t *testing.T) {
	many := "200 [" + strings.TrimSuffix(strings.Repeat(`{"title":"a","size":5,"seeders":1},`, 40), ",") + "]"
	f := newFake(t, map[string][]string{"POST /movies/7/search": {many}})
	if out, _ := f.tool("search_movie_releases", `{"movie_id":7}`); len(out["releases"].([]any)) != 15 {
		t.Errorf("got %v", out)
	}
	for _, room := range []int{2, 0} { // a list cut short is refused as well
		for i := 0; len(f.store) < maxChoices-room; i++ {
			f.store[fmt.Sprint(i)] = choice{}
		}
		_, problem := f.tool("search_movie_releases", `{"movie_id":7}`)
		has(t, problem, "too many pending choices")
	}
	f = newFake(t, map[string][]string{"POST /movies/7/search": {`502 {"code":"indexers_unavailable"}`}})
	_, problem := f.tool("search_movie_releases", `{"movie_id":7}`)
	has(t, problem, "not known whether")
}

const showJSON = `{"id":3,"title":"Show","tvdb_id":%d,"monitored":false,"seasons":[{"number":1,"episodes":[
 {"id":12,"number":2,"title":"Two","status":"%s","air_date":"2020-01-08"},{"id":11,"number":1,"status":"wanted","air_date":"2020-01-01"},
 {"id":13,"number":3,"status":"available","air_date":"2020-01-15"},{"id":14,"number":4,"status":"wanted","air_date":"2027-01-01"},
 {"id":15,"number":5,"status":"wanted"}]}]}`

func TestSeriesDownload(t *testing.T) {
	good, moved, other := "200 "+fmt.Sprintf(showJSON, 60, "wanted"), "200 "+fmt.Sprintf(showJSON, 60, "available"), "200 "+fmt.Sprintf(showJSON, 61, "wanted")
	small := `200 {"files":[{"path":"a","size":4000000000},{"path":"b","size":6000000000}],"episodes":[]}`
	for name, tc := range map[string]struct {
		episode string
		after   string
		files   string
		grab    string
		want    string
	}{
		"season":            {``, good, small, "/series/3/seasons/1/grab", ""},
		"episode":           {`,"episode":2`, good, small, "/series/3/episodes/12/grab", ""},
		"targets changed":   {``, moved, small, "", "wanted episodes have changed"},
		"another identity":  {``, other, small, "", "wanted episodes have changed"},
		"recheck fails":     {``, "500 {}", small, "", "could not re-check"},
		"too large":         {``, good, `200 {"files":[{"size":4000000000},{"size":6000000001}]}`, "", "10 GB"},
		"overflow":          {``, good, `200 {"files":[{"size":9223372036854775807},{"size":9223372036854775807}]}`, "", "10 GB"},
		"no files":          {``, good, `200 {"files":[]}`, "", "10 GB"},
		"size missing":      {``, good, `200 {"files":[{"path":"a"}]}`, "", "10 GB"},
		"files unavailable": {``, good, `422 {"code":"files_unavailable"}`, "", "10 GB"},
	} {
		path := "/series/3/seasons/1/search"
		if tc.episode != "" {
			path = "/series/3/episodes/12/search"
		}
		f := newFake(t, map[string][]string{
			"GET /series/3": {good, tc.after}, "POST " + path: {`200 {"items":[{"title":"Show S01","download_url":"` + sealed + `","size":50,"seeders":2}]}`},
			"POST /series/3/seasons/1/release-files": {tc.files}, "POST " + tc.grab: {"202 "},
			"GET /activity/queue":             {`200 {"items":[{"id":9,"title":"Show S01","created_at":"2026-12-25T12:00:00Z","episode":{"series_id":3,"season":1,"episode":2}}],"refreshed_at":"2026-12-25T12:00:01Z"}`},
			"GET /activity/history?limit=200": {`200 {"items":[],"total":0}`},
		})
		out, problem := f.tool("search_series_releases", `{"series_id":3,"season":1`+tc.episode+`}`)
		if problem != "" {
			t.Fatalf("%s: %s", name, problem)
		}
		id := out["releases"].([]any)[0].(map[string]any)["id"]
		out, problem = f.tool("start_series_download", fmt.Sprintf(`{"choice_id":%q,"confirm":true}`, id))
		has(t, problem, tc.want)
		if tc.want == "" && (problem != "" || out["download_id"] != 9.0) {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
		if tc.want != "" {
			for _, c := range f.calls {
				if strings.HasSuffix(c.path, "/grab") {
					t.Errorf("%s: dispatched", name)
				}
			}
		}
	}
	// A season's start is answered with 202 and no body, so nothing else is a start.
	for _, answer := range []string{"200 <!doctype html><title>Sign in</title>", `202 {"error":"sign in"}`, "200 ", "302 ", "403 <html>", "", shell, `422 {"code":"grab_rejected","message":"x"}`} {
		f := newFake(t, map[string][]string{
			"GET /series/3": {good}, "POST /series/3/seasons/1/search": {`200 {"items":[{"title":"Show S01","size":50}]}`},
			"POST /series/3/seasons/1/release-files": {small}, "POST /series/3/seasons/1/grab": {answer},
		})
		out, _ := f.tool("search_series_releases", `{"series_id":3,"season":1}`)
		start := fmt.Sprintf(`{"choice_id":%q,"confirm":true}`, out["releases"].([]any)[0].(map[string]any)["id"])
		_, problem := f.tool("start_series_download", start)
		has(t, problem, "dispatch unconfirmed, check the queue")
		_, problem = f.tool("start_series_download", start)
		has(t, problem, "already used")
		if n := len(f.sent("/grab")); n != 1 {
			t.Errorf("%q: %d starts", answer, n)
		}
	}
	// What a season is refused for, in the words of 4.2.0 and of 4.3.0.
	for words, want := range map[string]string{
		"grab pack: release contains no wanted episode file: Show S01":                                                                                    "the release holds no wanted episode; nothing was started",
		"grab pack: release contains no wanted file: Show S01":                                                                                            "the release holds no wanted episode; nothing was started",
		"grab pack: add torrent: download client holds its maximum number of torrents":                                                                    "Streamline rejected this release; nothing was started, choose another",
		"grab pack: not enough space on the download disk: needs 6.5 GB, 1.0 GB free with 0.0 GB still downloading and 10.0 GB kept in reserve: Show S01": "not enough space on the download disk; nothing was started",
		"Show S01 is already in the download client":                                                                                                      "release already exists in the download client",
		"this search result has expired; search again to grab it":                                                                                         "the release link has expired; search again",
	} {
		f := newFake(t, map[string][]string{
			"GET /series/3": {good}, "POST /series/3/seasons/1/search": {`200 {"items":[{"title":"Show S01","size":50}]}`},
			"POST /series/3/seasons/1/release-files": {small}, "POST /series/3/seasons/1/grab": {`422 {"code":"grab_rejected","message":"` + words + `"}`},
		})
		out, _ := f.tool("search_series_releases", `{"series_id":3,"season":1}`)
		_, problem := f.tool("start_series_download", fmt.Sprintf(`{"choice_id":%q,"confirm":true}`, out["releases"].([]any)[0].(map[string]any)["id"]))
		has(t, problem, want)
	}
	for _, in := range []string{`{"series_id":3,"season":1,"episode":3}`, `{"series_id":3,"season":1,"episode":4}`, `{"series_id":3,"season":1,"episode":5}`, `{"series_id":3,"season":9}`} {
		if _, problem := newFake(t, map[string][]string{"GET /series/3": {good}}).tool("search_series_releases", in); !strings.Contains(problem, "no aired episode is wanted") {
			t.Errorf("%s: got %q", in, problem)
		}
	}
}

func TestBothTitleSearchesTakeTheSameYear(t *testing.T) {
	var tools []struct {
		Name        string
		InputSchema struct{ Properties map[string]map[string]any }
	}
	if err := json.Unmarshal(toolsJSON, &tools); err != nil {
		t.Fatal(err)
	}
	years := map[string]map[string]any{}
	for _, tool := range tools {
		years[tool.Name] = tool.InputSchema.Properties["year"]
	}
	if a, b := years["search_movie_titles"], years["search_series_titles"]; a["maximum"] != 9999.0 || !maps.Equal(a, b) {
		t.Errorf("%v and %v", a, b)
	}
}

func TestSeriesDetails(t *testing.T) {
	list := `200 {"items":[{"id":3,"tvdb_id":60,"monitored":true}],"total":1}`
	f := newFake(t, map[string][]string{"GET /series?page=1&limit=100": {list}, "GET /series/3": {"200 " + fmt.Sprintf(showJSON, 60, "wanted")},
		"GET /series/lookup/77": {`200 {"season_count":4,"episode_count":30}`}})
	out, _ := f.tool("get_series_details", `{"tvdb_id":60}`)
	if e := out["entries"].([]any); len(e) != 1 || e[0].(map[string]any)["count"] != 5.0 {
		t.Errorf("got %v", out)
	}
	out, _ = f.tool("get_series_details", `{"tvdb_id":60,"season":1,"offset":4}`)
	if e := out["entries"].([]any); len(e) != 1 {
		t.Errorf("got %v", out)
	}
	out, _ = f.tool("get_series_details", `{"tvdb_id":77}`)
	if _, ok := out["entries"]; ok || out["season_count"] != 4.0 {
		t.Errorf("got %v", out)
	}
	_, problem := f.tool("get_series_details", `{"tvdb_id":77,"season":1}`)
	has(t, problem, "only for a series in the library")
}

func TestDownloadStatus(t *testing.T) {
	empty := `200 {"items":[],"refreshed_at":"2026-12-25T12:00:00Z"}`
	stale := `200 {"items":[],"refreshed_at":"2026-12-25T11:59:59Z"}`
	one := `200 {"items":[{"id":4,"title":"a","status":"downloading","progress":0.5,"movie":{"id":7}}],"refreshed_at":"2026-12-25T12:00:03Z"}`
	first, second := "GET /activity/history?limit=200", "GET /activity/history?cursor=c&limit=200"
	done := `200 {"items":[{"id":4,"title":"a","status":"completed","updated_at":"2026-12-25T11:00:00Z","imported_at":"2026-12-25T11:00:00Z","movie":{"id":7}}],"total":2}`
	for name, tc := range map[string]struct {
		answers map[string][]string
		status  any
		problem string
	}{
		"queued":             {map[string][]string{"GET /activity/queue": {one}}, "downloading", ""},
		"on the second page": {map[string][]string{"GET /activity/queue": {empty}, first: {`200 {"items":[{"id":1}],"next_cursor":"c","total":2}`}, second: {done}}, "completed", ""},
		"not found":          {map[string][]string{"GET /activity/queue": {empty}, first: {`200 {"items":[],"total":0}`}}, nil, "not found or history expired"},
		"stale queue":        {map[string][]string{"GET /activity/queue": {stale, stale, one}, first: {`200 {"items":[],"total":0}`}}, "downloading", ""},
		"queue never fresh":  {map[string][]string{"GET /activity/queue": {stale}, first: {`200 {"items":[],"total":0}`}}, nil, "could not read"},
		"queue fails":        {map[string][]string{"GET /activity/queue": {"500 {}"}}, nil, "could not read"},
		"history fails":      {map[string][]string{"GET /activity/queue": {empty}, first: {"500 {}"}}, nil, "could not read"},
		"second page fails":  {map[string][]string{"GET /activity/queue": {empty}, first: {`200 {"items":[{"id":1}],"next_cursor":"c","total":2}`}, second: {"500 {}"}}, nil, "could not read"},
		"history cut short":  {map[string][]string{"GET /activity/queue": {empty}, first: {`200 {"items":[{"id":1}],"total":2}`}}, nil, "changed while"},
		"history no items":   {map[string][]string{"GET /activity/queue": {empty}, first: {`200 {}`}}, nil, "could not be read"},
	} {
		out, problem := newFake(t, tc.answers).tool("download_status", `{"download_id":4}`)
		has(t, problem, tc.problem)
		if tc.problem == "" && (problem != "" || out["status"] != tc.status) {
			t.Errorf("%s: got %v %q", name, out, problem)
		}
		if tc.status == "completed" && out["jellyfin"] != "unknown" {
			t.Errorf("%s: jellyfin is %v", name, out["jellyfin"])
		}
	}
	// The host sends an empty movie with every record that is not a movie's.
	tv := strings.Replace(done, `"movie":{"id":7}`, `"movie":{"id":0,"title":"","tmdb_id":0},"episode":{"series_id":3,"season":1,"episode":2}`, 1)
	out, problem := newFake(t, map[string][]string{"GET /activity/queue": {empty}, first: {tv}}).tool("download_status", `{"download_id":4}`)
	if out["jellyfin"] != "not_applicable" {
		t.Errorf("TV: got %v %q", out, problem)
	}
}

func TestControlDownload(t *testing.T) {
	const unknown = "it is not known whether the download was paused"
	for answer, want := range map[string]string{
		"204 ": "", "200 <html>": unknown, `200 {"ok":true}`: unknown, "200 ": unknown, "500 {}": unknown, "": unknown, "307 ": unknown + " (something else answered in Streamline's place (HTTP 307))", "404 <html>": unknown, "409 ": unknown, gone404: "download was not found", held409: "held for an import decision",
		`403 {"message":"policy denied"}`: unknown + " (a refusal came that Streamline is not known to give (HTTP 403)", `404 {"message":"x"}`: unknown,
		`403 {"message":"admin role required"}`: "admin role required", "403 this API key is read-only": "read-only",
	} {
		out, problem := newFake(t, map[string][]string{"POST /activity/queue/4/pause": {answer}, "GET /activity/queue": {queued200(entry(4, "a", "downloading", 0))}}).tool("control_download", `{"id":4,"action":"pause"}`)
		has(t, problem, want)
		if want == "" && out["action"] != "pause" {
			t.Errorf("got %v %q", out, problem)
		}
	}
	if _, problem := newFake(t, map[string][]string{}).tool("control_download", `{"id":4,"action":"cancel"}`); problem == "" {
		t.Error("an unknown action was accepted")
	}
}

func TestSlowHostIsNotDispatched(t *testing.T) {
	f := newFake(t, map[string][]string{})
	h := &host{server: f.server(), started: f.clock.Add(-grabBudget - time.Second)}
	if _, _, err := h.grab("/movies/7/grab", &choice{}); err == nil || len(f.calls) != 0 {
		t.Error("dispatched with too little time left")
	}
}
