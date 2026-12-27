package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Putting a chosen release in the place of a download. How one is cancelled is in cancel.go.
//
// Streamline has POST /activity/queue/{id}/replace, but that one searches by
// itself, takes the best release it finds and blocks the old one. A release the
// user chose is therefore started first, looked up, and only then is the old
// download cancelled. DELETE /activity/queue/{id} is called without blocklist.

const (
	notCancellable = "NOT_CANCELLABLE: "
	notReplaceable = "NOT_REPLACEABLE: "
	recentFailure  = 30 * 24 * time.Hour
	maxExcluded    = 30
	blocklistPage  = 100 // the most /activity/blocklist gives
)

func (q queue) find(id uint32) *record {
	for _, r := range q.Items {
		if r.ID == id {
			return &r
		}
	}
	return nil
}

// unfinished says why a queue entry must be left alone, "" when it may go.
// Only what Streamline reports as still downloading may.
func (r record) unfinished() string {
	switch r.Status {
	case "downloading", "stalled", "paused", "error":
		if r.Progress < 1 {
			return ""
		}
		return "it has finished downloading and waits to be imported"
	case "importing":
		return "it has finished downloading and is being imported"
	case "held":
		return "it has finished downloading and is held for an import decision, which an administrator makes in Streamline"
	}
	return "its state is not known"
}

// running gives a download that has not finished, as far as the queue tells, and the
// queue that has it, taken at since or later.
func (h *host) running(id uint32, prefix string, since time.Time) (*record, queue, error) {
	q, err := h.queueSince(since)
	if err == nil && q.find(id) == nil && q.RefreshedAt.Before(h.started) {
		q, err = h.queueSince(h.started) // it may be newer than the first snapshot
	}
	if err != nil {
		return nil, q, because("could not read the download queue, nothing was changed", err)
	}
	r := q.find(id)
	if r == nil {
		return nil, q, h.ended(id, prefix, "; nothing was changed")
	}
	if why := r.unfinished(); why != "" {
		return nil, q, errors.New(prefix + why + "; nothing was changed")
	}
	return r, q, nil
}

// errGone is a download that is in neither list, which only a removal does.
var errGone = errors.New("the download is neither in the queue nor in the history: it was cancelled already or never existed; nothing was changed")

// ended explains a download that is not in the queue. untouched says that nothing was changed, if so.
func (h *host) ended(id uint32, prefix, untouched string) error {
	r, err := h.finished(id)
	switch {
	case err != nil:
		return because("the download is not in the queue and the download history could not be read"+untouched, err)
	case r == nil:
		return errGone
	case r.Status == "failed":
		return errors.New(prefix + "it has already ended as failed" + untouched)
	}
	return errors.New(prefix + "it is already finished" + untouched)
}

// mayReplace says why nothing can take over from a download, whatever its title.
// Newer versions of Streamline tell it with can_replace, but leave it out both for no
// and when they are too old to know it. Then the blocklist decides, which came in the
// same change: whoever has none is asked for nothing more, as this extension starts and
// cancels by itself and needs only a torrent and a title for that.
func (h *host) mayReplace(r *record) error {
	switch {
	case r.Uploaded:
		return errors.New(notReplaceable + "its files were uploaded by hand, so it is not a download; nothing was changed")
	case r.Hash == "":
		return errors.New(notReplaceable + "Streamline names no torrent for it; nothing was changed")
	case r.CanReplace:
		return nil
	}
	_, _, err := h.blocklist(1, 1)
	switch {
	case noRoute(err):
		return nil
	case err != nil:
		return because("it could not be found out whether another release can take over from this download, nothing was changed", err)
	}
	return errors.New(notReplaceable + "Streamline does not let another release take over from this kind of download; nothing was changed")
}

// blocklist reads one page. noRoute(err) means that this Streamline has no such list.
func (h *host) blocklist(page, limit int) ([]record, int, error) {
	var list struct {
		Items []record `json:"items"`
		Total *int     `json:"total"`
	}
	err := h.call("GET", fmt.Sprintf("/activity/blocklist?page=%d&limit=%d", page, limit), nil, &list)
	if err == nil && (list.Items == nil || list.Total == nil) {
		err = errUnreadable
	}
	if err != nil {
		return nil, 0, err
	}
	return list.Items, *list.Total, nil
}

// work is the film or show itself, as far as the name of a release is held against it.
type work struct {
	Name     string `json:"title"`
	Original string `json:"original_title"`
	Year     uint16 `json:"year"`
}

