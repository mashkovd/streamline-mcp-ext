package main

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Cancelling a download.
//
// Removing a torrent deletes its files, also those of one that has finished. So a download is
// removed only after a proof that its client reported it as stopped and unfinished. The queue
// alone is none: when Streamline cannot read a torrent, it repeats the last status and progress,
// gives the queue a new time and says nothing. Two things do prove it:
//
//   - For the built-in client GET /torrents/{hash} reads the torrent itself.
//   - For all others a change of the status in the queue does, as only a reading changes it to
//     "paused" or "error". The stop must have been answered while Streamline still gave the queue
//     from before the stop: no other was begun until then, so every later one was read after it.
//     A download that is paused already shows no change, so it is resumed for a moment first.
//     One in an error is never started here: its client may then check its files from the
//     beginning, and a finished torrent looks unfinished for that long.
//
// The other downloads of the same title are judged as strictly, as theirs may be the same files:
// see beside. That includes those that have left the queue, see rivalry, and in the built-in client those of the whole
// series that have the same name on disk. With other clients nobody can tell that of another episode: see season.
//
// What stays open: between the proof and the removal, another program can resume the torrent and
// it can finish, and so can another download of the title. Streamline has no removal under a condition.
// And a torrent that Streamline has no download for, or only proposes to take over, is not seen.

const (
	// Streamline gives the same queue for two seconds after it was taken.
	queueKept  = 1800 * time.Millisecond
	youngQueue = time.Second
	oldQueue   = 5 * time.Second

	// The latest beginning of a proof that leaves time to remove the download or to undo the
	// stop. The proof of a paused one takes a queue more.
	proofBudget       = 14 * time.Second
	pausedProofBudget = 10 * time.Second
)

// What became of the torrent in its client once the download is out of Streamline's queue.
const (
	clientConfirmed = "confirmed"       // the torrent and its files are gone
	clientFiles     = "files_pending"   // the torrent is gone, its files are not
	clientStays     = "still_in_client" // the torrent is still there
	clientUnsaid    = "not_confirmed"
)

var clientNotes = map[string]string{
	clientFiles:  "The torrent is gone, but its files could not be deleted yet: Streamline tries that again by itself.",
	clientStays:  "The download is out of Streamline's queue, but its torrent is still in the download client: tell the user to look there.",
	clientUnsaid: "The download is out of Streamline's queue. Streamline asked its client to remove the torrent and the files, but does not say whether that happened.",
}

// Whether the files of another download of the title went with it.
const (
	sameFiles   = "same"
	maybeShared = "unknown"
	ofSeason    = "season"   // not known either, and it is of another episode
	oldFiles    = "imported" // only those of one that was imported before, which the library has too
)

var sharedNotes = map[string]string{
	maybeShared: "It could not be checked whether both downloads wrote to files of the same name. If they did, the other one loses its files as well and may fail: tell the user, and look at download_queue in a while.",
	sameFiles:   "Both downloads wrote to files of the same name, so the other one loses its files as well and will probably fail: tell the user, and look at download_queue in a while.",
	oldFiles:    "Another download of this title was imported before. If both wrote to files of the same name, the download client has lost them for the other one too, and can no longer share it. Streamline keeps a file of its own in the library.",
}

type removal struct {
	client string
	shared string // "" when no other download of the title in the queue can have lost its files
	season string // names the downloads of other episodes of the season that may have, "" for none
	old    bool   // one of the title that was imported before may have, too
}

// risks says in words whose files may have gone as well.
func (g removal) risks() (all []string) {
	if words := sharedNotes[g.shared]; words != "" {
		all = append(all, words)
	}
	if g.season != "" {
		all = append(all, "Streamline does not say whether "+g.season+" had files in common with this one. If so, these are gone: tell the user.")
	}
	if g.old {
		all = append(all, sharedNotes[oldFiles])
	}
	return all
}

