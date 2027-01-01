package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// The host stops a request after 30 seconds without a word to the client.
	// Reading long lists stops before that, and a download is not dispatched
	// when too little time is left to report on it.
	readBudget  = 20 * time.Second
	grabBudget  = 12 * time.Second
	pageSize    = 100 // the most /movies and /series give
	historyPage = 200 // the most /activity/history gives
)

// host is Streamline's REST API as one caller sees it.
type host struct {
	*server
	base, key, keyHash, clientIP string
	started                      time.Time
	settings                     map[string]json.RawMessage
	secrets                      map[string]string
	limit                        sizeLimit
	user                         uint32 // whose key it is
	role                         string // of that account
	conn                         *connection
	date                         time.Time // of the last answer, by the clock of Streamline; zero if it had none
}

// hostError is an answer other than 2xx, or no usable answer: status 0 means
// the request got none, unreadable that the answer is not one that Streamline gives,
// whatever its status. What the request did is unknown in both cases. missing is a
// request that this version of Streamline does not know, so nothing was done. strange
// is a refusal of a change in Streamline's form, but with words that it is not known to
// use. plain is a refusal in bare text. body stays inside the extension.
type hostError struct {
	status     int
	unreadable bool
	missing    bool
	strange    bool
	plain      bool
	code, body string
}

func (e *hostError) Error() string { return explain(e) }

// uncertain says that a write may have happened although it failed.
func uncertain(err error) bool {
	var e *hostError
	return errors.As(err, &e) && (e.status == 0 || e.unreadable || e.status >= 500)
}

// unreadable says that something came back that is not Streamline's answer.
func unreadable(err error) bool {
	var e *hostError
	return errors.As(err, &e) && e.unreadable
}

// failed says that Streamline itself gave this status, with this code if one is named.
func failed(err error, status int, code string) bool {
	var e *hostError
	return errors.As(err, &e) && !e.unreadable && e.status == status && (code == "" || e.code == code)
}

// plainRefusals are the refusals that Streamline 4.2.0 and 4.3.0 write as bare
// text, before a request reaches the REST handlers. All others are JSON with a message.
var plainRefusals = map[string]int{
	"invalid API key":                             401,
	"this API key is read-only":                   403,
	"this action requires session authentication": 403,
	"too many failed attempts":                    429,
}

// knownRefusals are what Streamline 4.2.0 and 4.3.0 answer to each change made here when they refuse it: the
// words of a status, where # is the number in the path and @ the title of the release that was sent; a 422 must have
// the code as well. A program in between can refuse in
// the same form, JSON with a message, after it let the request through. So any other words, and words that belong to
// another request, do not prove that nothing was changed. Some of Streamline's own are left out, because it cannot say
// them here and anybody else can: "authentication required" is for requests without a key, "operation is not authorized"
// for ones that it has no rule for, and "request-only role cannot add directly" stands behind the check of the role.
var knownRefusals = []struct {
	request *regexp.Regexp
	words   map[int]string
	code    string
}{
	{regexp.MustCompile(`^POST /movies$`), map[int]string{403: `member role required`, 409: `movie already exists: tmdb_id \d+`, 422: `no quality profile configured`}, "no_quality_profile"},
	{regexp.MustCompile(`^POST /series$`), map[int]string{403: `member role required`, 409: `create tv show: ent: constraint failed: .+`, 422: `no quality profile configured`}, "no_quality_profile"},
	{regexp.MustCompile(`^PATCH /movies/(\d+)$`), map[int]string{403: `member role required`, 404: `movie # not found`}, ""},
	{regexp.MustCompile(`^PATCH /series/(\d+)$`), map[int]string{403: `member role required`, 404: `tv show # not found`}, ""},
	{regexp.MustCompile(`^POST /movies/(\d+)/grab$`), map[int]string{403: `member role required`, 404: `movie # not found`, 422: grabWords}, "grab_rejected"},
	{regexp.MustCompile(`^POST /series/(\d+)/episodes/\d+/grab$`), map[int]string{403: `member role required`, 404: `tv show # not found`, 422: grabWords + noneWanted}, "grab_rejected"},
	{regexp.MustCompile(`^POST /series/(\d+)/seasons/\d+/grab$`), map[int]string{403: `member role required`, 404: `tv show # not found`, 422: `(?:` + ofPack + `)?(?:` + grabWords + noneWanted + `)`}, "grab_rejected"},
	{regexp.MustCompile(`^POST /activity/queue/\d+/(?:pause|resume)$`), map[int]string{403: `admin role required`, 404: `ent: download_record not found`, 409: heldWords}, ""},
	{regexp.MustCompile(`^POST /torrents$`), map[int]string{403: `admin role required`, 404: `no builtin download client configured`, 422: clientFull + `|(?:parse magnet|add torrent|persist torrent session): .+`}, ""},
	{regexp.MustCompile(`^DELETE /activity/queue/\d+$`), map[int]string{403: `admin role required`, 404: `(?:delete download record: )?ent: download_record not found`, 409: heldWords}, ""},
}

