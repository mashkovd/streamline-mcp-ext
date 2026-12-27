package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	maxOptions     = 15
	maxChoices     = 512
	maxKeyChoices  = 60 // of these for one key: four full searches
	choiceLifetime = 10 * time.Minute

	kindMovie  = "movie"
	kindSeries = "series"
	kindNone   = "" // only shown: no choice is stored
)

// sizeLimit is the largest release that may be started, in GB of 10^9 bytes. The
// zero value lets nothing through.
type sizeLimit int64

const (
	limitSetting           = "max_release_gb"
	defaultLimit sizeLimit = 10
	// Above any film and any single season, and below what somebody writes who
	// thinks in megabytes or bytes.
	mostLimit sizeLimit = 1000

	changeLimit = `Whoever runs Streamline can change this limit with "` + limitSetting + `" in the settings of the extension "mcp" in Streamline's configuration file and a restart. It cannot be changed from the chat`
)

func releaseLimit(settings map[string]json.RawMessage) (sizeLimit, error) {
	raw, given := settings[limitSetting]
	if !given {
		return defaultLimit, nil
	}
	var gb sizeLimit // stays 0 for null
	if json.Unmarshal(raw, &gb) != nil || gb < 1 || gb > mostLimit {
		return 0, fmt.Errorf("the extension setting %q must be a whole number from 1 to %d, the size in GB of the largest release that may be started: there is no value for no limit, and without the setting it is %d", limitSetting, mostLimit, defaultLimit)
	}
	return gb, nil
}

func (l sizeLimit) String() string { return fmt.Sprintf("%d GB", int64(l)) }
func (l sizeLimit) bytes() int64   { return int64(l) * 1_000_000_000 }

// leftOut counts the releases that are not offered only because of their size.
type leftOut struct{ larger, unknown int }

// tell puts them into an answer, with the limit and who can change it.
func (o leftOut) tell(answer map[string]any, l sizeLimit) {
	if o.larger+o.unknown == 0 {
		return
	}
	var note []string
	if o.larger > 0 {
		note = append(note, fmt.Sprintf("Releases larger than the limit of %s were left out: %d. Tell the user if they miss one. %s.", l, o.larger, changeLimit))
	}
	if o.unknown > 0 {
		note = append(note, fmt.Sprintf("Releases of unknown size were left out: %d. They cannot be held against the limit of %s, and no other limit lets them in.", o.unknown, l))
	}
	answer["left_out_by_size"] = map[string]any{"limit_gb": int64(l), "larger": o.larger, "unknown_size": o.unknown, "note": strings.Join(note, " ")}
}

// choice is one release offered to one API key. release is the search result
// exactly as the host gave it: its sealed link only works sent back unchanged.
type choice struct {
	id, keyHash, kind string
	target            target
	release           json.RawMessage
}

type target struct {
	Movie    uint32   `json:"movie,omitempty"`
	Series   uint32   `json:"series,omitempty"`
	TVDB     uint32   `json:"tvdb,omitempty"`
	Season   uint16   `json:"season"`
	Episode  uint16   `json:"episode"`
	Episodes []uint32 `json:"episodes,omitempty"`
}

type choiceStore interface {
	// offer stores a choice; false means that there are too many already.
	offer(c choice, now time.Time) (bool, error)
	// take removes and returns a live choice, nil when there is none.
	take(id, keyHash, kind string, now time.Time) (*choice, error)
}

type release struct {
	Title      string  `json:"title"`
	Size       int64   `json:"size"`
	Seeders    uint32  `json:"seeders"`
	Resolution *string `json:"resolution"`
	Indexer    *string `json:"indexer"`
	Rejected   bool    `json:"rejected"`
	// A count of 0 also stands for an unknown one; this is a reported zero.
	NoSeeders bool       `json:"no_seeders"`
	BlockedAt *time.Time `json:"blocked_at"`
}

type releaseOption struct {
	ID         string  `json:"id,omitempty"`
	Title      string  `json:"title"`
	Size       int64   `json:"size_bytes"`
	Seeders    *uint32 `json:"seeders,omitempty"` // left out when the indexer gave no count
	Resolution *string `json:"resolution,omitempty"`
	Indexer    *string `json:"indexer,omitempty"`
}

