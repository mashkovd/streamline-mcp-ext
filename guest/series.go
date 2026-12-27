package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"
)

type show struct {
	title
	Seasons []struct {
		Number   uint16    `json:"number"`
		Episodes []episode `json:"episodes"`
	} `json:"seasons"`
}

type episode struct {
	ID      uint32 `json:"id"`
	Number  uint16 `json:"number"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	AirDate string `json:"air_date"`
	HasFile *bool  `json:"has_file"`
	Path    string `json:"path"`
	Missing bool   `json:"missing_from_disk"`
}

func (h *host) show(id uint32) (show, error) {
	var s show
	err := h.call("GET", fmt.Sprintf("/series/%d", id), nil, &s)
	if err == nil && s.ID != id {
		err = errUnreadable
	}
	return s, err
}

func searchSeriesTitles(h *host, a args) (any, error) {
	q, err := titleQuery(a)
	if err != nil {
		return nil, err
	}
	var found struct {
		Items []struct {
			TVDB  uint32 `json:"tvdb_id"`
			Title string `json:"title"`
			Year  uint16 `json:"year"`
			// TVDB's own images are not passed on.
			Poster string `json:"poster_url"`
		} `json:"items"`
	}
	err = h.call("GET", "/series/lookup?"+url.Values{"query": {q}}.Encode(), nil, &found)
	if err == nil && found.Items == nil {
		err = errUnreadable
	}
	if err != nil {
		return nil, because("series search failed", err)
	}
	undated := false
	rows, ids, all := []map[string]any{}, []uint32{}, []fit{}
	for _, s := range found.Items {
		// TVDB's lookup takes no year, so the filter is applied here.
		year, f := a.small("year"), fits(q, a.small("year"), s.Year, s.Title)
		if s.TVDB == 0 || year != 0 && s.Year != year {
			// One without a year may be the one that is meant.
			undated = undated || s.TVDB != 0 && f.near
			continue
		}
		row := map[string]any{"title": s.Title, "year": s.Year, "tvdb_id": s.TVDB}
		if poster := posterAddress(s.Poster); poster != "" {
			row["poster_url"] = poster
		}
		rows, all = append(rows, row), append(all, f)
		ids = append(ids, s.TVDB)
	}
	// The lookup's own already_added is silent when its library check fails.
	library, err := h.inLibrary("series", ids...)
	if err != nil {
		return nil, because("could not check the series library", err)
	}
	for i, id := range ids {
		if s, ok := library[id]; ok {
			rows[i]["series_id"] = s.ID
		}
	}
	if i := single(all); i >= 0 && !undated {
		row := rows[i]
		row["exact_match"] = true
		rows = slices.Insert(slices.Delete(rows, i, i+1), 0, row)
	}
	return map[string]any{"series": rows}, nil
}

func seriesDetails(h *host, a args) (any, error) {
	id := a.id("tvdb_id")
	library, err := h.inLibrary("series", id)
	if err != nil {
		return nil, because("could not check the series library", err)
	}
	known, inLibrary := library[id]
	_, oneSeason := a["season"]
	if !inLibrary {
		if oneSeason {
			return nil, errors.New("Streamline lists episodes only for a series in the library: add it first, new series are unmonitored")
		}
		var d struct {
			Seasons  *uint16 `json:"season_count"`
			Episodes *uint16 `json:"episode_count"`
		}
		if err := h.call("GET", fmt.Sprintf("/series/lookup/%d", id), nil, &d); err != nil {
			return nil, because("could not read the series from TVDB", err)
		}
		out := map[string]any{"in_library": false, "note": "seasons and episodes can be listed once the series is in the library"}
		if d.Seasons != nil {
			out["season_count"] = *d.Seasons
		}
		if d.Episodes != nil {
			out["episode_count"] = *d.Episodes
		}
		return out, nil
	}
	s, err := h.show(known.ID)
	if err != nil {
		return nil, because("could not read the series", err)
	}
	rows := []map[string]any{}
	for _, season := range s.Seasons {
		if !oneSeason {
			rows = append(rows, map[string]any{"season": season.Number, "count": len(season.Episodes)})
			continue
		}
		if season.Number != a.small("season") {
			continue
		}
		for _, e := range season.Episodes {
			row := map[string]any{"season": season.Number, "episode": e.Number}
			if e.Title != "" {
				row["title"] = e.Title
			}
			rows = append(rows, row)
		}
	}
	start := min(int(a.small("offset")), len(rows))
	return map[string]any{"entries": rows[start:min(start+40, len(rows))]}, nil
}

func addSeries(h *host, a args) (any, error) {
	if !a.yes("confirm") {
		return nil, errors.New("confirm adding this series to the library first")
	}
	id := a.id("tvdb_id")
	s, err := h.addTitle("series", id, map[string]any{"tvdb_id": id, "preset": "none"})
	if err != nil {
		return nil, err
	}
	return s.added(map[string]any{
		"series_id": s.ID, "title": s.Title, "year": s.Year, "monitored": *s.Monitored, "tvdb_id": s.TVDB,
	}), nil
}

// wantedEpisodes are the aired episodes of a season, or the one episode, that
// Streamline still wants.
func wantedEpisodes(s show, season, number uint16, now time.Time) []uint32 {
	var ids []uint32
	for _, se := range s.Seasons {
		if se.Number != season {
			continue
		}
		for _, e := range se.Episodes {
			if number != 0 && e.Number != number || e.Status != "wanted" {
				continue
			}
			if aired, ok := parseDate(e.AirDate); ok && !aired.After(now) {
				ids = append(ids, e.ID)
			}
		}
	}
	slices.Sort(ids)
	return ids
}

func parseDate(s string) (time.Time, bool) {
	for _, layout := range []string{time.DateOnly, time.RFC3339Nano} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func searchSeriesReleases(h *host, a args) (any, error) {
	s, err := h.show(a.id("series_id"))
	if err != nil {
		return nil, because("could not read the series", err)
	}
	t := target{Series: s.ID, TVDB: s.TVDB, Season: a.small("season"), Episode: a.small("episode")}
	t.Episodes = wantedEpisodes(s, t.Season, t.Episode, h.now())
	if len(t.Episodes) == 0 {
		return nil, errors.New("no aired episode is wanted there: it is unknown to Streamline, not aired, already in the library or downloading")
	}
	path := fmt.Sprintf("/series/%d/seasons/%d/search", s.ID, t.Season)
	if t.Episode != 0 {
		if len(t.Episodes) != 1 {
			return nil, errors.New("Streamline lists this episode more than once")
		}
		path = fmt.Sprintf("/series/%d/episodes/%d/search", s.ID, t.Episodes[0])
	}
	var found struct {
		Items []json.RawMessage `json:"items"`
	}
	err = h.call("POST", path, nil, &found)
	if err == nil && found.Items == nil {
		err = errUnreadable
	}
	if err != nil {
		return nil, because("series release search failed", err)
	}
	options, out, err := h.offer(kindSeries, t, found.Items)
	if err != nil {
		return nil, because("series release search failed", err)
	}
	head := map[string]any{}
	if s.Year != 0 {
		head["year"] = s.Year
	}
	data := map[string]any{"series_title": s.Title, "series_id": s.ID, "releases": options}
	out.tell(data, h.limit)
	return headed{data, head}, nil
}

// checkPayload refuses a TV release whose files are not known to fit the limit
// together.
func (h *host) checkPayload(c *choice) error {
	var list struct {
		Files []struct {
			Size *int64 `json:"size"`
		} `json:"files"`
	}
	unknown := "cannot verify payload within the limit of " + h.limit.String() + ", nothing was started"
	if err := h.call("POST", fmt.Sprintf("/series/%d/seasons/%d/release-files", c.target.Series, c.target.Season), c.release, &list); err != nil {
		return because(unknown, err)
	}
	var sum int64
	large := false
	for _, f := range list.Files {
		if f.Size == nil || *f.Size < 0 {
			return because(unknown, errUnreadable)
		}
		if large = large || *f.Size > h.limit.bytes()-sum; !large { // so the sum cannot overflow
			sum += *f.Size
		}
	}
	switch {
	case large:
		return errors.New("the files of this release are together larger than the limit of " + h.limit.String() + ", nothing was started; choose another release. " + changeLimit)
	case sum == 0:
		return errors.New(unknown + "; choose another release")
	}
	return nil
}

func startSeriesDownload(h *host, a args) (any, error) {
	c, r, err := h.take(kindSeries, a)
	if err != nil {
		return nil, err
	}
	t := c.target
	s, err := h.show(t.Series)
	if err != nil {
		return nil, because("could not re-check the series, nothing was started", err)
	}
	if len(t.Episodes) == 0 || s.TVDB != t.TVDB || !slices.Equal(t.Episodes, wantedEpisodes(s, t.Season, t.Episode, h.now())) {
		return nil, errors.New("the wanted episodes have changed since the search; nothing was started, search again")
	}
	if err := h.checkPayload(c); err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/series/%d/seasons/%d/grab", t.Series, t.Season)
	if t.Episode != 0 {
		path = fmt.Sprintf("/series/%d/episodes/%d/grab", t.Series, t.Episodes[0])
	}
	start := h.now()
	at, until, err := h.grab(path, c)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"series_id": t.Series, "season": t.Season, "episode": t.Episode, "dispatched_at": at}
	h.addDownloadID(out, t, r.Title, start, until)
	return out, nil
}
