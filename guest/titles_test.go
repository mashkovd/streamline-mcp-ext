package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestExactMatch(t *testing.T) {
	film := func(id int, title, original string, year int) string {
		return fmt.Sprintf(`{"tmdb_id":%d,"title":%q,"original_title":%q,"year":%d,"poster_url":"https://image.tmdb.org/t/p/w185/%d.jpg"}`, id, title, original, year, id)
	}
	dune := []string{film(1, "Dune: Part Two", "Dune: Part Two", 2024), film(2, "Dune", "Dune", 2021), film(3, "Dune", "Dune", 1984)}
	alien := []string{film(1, "Alien", "Alien", 1979), film(3, "Alien³", "Alien³", 1992)}
	many := []string{}
	for i := range 20 {
		many = append(many, film(100+i, fmt.Sprint("Heat ", i), "x", 2000))
	}
	for name, tc := range map[string]struct {
		query, year string
		films       []string
		want        float64 // the TMDB ID of the marked film, 0 for none
	}{
		"title and year":             {"dune", "2021", dune, 2},
		"two of that name":           {"dune", "", dune, 0},
		"the year is another":        {"dune", "2000", dune, 0},
		"only signs differ":          {"DUNE part two", "", dune, 1},
		"a part of a title":          {"part two", "", dune, 0},
		"original title":             {"Вий", "", []string{film(5, "Viy", "Вий", 1967)}, 5},
		"yo and ye":                  {"елки", "", []string{film(5, "Ёлки", "Ёлки", 2010)}, 5},
		"signs only":                 {"?!", "", []string{film(5, "!!!", "!!!", 2010)}, 0},
		"a raised digit":             {"alien", "", alien, 1},
		"typed as a plain one":       {"Alien 3", "", alien, 3},
		"raised after brackets":      {"[rec]", "", []string{film(5, "[REC]", "[REC]", 2007), film(6, "[REC]²", "[REC]²", 2009)}, 5},
		"a fraction is not nothing":  {"9 weeks", "", []string{film(5, "9½ Weeks", "9½ Weeks", 1986)}, 0},
		"nor is a sign":              {"1", "", []string{film(5, "+1", "+1", 2013)}, 0},
		"a sign asks":                {"alive", "", []string{film(5, "#Alive", "#살아있다", 2020), film(6, "Alive", "Alive", 1993)}, 0},
		"a sign that was typed":      {"1+1", "", []string{film(5, "1+1", "Intouchables", 2011)}, 5},
		"without the accent":         {"amelie", "", []string{film(5, "Amélie", "Le Fabuleux Destin d'Amélie Poulain", 2001)}, 5},
		"with an accent of its own":  {"Le\u0301on", "", []string{film(5, "Léon", "Léon", 1994)}, 5},
		"й in two parts":             {"Бии\u0306", "", []string{film(5, "Бий", "Бий", 1994), film(6, "Бии", "Бии", 1994)}, 5},
		"accents tell nobody apart":  {"leon", "", []string{film(5, "Léon", "Léon", 1994), film(6, "Leon", "Leon", 2018)}, 0},
		"a year nobody gave":         {"dune", "2021", append(slices.Clone(dune), film(9, "Dune", "Dune", 0)), 0},
		"after the fifteen":          {"heat 19", "", many, 119},
		"the second is out of sight": {"heat 0", "", append(slices.Clone(many), film(200, "Heat 0", "Heat 0", 1995)), 0},
	} {
		q, args := url.Values{"q": {tc.query}}, `{"query":`+fmt.Sprintf("%q", tc.query)
		if tc.year != "" {
			q.Set("year", tc.year)
			args += `,"year":` + tc.year
		}
		out, problem := newFake(t, map[string][]string{"GET /search/movie?" + q.Encode(): {"200 [" + strings.Join(tc.films, ",") + "]"}}).tool("search_movie_titles", args+"}")
		rows, _ := out["movies"].([]any)
		if len(rows) != min(len(tc.films), 15) {
			t.Fatalf("%s: %d rows %q", name, len(rows), problem)
		}
		var marked []any
		for _, r := range rows {
			if r := r.(map[string]any); r["exact_match"] != nil {
				marked = append(marked, r["tmdb_id"])
			}
		}
		if first := rows[0].(map[string]any); tc.want == 0 && marked != nil || tc.want != 0 && (len(marked) != 1 || marked[0] != tc.want || first["tmdb_id"] != tc.want) {
			t.Errorf("%s: marked %v, first %v", name, marked, first["tmdb_id"])
		}
	}
	f := newFake(t, map[string][]string{"GET /series?page=1&limit=100": {nothing},
		"GET /series/lookup?query=fargo": {`200 {"items":[{"tvdb_id":1,"title":"Fargo Stories","year":2001},{"tvdb_id":2,"title":"Fargo","year":2014,"poster_url":"https://artworks.thetvdb.com/a.jpg"}]}`}})
	out, problem := f.tool("search_series_titles", `{"query":"fargo"}`)
	if rows, _ := out["series"].([]any); len(rows) != 2 || rows[0].(map[string]any)["tvdb_id"] != 2.0 || rows[0].(map[string]any)["exact_match"] != true || rows[1].(map[string]any)["exact_match"] != nil || rows[0].(map[string]any)["poster_url"] != nil {
		t.Errorf("got %v %q", out, problem)
	}
}

