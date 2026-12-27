package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// Which episodes the name of a release has, for a download that is filed under S02E07.
func TestEpisodesOfARelease(t *testing.T) {
	for title, want := range map[string]string{
		"Show S02E07 1080p":                   "2x7",
		"Show.S02E07E08.1080p":                "2x7 2x8",
		"Show S02E07-E09 1080p":               "2x7 2x8 2x9",
		"Show S02E07-09 1080p":                "2x7 2x8 2x9",
		"Show.S02E07-08":                      "2x7 2x8",
		"Show S02E07 - S02E09":                "2x7 2x8 2x9",
		"Show S02E07+E09":                     "2x7 2x9",
		"Show S02E07 & E09 WEB":               "2x7 2x9",
		"Show S02 E07 E08":                    "2x7 2x8",
		"Show S2E1-8 of 13 [1080p]":           "2x1 2x2 2x3 2x4 2x5 2x6 2x7 2x8",
		"Show 2x07-08":                        "2x7 2x8",
		"Show 2x07-2x08":                      "2x7 2x8",
		"show s02e07e08e09":                   "2x7 2x8 2x9",
		"Show S02E13-S03E02":                  "2x13 2x7 3x2",
		"Show S02E07-1080p":                   "2x7",
		"Show S02E07-720p-GROUP":              "2x7",
		"Show S02E07-10bit":                   "2x7",
		"Show S02E07-x264-GROUP":              "2x7",
		"Show S02E07.264-GROUP":               "2x7",
		"Show S02E07 08 Street":               "2x7",
		"Show S02E07-2160p":                   "2x7",
		"Show S02E07-2024":                    "2x7",
		"Show S02E07 E-AC3":                   "2x7",
		"Show S02E09-02":                      "2x2 2x7 2x9", // no order of a list, so only these two are known
		"Show S02 Complete":                   "2x7",
		"Show 1920x1080":                      "2x7",
		"Show.S02E07.DD5.1x264-GROUP":         "2x7",
		"Show S02E07E08 16x9":                 "2x7 2x8",
		"Show 2x05-08":                        "2x5 2x6 2x7 2x8",
		"Episode without a number":            "2x7",
		"Сериал S02E07-08 из 13 | D | WEB-DL": "2x7 2x8",
	} {
		r := record{Title: title}
		r.Episode = &struct {
			Show    string `json:"show_title"`
			Series  uint32 `json:"series_id"`
			Season  uint16 `json:"season"`
			Episode uint16 `json:"episode"`
			Scope   string `json:"scope"`
		}{Series: 3, Season: 2, Episode: 7, Scope: "episode"}
		var got []string
		for at := range maps.Keys(r.episodes()) {
			got = append(got, fmt.Sprintf("%dx%d", at.season, at.episode))
		}
		slices.Sort(got)
		if strings.Join(got, " ") != want {
			t.Errorf("%s: got %v, want %s", title, got, want)
		}
	}
}