var (
	yearToken = regexp.MustCompile(`\b(?:19|20)\d\d\b`)
	numbered  = regexp.MustCompile(`(?i)\bS\d{1,3}(?:E\d|\b)|\b\d{1,2}x\d{2}`)
)

// otherYear says that a release names the year of another film or show. Streamline
// tells that itself since 4.3.0; the rule is the same as there: the last year in the
// name counts, not one that opens it or belongs to the title, and one year off is no
// other. A show's episode can be named like a year, so there it must stand before the number.
func (w work) otherYear(release string, series bool) bool {
	if series {
		at := numbered.FindStringIndex(release)
		if at == nil {
			return false
		}
		release = release[:at[0]]
	}
	all := yearToken.FindAllStringIndex(release, -1)
	if len(all) == 0 || all[len(all)-1][0] == 0 || w.Year == 0 {
		return false
	}
	last := release[all[len(all)-1][0]:all[len(all)-1][1]]
	year, _ := strconv.Atoi(last)
	return max(year-int(w.Year), int(w.Year)-year) > 1 &&
		!slices.Contains(yearToken.FindAllString(w.Name+" "+w.Original, -1), last)
}

// replaceTarget is what a download is for: its title, and in why the reason
// when another release cannot take over from it. An error means that there are
// no releases to look for either.
func (h *host) replaceTarget(r *record) (t target, w work, why string, err error) {
	if err := h.mayReplace(r); err != nil {
		return t, w, "", err
	}
	switch {
	case r.Movie != nil && r.Movie.ID != 0:
		var m struct {
			work
			ID    uint32            `json:"id"`
			Files []json.RawMessage `json:"media_files"`
		}
		err := h.call("GET", fmt.Sprintf("/movies/%d", r.Movie.ID), nil, &m)
		if err == nil && m.ID != r.Movie.ID {
			err = errUnreadable
		}
		if err != nil {
			return t, w, "", because("could not read the movie, nothing was changed", err)
		}
		if len(m.Files) > 0 {
			why = hasFile
		}
		m.Name = r.Movie.Title
		return target{Movie: m.ID}, m.work, why, nil
	case r.Episode != nil && r.Episode.Series != 0 && r.Episode.Scope == "":
		return t, w, "", errors.New(notReplaceable + "Streamline does not say whether it is an episode, a season or a whole series; nothing was changed")
	case r.Episode == nil || r.Episode.Series == 0 || r.Episode.Scope != "episode" && r.Episode.Scope != "season":
		return t, w, "", errors.New(notReplaceable + "only the download of a movie, an episode or a season can be compared with other releases here; nothing was changed")
	}
	e := r.Episode
	s, err := h.show(e.Series)
	if err != nil {
		return t, w, "", because("could not read the series, nothing was changed", err)
	}
	w = work{Name: e.Show, Year: s.Year}
	t = target{Series: s.ID, TVDB: s.TVDB, Season: e.Season}
	if e.Scope == "season" {
		return t, w, "it is a season pack, and Streamline would file a second one under a single episode while the first is running. To change it, cancel it and start another one from search_series_releases", nil
	}
	t.Episode = e.Episode
	for _, season := range s.Seasons {
		for _, ep := range season.Episodes {
			if season.Number != e.Season || ep.Number != e.Episode {
				continue
			}
			if ep.HasFile == nil {
				return t, w, "", because("could not read the series, nothing was changed", errUnreadable)
			}
			t.Episodes = append(t.Episodes, ep.ID)
			if *ep.HasFile {
				why = hasFile
			}
		}
	}
	if len(t.Episodes) != 1 {
		return t, w, "", errors.New(notReplaceable + "Streamline does not list its episode exactly once; nothing was changed")
	}
	return t, w, why, nil
}

const hasFile = "the library already has a file for it, and Streamline would refuse to import a release started by hand beside that file"

func replaceKind(id uint32) string { return fmt.Sprintf("replace:%d", id) }

// plain reduces a release name to what survives another tracker's spelling.
func plain(title string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, title)
}

func (r record) sameTitle(t target) bool {
	if t.Movie != 0 {
		return r.Movie != nil && r.Movie.ID == t.Movie
	}
	return r.Episode != nil && r.Episode.Series == t.Series
}