// tell puts it into an answer: codes for the cards, words for everybody else.
func (g removal) tell(answer map[string]any) {
	answer["client_removal"] = g.client
	var note []string
	if words := clientNotes[g.client]; words != "" {
		note = append(note, words)
	}
	if codes := g.codes(); len(codes) > 0 {
		answer["shared_files"] = codes[0]
		if len(codes) > 1 {
			answer["also_shared"] = codes[1:]
		}
	}
	if g.shared != "" {
		note = append(note, "Another download of this title is in the queue.")
	}
	note = append(note, g.risks()...)
	if len(note) > 0 {
		answer["note"] = strings.Join(note, " ")
	}
}

// codes are the same for the cards, the gravest first.
func (g removal) codes() (all []string) {
	if g.shared != "" {
		all = append(all, g.shared)
	}
	if g.season != "" {
		all = append(all, ofSeason)
	}
	if g.old {
		all = append(all, oldFiles)
	}
	return all
}

const lostTorrent = ". If its torrent is no longer in that client, an administrator can remove the entry in Streamline's web UI"

var (
	errOutcomeUnknown = errors.New("it is not known whether the download was cancelled: look at the queue before any further action")
	errNoProof        = errors.New("the download was not cancelled: Streamline could not show that it read the torrent after the stop, so it may have finished" + lostTorrent)
	errStopLate       = errors.New("the download was not cancelled: its download client was too slow to stop it, so it may have finished")
	errInError        = errors.New("the download was not cancelled: it is in an error, and Streamline could not show that it is unfinished. Tell the user to look at it in its download client" + lostTorrent)
	errChecking       = errors.New("the download was not cancelled: its progress fell when it was started, so its client is checking its files again or no longer has the torrent, and it is not known how far it is" + lostTorrent)
	errNoTime         = errors.New("the download was not cancelled: Streamline was too slow, and there was no time left to see whether it has finished. Try again")
)

func cancelDownload(h *host, a args) (any, error) {
	if !a.yes("confirm") {
		return nil, errors.New("confirm cancelling this download with the user first")
	}
	r, q, err := h.running(a.id("id"), notCancellable, time.Time{})
	if err == nil && q.RefreshedAt.Before(h.started) && slices.ContainsFunc(q.Items, r.rivals) {
		// A queue from before the call can still have another one that was cancelled or resumed a moment ago.
		r, q, err = h.running(r.ID, notCancellable, h.started)
	}
	if err != nil {
		return nil, err
	}
	kinds, err := h.clientKinds()
	if err == nil {
		err = kinds.known(r)
	}
	if err != nil {
		return nil, because("the download was not cancelled", err)
	}
	gone, kept, err := h.cancel(r, q, kinds, 0, &rivalry{})
	// Two calls that removed it at the same time have both cancelled it.
	if err != nil && (kept || err != errGone) {
		return nil, err
	}
	out := map[string]any{"id": r.ID, "status": "cancelled"}
	gone.tell(out)
	return out, nil
}

// clientKinds are the kinds of the download clients by their names.
type clientKinds map[string]string

// builtin says that the client of a download is Streamline's own, which can be asked
// about a single torrent.
func (k clientKinds) builtin(r record) bool { return k[r.Client] == "builtin" }

// known is no error when it can be told how to prove what a download is doing.
func (k clientKinds) known(r *record) error {
	switch k[r.Client] {
	case "builtin", "transmission", "qbittorrent", "deluge":
		return nil
	case "":
		return errors.New("Streamline does not list its download client" + lostTorrent)
	}
	return errors.New("this extension does not know the kind of its download client")
}

// clientKinds reads them. Only an administrator may ask.
func (h *host) clientKinds() (clientKinds, error) {
	var clients []struct {
		Name string `json:"name"`
		Type string `json:"client_type"`
	}
	err := h.call("GET", "/download-clients", nil, &clients)
	if err == nil && clients == nil {
		err = errUnreadable
	}
	kinds := clientKinds{}
	for _, c := range clients {
		if c.Name != "" {
			kinds[c.Name] = c.Type
		}
	}
	return kinds, err
}

