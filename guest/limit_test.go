package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// limited sets the size limit, or takes the setting away.
func (f *fakeHost) limited(gb string) *fakeHost {
	delete(f.settings, limitSetting)
	if gb != "" {
		f.settings[limitSetting] = json.RawMessage(gb)
	}
	return f
}

// The default, a small and a large one: exactly the limit is let through, a byte more is not.
func TestSizeLimitOfASearch(t *testing.T) {
	const gb = 1_000_000_000
	for setting, limit := range map[string]int64{"": 10, "1": 1, "25": 25, "1000": 1000} {
		size := func(name string, n int64, more string) string {
			return fmt.Sprintf(`{"title":%q,"size":%d,"seeders":1%s}`, name, n, more)
		}
		list := "[" + strings.Join([]string{size("below", limit*gb-1, ""), size("at", limit*gb, ""), size("above", limit*gb+1, ""), size("far above", limit*gb*3, ""),
			size("zero", 0, ""), size("negative", -5, ""), size("large and refused", limit*gb+1, `,"rejected":true`)}, ",") + "]"
		for tool, f := range map[string]*fakeHost{
			`search_movie_releases {"movie_id":7}`:              newFake(t, map[string][]string{"POST /movies/7/search": {"200 " + list}}),
			`search_series_releases {"series_id":3,"season":1}`: newFake(t, map[string][]string{"GET /series/3": {"200 " + fmt.Sprintf(showJSON, 60, "wanted")}, "POST /series/3/seasons/1/search": {`200 {"items":` + list + `}`}}),
		} {
			name, in, _ := strings.Cut(tool, " ")
			out, problem := f.limited(setting).tool(name, in)
			var got []string
			for _, r := range out["releases"].([]any) {
				got = append(got, r.(map[string]any)["title"].(string))
			}
			if problem != "" || !slices.Equal(got, []string{"below", "at"}) {
				t.Errorf("%s with %q: %v %q", name, setting, got, problem)
			}
			left, _ := out["left_out_by_size"].(map[string]any)
			if left["limit_gb"] != float64(limit) || left["larger"] != 2.0 || left["unknown_size"] != 2.0 {
				t.Errorf("%s with %q: left out %v", name, setting, left)
			}
			note, _ := left["note"].(string)
			has(t, note, fmt.Sprintf("larger than the limit of %d GB were left out: 2", limit))
			has(t, note, "Releases of unknown size were left out: 2")
			has(t, note, `"max_release_gb" in the settings of the extension "mcp" in Streamline's configuration file`)
		}
	}
	// Nothing is said of a limit that left nothing out, nor of who can change it when that would not help.
	f := newFake(t, map[string][]string{"POST /movies/7/search": {`200 [{"title":"a","size":5}]`, `200 [{"title":"a","size":0}]`}})
	if out, _ := f.tool("search_movie_releases", `{"movie_id":7}`); out["left_out_by_size"] != nil {
		t.Errorf("got %v", out)
	}
	out, _ := f.tool("search_movie_releases", `{"movie_id":7}`)
	if note := fmt.Sprint(out["left_out_by_size"]); strings.Contains(note, limitSetting) || !strings.Contains(note, "of unknown size were left out: 1") {
		t.Errorf("got %v", note)
	}
	// Those after the fifteenth option count as well.
	many := strings.Repeat(`{"title":"a","size":5},`, 15)
	out, _ = newFake(t, map[string][]string{"POST /movies/7/search": {"200 [" + many + `{"title":"b","size":5},{"title":"c","size":10000000001}]`}}).tool("search_movie_releases", `{"movie_id":7}`)
	if left, _ := out["left_out_by_size"].(map[string]any); left["larger"] != 1.0 || len(out["releases"].([]any)) != 15 {
		t.Errorf("got %v", out)
	}
}

// What was stored under one limit is held against the one that is set when it is used.
func TestSizeLimitOfAStoredChoice(t *testing.T) {
	setup := func(before string) (*fakeHost, string) {
		f := newFake(t, map[string][]string{"POST /movies/7/search": {`200 [{"title":"a","size":20000000000}]`}, "POST /movies/7/grab": {accepted},
			"GET /activity/queue": {`200 {"items":[],"refreshed_at":"2026-12-25T12:00:00Z"}`}, "GET /activity/history?limit=200": {`200 {"items":[],"total":0}`}})
		out, _ := f.limited(before).tool("search_movie_releases", `{"movie_id":7}`)
		return f, fmt.Sprintf(`{"choice_id":%q,"confirm":true}`, out["releases"].([]any)[0].(map[string]any)["id"])
	}
	for after, limit := range map[string]string{"": "10 GB", "19": "19 GB"} {
		f, in := setup("25")
		_, problem := f.limited(after).tool("start_movie_download", in)
		has(t, problem, "larger than the limit of "+limit+", nothing was started")
		has(t, problem, changeLimit)
		if f.called("POST", "/movies/7/grab") {
			t.Error("dispatched over the limit")
		}
	}
	f, in := setup("25")
	if _, problem := f.limited("20").tool("start_movie_download", in); problem != "" || !f.called("POST", "/movies/7/grab") {
		t.Errorf("exactly the limit was refused: %q", problem)
	}
	// A chat cannot move it.
	f, in = setup("25")
	_, problem := f.limited("").tool("start_movie_download", strings.TrimSuffix(in, "}")+`,"max_release_gb":1000}`)
	has(t, problem, `unknown argument "max_release_gb"`)
	// A server that was never asked about its settings lets nothing through.
	if status, _ := f.limited(`"off"`).post(`{"jsonrpc":"2.0","id":1,"method":"ping"}`, nil); status != 500 {
		t.Errorf("an unreadable limit: %d", status)
	}
}