// offer turns search results into choices the caller can start.
func (h *host) offer(kind string, t target, results []json.RawMessage) ([]releaseOption, leftOut, error) {
	options, out := []releaseOption{}, leftOut{}
	for _, raw := range results {
		var r release
		if json.Unmarshal(raw, &r) != nil {
			return nil, out, errUnreadable
		}
		switch {
		case r.Rejected:
			continue
		case r.Size <= 0:
			out.unknown++
			continue
		case r.Size > h.limit.bytes():
			out.larger++
			continue
		case len(options) == maxOptions: // the rest is only counted
			continue
		}
		option := releaseOption{Title: r.Title, Size: r.Size, Resolution: r.Resolution}
		if r.Seeders != 0 || r.NoSeeders {
			option.Seeders = &r.Seeders
		}
		if kind != kindSeries {
			option.Indexer = r.Indexer
		}
		if kind != kindNone {
			option.ID = rand.Text()
			c := choice{id: option.ID, keyHash: h.keyHash, kind: kind, target: t, release: raw}
			stored, err := h.choices.offer(c, h.now())
			if err != nil {
				return nil, out, errors.New("the release choices could not be stored")
			}
			if !stored {
				return nil, out, errors.New("too many pending choices, try again in ten minutes")
			}
		}
		options = append(options, option)
	}
	return options, out, nil
}

func (h *host) take(kind string, a args) (*choice, release, error) {
	if !a.yes("confirm") {
		return nil, release{}, errors.New("confirm the selected release before starting the download")
	}
	c, err := h.choices.take(a.text("choice_id"), h.keyHash, kind, h.now())
	if err != nil {
		return nil, release{}, errors.New("the release choice could not be read; nothing was started")
	}
	var r release
	if c == nil || json.Unmarshal(c.release, &r) != nil || r.Rejected || r.Size <= 0 {
		return nil, release{}, errors.New("release choice is invalid, expired or already used; search again")
	}
	// The choice may have been stored while another limit was set.
	if r.Size > h.limit.bytes() {
		return nil, release{}, errors.New("this release is larger than the limit of " + h.limit.String() + ", nothing was started; choose another release. " + changeLimit)
	}
	return c, r, nil
}

var errUnconfirmed = errors.New("dispatch unconfirmed, check the queue before any further action")

// grab dispatches a release exactly as the host gave it and says when. No error means
// that Streamline accepted it: a movie's start is answered with the movie and the time,
// that of a season or an episode with a status alone.
//
// until is the last moment at which the record of this download can have been made, by the
// clock that dates the records. For a movie it is the time in the answer, which Streamline
// takes after it has made the record. For a series it is the date of the answer, which has
// whole seconds only, so the rest of that second counts as well. It is zero, and so before every
// record, if there is no such date: Streamline always sends one. The clock of this
// extension would not do, as the answer can have been on its way for long.
func (h *host) grab(path string, c *choice) (at, until time.Time, err error) {
	if h.elapsed() > grabBudget {
		return at, until, errors.New("Streamline was too slow to answer, so the download was not started; search again")
	}
	var sent struct {
		Movie uint32    `json:"movie_id"`
		At    time.Time `json:"dispatched_at"`
	}
	if c.target.Movie == 0 {
		err, sent.At = h.change("POST", path, c.release, bare{status: 202}), h.now().UTC()
		if !h.date.IsZero() {
			until = h.date.Add(time.Second - 1)
		}
	} else if err = h.change("POST", path, c.release, &sent); err == nil && (sent.Movie != c.target.Movie || sent.At.IsZero()) {
		err = errUnreadable
	}
	if err != nil {
		return at, until, notStarted(err)
	}
	if c.target.Movie != 0 {
		until = sent.At
	}
	return sent.At, until, nil
}

// notStarted explains a grab that failed, or may have.
func notStarted(err error) error {
	var e *hostError
	reason := ""
	if errors.As(err, &e) {
		reason = strings.TrimPrefix(e.body, ofPack)
	}
	switch {
	case uncertain(err): // a success that is not Streamline's proves nothing either
		return errUnconfirmed
	case failed(err, 404, ""):
		return errors.New("the title is no longer available; nothing was started")
	case strings.HasSuffix(reason, "is already in the download client"):
		return errors.New("release already exists in the download client")
	case strings.HasPrefix(reason, "this search result has expired"):
		return errors.New("the release link has expired; search again")
	case strings.HasPrefix(reason, "not enough space on the download disk"):
		return errors.New("not enough space on the download disk; nothing was started")
	case strings.HasPrefix(reason, "release contains no wanted episode file") || strings.HasPrefix(reason, "release contains no wanted file"): // 4.2.0, 4.3.0
		return errors.New("the release holds no wanted episode; nothing was started")
	case e != nil && e.code == "grab_rejected":
		return errors.New("Streamline rejected this release; nothing was started, choose another")
	}
	return because("nothing was started", err)
}
