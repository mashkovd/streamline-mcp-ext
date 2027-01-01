package main

import (
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Adding a magnet link that the user has. POST /torrents is of Streamline's built-in client only, and of an
// administrator. A magnet names no files and no size, so the limit on releases cannot be kept: the tool is there only
// where whoever runs Streamline has turned it on.
const (
	magnetSetting = "magnet_links"
	magnetTool    = "add_magnet"
	longestMagnet = 16 << 10

	nothingAdded = "nothing was added"
	clientFull   = "download client holds its maximum number of torrents"
	magnetNote   = "It is not linked to a film or a series, so download_queue does not list it and no tool here can pause or cancel it: follow it on the Torrents page of Streamline. " +
		"When it has finished, Streamline imports it if it can tell by itself what it is, and asks under Needs attention if not."
)

func magnetsOn(settings map[string]json.RawMessage) bool {
	on, err := boolSetting(settings, magnetSetting)
	return err == nil && on
}

// infoHash is the hash of the one torrent that a magnet link names, as 40 small hexadecimal digits.
func infoHash(magnet string) (string, bool) {
	query, ok := strings.CutPrefix(magnet, "magnet:?")
	if !ok || len(magnet) > longestMagnet {
		return "", false
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return "", false
	}
	found := ""
	for _, xt := range values["xt"] {
		text, ok := strings.CutPrefix(xt, "urn:btih:")
		if !ok {
			continue
		}
		var raw []byte
		switch len(text) {
		case 40:
			raw, err = hex.DecodeString(text)
		case 32:
			raw, err = base32.StdEncoding.DecodeString(strings.ToUpper(text))
		default:
			return "", false
		}
		if err != nil || len(raw) != 20 || found != "" && found != hex.EncodeToString(raw) {
			return "", false
		}
		found = hex.EncodeToString(raw)
	}
	return found, found != ""
}

// holds says whether the built-in client has a torrent.
func (h *host) holds(hash string) (bool, error) {
	all := h.torrents()
	switch {
	case all.unread != nil:
		return false, all.unread
	case all.list == nil:
		return false, errNoBuiltin
	}
	_, ok := all.list[hash]
	return ok, nil
}

var errNoBuiltin = errors.New("NO_BUILTIN_CLIENT: magnet links can be added only to Streamline's built-in torrent client, and this Streamline has none; with another client, add the link there and give it the mark \"streamline\", a category or a label")

func addMagnet(h *host, a args) (any, error) {
	if !magnetsOn(h.settings) {
		return nil, fmt.Errorf(`MAGNETS_OFF: %s; adding magnet links is off on this server, as the limit on the size of a release cannot be kept for them: whoever runs Streamline can set "%s: true" in the settings of the extension "mcp" in Streamline's configuration file and restart it`, nothingAdded, magnetSetting)
	}
	if !a.yes("confirm") {
		return nil, errors.New("confirm must be true, and only after the user has asked to add this very link; " + nothingAdded)
	}
	magnet := strings.TrimSpace(a.text("magnet"))
	hash, ok := infoHash(magnet)
	if !ok {
		return nil, errors.New(`this is not a magnet link of one torrent: it must start with "magnet:?" and have xt=urn:btih: with the torrent's hash; ` + nothingAdded)
	}
	answered := func(status string) map[string]any {
		return map[string]any{"hash": hash, "status": status, "note": magnetNote}
	}
	has, err := h.holds(hash)
	switch {
	case errors.Is(err, errNoBuiltin):
		return nil, err
	case err != nil:
		return nil, because(nothingAdded+", could not read the torrents of the built-in client", err)
	case has:
		return answered("already_there"), nil
	case h.elapsed() > grabBudget:
		return nil, errors.New(nothingAdded + ": too little time was left to add it and to report on it, try again")
	}
	var added struct {
		Hash string `json:"hash"`
	}
	err = h.change("POST", "/torrents", map[string]string{"magnet": magnet}, &added)
	if err == nil && !strings.EqualFold(added.Hash, hash) {
		err = errUnreadable
	}
	var refused *hostError
	switch {
	case err == nil:
		return answered("added"), nil
	case uncertain(err):
		// It was not there a moment ago, so if it is there now, it was added.
		if has, again := h.holds(hash); again == nil && has {
			return answered("added"), nil
		}
		return nil, fmt.Errorf("it is not known whether the torrent was added (%s): look at the Torrents page of Streamline before trying again", explain(err))
	case errors.As(err, &refused) && refused.status == 422 && refused.body == clientFull:
		return nil, errors.New(nothingAdded + ": the built-in client holds as many torrents as it may; one has to be removed on the Torrents page of Streamline first")
	}
	return nil, because(nothingAdded, err)
}