const heldWords = `download is held; resolve it via POST /downloads/\{id\}/resolve`

// grabWords are all reasons that Streamline has for grab_rejected at the start of a film, and noneWanted is one more for a
// series. Each comes before it has given the torrent to a download client. For a season it puts ofPack in front of those
// that it finds out while it starts the release, and not of those from before that.
const grabWords = `@ is already in the download client` +
	`|this search result has expired; search again to grab it` +
	`|(?:fetch torrent: )?download URL does not belong to a configured indexer(?:: unparseable URL|: unsupported scheme ".*")?` +
	`|fetch torrent: request to (?:\S+|<redacted url>) failed: transport error` +
	`|not enough space on the download disk: needs \S+ GB, \S+ GB free with \S+ GB still downloading and \S+ GB kept in reserve: @` +
	`|add torrent: download client holds its maximum number of torrents` +
	`|add torrent: torrent name cannot be used in the download path: ".*" (?:is already the name of another torrent or of other files there|is not a plain folder name)`

const (
	noneWanted = `|release contains no wanted (?:episode )?file: @`
	ofPack     = "grab pack: "
)

// known says that Streamline gives this refusal to this request, which was sent with this body.
func (e *hostError) known(method, path string, sent any) bool {
	if e.plain {
		return plainRefusals[e.body] == e.status
	}
	for _, k := range knownRefusals {
		at := k.request.FindStringSubmatch(method + " " + path)
		if at == nil {
			continue
		}
		if e.status == 422 && e.code != k.code {
			return false
		}
		words := k.words[e.status]
		if len(at) > 1 {
			words = strings.ReplaceAll(words, "#", at[1])
		}
		var r release
		if raw, ok := sent.(json.RawMessage); ok && json.Unmarshal(raw, &r) == nil {
			words = strings.ReplaceAll(words, "@", regexp.QuoteMeta(r.Title))
		}
		return words != "" && regexp.MustCompile(`^(?:`+words+`)$`).MatchString(e.body)
	}
	return false
}

// change is call for a request that changes something in Streamline.
func (h *host) change(method, path string, in, out any) error {
	err := h.call(method, path, in, out)
	if noRoute(err) {
		// The page of the web interface, for a request that every supported version knows. Something in between can
		// have sent it, or one like it, after it let the request through.
		return errUnreadable
	}
	return known(method, path, in, err)
}

// known lets a refusal count only in words that are known. With any others it is not known
// what became of the request, or what Streamline would have said.
func known(method, path string, sent any, err error) error {
	var e *hostError
	if errors.As(err, &e) && !e.unreadable && e.status >= 400 && e.status < 500 && !e.known(method, path, sent) {
		return &hostError{status: e.status, unreadable: true, strange: true}
	}
	return err
}

// bare is given to call in place of a target for a change that Streamline answers with
// this status and no body. A 2xx alone does not prove the change: a proxy's login page
// has one too. Streamline 4.2.0 and 4.3.0 answer 204 to pause, resume and DELETE and
// 202 to the start of a season or an episode. If orObject is set, a JSON object will do as well.
type bare struct {
	status   int
	orObject bool
}

func (b bare) is(status int, answer []byte) bool {
	text := strings.TrimSpace(string(answer))
	return status == b.status && (text == "" || b.orObject && text[0] == '{' && json.Valid(answer))
}

