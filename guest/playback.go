package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Whether a title can be played is asked of Jellyfin itself, with a key of its
// own from secret_files. Only reading requests are sent, and neither the address,
// the key nor a file path ever gets into an answer or the log.
const (
	jellyfinSecret = "jellyfin"
	jellyfinPage   = 500

	// An extension cannot give up on a request: when Jellyfin takes it and says
	// nothing, Streamline ends the whole call after 30 seconds. So every check leaves
	// a mark until it has its answer. A mark that stays may also come from a caller who
	// went away, which ends the call without a word too. So it takes two, one left after
	// the other had become old, and they keep only their own account away.
	jellyfinSlow  = 8 * time.Second
	jellyfinPause = 5 * time.Minute
)

type checkStore interface {
	// begin marks a check of this account as running. False means that two of its
	// checks, begun at least slow apart and not longer than pause ago, have had no
	// answer for slow: do not ask now.
	begin(user uint32, now time.Time) (bool, error)
	// end removes all marks: Jellyfin does answer.
	end() error
}

type pathMapping struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type jellyfin struct {
	*host
	base, address, key string
	paths              []pathMapping
}

// jellyfinSettings gives nil when no Jellyfin is set up.
func jellyfinSettings(settings map[string]json.RawMessage, secrets map[string]string) (*jellyfin, error) {
	raw, given := settings["jellyfin"]
	if !given {
		if _, paths := settings["jellyfin_paths"]; paths {
			return nil, errors.New(`the extension setting "jellyfin_paths" needs "jellyfin"`)
		}
		return nil, nil
	}
	bad := errors.New(`the extension setting "jellyfin" must be the host:port of Jellyfin or its http or https address, for example "127.0.0.1:8096"`)
	var s string
	if json.Unmarshal(raw, &s) != nil || s == "" {
		return nil, bad
	}
	if !strings.Contains(s, "://") {
		if s = "http://" + s; strings.Contains(s[7:], "/") {
			return nil, bad
		}
	}
	u, err := url.Parse(strings.TrimRight(s, "/"))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, bad
	}
	// Streamline compares hosts with their port.
	u.Host = strings.ToLower(u.Host)
	if u.Port() == "" {
		u.Host = strings.TrimSuffix(u.Host, ":") + map[string]string{"http": ":80", "https": ":443"}[u.Scheme]
	}
	j := &jellyfin{base: u.String(), address: u.Host, key: strings.TrimSpace(secrets[jellyfinSecret])}
	if raw, given := settings["jellyfin_paths"]; given {
		bad := errors.New(`the extension setting "jellyfin_paths" must be a list of {from: "/folder in Streamline", to: "/the same folder in Jellyfin"}`)
		if json.Unmarshal(raw, &j.paths) != nil {
			return nil, bad
		}
		for _, m := range j.paths {
			if !strings.HasPrefix(m.From, "/") || m.To == "" {
				return nil, bad
			}
		}
	}
	if j.key == "" || strings.ContainsFunc(j.key, func(r rune) bool { return r <= ' ' || r > '~' || r == '"' || r == '\\' }) {
		return nil, errors.New(`the extension setting "jellyfin" needs a Jellyfin API key in the entry's "secret_files", under the name "jellyfin"`)
	}
	return j, nil
}

func checkJellyfin(settings map[string]json.RawMessage, secrets map[string]string, hosts []string) error {
	j, err := jellyfinSettings(settings, secrets)
	if err == nil && j != nil && !slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, j.address) }) {
		err = errors.New(`the host of the extension setting "jellyfin" must also be in the entry's "hosts", with its port`)
	}
	return err
}

// jellyfin is nil when none is set up. Settings that make no sense do not get
// past the check at the start.
func (h *host) jellyfin() *jellyfin {
	j, err := jellyfinSettings(h.settings, h.secrets)
	if err != nil || j == nil {
		return nil
	}
	j.host = h
	return j
}