// unwanted collects the releases of a title that are no alternative, by plain
// name, with the reason: running, failed lately, or blocked. blind says that this
// Streamline does not tell which are blocked.
func (h *host) unwanted(r *record, t target) (out map[string]string, blind bool, err error) {
	out = map[string]string{}
	q, err := h.queue()
	if err != nil {
		return nil, false, because("could not read the download queue", err)
	}
	oldest := h.now().Add(-recentFailure)
	err = h.history(func(d record) bool {
		if d.UpdatedAt != nil && d.UpdatedAt.Before(oldest) {
			return false
		}
		if d.Status == "failed" && d.sameTitle(t) {
			out[plain(d.Title)] = "failed in the last 30 days"
		}
		return true
	})
	if err != nil {
		return nil, false, because("could not read download history", err)
	}
	for page, seen := 1, 0; ; page++ {
		if err := h.inTime(); err != nil {
			return nil, false, err
		}
		items, total, err := h.blocklist(page, blocklistPage)
		if page == 1 && noRoute(err) {
			blind = true
			break
		}
		if err != nil {
			return nil, false, because("could not read the blocklist", err)
		}
		for _, d := range items {
			if d.sameTitle(t) {
				out[plain(d.Title)] = "blocklisted"
			}
		}
		if seen += len(items); seen >= total {
			break
		}
		if len(items) == 0 {
			return nil, false, errChanged
		}
	}
	for _, d := range q.Items {
		if d.sameTitle(t) {
			out[plain(d.Title)] = "already in the queue"
		}
	}
	out[plain(r.Title)] = "the current release"
	return out, blind, nil
}

var notTheFilm = regexp.MustCompile(`(?i)(^|[^a-z])(trailer|teaser|featurette|sample)s?([^a-z]|$)`)

func downloadAlternatives(h *host, a args) (any, error) {
	r, q, err := h.running(a.id("id"), notReplaceable, time.Time{})
	if err != nil {
		return nil, err
	}
	t, w, why, err := h.replaceTarget(r)
	if err != nil {
		return nil, err
	}
	unwanted, blind, err := h.unwanted(r, t)
	if err != nil {
		return nil, err
	}
	var results []json.RawMessage
	if t.Movie != 0 {
		err = h.call("POST", fmt.Sprintf("/movies/%d/search", t.Movie), nil, &results)
	} else {
		path := fmt.Sprintf("/series/%d/seasons/%d/search", t.Series, t.Season)
		if len(t.Episodes) == 1 {
			path = fmt.Sprintf("/series/%d/episodes/%d/search", t.Series, t.Episodes[0])
		}
		var found struct {
			Items []json.RawMessage `json:"items"`
		}
		err = h.call("POST", path, nil, &found)
		results = found.Items
	}
	if err == nil && results == nil {
		err = errUnreadable
	}
	if err != nil {
		return nil, because("release search failed", err)
	}
	var left []json.RawMessage
	excluded, count, bySize := []map[string]any{}, 0, leftOut{}
	for _, raw := range results {
		var o release
		if json.Unmarshal(raw, &o) != nil {
			return nil, because("release search failed", errUnreadable)
		}
		reason := unwanted[plain(o.Title)]
		switch {
		case reason != "":
		case o.BlockedAt != nil:
			reason = "blocklisted"
		case o.NoSeeders:
			reason = "no seeders"
		case notTheFilm.MatchString(o.Title) && !notTheFilm.MatchString(w.Name):
			reason = "a trailer or sample"
		case w.otherYear(o.Title, t.Movie == 0):
			reason = "names another year"
		case o.Rejected:
			reason = "refused by the quality profile"
		case o.Size <= 0:
			reason = "of unknown size"
			bySize.unknown++
		case o.Size > h.limit.bytes():
			reason = "larger than the limit of " + h.limit.String()
			bySize.larger++
		case len(left) == maxOptions:
			reason = fmt.Sprintf("only the first %d are shown", maxOptions)
		default:
			left = append(left, raw)
			continue
		}
		if count++; count <= maxExcluded {
			excluded = append(excluded, map[string]any{"title": o.Title, "reason": reason})
		}
	}
	kind := replaceKind(r.ID)
	if why != "" {
		kind = kindNone
	}
	options, _, err := h.offer(kind, t, left)
	if err != nil {
		return nil, because("release search failed", err)
	}
	out := map[string]any{
		"id": r.ID, "current_release": r.Title, "replaceable": why == "", "releases": options,
		"excluded": excluded, "excluded_count": count,
	}
	bySize.tell(out, h.limit)
	if why != "" {
		out["note"] = notReplaceable + why
	} else if h.torrents().name(*r) == "" {
		out["note"] = "Tell the user before they choose: Streamline does not say which files this download writes. If the chosen release has files of the same name, replacing the download removes them too, and the new one may fail."
		if (&rivalry{}).season(r, q, torrents{}) != "" {
			out["note"] = out["note"].(string) + " The same goes for the downloads of other episodes of this season."
		}
	}
	if blind {
		out["blocklist_note"] = "This version of Streamline does not tell which releases are blocked. One that was blocked more than 30 days ago can be among these."
	}
	return out, nil
}

