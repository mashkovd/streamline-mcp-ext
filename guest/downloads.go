package main

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"time"
)

// record is a download as the queue or the history lists it.
type record struct {
	ID        uint32     `json:"id"`
	Title     string     `json:"title"`
	Status    string     `json:"status"`
	Progress  float64    `json:"progress"`
	Size      int64      `json:"size"`
	Selected  int64      `json:"selected_bytes"` // left out unless only some files of the torrent are loaded
	Speed     *int64     `json:"download_speed"`
	ETA       *int64     `json:"eta"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
	Imported  *time.Time `json:"imported_at"`
	Movie     *struct {
		ID    uint32 `json:"id"`
		Title string `json:"title"`
	} `json:"movie"`
	Episode *struct {
		Show    string `json:"show_title"`
		Series  uint32 `json:"series_id"`
		Season  uint16 `json:"season"`
		Episode uint16 `json:"episode"`
		Scope   string `json:"scope"`
	} `json:"episode"`
	Client     string `json:"download_client"`
	Hash       string `json:"torrent_hash"`
	Uploaded   bool   `json:"uploaded"`    // files a person gave to Streamline, no download
	CanReplace bool   `json:"can_replace"` // left out for no, and by 4.2.0
	Retryable  *bool  `json:"retryable"`   // the import failed, and its files are still there; not told by 4.2.0
	Failure    string `json:"failure_reason"`
	Blocked    string `json:"blocked_reason"` // not told by 4.2.0
}

// fileless says that a failed download is known to have left no files: it never finished, or
// Streamline removed its torrent with them. 4.3.0 says so with retryable, which is false as well for
// a release that a person has blocked afterwards, and that takes no file away. Of 4.2.0 only the
// words are known with which a held one was rejected.
func (r record) fileless() bool {
	if r.Status != "failed" {
		return false
	}
	if r.Retryable != nil {
		return !*r.Retryable && r.Blocked != "by_hand"
	}
	return r.Failure == "rejected by user" || r.Failure == "rejected by user (re-grab)"
}

// video says that a download is of a film or of episodes. Streamline downloads music and
// books as well, and those are none of this server's business: they are not listed, and an
// ID of one is answered like an ID that does not exist. So would be one that Streamline names no
// title for; 4.2.0 and 4.3.0 take those out of the queue by themselves. It sends an empty movie with every record that is not a movie's.
func (r record) video() bool {
	return r.Movie != nil && r.Movie.ID != 0 || r.Episode != nil && r.Episode.Series != 0
}

// bytes is the size of what is loaded: as the indexer gave it for the release, or of the
// chosen files. 0 means that Streamline does not know it.
func (r record) bytes() int64 {
	if r.Selected > 0 {
		return r.Selected
	}
	return max(r.Size, 0)
}

type queue struct {
	Items       []record  `json:"items"`
	RefreshedAt time.Time `json:"refreshed_at"`
	others      []uint32  // the IDs that are left out of Items, as they are no video
}

// queue reads the downloads of films and episodes. When Streamline cannot read a torrent, it
// repeats the last status and progress and does not say so: only a change proves a reading.
func (h *host) queue() (queue, error) {
	var q queue
	err := h.call("GET", "/activity/queue", nil, &q)
	if err == nil && (q.Items == nil || q.RefreshedAt.IsZero()) {
		err = errUnreadable
	}
	q.Items = slices.DeleteFunc(q.Items, func(r record) bool {
		if !r.video() {
			q.others = append(q.others, r.ID)
		}
		return !r.video()
	})
	return q, err
}

// queueSince reads a queue taken at or after t. Streamline serves the same
// snapshot for two seconds, so one taken for somebody else can be too old to
// show a new download.
func (h *host) queueSince(t time.Time) (queue, error) {
	for try := 0; ; try++ {
		q, err := h.queue()
		if err != nil || !q.RefreshedAt.Before(t) {
			return q, err
		}
		if try == 3 || h.elapsed() > readBudget {
			return queue{}, errors.New("Streamline's queue is out of date")
		}
		h.sleep(700 * time.Millisecond)
	}
}

func (h *host) historyPage(cursor string) (items []record, next string, total int, err error) {
	params := url.Values{"limit": {fmt.Sprint(historyPage)}}
	if cursor != "" {
		params.Set("cursor", cursor)
	}
	var p struct {
		Items []record `json:"items"`
		Next  string   `json:"next_cursor"`
		Total *int     `json:"total"`
	}
	if err := h.call("GET", "/activity/history?"+params.Encode(), nil, &p); err != nil {
		return nil, "", 0, err
	}
	if p.Items == nil || p.Total == nil {
		return nil, "", 0, errUnreadable
	}
	return p.Items, p.Next, *p.Total, nil
}

// findStarted finds the record a grab made. The grab itself does not name it, so
// it is looked for among the records made between the request and its answer: exactly one
// must match, in the queue or in the history, or the id is 0. One made after the answer
// is somebody else's, also if it is the only one because the right one was removed
// meanwhile. The queue it read comes with it.
func (h *host) findStarted(t target, title string, since, until time.Time) (uint32, queue) {
	q, err := h.queueSince(h.now())
	var recent []record
	if err == nil {
		recent, _, _, err = h.historyPage("")
	}
	ids := map[uint32]bool{}
	for _, r := range append(q.Items, recent...) {
		if r.Title == title && !r.CreatedAt.Before(since) && !r.CreatedAt.After(until) && r.is(t) {
			ids[r.ID] = true
		}
	}
	if err == nil && len(ids) == 1 {
		for id := range ids {
			return id, q
		}
	}
	return 0, q
}

func (h *host) addDownloadID(out map[string]any, t target, title string, since, until time.Time) {
	if id, _ := h.findStarted(t, title, since, until); id != 0 {
		out["download_id"] = id
		return
	}
	out["note"] = "the download was started, but its download_id could not be determined with certainty: find it with download_queue. If this very release was downloading already for other episodes, these were joined to that download"
}

func (r record) is(t target) bool {
	if t.Movie != 0 {
		return r.Movie != nil && r.Movie.ID == t.Movie
	}
	return r.Episode != nil && r.Episode.Series == t.Series && r.Episode.Season == t.Season &&
		(t.Episode == 0 || r.Episode.Episode == t.Episode)
}

func downloadQueue(h *host, _ args) (any, error) {
	q, err := h.queue()
	if err != nil {
		return nil, because("could not read the download queue", err)
	}
	items := []map[string]any{}
	for _, r := range q.Items {
		item := map[string]any{"id": r.ID, "title": r.Title, "status": r.Status, "progress": r.Progress}
		if size := r.bytes(); size > 0 {
			item["size_bytes"] = size
		}
		if r.Speed != nil {
			item["download_speed"] = *r.Speed
		}
		if r.ETA != nil {
			item["eta"] = *r.ETA
		}
		items = append(items, item)
	}
	out := map[string]any{"items": items, "refreshed_at": q.RefreshedAt}
	if len(q.others) > 0 {
		out["not_shown"] = len(q.others)
		out["note"] = "not_shown counts the downloads in Streamline's queue that are not of a film or a series, or that Streamline names no title for. This server does not serve them."
	}
	return out, nil
}

func controlDownload(h *host, a args) (any, error) {
	action := a.text("action")
	if action != "pause" && action != "resume" {
		return nil, errors.New("action must be pause or resume")
	}
	id := a.id("id")
	q, err := h.queue()
	if err == nil && q.find(id) == nil && q.RefreshedAt.Before(h.started) {
		q, err = h.queueSince(h.started) // it may be newer than the first snapshot
	}
	if err != nil {
		return nil, because("nothing was changed, could not read the download queue", err)
	}
	if q.find(id) == nil {
		return nil, errors.New("download was not found")
	}
	err = h.change("POST", fmt.Sprintf("/activity/queue/%d/%s", id, action), nil, bare{status: 204})
	switch {
	case failed(err, 404, ""):
		return nil, errors.New("download was not found")
	case failed(err, 409, ""):
		return nil, errors.New("download is held for an import decision")
	case uncertain(err):
		return nil, fmt.Errorf("it is not known whether the download was %sd (%s): look at download_queue before trying again", action, explain(err))
	case err != nil:
		return nil, because("nothing was changed, could not "+action+" the download", err)
	}
	return map[string]any{"id": id, "action": action}, nil
}

func downloadStatus(h *host, a args) (any, error) {
	id := a.id("download_id")
	q, err := h.queue()
	if err != nil {
		return nil, because("could not read the download queue", err)
	}
	if out := queued(q, id); out != nil {
		return out, nil
	}
	r, err := h.finished(id)
	if err != nil {
		return nil, because("could not read download history", err)
	}
	if r == nil {
		// The queue may have been a snapshot older than the download.
		if q, err = h.queueSince(h.started); err != nil {
			return nil, because("could not read the download queue", err)
		}
		if out := queued(q, id); out != nil {
			return out, nil
		}
		return nil, errors.New("download not found or history expired")
	}
	out := map[string]any{"download_id": r.ID, "title": r.Title, "status": r.Status}
	if r.UpdatedAt != nil {
		out["updated_at"] = *r.UpdatedAt
	}
	if r.Status == "completed" && r.Imported != nil {
		out["imported_at"] = *r.Imported
		h.addPlayback(out, *r)
	}
	return out, nil
}

// addPlayback says what the title of an imported download is. It does not ask
// Jellyfin: one that never answers ends the whole call, and with it the answer that
// Streamline has given already. That is for get_playback_status, a call of its own.
func (h *host) addPlayback(out map[string]any, r record) {
	on := h.jellyfin() != nil
	var t target
	switch {
	case r.Movie != nil && r.Movie.ID != 0: // the host sends an empty movie with all other records
		out["jellyfin"], t.Movie = "unknown", r.Movie.ID
	default:
		out["jellyfin"], t.Series, t.Season, t.Episode = "not_applicable", r.Episode.Series, r.Episode.Season, r.Episode.Episode
		if on {
			out["jellyfin"] = "unknown"
		}
		if r.Episode.Scope != "episode" || t.Episode == 0 {
			out["series_id"], out["season"] = t.Series, t.Season
			if on {
				out["note"] = "this download is not known to be a single episode: ask get_playback_status for one episode at a time"
			}
			return
		}
	}
	maps.Copy(out, targetFields(t))
	if on {
		out["playback"] = map[string]any{"status": "unknown", "reason": "not_asked",
			"explanation": "Jellyfin was not asked: call get_playback_status with the IDs of this title"}
	}
}

func queued(q queue, id uint32) map[string]any {
	for _, r := range q.Items {
		if r.ID == id {
			out := map[string]any{
				"download_id": r.ID, "title": r.Title, "status": r.Status, "progress": r.Progress, "refreshed_at": q.RefreshedAt,
			}
			if size := r.bytes(); size > 0 {
				out["size_bytes"] = size
			}
			return out
		}
	}
	return nil
}

// finished looks a film's or an episode's record up in the whole history; nil means it is not there.
func (h *host) finished(id uint32) (*record, error) {
	r, err := h.inHistory(id)
	if r != nil && !r.video() {
		r = nil
	}
	return r, err
}

func (h *host) inHistory(id uint32) (found *record, err error) {
	err = h.history(func(r record) bool {
		if r.ID == id {
			found = &r
		}
		return found == nil
	})
	return found, err
}

// history gives the finished downloads, last changed first, until more says
// no. No error means that it gave all of them or was told to stop.
func (h *host) history(more func(record) bool) error {
	cursor, seen := "", 0
	for {
		if err := h.inTime(); err != nil {
			return err
		}
		items, next, total, err := h.historyPage(cursor)
		if err != nil {
			return err
		}
		for _, r := range items {
			if !more(r) {
				return nil
			}
		}
		seen += len(items)
		if next == "" {
			if seen < total {
				return errChanged
			}
			return nil
		}
		if next == cursor || len(items) == 0 {
			return errUnreadable
		}
		cursor = next
	}
}