// mapped is a path of Streamline as Jellyfin sees it: the first folder that holds
// it decides, and without one both see the same path.
func (j *jellyfin) mapped(p string) string {
	for _, m := range j.paths {
		from := path.Clean(m.From)
		rest, ok := strings.CutPrefix(p, strings.TrimSuffix(from, "/")+"/")
		if !ok {
			continue
		}
		if to := strings.TrimRight(m.To, `/\`); strings.HasPrefix(m.To, `\\`) || len(m.To) > 1 && m.To[1] == ':' { // Windows
			return to + `\` + strings.ReplaceAll(rest, "/", `\`)
		} else {
			return to + "/" + rest
		}
	}
	return p
}

// Why a title is not known to be ready. The cards have words of their own for the
// codes, the text is for everybody else.
type verdict struct{ status, code string }

var (
	playReady     = verdict{"ready", "server_ready"}
	playOff       = verdict{"not_configured", "not_configured"}
	noDownload    = verdict{"not_ready", "not_downloaded"}
	stillLoading  = verdict{"not_ready", "downloading"}
	notImported   = verdict{"not_ready", "importing"}
	importFailed  = verdict{"not_ready", "import_failed"}
	noneLeft      = verdict{"not_ready", "download_failed"}
	someFailure   = verdict{"not_ready", "download_or_import_failed"}
	fileGone      = verdict{"not_ready", "file_not_registered"}
	fileMissing   = verdict{"not_ready", "file_missing"}
	notInJellyfin = verdict{"not_ready", "not_in_jellyfin"}
	noSource      = verdict{"not_ready", "no_source"}
	otherFile     = verdict{"unknown", "other_file"}
	queueUnread   = verdict{"unknown", "queue_unreadable"}
	historyUnread = verdict{"unknown", "history_unreadable"}
	pathHidden    = verdict{"unknown", "path_hidden"}
	noProviderID  = verdict{"unknown", "no_provider_id"}
	jellySilent   = verdict{"unknown", "jellyfin_unanswered"}
	jellyRefused  = verdict{"unknown", "jellyfin_refused"}
	jellyUnread   = verdict{"unknown", "jellyfin_unreadable"}
	jellyWaiting  = verdict{"unknown", "jellyfin_waiting"}
	jellyTooSlow  = verdict{"unknown", "jellyfin_too_slow"}
	storeFailed   = verdict{"unknown", "store_failed"}
)

var explanations = map[string]string{
	"server_ready":              "Jellyfin has this title under its exact provider ID, with a playable source that is the very file Streamline registered. This does not prove that a certain device can play it, nor that a certain Jellyfin user may see it",
	"not_configured":            `Jellyfin is not set up in this extension, so nobody asked it. Whoever runs Streamline can switch the check on in the entry of the extension "mcp" in Streamline's configuration file: the setting "jellyfin" with Jellyfin's host:port, the same host in "hosts", and a Jellyfin API key as "jellyfin" in "secret_files"; then restart Streamline`,
	"not_downloaded":            "Streamline has no file for it and lists no download of it, neither running nor in its history",
	"downloading":               "the download has not finished",
	"importing":                 "it is downloaded, but Streamline has not moved it to the library yet; it may be waiting for a decision in Streamline",
	"import_failed":             "a download of it finished, but Streamline gave up moving it to the library; whoever runs Streamline finds the reason in its download history and can retry the import there. Another download may fail the same way",
	"download_failed":           "Streamline's last download of it failed or was rejected, see Streamline's download history; how far it had got is not known",
	"download_or_import_failed": "Streamline's last download of it failed, was rejected or could not be moved to the library; this version of Streamline does not tell which, but its download history has the reason",
	"file_not_registered":       "Streamline completed a download for it, but has no file registered for it now: the file was removed from the library since, or the download did not hold it",
	"file_missing":              "Streamline registered a file, but found it missing from the disk",
	"not_in_jellyfin":           "Jellyfin does not list it under its provider ID: it has not scanned the file yet, or identified it as something else",
	"no_source":                 "Jellyfin lists the title, but with no file to play",
	"other_file":                `Jellyfin lists the title with another file than the one Streamline registered: it has not scanned the new file yet, or it sees the folders under other paths and the setting "jellyfin_paths" is missing or wrong`,
	"queue_unreadable":          "Streamline has no file for it, and its download queue could not be read",
	"history_unreadable":        "Streamline has no file for it and lists no running download, but its download history could not be read to the end",
	"path_hidden":               "Streamline did not tell this account where the file is, so it cannot be compared with Jellyfin's",
	"no_provider_id":            "Streamline has no provider ID for it, and a title alone proves nothing",
	"jellyfin_unanswered":       "Jellyfin did not answer or reported an error",
	"jellyfin_refused":          "Jellyfin does not accept the API key of this extension, or does not let it read the library",
	"jellyfin_unreadable":       "Jellyfin's answer was incomplete, changed while it was read or could not be read",
	"jellyfin_waiting":          "two earlier checks of this account still wait for Jellyfin or never got their answer, so Jellyfin is not asked again for up to five minutes",
	"store_failed":              "the extension could not use its own database, so Jellyfin was not asked",
	"jellyfin_too_slow":         "there was not enough time to read Jellyfin's library",
}

// playback keeps the steps apart: what is not observed is "unknown", and what was
// not looked at is "not_checked".
type playback struct {
	verdict
	downloaded, imported, listed, source string
}

func (p playback) report(out map[string]any, now time.Time) map[string]any {
	out["status"], out["reason"], out["explanation"] = p.status, p.code, explanations[p.code]
	out["downloaded"], out["imported"], out["in_jellyfin"], out["playable_source"] = p.downloaded, p.imported, p.listed, p.source
	out["checked_at"] = now.UTC().Format(time.RFC3339)
	return out
}

// owned is what Streamline has registered for a movie or an episode.
type owned struct {
	target
	provider        string // the name of the provider in Jellyfin
	id              uint32
	paths           []string
	missing, hidden bool
}

func (o *owned) add(p string, missing bool) {
	switch {
	case missing:
		o.missing = true
	case p == "":
		o.hidden = true
	default:
		o.paths = append(o.paths, p)
	}
}

// fileless says that nothing was ever registered, or no longer is.
func (o *owned) fileless() bool { return len(o.paths) == 0 && !o.hidden && !o.missing }

func playbackStatus(h *host, a args) (any, error) {
	t := target{Movie: a.id("movie_id"), Series: a.id("series_id"), Season: a.small("season"), Episode: a.small("episode")}
	_, movie := a["movie_id"]
	_, season := a["season"]
	if movie && len(a) != 1 || !movie && (t.Series == 0 || !season || t.Episode == 0) {
		return nil, errors.New("give either movie_id, or series_id, season and episode")
	}
	p, err := h.playback(t)
	if err != nil {
		return nil, err
	}
	return p.report(targetFields(t), h.now()), nil
}

func targetFields(t target) map[string]any {
	if t.Series != 0 {
		return map[string]any{"series_id": t.Series, "season": t.Season, "episode": t.Episode}
	}
	return map[string]any{"movie_id": t.Movie}
}

func (h *host) owned(t target) (owned, error) {
	o := owned{target: t}
	if t.Series == 0 {
		var m struct {
			ID    uint32 `json:"id"`
			TMDB  uint32 `json:"tmdb_id"`
			Files []struct {
				Path    string `json:"path"`
				Missing bool   `json:"missing_from_disk"`
			} `json:"media_files"`
		}
		err := h.call("GET", fmt.Sprintf("/movies/%d", t.Movie), nil, &m)
		if err == nil && m.ID != t.Movie {
			err = errUnreadable
		}
		if err != nil {
			return o, because("could not read the movie", err)
		}
		o.provider, o.id = "tmdb", m.TMDB
		for _, f := range m.Files {
			o.add(f.Path, f.Missing)
		}
		return o, nil
	}
	s, err := h.show(t.Series)
	if err != nil {
		return o, because("could not read the series", err)
	}
	o.provider, o.id = "tvdb", s.TVDB
	found := false
	for _, season := range s.Seasons {
		for _, e := range season.Episodes {
			if season.Number != t.Season || e.Number != t.Episode {
				continue
			}
			if e.HasFile == nil {
				return o, because("could not read the episode", errUnreadable)
			}
			if found = true; *e.HasFile {
				o.add(e.Path, e.Missing)
			}
		}
	}
	if !found {
		return o, errors.New("Streamline does not list this episode")
	}
	return o, nil
}

// covers says that a download may hold the file of t: a pack is filed under one
// of its episodes, and an old record does not say what it is.
func (r record) covers(t target) bool {
	if t.Series == 0 {
		return r.is(t)
	}
	if r.Episode == nil || r.Episode.Series != t.Series {
		return false
	}
	return r.Episode.Scope == "series" || r.Episode.Season == t.Season && (r.Episode.Scope != "episode" || r.Episode.Episode == t.Episode)
}

// playback follows a title from the download to a source in Jellyfin. An error
// means that Streamline did not show the title.
func (h *host) playback(t target) (playback, error) {
	o, err := h.owned(t)
	if err != nil {
		return playback{}, err
	}
	way, downloaded := fileMissing, "unknown"
	if o.fileless() {
		if way, downloaded = h.underway(t); way == fileGone {
			// It may have been imported between the two readings.
			if o, err = h.owned(t); err != nil {
				return playback{}, err
			}
		}
	}
	p := playback{downloaded: "yes", imported: "yes", listed: "not_checked", source: "not_checked"}
	j := h.jellyfin()
	switch {
	case len(o.paths) == 0 && !o.hidden:
		p.imported, p.verdict, p.downloaded = "no", way, downloaded
		if o.missing {
			p.verdict, p.downloaded = fileMissing, "unknown"
		}
		if j == nil {
			p.verdict = playOff
		}
	case j == nil:
		p.verdict = playOff
	case len(o.paths) == 0:
		p.verdict = pathHidden
	case o.id == 0:
		p.verdict, p.listed, p.source = noProviderID, "unknown", "unknown"
	default:
		p.verdict = j.check(o)
		p.listed, p.source = "unknown", "unknown"
		switch p.verdict {
		case playReady:
			p.listed, p.source = "yes", "yes"
		case noSource:
			p.listed, p.source = "yes", "no"
		case otherFile:
			p.listed = "yes"
		case notInJellyfin:
			p.listed, p.source = "no", "no"
		}
	}
	return p, nil
}

// underway says what became of a title without a file. A download that ended is in
// the history only, so the queue alone does not prove that there was none.
func (h *host) underway(t target) (verdict, string) {
	q, err := h.queue()
	for again := false; ; again = true {
		if err != nil {
			return queueUnread, "unknown"
		}
		loading := false
		for _, r := range q.Items {
			if !r.covers(t) {
				continue
			}
			if r.Progress >= 1 || r.Status == "importing" || r.Status == "held" {
				return notImported, "yes"
			}
			loading = true
		}
		if loading {
			return stillLoading, "no"
		}
		if again {
			return noDownload, "no"
		}
		var last *record
		if h.history(func(r record) bool {
			if r.covers(t) {
				last = &r
			}
			return last == nil
		}) != nil {
			return historyUnread, "unknown"
		}
		if last != nil {
			return last.ended(t)
		}
		if !q.RefreshedAt.Before(h.started) {
			return noDownload, "no"
		}
		// That queue may be older than the download.
		q, err = h.queueSince(h.started)
	}
}

// ended is what the history tells about a title that has no file, and whether it
// was downloaded. A pack does not say which episodes it really held.
func (r record) ended(t target) (verdict, string) {
	downloaded := "yes"
	if t.Series != 0 && r.Episode.Scope != "episode" {
		downloaded = "unknown"
	}
	switch {
	case r.Status == "completed":
		return fileGone, downloaded
	case r.Status == "failed" && r.Retryable == nil:
		return someFailure, "unknown"
	case r.Status == "failed" && *r.Retryable:
		return importFailed, downloaded
	case r.Status == "failed":
		return noneLeft, "unknown"
	}
	return historyUnread, "unknown"
}

type jellyfinItem struct {
	ID       string `json:"Id"`
	Type     string
	SeriesID string `json:"SeriesId"`
	// The season and the first and last episode of one file.
	ParentIndexNumber, IndexNumber, IndexNumberEnd *int64
	ProviderIds                                    map[string]string
	MediaSources                                   []struct {
		ID                                                            string `json:"Id"`
		Path, Protocol                                                string
		SupportsDirectPlay, SupportsDirectStream, SupportsTranscoding bool
	}
}

func (it jellyfinItem) hasID(provider string, id uint32) bool {
	for k, v := range it.ProviderIds {
		if strings.EqualFold(k, provider) && v == strconv.FormatUint(uint64(id), 10) {
			return true
		}
	}
	return false
}

// jellyfinError is why Jellyfin could not be observed.
type jellyfinError struct{ verdict }

func (e jellyfinError) Error() string { return explanations[e.code] }

// check asks Jellyfin, between the two marks that keep a silent one from taking
// the time of every later call.
func (j *jellyfin) check(o owned) verdict {
	free, err := j.checks.begin(j.user, j.now())
	switch {
	case err != nil:
		return storeFailed
	case !free:
		return jellyWaiting
	}
	v, err := j.find(o)
	if j.checks.end() != nil {
		j.log("get_playback_status", "the marks of the checks could not be removed")
	}
	var e jellyfinError
	if errors.As(err, &e) {
		return e.verdict
	}
	return v
}

func (j *jellyfin) find(o owned) (verdict, error) {
	result := notInJellyfin
	// Looks at the sources of one item that is the title for certain.
	look := func(it jellyfinItem) error {
		sources, usable, err := j.sources(it, o.paths)
		switch {
		case err != nil:
			return err
		case sources:
			result = playReady
		case usable:
			result = otherFile
		case result == notInJellyfin:
			result = noSource
		}
		return nil
	}
	kind := "Movie"
	if o.Series != 0 {
		kind = "Series"
	}
	// Jellyfin has no filter by provider ID, and ignores one silently, so the list
	// is read and compared here.
	err := j.items(kind, url.Values{"Fields": {"ProviderIds"}}, func(it jellyfinItem) (bool, error) {
		if !it.hasID(o.provider, o.id) {
			return true, nil
		}
		if o.Series == 0 {
			err := look(it)
			return result != playReady, err
		}
		err := j.items("Episode", url.Values{"ParentId": {it.ID}, "ParentIndexNumber": {strconv.Itoa(int(o.Season))}}, func(e jellyfinItem) (bool, error) {
			if e.SeriesID != it.ID || e.ParentIndexNumber == nil || *e.ParentIndexNumber != int64(o.Season) || e.IndexNumber == nil {
				return true, nil
			}
			last := *e.IndexNumber
			if e.IndexNumberEnd != nil {
				last = max(last, *e.IndexNumberEnd)
			}
			if n := int64(o.Episode); n < *e.IndexNumber || n > last {
				return true, nil
			}
			err := look(e)
			return result != playReady, err
		})
		return result != playReady, err
	})
	return result, err
}

// sources says whether the item plays one of the files, and whether it has any
// file at all.
func (j *jellyfin) sources(it jellyfinItem, paths []string) (ours, some bool, err error) {
	var list struct{ Items []jellyfinItem }
	if err := j.get("/Items", url.Values{"Ids": {it.ID}, "Fields": {"MediaSources"}}, &list); err != nil {
		return false, false, err
	}
	// The title was listed a moment ago, so an answer without it is no observation.
	if len(list.Items) != 1 || list.Items[0].ID != it.ID || list.Items[0].Type != it.Type || list.Items[0].MediaSources == nil {
		return false, false, jellyfinError{jellyUnread}
	}
	for _, s := range list.Items[0].MediaSources {
		if s.ID == "" || s.Path == "" || s.Protocol != "File" || !s.SupportsDirectPlay && !s.SupportsDirectStream && !s.SupportsTranscoding {
			continue
		}
		if some = true; slices.ContainsFunc(paths, func(p string) bool { return j.mapped(p) == s.Path }) {
			return true, true, nil
		}
	}
	return false, some, nil
}

var jellyfinID = regexp.MustCompile(`^[0-9A-Za-z-]{1,64}$`)

// items gives all items of one type until visit says no. No error means that it
// gave all of them or was told to stop: a list cut short is an error.
func (j *jellyfin) items(kind string, q url.Values, visit func(jellyfinItem) (bool, error)) error {
	for k, v := range map[string]string{"Recursive": "true", "IncludeItemTypes": kind, "SortBy": "SortName", "SortOrder": "Ascending", "Limit": strconv.Itoa(jellyfinPage),
		"CollapseBoxSetItems": "false", "EnableTotalRecordCount": "true", "EnableImages": "false", "EnableUserData": "false"} {
		q.Set(k, v)
	}
	seen, total := map[string]bool{}, -1
	for start := 0; ; {
		q.Set("StartIndex", strconv.Itoa(start))
		var page struct {
			Items            []jellyfinItem
			TotalRecordCount *int
		}
		if err := j.get("/Items", q, &page); err != nil {
			return err
		}
		if page.Items == nil || page.TotalRecordCount == nil || total >= 0 && *page.TotalRecordCount != total {
			return jellyfinError{jellyUnread}
		}
		total = *page.TotalRecordCount
		for _, it := range page.Items {
			if !jellyfinID.MatchString(it.ID) || it.Type != kind {
				return jellyfinError{jellyUnread}
			}
			seen[it.ID] = true
			if more, err := visit(it); err != nil || !more {
				return err
			}
		}
		if start += len(page.Items); start >= total || len(page.Items) == 0 {
			break
		}
	}
	if len(seen) != total {
		return jellyfinError{jellyUnread}
	}
	return nil
}

func (j *jellyfin) get(path string, q url.Values, out any) error {
	if j.inTime() != nil {
		return jellyfinError{jellyTooSlow}
	}
	// Jellyfin 12 takes the first header only, older servers of its family the second.
	status, _, body, err := j.fetch("GET", j.base+path+"?"+q.Encode(), map[string][]string{
		"Accept": {"application/json"}, "Authorization": {`MediaBrowser Token="` + j.key + `"`}, "X-Emby-Token": {j.key},
	}, nil)
	switch {
	case err != nil, status >= 500:
		return jellyfinError{jellySilent}
	case status == 401, status == 403:
		return jellyfinError{jellyRefused}
	case status != 200 || json.Unmarshal(body, out) != nil:
		return jellyfinError{jellyUnread}
	}
	return nil
}