func (h *host) call(method, path string, in, out any) error {
	headers := map[string][]string{"X-API-Key": {h.key}, "Accept": {"application/json"}}
	if h.clientIP != "" {
		headers["X-Forwarded-For"] = []string{h.clientIP}
	}
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return errors.New("the request to Streamline could not be built")
		}
		headers["Content-Type"] = []string{"application/json"}
	}
	status, got, answer, err := h.fetch(method, h.base+path, headers, body)
	h.date = dated(got)
	if err != nil {
		return &hostError{}
	}
	if status < 200 || status > 299 {
		e := &hostError{status: status, body: strings.TrimSpace(string(answer))}
		e.plain = plainRefusals[e.body] == status
		own := e.plain
		var parsed struct{ Message, Code string }
		if json.Unmarshal(answer, &parsed) == nil {
			e.code, e.body, e.plain = parsed.Code, parsed.Message, false
			own = status >= 400 && status != 408 && parsed.Message != ""
		}
		// A redirect, a 408 or a proxy's own 403 does not tell what became of the
		// request. After a 5xx that is not known anyway, whoever sent it.
		e.unreadable = status < 500 && !own
		return e
	}
	if webPage(answer) {
		return errNoRoute
	}
	readable := false
	if want, ok := out.(bare); ok {
		readable = want.is(status, answer)
	} else {
		readable = json.Unmarshal(answer, out) == nil
	}
	if !readable {
		return errUnreadable
	}
	return nil
}

// dated is when an answer was sent, in whole seconds. If something in between has added a date of its
// own, the earliest one counts.
func dated(headers map[string][]string) (first time.Time) {
	for _, v := range header(headers, "Date") {
		if at, err := time.Parse("Mon, 02 Jan 2006 15:04:05 GMT", v); err == nil && (first.IsZero() || at.Before(first)) {
			first = at
		}
	}
	return first
}

// errNoRoute is the answer to a request that Streamline does not know. It has no 404
// for it: with any method it sends 200 and the page of its web interface. That helps where something is only read; of a
// change it is no proof that nothing was done, see change.
var errNoRoute = &hostError{status: 200, missing: true}

func noRoute(err error) bool {
	var e *hostError
	return errors.As(err, &e) && e.missing
}

// webPage recognises that page, and no other HTML, such as a proxy's.
func webPage(answer []byte) bool {
	s := strings.TrimSpace(string(answer[:min(len(answer), 8192)]))
	return len(s) > 15 && strings.EqualFold(s[:15], "<!doctype html>") &&
		strings.Contains(s, "<title>Streamline</title>") && strings.Contains(s, `<div id="app">`)
}

// whoami asks whose key this is.
func (h *host) whoami() error {
	var me struct {
		ID   uint32 `json:"id"`
		Role string `json:"role"`
	}
	err := known("GET", "/auth/me", nil, h.call("GET", "/auth/me", nil, &me)) // a dead key ends a connection
	if err == nil && me.ID == 0 {
		err = errUnreadable
	}
	if err == nil {
		h.user, h.role = me.ID, me.Role
	}
	return err
}

// mayControl is false for an account that is known not to be allowed to pause, resume, cancel or replace a download.
// Only an administrator's is. It only tells the cards what to offer: Streamline decides. It does not tell here
// whether the key may only read, and a role that this extension does not know is left to it as well.
func (h *host) mayControl() bool { return h.role != "member" && h.role != "request_only" }

var errUnreadable = &hostError{status: 200, unreadable: true}

var roleRequired = regexp.MustCompile(`^(?:member|admin) role required$`)