// cancel removes a download with its partial files. q is the queue that has it. kept says that it
// is known not to have been cancelled by this call; errGone that another one did it. A download is
// kept when another one may lose its files with it that has finished or may have. fresh is the
// download that this call has started to replace it, 0 for none; then it is also kept for one that is
// still running, unless their names are only not told. If it stays, it goes on as it was before,
// except after an error, see undo. others is what this call has seen of the other downloads so far.
func (h *host) cancel(r *record, q queue, kinds clientKinds, fresh uint32, others *rivalry) (gone removal, kept bool, err error) {
	builtin := kinds.builtin(*r)
	var own torrents
	asked := false
	share := func() error {
		if h.inTime() != nil {
			return errNoTime
		}
		var err error
		if q, err = others.look(h, r, q); err != nil {
			return because("the download was not cancelled", err)
		}
		// What Streamline's own client tells is read anew for the look before the removal, unless it
		// has none of the others: nothing needless is to stand between the proof and that.
		if near := others.near(r, q, kinds); !asked && len(near) > 0 || asked && slices.ContainsFunc(near, func(o record) bool {
			return kinds.builtin(o) && (r.touches(o, own) || q.find(o.ID) != nil)
		}) {
			own, asked = others.torrents(h), true
		}
		if d := others.endangers(r, q, own, fresh); d != nil && d.final {
			return errors.New(notCancellable + d.why)
		} else if d != nil {
			return errors.New("the download was not cancelled: " + d.why)
		}
		var why string
		if gone.shared, why = shareFiles(r, q, own); why != "" && fresh != 0 {
			return errors.New("the download was not cancelled: " + why)
		}
		gone.season, gone.old = others.season(r, q, own), others.seeds(r, own, kinds)
		return nil
	}
	if err := share(); err != nil {
		return gone, true, err
	}
	s := &stopping{host: h, r: r}
	if builtin {
		// The queue is only of use here for the others.
		// One of another episode that is only warned of may be one that was cancelled a moment ago.
		old := s.now().Sub(q.RefreshedAt) > oldQueue || gone.season != "" || slices.ContainsFunc(q.Items, func(o record) bool { return r.rivals(o) && !kinds.builtin(o) })
		q, err = s.inEngine(q, old)
	} else {
		q, err = s.inClient(q)
	}
	if err == nil {
		if err = share(); err == nil && h.inTime() != nil {
			err = errNoTime
		}
	}
	if err != nil {
		return gone, true, s.undo(err)
	}
	if kept, err = h.remove(r); err != nil && !errors.Is(err, errGone) {
		return gone, kept, s.undo(err)
	}
	if !kept {
		gone.client = h.clientRemoval(r, builtin)
	}
	return gone, kept, err
}

// stopping is the proof for one download, and what has to be undone if it fails.
type stopping struct {
	*host
	r         *record
	wasPaused bool
	woken     bool   // it was paused, and was started for the proof
	inError   bool   // seen in an error
	finished  bool   // seen to have finished, whatever the queue said before
	last      string // the last order that was given: pause, resume, or "?" when its outcome is not known
}

// order pauses or resumes the download. No error means that the order was given, or that
// something answered that is not Streamline: then what is read next decides.
func (s *stopping) order(action string) error {
	err := s.change("POST", fmt.Sprintf("/activity/queue/%d/%s", s.r.ID, action), nil, bare{status: 204})
	switch {
	case err == nil:
		s.last = action
		return nil
	case unreadable(err), failed(err, 404, ""):
		s.last = "?"
		return nil
	case failed(err, 409, ""):
		s.finished = true
		return errors.New(notCancellable + "it has finished downloading and is held for an import decision")
	case !uncertain(err):
		return because("the download was not cancelled", err)
	}
	s.last = "?"
	verb := map[string]string{"pause": "stop", "resume": "start"}[action]
	return fmt.Errorf("the download was not cancelled: Streamline could not %s it in its download client, so it is not known how far it is%s", verb, lostTorrent)
}

// noProof is the reason when nothing showed that the torrent was read after the stop.
func (s *stopping) noProof() error {
	if s.inError {
		return errInError
	}
	return errNoProof
}