func replaceDownload(h *host, a args) (any, error) {
	if !a.yes("confirm") {
		return nil, errors.New("confirm the replacement and the chosen release with the user first")
	}
	id := a.id("id")
	old, before, err := h.running(id, notReplaceable, h.started)
	if err != nil {
		return nil, err
	}
	// Asked before anything is started: may this key cancel, and can the old
	// download be reached to be cancelled? Only an administrator may ask.
	err = h.call("POST", "/download-clients/"+url.PathEscape(old.Client)+"/test", nil, bare{status: 200, orObject: true})
	if failed(err, 403, "") || failed(err, 429, "") {
		return nil, because("nothing was changed", err)
	} else if err != nil {
		return nil, errors.New("Streamline did not reach the download client, so the download could not be replaced; nothing was changed")
	}
	kinds, err := h.clientKinds()
	if err == nil {
		err = kinds.known(old)
	}
	if err != nil {
		return nil, because("nothing was changed", err)
	}
	t, _, why, err := h.replaceTarget(old)
	if err != nil {
		return nil, err
	}
	if why != "" {
		return nil, errors.New(notReplaceable + why + "; nothing was changed")
	}
	// The old one would have to stay then, so nothing is started beside it.
	others := &rivalry{}
	if before, err = others.look(h, old, before); err != nil {
		return nil, because("nothing was changed", err)
	}
	if len(others.near(old, before, kinds)) > 0 {
		if d := others.endangers(old, before, others.torrents(h), 0); d != nil && d.final {
			return nil, errors.New(notReplaceable + d.why + "; nothing was changed")
		} else if d != nil {
			return nil, errors.New("nothing was changed: " + d.why)
		}
	}
	c, r, err := h.take(replaceKind(id), a)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(c.target, t) {
		return nil, errors.New("the title has changed since the search; nothing was changed, ask for the alternatives again")
	}
	path := fmt.Sprintf("/movies/%d/grab", t.Movie)
	if t.Series != 0 {
		if err := h.checkPayload(c); err != nil {
			return nil, err
		}
		path = fmt.Sprintf("/series/%d/episodes/%d/grab", t.Series, t.Episodes[0])
	}
	start := h.now()
	out := func(status, note string, download uint32) (any, error) {
		m := map[string]any{"id": id, "status": status, "title": r.Title}
		if download != 0 {
			m["download_id"] = download
		}
		if note != "" {
			m["note"] = note
		}
		return m, nil
	}
	const left = "The chosen release was started. The old download left the queue in the meantime and was not cancelled by this call: see download_status. If it was replaced twice at once, another release of the title is downloading too: look at download_queue and let the user decide which one to keep."
	const both = "Both downloads may be running now. Tell the user and let them decide which one to keep."
	_, until, err := h.grab(path, c)
	if errors.Is(err, errUnconfirmed) {
		return out("unconfirmed", "It is not known whether the chosen release was started. The old download was left as it was. Look at download_queue before any further action.", 0)
	} else if err != nil {
		return nil, fmt.Errorf("%w; the old download was left as it was", err)
	}
	created, q := h.findStarted(t, r.Title, start, until)
	kept := func(why string) (any, error) {
		return out("started_old_kept", "The chosen release was started, but the old download was not cancelled: "+why+". "+both, created)
	}
	fresh := q.find(created)
	if created == 0 || fresh == nil {
		return kept("the new one could not be found in the queue with certainty")
	}
	if fresh.Status == "error" {
		return kept("the download client reports an error for the new one")
	}
	if old = q.find(id); old == nil {
		return out("started_old_gone", left, created)
	}
	if why := old.unfinished(); why != "" {
		return kept(why)
	}
	if _, why := shareFiles(old, q, others.torrents(h)); why != "" {
		return kept(why)
	}
	gone, known, err := h.cancel(old, q, kinds, created, others)
	if err == errGone {
		return out("started_old_gone", left, created)
	} else if errors.Is(err, errGone) {
		return out("started_old_gone", "The chosen release was started. Of the old one: "+err.Error()+". If it was replaced twice at once, another release of the title is downloading too: look at download_queue.", created)
	} else if err != nil && known {
		return kept(err.Error())
	} else if err != nil {
		shared := strings.Join(gone.risks(), " ")
		if shared != "" {
			shared = " If the old one was cancelled: " + shared
		}
		return out("started_old_unknown", "The chosen release was started. "+explain(err)+". "+both+shared, created)
	}
	m := map[string]any{"id": id, "status": "replaced", "title": r.Title, "download_id": created}
	gone.tell(m)
	return m, nil
}