// explain is the short text a caller gets. Host bodies are matched, never
// repeated: they can carry addresses and links.
func explain(err error) string {
	var e *hostError
	if !errors.As(err, &e) {
		return err.Error()
	}
	switch {
	case e.missing:
		return "this version of Streamline cannot do this, a newer one is needed"
	case e.strange:
		return "a refusal came that Streamline is not known to give (HTTP " + strconv.Itoa(e.status) + "), so something else may have sent it"
	case e.unreadable && (e.status < 200 || e.status > 299):
		return "something else answered in Streamline's place (HTTP " + strconv.Itoa(e.status) + ")"
	case e.unreadable:
		return "Streamline's answer could not be read"
	case e.status == 0:
		return `Streamline's API did not answer: check the extension setting "api" and that it is in "hosts"`
	case e.status == 401:
		return "Streamline does not accept this API key"
	case e.status == 403 && e.plain && e.body == "this API key is read-only":
		return "this API key is read-only: use a full-scope key"
	case e.status == 403 && roleRequired.MatchString(e.body):
		return "the role of this API key's account is too low: " + e.body
	case e.status == 403:
		return "Streamline does not allow this for this API key"
	case e.code == "no_quality_profile":
		return "configure a default quality profile first"
	case e.code == "indexers_unavailable":
		return "the indexers did not answer, so it is not known whether there are releases"
	case e.status == 404:
		return "Streamline did not find it, or could not read it"
	case e.status == 409:
		return "Streamline refused: it conflicts with the present state"
	case e.status == 422:
		return "Streamline refused the request as invalid"
	case e.status == 429:
		return "too many requests or failed sign-ins: try again later"
	case e.status >= 500:
		return "Streamline failed to handle the request (HTTP " + strconv.Itoa(e.status) + ")"
	}
	return "unexpected answer from Streamline (HTTP " + strconv.Itoa(e.status) + ")"
}

// because puts what was being done in front of why it failed.
func because(what string, err error) error { return fmt.Errorf("%s: %s", what, explain(err)) }

// connectStatus is the HTTP status for a key check that failed.
func connectStatus(err error) int {
	for _, status := range []int{401, 403, 429} {
		if failed(err, status, "") {
			return status
		}
	}
	return 502
}

func (h *host) elapsed() time.Duration { return h.now().Sub(h.started) }

func (h *host) inTime() error {
	if h.elapsed() > readBudget {
		return errors.New("the list is too long to read in the time an extension has")
	}
	return nil
}

var errChanged = errors.New("the list changed while it was being read: try again")

// title is a movie or a series as the library lists it.
type title struct {
	ID        uint32 `json:"id"`
	TMDB      uint32 `json:"tmdb_id"`
	TVDB      uint32 `json:"tvdb_id"`
	Title     string `json:"title"`
	Year      uint16 `json:"year"`
	Monitored *bool  `json:"monitored"`

	note string // what has to be said of a title that this call is not known to have added
}

// added is the answer to an add.
func (t title) added(out map[string]any) map[string]any {
	if t.note != "" {
		out["note"] = t.note
	}
	return out
}

func (t title) external(kind string) uint32 {
	if kind == "movies" {
		return t.TMDB
	}
	return t.TVDB
}

// inLibrary finds titles by their provider id. The REST API has no such
// lookup, so it reads the list until all are found. A title missing from the
// result is certain not to be in the library: a partial read is an error.
func (h *host) inLibrary(kind string, want ...uint32) (map[uint32]title, error) {
	missing := map[uint32]bool{}
	for _, id := range want {
		missing[id] = true
	}
	found, seen := map[uint32]title{}, map[uint32]bool{}
	for page := 1; len(missing) > 0; page++ {
		if err := h.inTime(); err != nil {
			return nil, err
		}
		var list struct {
			Items []title `json:"items"`
			Total *int    `json:"total"`
		}
		if err := h.call("GET", fmt.Sprintf("/%s?page=%d&limit=%d", kind, page, pageSize), nil, &list); err != nil {
			return nil, err
		}
		if list.Items == nil || list.Total == nil {
			return nil, errUnreadable
		}
		for _, t := range list.Items {
			id := t.external(kind)
			if t.ID == 0 || t.Monitored == nil {
				return nil, errUnreadable
			}
			seen[t.ID] = true
			if missing[id] {
				found[id] = t
				delete(missing, id)
			}
		}
		if len(seen) >= *list.Total {
			break
		}
		if len(list.Items) == 0 {
			return nil, errChanged
		}
	}
	return found, nil
}