// undo lets the download go on as before, unless it was paused and is seen to have finished. One
// in an error is not started again, as its client could then check or fetch its files anew.
func (s *stopping) undo(err error) error {
	if errors.Is(err, errGone) {
		if s.last != "" {
			return errLeft
		}
		return err
	}
	if s.last != "" && !s.wasPaused && s.inError {
		return fmt.Errorf("%w. It was not started again, so it may be paused now", err)
	}
	want, risk := "resume", "It may have been left paused: control_download can resume it"
	if s.wasPaused {
		want, risk = "pause", "It may be running now: control_download can pause it"
	}
	if s.last == "" || s.wasPaused && s.finished {
		return err
	}
	if s.last != want {
		undone := s.change("POST", fmt.Sprintf("/activity/queue/%d/%s", s.r.ID, want), nil, bare{status: 204})
		if failed(undone, 404, "") {
			return err
		} else if undone != nil {
			return fmt.Errorf("%w. %s", err, risk)
		}
	}
	if s.woken { // Streamline shows as paused also what waits in its client's own queue
		return fmt.Errorf("%w. If its client had only kept it waiting in a queue of its own, this call has paused it: resume it then, and cancel it once it shows as downloading", err)
	}
	return err
}

// look finds the download in a queue and refuses one that has finished.
func (s *stopping) look(since time.Time) (*record, queue, error) {
	q, err := s.queueSince(since)
	if err != nil {
		return nil, q, because("the download was not cancelled: could not read the download queue", err)
	}
	now := q.find(s.r.ID)
	if now == nil {
		return nil, q, s.ended(s.r.ID, notCancellable, "")
	}
	s.inError = s.inError || now.Status == "error"
	if why := now.unfinished(); why != "" {
		s.finished = true
		return nil, q, errors.New(notCancellable + why)
	}
	return now, q, nil
}

// inClient proves it by the queue. q must have the download; the queue of the proof is returned.
func (s *stopping) inClient(q queue) (queue, error) {
	now, err := q.find(s.r.ID), error(nil)
	if now == nil || s.now().Sub(q.RefreshedAt) > youngQueue {
		if now, q, err = s.look(s.now()); err != nil {
			return q, err
		}
	}
	s.wasPaused, s.inError = now.Status == "paused", now.Status == "error"
	budget := proofBudget
	if s.wasPaused {
		budget = pausedProofBudget
	}
	if s.elapsed() > budget {
		return q, errNoTime
	}
	if !s.wasPaused {
		return s.stop(now, q)
	}
	from := now.Progress
	s.woken = true
	if err := s.order("resume"); err != nil {
		return q, err
	}
	for try := 0; ; try++ {
		if now, q, err = s.look(s.now()); err != nil {
			return q, err
		}
		if now.Status != "paused" {
			if now.Progress < from {
				return q, errChecking
			}
			break
		}
		if try == 1 || s.elapsed() > proofBudget {
			return q, errNoProof
		}
	}
	return s.stop(now, q)
}

// stop pauses the download, which q had as was, and looks for a later queue that proves that it
// was read since. An error is only taken with a progress that has not fallen: a client that has
// lost the files of a finished torrent says that it is in an error at 0.
func (s *stopping) stop(was *record, q queue) (queue, error) {
	if err := s.order("pause"); err != nil {
		return q, err
	}
	if s.now().Sub(q.RefreshedAt) >= queueKept {
		return q, errStopLate // a queue taken before the stop may be the next one
	}
	for try := 1; ; try++ {
		now, after, err := s.look(s.now())
		if err != nil {
			return after, err
		}
		if now.Status == "paused" && was.Status != "paused" ||
			now.Status == "error" && (now.Progress > was.Progress || was.Status != "error" && now.Progress == was.Progress) {
			return after, nil
		}
		if try == 2 || s.inTime() != nil {
			return after, s.noProof()
		}
	}
}

// engineTorrent is a torrent as the built-in client itself has it at this moment.
type engineTorrent struct {
	Hash     string     `json:"hash"`
	Name     string     `json:"name"`
	Status   string     `json:"status"`
	Progress *float64   `json:"progress"`
	Size     *int64     `json:"size"`
	Files    []struct{} `json:"files"`
}