// episodeList finds the episodes that a release names: S02E07E08, S02E07-E08, S02E07-08, S02E07 + S02E08, 2x07-08.
// A dash means all from the first to the last. A number alone counts only right after a dash and with no letter or
// digit behind it, so S02E07-1080p and S02E07-10bit name one episode.
var (
	episodeList = regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:S(\d{1,3})[ ._-]?E|(\d{1,2})x)(\d{1,4})((?:[ ._]?[-–+&,]?[ ._]?(?:S\d{1,3})?E\d{1,4}|[-–](?:\d{1,2}x)?\d{1,3}\b|x\d{2}\b)*)`)
	nextEpisode = regexp.MustCompile(`(?i)([-–]?)[ ._]?(?:S(\d{1,3})E|(\d{1,2})x|[Ex])?(\d{1,4})`)
)

// place is an episode of a series. 0 and last stand for the first and the last one there is.
type place struct{ season, episode int }

const last = 1 << 20

func (p place) compare(o place) int {
	return cmp.Or(cmp.Compare(p.season, o.season), cmp.Compare(p.episode, o.episode))
}

// span is all episodes from one to another, also over several seasons: from S01E12 to S02E02 is the end of season 1 and
// the beginning of season 2, however many episodes season 1 has.
type span struct{ from, to place }

func (s span) meets(o span) bool { return s.from.compare(o.to) <= 0 && o.from.compare(s.to) <= 0 }

// spans are the episodes that the download of an episode, a season or a series is known to hold: what it is filed
// under, and what its release names.
func (r record) spans() []span {
	e := r.Episode
	filed := span{place{int(e.Season), int(e.Episode)}, place{int(e.Season), int(e.Episode)}}
	switch e.Scope {
	case "episode":
	case "season":
		filed.from.episode, filed.to.episode = 0, last
	default: // the whole series, or not told
		return []span{{place{0, 0}, place{last, last}}}
	}
	all := []span{filed}
	number := func(s string) int { n, _ := strconv.Atoi(s); return n }
	for _, m := range episodeList.FindAllStringSubmatch(r.Title, -1) {
		at := place{number(m[1] + m[2]), number(m[3])}
		named := []span{{at, at}}
		for _, m := range nextEpisode.FindAllStringSubmatch(m[4], -1) {
			next := place{at.season, number(m[4])}
			if season := m[2] + m[3]; season != "" {
				next.season = number(season)
			}
			if m[1] != "" && at.compare(next) < 0 {
				named = append(named, span{at, next})
			} else {
				named = append(named, span{next, next})
			}
			at = next
		}
		// 2x07 is an episode only if this download is filed under it: 5.1x264 and 16x9 look the same.
		if m[1] == "" && !slices.ContainsFunc(named, filed.meets) {
			continue
		}
		all = append(all, named...)
	}
	return all
}

// meets says that two downloads of a series are known to have an episode in common.
func (r record) meets(o record) bool {
	others := o.spans()
	return slices.ContainsFunc(r.spans(), func(s span) bool { return slices.ContainsFunc(others, s.meets) })
}

// sameSeason says that two downloads of a series have episodes of one season, as far as that is known.
func (r record) sameSeason(o record) bool {
	seasons := func(r record) []span {
		all := r.spans()
		for i := range all {
			all[i].from.episode, all[i].to.episode = 0, last
		}
		return all
	}
	others := seasons(o)
	return slices.ContainsFunc(seasons(r), func(s span) bool { return slices.ContainsFunc(others, s.meets) })
}

// sibling says that another download is of the same series.
func (r record) sibling(o record) bool {
	return r.ID != o.ID && r.Episode != nil && o.Episode != nil && r.Episode.Series != 0 && r.Episode.Series == o.Episode.Series
}

// touches says that a removal of this download concerns another one: it can hold the same movie or episode, or it is
// one of the same series that is known to have the same torrent or files of the same name.
func (r record) touches(o record, own torrents) bool {
	return r.rivals(o) || r.sibling(o) && (r.sameTorrent(o) || own.name(r) != "" && strings.EqualFold(own.name(r), own.name(o)))
}

func (r record) sameTorrent(o record) bool { return r.Hash != "" && strings.EqualFold(r.Hash, o.Hash) }

// rivals says that another download can hold the same movie or episode.
func (r record) rivals(o record) bool {
	switch {
	case r.ID == o.ID:
		return false
	case r.Movie != nil && r.Movie.ID != 0:
		return o.Movie != nil && o.Movie.ID == r.Movie.ID
	}
	return r.sibling(o) && r.meets(o)
}