// For TV the files count, right before the start and for a replacement too.
func TestSizeLimitOfTheFiles(t *testing.T) {
	const files = `200 {"files":[{"size":15000000000},{"size":10000000000}]}`
	for setting, limit := range map[string]string{"25": "", "24": "24 GB", "": "10 GB"} {
		f := newFake(t, map[string][]string{"POST /series/3/seasons/1/release-files": {files}}).limited(setting)
		limits, err := releaseLimit(f.settings)
		if err != nil {
			t.Fatal(err)
		}
		h := &host{server: f.server(), base: "http://127.0.0.1:8080/api/v1", limit: limits, started: f.clock}
		err = h.checkPayload(&choice{target: target{Series: 3, Season: 1}})
		if (err == nil) != (limit == "") {
			t.Errorf("limit %q: %v", setting, err)
		}
		if err != nil {
			has(t, err.Error(), "together larger than the limit of "+limit+", nothing was started")
			has(t, err.Error(), changeLimit)
		}
	}
}

func TestSizeLimitOfAlternatives(t *testing.T) {
	list := `200 [{"title":"Film Two","size":20000000000},{"title":"Film Three","size":30000000000},{"title":"Film Four","size":0},{"title":"Film Five","size":30000000000,"rejected":true}]`
	f := alternatives(t, map[string][]string{"POST /movies/7/search": {list}, "GET /activity/queue": {queued200(entry(4, "Film.Old", "downloading", .5))}}).limited("25")
	out, problem := f.tool("download_alternatives", `{"id":4}`)
	if problem != "" || len(out["releases"].([]any)) != 1 {
		t.Fatalf("got %v %q", out, problem)
	}
	reasons := map[string]string{}
	for _, e := range out["excluded"].([]any) {
		reasons[e.(map[string]any)["title"].(string)] = e.(map[string]any)["reason"].(string)
	}
	if reasons["Film Three"] != "larger than the limit of 25 GB" || reasons["Film Four"] != "of unknown size" || reasons["Film Five"] != "refused by the quality profile" {
		t.Errorf("got %v", reasons)
	}
	left, _ := out["left_out_by_size"].(map[string]any)
	if left["limit_gb"] != 25.0 || left["larger"] != 1.0 || left["unknown_size"] != 1.0 {
		t.Errorf("left out %v", left)
	}
	// The list of reasons ends, the numbers for the size do not.
	many := strings.TrimSuffix(list, "]") + strings.Repeat(`,{"title":"Film Six","size":30000000000}`, 2*maxExcluded) + "]"
	g := alternatives(t, map[string][]string{"POST /movies/7/search": {many}, "GET /activity/queue": {queued200(entry(4, "Film.Old", "downloading", .5))}}).limited("25")
	all, _ := g.tool("download_alternatives", `{"id":4}`)
	if left, _ := all["left_out_by_size"].(map[string]any); left["larger"] != 2.0*maxExcluded+1 || len(all["excluded"].([]any)) != maxExcluded {
		t.Errorf("of many: %v", left)
	}
	id := out["releases"].([]any)[0].(map[string]any)["id"]
	_, problem = f.limited("").tool("replace_download", fmt.Sprintf(`{"id":4,"choice_id":%q,"confirm":true}`, id))
	has(t, problem, "larger than the limit of 10 GB, nothing was started")
	if f.called("POST", "/movies/7/grab") {
		t.Error("dispatched over the limit")
	}
}

// The card of downloads finds out by these words why a release was left out.
func TestCardKnowsTheReasonsOfAlternatives(t *testing.T) {
	_, list, _ := strings.Cut(cardSource, "const reasons = ")
	list, _, _ = strings.Cut(list, ";\n")
	var reasons []string
	if err := json.Unmarshal([]byte(list), &reasons); err != nil || len(reasons) != 8 {
		t.Fatalf("%v: %s", err, list)
	}
	server, err := os.ReadFile("queue.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range reasons {
		if !strings.Contains(string(server), `"`+reason+`"`) || !strings.Contains(cardSource, reason) {
			t.Errorf("%q is not known on both sides", reason)
		}
	}
}

// A chat keeps the texts of the tools, so they name no number.
func TestToolsTellOfTheSizeLimit(t *testing.T) {
	var tools []struct{ Name, Description string }
	if err := json.Unmarshal(toolsJSON, &tools); err != nil {
		t.Fatal(err)
	}
	told := 0
	for _, tool := range tools {
		if strings.Contains(tool.Description, "size limit of this server") {
			told++
		}
		if strings.Contains(tool.Description, " GB") {
			t.Errorf("%s names a fixed limit", tool.Name)
		}
	}
	if told != 6 {
		t.Errorf("%d tools tell of the limit", told)
	}
}