func (s *stopping) torrent() (engineTorrent, error) {
	var t engineTorrent
	if s.r.Hash == "" {
		return t, errors.New("the download was not cancelled: Streamline names no torrent for it" + lostTorrent)
	}
	err := s.call("GET", "/torrents/"+url.PathEscape(s.r.Hash), nil, &t)
	var e *hostError
	if failed(err, 404, "") && errors.As(err, &e) && e.body == "torrent not found" {
		return t, errors.New("the download was not cancelled: its torrent is not in the built-in client" + lostTorrent)
	}
	if err == nil && (!strings.EqualFold(t.Hash, s.r.Hash) || t.Progress == nil || t.Size == nil || t.Files == nil) {
		err = errUnreadable
	}
	if err != nil {
		return t, because("the download was not cancelled: could not read its torrent in the built-in client", err)
	}
	switch {
	case *t.Progress >= 1, t.Status == "seeding", t.Status == "completed":
		s.finished = true
		return t, errors.New(notCancellable + "it has finished downloading and waits to be imported")
	case t.Status == "downloading", t.Status == "stalled", t.Status == "fetching", t.Status == "paused":
		return t, nil
	}
	return t, errors.New("the download was not cancelled: the built-in client is still checking its files, so it is not known how far it is. Try again later")
}

// inEngine proves it by the built-in client. That says "paused" of a finished torrent too, so
// the progress counts, and a size of 0 with files in it is one that is not worked out yet.
// The queue is given back, a new one if again is set, which is read before the proof.
func (s *stopping) inEngine(q queue, again bool) (queue, error) {
	if s.elapsed() > proofBudget {
		return q, errNoTime
	}
	t, err := s.torrent()
	if err != nil {
		return q, err
	}
	s.wasPaused = t.Status == "paused"
	if err := s.order("pause"); err != nil {
		return q, err
	}
	if again {
		if q, err = s.queueSince(s.now()); err != nil {
			return q, because("the download was not cancelled: could not read the download queue", err)
		}
	}
	if t, err = s.torrent(); err != nil {
		return q, err
	}
	if t.Status != "paused" || *t.Size == 0 && len(t.Files) > 0 {
		return q, errNoProof
	}
	return q, nil
}

// errLeft is a download that left the queue after this call had stopped or started it. It also
// is errGone. Deleting a title takes its download out of the queue, and its torrent stays.
var errLeft error = leftError{}

type leftError struct{}

func (leftError) Is(target error) bool { return target == errGone }
func (leftError) Error() string {
	return "the download left Streamline's queue during this call: it was cancelled, by this call or another one, or its title was deleted from the library. In that case its torrent may still be in the download client, paused or running: tell the user to look there"
}

// titled says that the title of a download is certain to be in the library.
func (h *host) titled(r *record) bool {
	path, id := "/movies/", uint32(0)
	if r.Movie != nil {
		id = r.Movie.ID
	}
	if id == 0 {
		path, id = "/series/", r.Episode.Series
	}
	var t title
	return h.call("GET", fmt.Sprint(path, id), nil, &t) == nil && t.ID == id
}

// remove takes the download out of Streamline.
func (h *host) remove(r *record) (kept bool, err error) {
	err = h.change("DELETE", fmt.Sprintf("/activity/queue/%d", r.ID), nil, bare{status: 204})
	switch {
	case err == nil:
		return false, nil
	case failed(err, 409, ""):
		return true, errors.New(notCancellable + "it has finished downloading and is held for an import decision")
	case !uncertain(err) && !failed(err, 404, ""):
		return true, because("the download was not cancelled", err)
	}
	// Nothing certain was said, so the queue and the history decide.
	missing := failed(err, 404, "")
	q, err := h.queueSince(h.now())
	if err != nil {
		return false, errOutcomeUnknown
	}
	// Streamline removes the torrent and its files first and its own entry last, so an entry that
	// is still there does not say that they are. (One without a title is not seen so far: Streamline
	// takes it out of the queue together with the title.)
	if q.find(r.ID) != nil || slices.Contains(q.others, r.ID) {
		return false, errors.New("Streamline did not confirm the cancellation and the download is still in the queue. Its torrent and files may be deleted already: look at the queue and in the download client before repeating it")
	}
	done, err := h.inHistory(r.ID)
	if err != nil {
		return false, errOutcomeUnknown
	}
	if done != nil {
		return true, errors.New(notCancellable + "it ended in the meantime and was not cancelled")
	}
	if !h.titled(r) {
		return false, errLeft
	}
	if missing {
		return false, errGone // another call removed it at the same time
	}
	return false, nil
}

