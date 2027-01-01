package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const (
	magnetHash = "0123456789abcdef0123456789abcdef01234567"
	magnetArgs = `{"magnet":"magnet:?xt=urn:btih:0123456789ABCDEF0123456789ABCDEF01234567&dn=x","confirm":true}`
	noTorrents = `200 {"items":[]}`
	oneTorrent = `200 {"items":[{"hash":"` + magnetHash + `"}]}`
)

func magnets(t *testing.T, answers map[string][]string) *fakeHost {
	f := newFake(t, answers)
	f.settings[magnetSetting] = json.RawMessage("true")
	return f
}

func TestAddMagnet(t *testing.T) {
	const added = `201 {"hash":"` + magnetHash + `"}`
	for name, tc := range map[string]struct {
		list          []string
		post          string
		status, error string
		posted        bool
	}{
		"added":                        {[]string{noTorrents}, added, "added", "", true},
		"there already":                {[]string{oneTorrent}, added, "already_there", "", false},
		"no built-in client":           {[]string{`404 {"message":"no builtin download client configured"}`}, added, "", "NO_BUILTIN_CLIENT: ", false},
		"not an administrator":         {[]string{`403 {"message":"admin role required"}`}, added, "", "nothing was added, could not read", false},
		"list unreadable":              {[]string{"200 {}"}, added, "", "nothing was added, could not read", false},
		"client full":                  {[]string{noTorrents}, `422 {"message":"download client holds its maximum number of torrents"}`, "", "nothing was added: the built-in client holds", true},
		"refused":                      {[]string{noTorrents}, `422 {"message":"add torrent: secret"}`, "", "nothing was added: Streamline refused", true},
		"read-only key":                {[]string{noTorrents}, "403 this API key is read-only", "", "nothing was added: this API key is read-only", true},
		"unknown words":                {[]string{noTorrents, noTorrents}, `422 {"message":"x"}`, "", "it is not known whether", true},
		"no answer, it is there":       {[]string{noTorrents, oneTorrent}, "", "added", "", true},
		"failure, it is not there":     {[]string{noTorrents, noTorrents}, "500 {}", "", "it is not known whether", true},
		"success of another":           {[]string{noTorrents, noTorrents}, `201 {"hash":"ff"}`, "", "it is not known whether", true},
		"a page in place of an answer": {[]string{noTorrents, noTorrents}, "200 <html>", "", "it is not known whether", true},
	} {
		f := magnets(t, map[string][]string{"GET /torrents": tc.list, "POST /torrents": {tc.post}})
		out, problem := f.tool(magnetTool, magnetArgs)
		status, _ := out["status"].(string)
		if status != tc.status || !strings.HasPrefix(problem, tc.error) || (tc.error == "") != (problem == "") || f.called("POST", "/torrents") != tc.posted {
			t.Errorf("%s: %q %q", name, status, problem)
		}
		if strings.Contains(problem, "secret") || strings.Contains(problem, "btih:0") {
			t.Errorf("%s repeats too much: %q", name, problem)
		}
	}
}

func TestMagnetsAreOffUntilTurnedOn(t *testing.T) {
	f := newFake(t, map[string][]string{})
	if n := f.names(); slices.Contains(n, magnetTool) || len(n) != 16 {
		t.Errorf("lists %v", n)
	}
	if _, problem := f.tool(magnetTool, magnetArgs); !strings.HasPrefix(problem, "MAGNETS_OFF: ") || f.changes() != "" {
		t.Errorf("got %q", problem)
	}
	f = magnets(t, map[string][]string{})
	if n := f.names(); !slices.Contains(n, magnetTool) {
		t.Errorf("lists %v", n)
	}
	f.allowed = map[uint32]bool{}
	if _, problem := f.tool(magnetTool, magnetArgs); !strings.HasPrefix(problem, "WRITES_OFF: ") || f.changes() != "" {
		t.Errorf("got %q", problem)
	}
}

func TestInfoHash(t *testing.T) {
	const hash = "magnet:?xt=urn:btih:" + magnetHash
	for magnet, want := range map[string]string{
		hash:                              magnetHash,
		hash + "&tr=udp://a:1&xt=urn:x:y": magnetHash,
		"magnet:?xt=urn:btih:AERUKZ4JVPG66AJDIVTYTK6N54ASGRLH": magnetHash,
		"":                                    "",
		"http://a/?xt=urn:btih:" + magnetHash: "",
		"magnet:?dn=x":                        "",
		"magnet:?xt=urn:btih:012345":          "",
		"magnet:?xt=urn:btih:zz23456789abcdef0123456789abcdef01234567": "",
		hash + "&xt=urn:btih:ff23456789abcdef0123456789abcdef01234567": "",
		hash + "&dn=" + strings.Repeat("a", longestMagnet):             "",
	} {
		if got, ok := infoHash(magnet); got != want || ok != (want != "") {
			t.Errorf("%.80q: %q %v", magnet, got, ok)
		}
	}
}

// A magnet that is not one starts no request.
func TestNoRequestForWhatIsNoMagnet(t *testing.T) {
	for _, in := range []string{`{"magnet":"https://a/x.torrent","confirm":true}`, `{"magnet":"magnet:?xt=urn:btih:` + magnetHash + `","confirm":false}`} {
		f := magnets(t, map[string][]string{})
		if _, problem := f.tool(magnetTool, in); problem == "" || f.called("GET", "/torrents") {
			t.Errorf("%s: %q", in, problem)
		}
	}
}