// TVDB tells namesakes apart by a remark in brackets, and gives some without a year.
func TestExactMatchOfASeries(t *testing.T) {
	one := func(id int, title string, year int) string {
		return fmt.Sprintf(`{"tvdb_id":%d,"title":%q,"year":%d}`, id, title, year)
	}
	cards := []string{one(262980, "House of Cards (US)", 2013), one(79861, "House of Cards", 1990)}
	for name, tc := range map[string]struct {
		query, year string
		items       []string
		want        float64
	}{
		"a namesake with a country": {"House of Cards", "", cards, 0},
		"its country was typed":     {"house of cards us", "", cards, 262980},
		"its year was given":        {"House of Cards", "1990", cards, 79861},
		"only the marked one":       {"House of Cards", "", cards[:1], 0},
		"in square brackets":        {"Ghosts", "", []string{one(1, "Ghosts", 2019), one(2, "Ghosts [DE]", 2025)}, 0},
		"a namesake without a year": {"Ghosts", "2019", []string{one(1, "Ghosts", 2019), one(2, "Ghosts", 0)}, 0},
		"another without a year":    {"Ghosts", "2019", []string{one(1, "Ghosts", 2019), one(2, "Spirits", 0)}, 1},
	} {
		args := fmt.Sprintf(`{"query":%q`, tc.query)
		if tc.year != "" {
			args += `,"year":` + tc.year
		}
		f := newFake(t, map[string][]string{"GET /series?page=1&limit=100": {nothing}, "GET /series/lookup?" + url.Values{"query": {tc.query}}.Encode(): {`200 {"items":[` + strings.Join(tc.items, ",") + `]}`}})
		out, problem := f.tool("search_series_titles", args+"}")
		got := 0.0
		for i, r := range out["series"].([]any) {
			if r := r.(map[string]any); r["exact_match"] == true {
				if got = r["tvdb_id"].(float64); i != 0 {
					t.Errorf("%s: not in the first place", name)
				}
			}
		}
		if got != tc.want || problem != "" {
			t.Errorf("%s: marked %v %q", name, got, problem)
		}
	}
}

func TestPostersComeFromOneHost(t *testing.T) {
	for given, want := range map[string]bool{
		"https://image.tmdb.org/t/p/w185/a.jpg": true, "http://image.tmdb.org/a.jpg": false, "https://image.tmdb.org.evil.test/a.jpg": false, "https://evil.test/image.tmdb.org": false,
		"https://image.tmdb.org@evil.test/a": false, "https://x@image.tmdb.org/a": false, "https://image.tmdb.org:444/a": false, "//image.tmdb.org/a": false, "data:image/png,x": false, "": false,
	} {
		out, _ := newFake(t, map[string][]string{"GET /search/movie?q=x": {fmt.Sprintf(`200 [{"tmdb_id":1,"title":"a","poster_url":%q}]`, given)}}).tool("search_movie_titles", `{"query":"x"}`)
		if got := out["movies"].([]any)[0].(map[string]any)["poster_url"]; (got == given) != want || !want && got != nil {
			t.Errorf("%s: got %v", given, got)
		}
	}
	for _, c := range []card{downloadsCard(), titlesCard()} {
		csp, _ := json.Marshal(readCard(c.uri)["_meta"].(map[string]any)["ui"].(map[string]any)["csp"])
		want := `{"connectDomains":[],"resourceDomains":[]}`
		if c.name == "streamline-titles" {
			want = `{"connectDomains":[],"resourceDomains":["https://image.tmdb.org"]}`
		}
		if string(csp) != want {
			t.Errorf("%s: %s", c.name, csp)
		}
	}
}

// What the owner decided: an exact title is added at once, a release never chosen.
func TestTextsLetAnExactMatchBeAdded(t *testing.T) {
	f := newFake(t, map[string][]string{})
	_, out := f.post(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`, nil)
	texts := map[string]string{"instructions": out["result"].(map[string]any)["instructions"].(string)}
	var tools []struct {
		Name, Description string
		Annotations       map[string]bool
		InputSchema       json.RawMessage
	}
	if err := json.Unmarshal(toolsJSON, &tools); err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		texts[tool.Name] = tool.Description + string(tool.InputSchema)
		if strings.HasPrefix(tool.Name, "add_") && tool.Annotations["destructiveHint"] != false || strings.HasPrefix(tool.Name, "add_") && len(tool.Annotations) != 4 {
			t.Errorf("%s: %v", tool.Name, tool.Annotations)
		}
	}
	for name, parts := range map[string][]string{
		"instructions":        {"at once without asking", "such as (US)", "Add nothing when the user only asks", "only after the user has picked a release", ownCards},
		"search_movie_titles": {"add_movie_to_library at once without asking", "such as (US)", "ask first", "only asks a question"}, "search_series_titles": {"add_series_to_library at once without asking", "such as (US)", "ask first", "only asks a question"},
		"add_movie_to_library": {"at once for an exact match", "Never for a mere question", "needs the user's choice of a release"}, "add_series_to_library": {"at once for an exact match", "Never for a mere question", "needs the user's choice of a release"},
	} {
		for _, part := range parts {
			has(t, texts[name], part)
		}
		for _, bad := range []string{"After the user approves", "explicit approval", "ask the user before"} {
			if strings.Contains(texts[name], bad) {
				t.Errorf("%s still says %q", name, bad)
			}
		}
	}
}