// clientRemoval finds out what became of the torrent. Streamline reports a removal as done also
// when its client did not do it. Only the built-in client can be asked. A test of another one
// would prove nothing either way, and one that hangs would cost the whole answer.
func (h *host) clientRemoval(r *record, builtin bool) string {
	if !builtin {
		return clientUnsaid
	}
	type torrent struct {
		Hash string `json:"hash"`
	}
	var list struct {
		Items     []torrent `json:"items"`
		Pending   []torrent `json:"pending_removals"`
		Restoring any       `json:"restoring"`
	}
	err := h.call("GET", "/torrents", nil, &list)
	mine := func(t torrent) bool { return strings.EqualFold(t.Hash, r.Hash) }
	switch {
	case err != nil || list.Items == nil || list.Pending == nil || list.Restoring != nil:
		return clientUnsaid
	case slices.ContainsFunc(list.Items, mine):
		return clientStays
	case slices.ContainsFunc(list.Pending, mine):
		return clientFiles
	}
	return clientConfirmed
}

const (
	mayShare       = "Both may write to files of the same name, and these would be deleted too"
	finishedBeside = "another download of this title has finished and is still in the queue. " + mayShare + ". It can go once the other one has been imported"
	unsureBeside   = "Streamline does not show for certain that another download of this title (id %d) is unfinished. " + mayShare +
		". Try it when download_queue shows a speed for the other one, which control_download can resume if it is paused, or when that has been imported. If neither gets any data," + byHand
	failedBeside = "another download of this title (id %d) has failed, and its files may still be there. " + mayShare +
		". It can go once the import of the other one was retried and has worked, or its entry was deleted from Streamline's history because nobody needs its files: an administrator can do both in Streamline's web UI"
	leftBeside = "another download of this title (id %d) left the queue during this call, and Streamline does not tell how it ended. " + mayShare + ". Try again"
	byHand     = " the user can look which files both have, and remove one of them in the download client or in Streamline's web UI"

	freshFinished = "the new one has finished already. " + mayShare
	freshEnded    = "the new one is no longer in the queue"
)

// danger is why a removal could take files of another download that has finished.
type danger struct {
	why   string
	final bool // it has finished; if not, that is only not known, and another try can be of use
}

// What can be said of another download of the title.
type neighbour int

const (
	unsure     neighbour = iota
	apart                // its files are known to have another name
	unfinished           // it was read now, and has not finished
	finished
)

// beside judges another download of the title. The queue may only repeat what was so once, see
// above, so a status and a progress below 1 prove nothing. A speed does: Streamline sends one only in a row
// that it has just read. A progress that rises is no proof, as it also rises while a client checks
// the files of a finished torrent, and then there is no speed. So one that is paused, stalled or
// silent cannot be told from a finished one, except in Streamline's own client.
func beside(old, o record, own torrents) neighbour {
	if o.Uploaded { // it lies in a folder of Streamline's own, where no download client writes
		return apart
	}
	if a, b := own.name(old), own.name(o); a != "" && b != "" && !strings.EqualFold(a, b) {
		return apart
	}
	if o.Status == "importing" || o.Status == "held" || o.Progress >= 1 {
		return finished
	}
	if t, ok := own.list[strings.ToLower(o.Hash)]; ok && t.Progress != nil && t.Size != nil {
		switch {
		case *t.Progress >= 1, t.Status == "seeding", t.Status == "completed":
			return finished
		case *t.Size > 0 && (t.Status == "downloading" || t.Status == "stalled" || t.Status == "paused"):
			return unfinished
		}
		return unsure // it is checking its files, or what it is to load is not worked out yet
	}
	if o.Status == "downloading" && o.Speed != nil && *o.Speed > 0 {
		return unfinished
	}
	return unsure
}

// rivalry is what one call has seen of the other downloads of a title and of its series. The queue does not
// show one that has ended, and its files can be there all the same: Streamline leaves those of a
// failed import where they are, and a torrent that was imported goes on being shared.
type rivalry struct {
	past   map[uint32]record // from the history; nil before the first look
	queued map[uint32]record // those that the queue had at some look
	own    torrents          // as read last
}

