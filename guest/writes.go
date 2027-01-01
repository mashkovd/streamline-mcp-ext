package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
)

// Changing anything needs two switches, both off by default: the setting
// "writes" for the whole extension, and a switch per user that only an
// administrator's browser session can flip, never an API key.
const (
	cardID     = "mcp"
	cardSwitch = "allow_changes"
)

// readTools are the tools that work with writing off. All others need it, so
// a new tool is behind the switches until it is listed here.
var readTools = map[string]bool{
	"search_movie_titles":  true,
	"search_series_titles": true,
	"get_series_details":   true,
	"download_queue":       true,
	"download_status":      true,
	"get_playback_status":  true,
}

type writerStore interface {
	// writer reports a user's switch: false when it was never set.
	writer(user uint32) (bool, error)
	setWriter(user uint32, on bool) error
}

// switchOff is one reason why nothing may be changed: a code for the cards and
// a text for everybody else.
type switchOff struct{ code, text string }

// writesOff is empty when both switches are on, and the connection, if there is
// one, was allowed to make changes. A switch that could not be read is off, and
// the text says that it was not read.
func (h *host) writesOff() []switchOff {
	var off []switchOff
	add := func(code, text string) { off = append(off, switchOff{code, text}) }
	if on, err := boolSetting(h.settings, "writes"); err != nil {
		add("server", err.Error())
	} else if !on {
		add("server", `they are off for this whole server: whoever runs Streamline can set "writes: true" in the settings of the extension "mcp" in Streamline's configuration file and restart it`)
	}
	if on, err := h.writers.writer(h.user); err != nil {
		add("unknown", "the switch of this API key's account could not be read, which counts as off: try again")
	} else if !on {
		add("account", `they are off for this API key's account: an administrator can turn on "Allow changes through MCP" in Streamline's web UI under Settings, Users, this user, Extensions`)
	}
	if h.conn != nil && h.conn.readOnly {
		add("connection", `this connection was allowed to read only: disconnect it, connect again and choose "Allow reading and changes"`)
	}
	return off
}

func codes(off []switchOff) []string {
	list := []string{}
	for _, s := range off {
		list = append(list, s.code)
	}
	return list
}

func refusal(off []switchOff) error {
	if len(off) == 0 {
		return nil
	}
	var why []string
	for _, s := range off {
		why = append(why, s.text)
	}
	return errors.New("WRITES_OFF: changes and release searches are not allowed here, nothing was done; " + strings.Join(why, "; and "))
}

// listedTools is the answer to tools/list, with the links to the cards. With
// writing off the tools behind the switches are left out.
func (h *host) listedTools() ([]map[string]any, error) {
	var all, some []map[string]any
	if err := json.Unmarshal(toolsJSON, &all); err != nil {
		return nil, err
	}
	write, links := len(h.writesOff()) == 0, cardLinks()
	for _, tool := range all {
		name, _ := tool["name"].(string)
		if !write && !readTools[name] || name == magnetTool && !magnetsOn(h.settings) {
			continue
		}
		meta := map[string]any{}
		if uri := links[name]; uri != "" {
			meta["ui"] = map[string]any{"resourceUri": uri}
		}
		if oauthOn(h.settings) { // ChatGPT asks for sign-in only where a tool says so
			scope := scopeWrite
			if readTools[name] {
				scope = scopeRead
			}
			schemes := []any{map[string]any{"type": "oauth2", "scopes": []string{scope}}}
			tool["securitySchemes"], meta["securitySchemes"] = schemes, schemes
		}
		if len(meta) > 0 {
			tool["_meta"] = meta
		}
		some = append(some, tool)
	}
	return some, nil
}

// The rest of this rule follows the data, see seenHint.
const ownCards = "The titles, the releases and the downloads appear in this server's own cards: do not draw a second card, widget or table with the same data."

// instructions is what a client may put in front of its model.
func (h *host) instructions() string {
	if err := refusal(h.writesOff()); err != nil {
		return "This server is read-only for you. " + err.Error() + ". " + ownCards
	}
	return "When the user wants a title in the library, or wants to watch or download it, and exactly one result has the title they named, and the year if they gave one, add it at once without asking, then search its releases and show them. " +
		"When several results fit, one with a remark such as (US) included, none is exact, or it is unclear whether a movie or a series is meant, ask first. Add nothing when the user only asks a question. New titles are not monitored, and adding downloads nothing. " +
		"A download starts only after the user has picked a release: never pick one for them. Cancel or replace only what the user asked for in this conversation, never on your own. " +
		"Downloaded is not the same as ready to watch: get_playback_status tells. " + ownCards
}

// internal answers Streamline itself. It arrives without a mount, which no
// client can produce, so it needs no key.
func (s *server) internal(r httpRequest) (int, []byte) {
	switch {
	case r.Method == "POST" && r.Path == "/hooks/settings":
		if err := checkSettings(r.Settings, r.Secrets, r.Hosts); err != nil {
			return 422, []byte(err.Error())
		}
		return 204, nil
	case r.Path == "/cards/"+cardID && r.User != 0:
		return s.card(r)
	}
	return 404, nil
}

// checkSettings runs before the extension starts: what it refuses, does not start.
func checkSettings(settings map[string]json.RawMessage, secrets map[string]string, hosts []string) error {
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		if !slices.Contains([]string{"api", "writes", limitSetting, "oauth", "public_url", "oauth_registration", callbacksSetting, "jellyfin", "jellyfin_paths", magnetSetting}, name) {
			return fmt.Errorf(`unknown extension setting %.40q: there are "api", "writes", "magnet_links", "max_release_gb", "oauth", "public_url", "oauth_registration", "oauth_callbacks", "jellyfin" and "jellyfin_paths"`, name)
		}
	}
	if _, err := boolSetting(settings, "writes"); err != nil {
		return err
	}
	if _, err := boolSetting(settings, magnetSetting); err != nil {
		return err
	}
	if _, err := releaseLimit(settings); err != nil {
		return err
	}
	if err := checkOAuth(settings); err != nil {
		return err
	}
	base, err := apiBase(settings["api"])
	if err != nil {
		return err
	}
	u, err := url.Parse(base)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, u.Host) }) {
		return errors.New(`the extension setting "api" must also be in the entry's "hosts"`)
	}
	return checkJellyfin(settings, secrets, hosts)
}

// card reads or writes one user's switch for an administrator.
func (s *server) card(r httpRequest) (int, []byte) {
	switch r.Method {
	case "GET":
		on, err := s.writers.writer(r.User)
		if err != nil {
			s.log("settings card", "the switch could not be read")
			return 500, nil
		}
		return 200, fmt.Appendf(nil, `{"values":{%q:%t}}`, cardSwitch, on)
	case "PUT":
		var body struct {
			Values map[string]json.RawMessage `json:"values"`
		}
		if json.Unmarshal(r.Body, &body) != nil {
			return 400, nil
		}
		raw, given := body.Values[cardSwitch]
		if !given {
			return 204, nil
		}
		if string(raw) != "true" && string(raw) != "false" {
			return 400, nil
		}
		if err := s.writers.setWriter(r.User, string(raw) == "true"); err != nil {
			s.log("settings card", "the switch could not be stored")
			return 500, nil
		}
		return 204, nil
	}
	return 405, nil
}