// The files of another episode can go with a download as well. What is known is refused like for one title, what is
// not known is only told, or cancelling would be useless in any series.
func TestCancelBesideAnotherEpisode(t *testing.T) {
	tv := func(row string, title string, season, episode int) string {
		row = strings.Replace(row, `"movie":{"id":7,"title":"Film"}`, fmt.Sprintf(`"movie":{"id":0},"episode":{"series_id":3,"season":%d,"episode":%d,"scope":"episode"}`, season, episode), 1)
		return strings.NewReplacer(`"Twin"`, fmt.Sprintf("%q", title)).Replace(row)
	}
	const (
		none, imported = `404 {"message":"no builtin download client configured"}`, `,"imported_at":"2026-12-20T12:00:00Z"`
		done, failed   = "NOT_CANCELLABLE: another download of this title has finished", "another download of this title (id 8) has failed"
		unsure, left   = "another download of this title (id 8) is unfinished", "another download of this title (id 8) left the queue"
	)
	inClient, own := func(name, status string, progress float64) string {
		return fmt.Sprintf(`200 {"items":[{"hash":"h4","name":"Season 2"},{"hash":"h8","name":%q,"status":%q,"progress":%g,"size":9}],"pending_removals":[]}`, name, status, progress)
	}, strings.Replace(external, "transmission", "builtin", 1)
	runs, over := tv(entry(8, "Twin", "downloading", .5), "Show S02E08", 2, 8), tv(entry(8, "Twin", "downloading", 1), "Show S02E08", 2, 8)
	two := func(row string) string { return tv(row, "Show S02E07E08", 2, 8) }
	for name, tc := range map[string]struct {
		title    string // of the one that is cancelled, S02E07
		queue    string // the other one, "" when it is not there
		history  []string
		clients  string
		torrents []string
		want     string // "" for cancelled
		shared   string
		steps    string
	}{
		// Any other client: nobody tells the names.
		"runs":                      {"Show S02E07", runs, nil, external, nil, "", "season", "pause DELETE"},
		"finished":                  {"Show S02E07", over, nil, external, nil, "", "season", "pause DELETE"},
		"silent":                    {"Show S02E07", tv(unread(8, "Twin", "downloading", .5), "Show S02E08", 2, 8), nil, external, nil, "", "season", "pause DELETE"},
		"its import failed":         {"Show S02E07", "", []string{history200(tv(past(8, "failed", ""), "Show S02E08", 2, 8))}, external, nil, "", "season", "pause DELETE"},
		"failed without files":      {"Show S02E07", "", []string{history200(tv(past(8, "failed", `,"retryable":false`), "Show S02E08", 2, 8))}, external, nil, "", "", "pause DELETE"},
		"failed, made up for since": {"Show S02E07", "", []string{history200(tv(past(9, "completed", `,"imported_at":"2026-12-21T12:00:00Z"`), "Show S02E08", 2, 8), tv(past(8, "failed", ""), "Show S02E08", 2, 8))}, external, nil, "", "", "pause DELETE"},
		"imported":                  {"Show S02E07", "", []string{history200(tv(past(8, "completed", imported), "Show S02E08", 2, 8))}, external, nil, "", "", "pause DELETE"},
		"another season":            {"Show S02E07", tv(entry(8, "Twin", "downloading", 1), "Show S03E07", 3, 7), nil, external, nil, "", "", "pause DELETE"},
		"another series":            {"Show S02E07", strings.Replace(over, `"series_id":3`, `"series_id":5`, 1), nil, external, nil, "", "", "pause DELETE"},
		"uploaded":                  {"Show S02E07", strings.Replace(over, `"status"`, `"uploaded":true,"status"`, 1), nil, external, nil, "", "", "pause DELETE"},
		// The names of the releases tell.
		"both episodes in one":           {"Show S02E07", two(entry(8, "Twin", "downloading", 1)), nil, external, nil, done, "", ""},
		"both episodes in one, silent":   {"Show S02E07", two(unread(8, "Twin", "downloading", .5)), nil, external, nil, unsure, "", ""},
		"both episodes in one, runs":     {"Show S02E07", two(entry(8, "Twin", "downloading", .5)), nil, external, nil, "", "unknown", "pause DELETE"},
		"both episodes in one, failed":   {"Show S02E07", "", []string{history200(two(past(8, "failed", "")))}, external, nil, failed, "", ""},
		"both episodes in one, imported": {"Show S02E07", "", []string{history200(two(past(8, "completed", imported)))}, external, nil, "", "imported", "pause DELETE"},
		"this one has both, finished":    {"Show S02E07-E08", over, nil, external, nil, done, "", ""},
		"this one has others":            {"Show S02E05-07", over, nil, external, nil, "", "season", "pause DELETE"},
		"the same torrent, finished":     {"Show S02E07", strings.Replace(over, `"h8"`, `"H4"`, 1), nil, external, nil, done, "", ""},
		"the same torrent, imported":     {"Show S02E07", "", []string{history200(strings.Replace(tv(past(8, "completed", imported), "Show S02E08", 2, 8), `"h8"`, `"h4"`, 1))}, external, nil, "", "imported", "pause DELETE"},
		// The built-in client tells the names on disk.
		"one name, finished":          {"Show S02E07", over, nil, own, []string{inClient("Season 2", "seeding", 1)}, done, "", ""},
		"one name, another season":    {"Show S02E07", tv(entry(8, "Twin", "downloading", .5), "Show S03E07", 3, 7), nil, own, []string{inClient("season 2", "seeding", 1)}, done, "", ""},
		"one name, being checked":     {"Show S02E07", runs, nil, own, []string{inClient("Season 2", "checking", .5)}, unsure, "", ""},
		"one name, runs":              {"Show S02E07", runs, nil, own, []string{inClient("Season 2", "downloading", .5)}, "", "same", "pause DELETE"},
		"one name, finishes meantime": {"Show S02E07", runs, nil, own, []string{inClient("Season 2", "downloading", .5), inClient("Season 2", "seeding", 1)}, done, "", "pause resume"},
		"one name, unread meantime":   {"Show S02E07", tv(unread(8, "Twin", "downloading", .5), "Show S02E08", 2, 8), nil, own, []string{inClient("Season 2", "downloading", .5), "500 {}"}, unsure, "", "pause resume"},
		"one name, failed":            {"Show S02E07", "", []string{history200(tv(past(8, "failed", ""), "Show S02E08", 2, 8))}, own, []string{inClient("Season 2", "seeding", 1)}, failed, "", ""},
		"one name, imported":          {"Show S02E07", "", []string{history200(tv(past(8, "completed", imported), "Show S02E08", 2, 8))}, own, []string{inClient("Season 2", "seeding", 1)}, "", "imported", "pause DELETE"},
		"one name, leaves":            {"Show S02E07", "leaves", nil, own, []string{inClient("Season 2", "downloading", .5)}, left, "", "pause resume"},
		"other names":                 {"Show S02E07", over, nil, own, []string{inClient("S02E08.mkv", "seeding", 1)}, "", "", "pause DELETE"},
		"names unread":                {"Show S02E07", over, nil, own, []string{"500 {}"}, "", "season", "pause DELETE"},
	} {
		first, last := []string{tv(entry(4, "Twin", "downloading", .5), tc.title, 2, 7)}, []string{tv(entry(4, "Twin", "paused", .5), tc.title, 2, 7)}
		if tc.queue == "leaves" {
			first = append(first, runs)
		} else if tc.queue != "" {
			first, last = append(first, tc.queue), append(last, tc.queue)
		}
		if tc.history == nil {
			tc.history = []string{nothing}
		}
		if tc.torrents == nil {
			tc.torrents = []string{none}
		}
		before := queued200(first...)
		if tc.queue == "leaves" { // Streamline has given nothing newer for a while, so another queue is read at the stop
			before = strings.Replace(before, soon, "2026-12-25T11:59:50Z", 1)
		}
		f := newFake(t, map[string][]string{"GET /activity/queue": {before, queued200(last...)}, pause: {"204 "}, "POST /activity/queue/4/resume": {"204 "}, "DELETE /activity/queue/4": {"204 "},
			clients: {tc.clients}, "GET /torrents": tc.torrents, hist: tc.history,
			"GET /torrents/h4": {`200 {"hash":"h4","status":"downloading","progress":0.5,"size":9,"files":[{}]}`, `200 {"hash":"h4","status":"paused","progress":0.5,"size":9,"files":[{}]}`}})
		out, problem := f.tool("cancel_download", `{"id":4,"confirm":true}`)
		has(t, problem, tc.want)
		shared, _ := out["shared_files"].(string)
		note, _ := out["note"].(string)
		if (tc.want == "") != (out["status"] == "cancelled") || shared != tc.shared || f.changes() != tc.steps || strings.Contains(note, "whether download 8, of another episode of this season, had files in common") != (shared == "season") {
			t.Errorf("%s: got %v %q, sent %q", name, out, problem, f.changes())
		}
	}
}

