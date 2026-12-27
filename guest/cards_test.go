package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tools each page may call.
var pageTools = map[string][]string{
	"card": {"cancel_download", "control_download", "download_alternatives", "download_queue", "download_status", "get_playback_status", "replace_download"},
	"film": {"add_movie_to_library", "cancel_download", "control_download", "download_queue", "download_status", "get_playback_status", "search_movie_releases", "search_movie_titles", "search_series_releases",
		"search_series_titles", "start_movie_download", "start_series_download"},
}

// A page is one file that loads nothing, writes text only as text and calls
// only its own tools.
func TestCardPagesStaySelfContained(t *testing.T) {
	tool := regexp.MustCompile(`"((?:add|cancel|control|download|get|replace|search|start)_[a-z_]+)"`)
	for name, c := range map[string]card{"card": downloadsCard(), "film": titlesCard()} {
		for _, bad := range []string{"http://", "https://", "src=", "@import", "url(", "innerHTML", "outerHTML", "insertAdjacentHTML", "eval(", "fetch(",
			"localStorage", "shared.css", "shared.js", "releases.js", "controls.js", "Bridge", "Мост"} {
			if strings.Contains(c.page, bad) {
				t.Errorf("%s contains %s", name, bad)
			}
		}
		var names []string
		for _, m := range tool.FindAllStringSubmatch(c.page, -1) {
			if toolHandlers[m[1]] == nil {
				t.Errorf("%s calls %s, which is no tool here", name, m[1])
			}
			names = append(names, m[1])
		}
		slices.Sort(names)
		if names = slices.Compact(names); !slices.Equal(names, pageTools[name]) {
			t.Errorf("%s calls %v", name, names)
		}
	}
}

// Some chats refuse or cut a large page.
func TestCardPagesStaySmall(t *testing.T) {
	for _, c := range []card{downloadsCard(), titlesCard()} {
		if len(c.page) > 60000 {
			t.Errorf("%s has %d bytes", c.name, len(c.page))
		}
	}
}

func TestTightKeepsWhatIsQuoted(t *testing.T) {
	for line, want := range map[string]string{
		`const a = {b: "c, d: \" = e", f: 'g = h'};`: `let a={b:"c, d: \" = e",f:'g = h'};`,
		`const re = /a = "b[/ ]/, c = "d  e";`:       `let re=/a = "b[/ ]/,c="d  e";`,
		`return x in y ? -1 : a - -b;`:               `return x in y?-1:a- -b;`,
		`f(a / 2, true, x.true, "true", isfalse);`:   `f(a/2,!0,x.true,"true",isfalse);`,
		`return /a b/.test(c) ? 1 : 2;`:              `return /a b/.test(c)?1:2;`,
		"x = `a = b`; y = 1;":                        "x=`a = b`; y = 1;",
		`case "a b": return "c";`:                    `case "a b":return "c";`,
		`f = () => { a + " + "; b; }; c;`:            `f=()=>{a+" + ";b};c;`,
		`a + +b; c++ + d; e += 1;`:                   `a+ +b;c++ +d;e+=1;`,
	} {
		if got := tight(line); got != want {
			t.Errorf("%s\ngives %s", line, got)
		}
	}
}

// ChatGPT gives this text to its model with a card that it has drawn. A chat may keep a
// card by its address, so another description has another address.
func TestCardsAreDescribed(t *testing.T) {
	for _, c := range []card{downloadsCard(), titlesCard()} {
		about, _ := readCard(c.uri)["_meta"].(map[string]any)["openai/widgetDescription"].(string)
		has(t, about, "Do not repeat or redraw any of it")
		if !strings.Contains(about, map[string]string{"streamline-downloads": "download queue", "streamline-titles": "titles or releases"}[c.name]) || len(about) > 400 {
			t.Errorf("%s: %s", c.name, about)
		}
		// With changes off a card has no such buttons, and a series title never has one.
		has(t, about, "If changes are allowed, ")
		if c.name == "streamline-titles" {
			has(t, about, "series titles have none")
		}
	}
	has(t, seenHint, "with buttons where something can be done")
	if a, b := assemble("x", "page", "one"), assemble("x", "page", "two"); a.uri == b.uri || a.page != b.page || a.uri != assemble("x", "page", "one").uri {
		t.Errorf("%s and %s", a.uri, b.uri)
	}
}