// torrents reads what Streamline's own client has. If it cannot be read any more, the names stay known, as they do not
// change, and nothing else does.
func (v *rivalry) torrents(h *host) torrents {
	now := h.torrents()
	if now.unread != nil && v.own.list != nil {
		now.list = maps.Clone(v.own.list)
		for hash, t := range now.list {
			t.Progress = nil
			now.list[hash] = t
		}
	}
	v.own = now
	return now
}

// look reads what the history has of them. q must have been read before, so that one that has
// left the queue in between is in the history; it is taken out of the queue that comes back. The
// first look reads all of the history, the later ones what has changed since this call began.
func (v *rivalry) look(h *host, old *record, q queue) (queue, error) {
	first := v.past == nil
	if first {
		v.past, v.queued = map[uint32]record{}, map[uint32]record{}
	}
	recent, now := h.started.Add(-time.Minute), map[uint32]bool{}
	near := func(o record) bool { return old.rivals(o) || old.sibling(o) }
	err := h.history(func(r record) bool {
		if !first && r.UpdatedAt != nil && r.UpdatedAt.Before(recent) {
			return false
		}
		if near(r) {
			v.past[r.ID], now[r.ID] = r, true
		}
		return true
	})
	if err != nil {
		v.past = nil
		return q, because("the download history could not be read, and another download of this title may have left files there", err)
	}
	q.Items = slices.Clone(q.Items)
	q.Items = slices.DeleteFunc(q.Items, func(o record) bool {
		if near(o) {
			v.queued[o.ID] = o
		}
		return now[o.ID]
	})
	return q, nil
}

// near are all others that are known, in the queue or not, whose files can be compared or have to be: those of the
// title, and of its series those with the same torrent or in Streamline's own client, if that has this one too.
func (v *rivalry) near(old *record, q queue, kinds clientKinds) (all []record) {
	for _, o := range slices.AppendSeq(slices.Clone(q.Items), maps.Values(v.past)) {
		if old.rivals(o) || old.sibling(o) && (old.sameTorrent(o) || kinds.builtin(*old) && kinds.builtin(o)) {
			all = append(all, o)
		}
	}
	return all
}

// seeds says that one that was imported may still be shared from files that go with this one's.
func (v *rivalry) seeds(old *record, own torrents, kinds clientKinds) bool {
	for _, o := range v.past {
		_, there := own.list[strings.ToLower(o.Hash)]
		if o.imported() && old.touches(o, own) && beside(*old, o, own) != apart && (there || own.unread != nil || !kinds.builtin(o)) {
			return true
		}
	}
	return false
}

// season names the downloads of other episodes of the season that may have had files in common with this one, "" for
// none. Nobody can tell that of most clients, and to refuse beside every one of them would make cancelling useless.
//
// It is only said where something can be lost: not of those that were imported, which are in the library and which
// nearly every series has, not of an import that failed and was made up for since, and not where names are known.
func (v *rivalry) season(old *record, q queue, own torrents) string {
	var ids []uint32
	see := func(o record) {
		if old.sibling(o) && !old.touches(o, own) && old.sameSeason(o) && beside(*old, o, own) != apart {
			ids = append(ids, o.ID)
		}
	}
	for _, o := range q.Items {
		see(o)
	}
	for _, o := range v.past {
		if old.sibling(o) && q.find(o.ID) == nil && !o.imported() && !o.fileless() && !v.madeUp(o) {
			see(o)
		}
	}
	switch len(ids) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("download %d, of another episode of this season,", ids[0])
	}
	return fmt.Sprintf("%d downloads of other episodes of this season", len(ids))
}

// madeUp says that later downloads have brought all episodes of one that failed into the library.
func (v *rivalry) madeUp(failed record) bool {
	var since []span
	for _, o := range v.past {
		if o.imported() && failed.UpdatedAt != nil && o.Imported.After(*failed.UpdatedAt) && failed.sibling(o) {
			since = append(since, o.spans()...)
		}
	}
	for _, s := range failed.spans() {
		for need := s.from; need.compare(s.to) <= 0; {
			i := slices.IndexFunc(since, span{need, need}.meets)
			if i < 0 {
				return false
			}
			need = place{since[i].to.season, since[i].to.episode + 1}
		}
	}
	return true
}