// addTitle registers a title and turns its monitoring off, which the REST API
// can only do in two steps. A title that Streamline says is in the library is left as it is.
func (h *host) addTitle(kind string, id uint32, body map[string]any) (title, error) {
	noun, provider := "movie", "TMDB"
	if kind == "series" {
		noun, provider = "series", "TVDB"
	}
	var t title
	err := h.change("POST", "/"+kind, body, &t)
	if err == nil && (t.ID == 0 || t.external(kind) != id) {
		err = errUnreadable
	}
	if err != nil {
		return h.unadded(kind, noun, provider, id, err)
	}
	var after title
	path := fmt.Sprintf("/%s/%d", kind, t.ID)
	err = h.change("PATCH", path, map[string]any{"monitored": false}, &after)
	if err == nil && (after.ID != t.ID || after.Monitored == nil || *after.Monitored) {
		err = errUnreadable
	}
	if err == nil {
		return after, nil
	}
	// The answer does not prove it, so the title itself tells.
	var now title
	if h.call("GET", path, nil, &now) != nil || now.ID != t.ID || now.external(kind) != id || now.Monitored == nil {
		return title{}, fmt.Errorf("the %s was added with library ID %d and may be monitored, so Streamline may download it by itself: turning monitoring off was not confirmed (%s), and the library could not be read. Look in Streamline", noun, t.ID, explain(err))
	}
	if *now.Monitored {
		return title{}, fmt.Errorf("the %s was added with library ID %d and IS monitored, so Streamline may download it by itself: turning monitoring off was not confirmed (%s). Turn it off in Streamline", noun, t.ID, explain(err))
	}
	return now, nil
}

// unadded says what is in the library after an add that was refused or that got no clear answer.
// It changes nothing. The library was not read before the add, so of a title that is there now
// nobody can say who added it: this call, or somebody who wants its monitoring as it is.
func (h *host) unadded(kind, noun, provider string, id uint32, failure error) (title, error) {
	exists, sure := failed(failure, 409, ""), !uncertain(failure)
	var e *hostError
	gaveUp := errors.As(failure, &e) && e.status == 500 && e.body == "internal error" // Streamline's own words for an unknown ID, too
	found, err := h.inLibrary(kind, id)
	t, there := found[id]
	why := explain(failure)
	state := "is not monitored"
	if there && *t.Monitored {
		state = "IS monitored, so Streamline may download it by itself"
	}
	switch {
	case err != nil && exists:
		return title{}, because("Streamline says that the "+noun+" is in the library, but it could not be read", err)
	case err != nil && sure:
		return title{}, fmt.Errorf("Streamline refused to add the %s: %s. Whether it is in the library could not be read (%s)", noun, why, explain(err))
	case err != nil:
		return title{}, fmt.Errorf("it is not known whether the %s was added (%s), and the library could not be read (%s); if it is in the library, it may be monitored: check before trying again", noun, why, explain(err))
	case there && exists:
		t.note = fmt.Sprintf("Streamline answered that the %s is in the library. It %s. Who added it is not known, so its monitoring was left as it was.", noun, state)
		return t, nil
	case exists:
		return title{}, errors.New("Streamline says that the " + noun + " is in the library, but does not list it")
	case there && !sure && !*t.Monitored: // what was asked for, whoever did it
		t.note = fmt.Sprintf("The %s is in the library and %s. Whether this call added it is not certain (%s).", noun, state, why)
		return t, nil
	case there:
		advice := ""
		if *t.Monitored {
			advice = ": if nobody wants it, turn it off in Streamline"
		}
		return title{}, fmt.Errorf("the %s is in the library with library ID %d and %s. Whether this call added it is not certain (%s), so its monitoring was left as it was%s", noun, t.ID, state, why, advice)
	case failed(failure, 422, "no_quality_profile"):
		return title{}, errors.New("configure a default " + noun + " quality profile first")
	case gaveUp:
		return title{}, fmt.Errorf("Streamline could not register the %s, and it is not in the library: check the %s ID before trying again", noun, provider)
	case sure:
		return title{}, because("nothing was changed, the "+noun+" was not registered", failure)
	}
	return title{}, fmt.Errorf("it is not known whether the %s was added (%s): it is not in the library now, but the request may still be at work, and then it will be monitored. Check the library and the %s ID before trying again", noun, why, provider)
}