// The same for a replacement: the person is told before the choice, and in the answer.
func TestReplaceBesideAnotherEpisode(t *testing.T) {
	tv := func(row string, title string, episode int) string {
		return strings.Replace(row, `"movie":{"id":7,"title":"Film"}`, fmt.Sprintf(`"movie":{"id":0},"episode":{"show_title":"Show","series_id":3,"season":1,"episode":%d,"scope":"episode"}`, episode), 1)
	}
	old, stopped, fresh := tv(entry(4, "Show S01E02", "downloading", .5), "", 2), tv(entry(4, "Show S01E02", "paused", .5), "", 2), tv(entry(8, "Show New", "downloading", 0), "", 2)
	for title, tc := range map[string]struct {
		before string // in the note of the alternatives
		status any
		also   string
	}{
		"Show S01E03":    {"The same goes for the downloads of other episodes of this season.", "replaced", "[season]"},
		"Show S01E02E03": {"", nil, "<nil>"},
	} {
		other := tv(entry(9, title, "downloading", 1), "", 3)
		f := alternatives(t, map[string][]string{"GET /activity/queue": {queued200(old, other)}, "GET /series/3": {`200 {"id":3,"tvdb_id":60,"title":"Show","year":2024,"seasons":[{"number":1,"episodes":[{"id":12,"number":2,"has_file":false}]}]}`},
			"POST /series/3/episodes/12/search": {`200 {"items":[` + found("Show New", "") + `]}`}, "POST /series/3/seasons/1/release-files": {`200 {"files":[{"size":5}]}`},
			"POST /series/3/episodes/12/grab": {"202 "}, "DELETE /activity/queue/4": {"204 "}})
		out, problem := f.tool("download_alternatives", `{"id":4}`)
		note, _ := out["note"].(string)
		has(t, note, "does not say which files")
		if strings.Contains(note, "other episodes") != (tc.before != "") {
			t.Errorf("%s: %v %q", title, out, problem)
		}
		id := out["releases"].([]any)[0].(map[string]any)["id"]
		f.answers["GET /activity/queue"] = []string{queued200(old, other), queued200(old, other, fresh), queued200(stopped, other, fresh)}
		out, problem = f.tool("replace_download", fmt.Sprintf(`{"id":4,"choice_id":%q,"confirm":true}`, id))
		if out["status"] != tc.status || fmt.Sprint(out["also_shared"]) != tc.also || (tc.status == nil) != strings.HasPrefix(problem, "NOT_REPLACEABLE: another download of this title has finished") || f.called("POST", "/series/3/episodes/12/grab") != (tc.status != nil) {
			t.Errorf("%s: got %v %q", title, out, problem)
		}
	}
}