// imported says that the library has the files of a download as its own: Streamline links, copies or moves them.
func (r record) imported() bool { return r.Status == "completed" && r.Imported != nil }

// endangers says why the removal of a download may take the files of another one of the title that
// has finished or may have, nil when it cannot. For the last look before the removal q must be new.
//
// fresh, the one that this call has just started, need not be proven unfinished: it seldom has a speed
// within seconds, and no download could be replaced then. What it has is what it loaded since this
// call began: clients refuse a torrent that they have already, and one that takes it all the same, such as
// Streamline's own, shows it as finished. So if it is seen to have finished, or has left the queue, the old one
// stays. If it has finished and that is not seen, what it loaded in these seconds is at risk, and the answer says
// that the files may be shared.
func (v *rivalry) endangers(old *record, q queue, own torrents, fresh uint32) (d *danger) {
	for _, o := range q.Items {
		if !old.touches(o, own) {
			continue
		}
		switch state := beside(*old, o, own); {
		case state == finished && o.ID == fresh:
			return &danger{freshFinished, true}
		case state == finished:
			return &danger{finishedBeside, true}
		case state == unsure && o.ID != fresh && d == nil:
			d = &danger{fmt.Sprintf(unsureBeside, o.ID), false}
		}
	}
	if fresh != 0 && q.find(fresh) == nil {
		return &danger{freshEnded, false}
	}
	// In the order of their IDs, so that the same state gives the same answer.
	for _, id := range slices.Sorted(maps.Keys(v.past)) {
		o := v.past[id]
		if state := beside(*old, o, own); d == nil && old.touches(o, own) && !o.imported() && !o.fileless() && state != apart && state != unfinished {
			d = &danger{fmt.Sprintf(failedBeside, id), false}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(v.queued)) {
		if _, ended := v.past[id]; d == nil && old.touches(v.queued[id], own) && !ended && q.find(id) == nil {
			d = &danger{fmt.Sprintf(leftBeside, id), false}
		}
	}
	return d
}

// shareFiles looks for another download in the queue whose files would go with this one's: of the same title,
// or of its series if the names are known. Two torrents of one name write to one place. why is a reason to spare this one.
func shareFiles(old *record, q queue, own torrents) (shared, why string) {
	if !slices.ContainsFunc(q.Items, func(o record) bool { return old.touches(o, own) }) {
		return "", ""
	}
	if own.unread != nil {
		return maybeShared, "the torrents of the built-in client could not be read"
	}
	for _, r := range q.Items {
		if !old.touches(r, own) {
			continue
		}
		a, b := own.name(*old), own.name(r)
		if (a == "" || b == "") && !old.sameTorrent(r) {
			shared = maybeShared
		} else if strings.EqualFold(a, b) {
			return sameFiles, "both write to files of the same name, so removing one would take the other one's files"
		}
	}
	return shared, ""
}

// torrents are what Streamline's own client has, by info hash in small letters. Nobody tells
// the names on disk of another client's.
type torrents struct {
	list   map[string]engineTorrent
	unread error
}

func (t torrents) name(r record) string { return t.list[strings.ToLower(r.Hash)].Name }

// torrents reads them; 404 means that there is no such client, and so none of them.
func (h *host) torrents() torrents {
	var answer struct {
		Items     []engineTorrent `json:"items"`
		Restoring any             `json:"restoring"`
	}
	err := h.call("GET", "/torrents", nil, &answer)
	if failed(err, 404, "") {
		return torrents{}
	}
	if err == nil && answer.Items == nil {
		err = errUnreadable
	}
	if err != nil {
		return torrents{unread: err}
	}
	list := map[string]engineTorrent{}
	for _, t := range answer.Items {
		if answer.Restoring != nil { // these come from its store, not from the torrents
			t.Progress = nil
		}
		list[strings.ToLower(t.Hash)] = t
	}
	return torrents{list: list}
}