// What a card makes of an error depends on its words, so a changed text of the
// server has to be changed in testdata/cards.js too, where it is judged.
func TestCardsKnowTheServersTexts(t *testing.T) {
	scenes, err := os.ReadFile("testdata/cards.js")
	if err != nil {
		t.Fatal(err)
	}
	var source strings.Builder
	files, _ := filepath.Glob("*.go")
	for _, name := range files {
		if !strings.HasSuffix(name, "_test.go") {
			b, _ := os.ReadFile(name)
			source.Write(b)
		}
	}
	_, table, _ := strings.Cut(string(scenes), "const ROLE = ")
	table, _, ok := strings.Cut(table, "]];")
	text := regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
	classes := []string{"unknown", "monitored", "stale", "role", "refused", "never", "off"}
	checked := 0
	for _, m := range text.FindAllStringSubmatch(table, -1) {
		part := strings.ReplaceAll(m[1], `\"`, `"`)
		// Short joints and what stands for a value are not worth a look.
		if slices.Contains(classes, part) || len(part) < 10 || part == "admin role required" {
			continue
		}
		checked++
		plain := strings.ReplaceAll(source.String(), `\"`, `"`)
		if !strings.Contains(plain, part) && !strings.Contains(plain, strings.TrimSuffix(part, "; nothing was changed")) {
			t.Errorf("the server never says %q", part)
		}
	}
	if !ok || checked < 30 {
		t.Errorf("only %d texts found", checked)
	}
}

// A card has words of its own, in both languages, for every reason that the server
// gives; those of ready and not_configured are in the status already.
func TestCardsKnowTheReasons(t *testing.T) {
	_, texts, _ := strings.Cut(sharedScript, "\n    because: {\n")
	texts, _, ok := strings.Cut(texts, "]},\n")
	if !ok {
		t.Fatal("the texts were not found")
	}
	for code := range explanations {
		if code != "server_ready" && code != "not_configured" && !regexp.MustCompile(`(?m)^ *`+code+`: \["[^"]+", "[^"]*[а-я][^"]*"\]?,?$`).MatchString(texts) {
			t.Errorf("no words in two languages for %s", code)
		}
	}
}

// What the cards take for the end of the access is what the server says then.
func TestCardsKnowTheEndOfAccess(t *testing.T) {
	scenes, err := os.ReadFile("testdata/cards.js")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(scenes), "const ENDED = [")
	list, _, _ = strings.Cut(list, "];")
	source, err := os.ReadFile("oauth.go")
	if err != nil {
		t.Fatal(err)
	}
	texts := regexp.MustCompile(`o\.unauthorized\("invalid_token", ("[^"]+")\)`).FindAllStringSubmatch(string(source), -1)
	if len(texts) != 3 {
		t.Errorf("%d texts", len(texts))
	}
	for _, m := range texts {
		has(t, list, m[1])
	}
	has(t, string(source), `v += `+"`, error=\"` + code + `\"")
}

// The scripts of the pages run against a fake chat, see testdata/cards.js.
// macOS has an engine of its own; elsewhere this needs node.
func TestCardPages(t *testing.T) {
	engine := "/System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc"
	if runtime.GOOS != "darwin" {
		var err error
		if engine, err = exec.LookPath("node"); err != nil {
			t.Skip("no JavaScript engine")
		}
	}
	pages, _ := json.Marshal(map[string]string{"card": downloadsCard().page, "film": titlesCard().page})
	script := []byte("const PAGES = " + string(pages) + ";\n")
	for _, name := range []string{"testdata/page.js", "testdata/cards.js"} {
		part, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		script = append(script, part...)
	}
	file := filepath.Join(t.TempDir(), "scenes.js")
	if err := os.WriteFile(file, script, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, engine, file).CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "PASS ") {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Logf("%s", out)
}

// A chat that has not refreshed its tools still asks for the address of before.
func TestEarlierCardAddress(t *testing.T) {
	for _, c := range []card{downloadsCard(), titlesCard()} {
		old := "ui://streamline/" + c.name + "-0123456789ab.html"
		got := readCard(old)
		if got == nil || got["uri"] != old || got["text"] != c.page || got["_meta"].(map[string]any)["openai/widgetDescription"] != c.about {
			t.Errorf("%s does not open the present card", old)
		}
	}
	for _, uri := range []string{"ui://streamline/other-0123456789ab.html", "ui://streamline/streamline-titles-0123456789a.html", "ui://streamline/streamline-titles-0123456789ab.html?x", "ui://other/streamline-titles-0123456789ab.html"} {
		if readCard(uri) != nil {
			t.Errorf("%s is taken for a card", uri)
		}
	}
}
