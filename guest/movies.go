package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func titleQuery(a args) (string, error) {
	q := strings.TrimSpace(a.text("query"))
	if q == "" || len(q) > 512 || a.small("year") > 9999 {
		return "", errors.New("provide a title up to 512 bytes and optionally a release year")
	}
	return q, nil
}

// Letters with an accent, and what people type for them.
var plainLetters = func() map[rune]string {
	m := map[rune]string{'ё': "е", 'æ': "ae", 'œ': "oe", 'ß': "ss", 'ø': "o", 'ł': "l", 'đ': "d", 'ð': "d", 'þ': "th", 'ı': "i"}
	for plain, all := range map[string]string{"a": "àáâãäåāăą", "c": "çćĉċč", "d": "ď", "e": "èéêëēĕėęě", "g": "ĝğġģ", "h": "ĥ", "i": "ìíîïĩīĭį", "j": "ĵ", "k": "ķ", "l": "ĺļľ",
		"n": "ñńņň", "o": "òóôõöōŏő", "r": "ŕŗř", "s": "śŝşšș", "t": "ţťț", "u": "ùúûüũūŭůűų", "w": "ŵ", "y": "ýÿŷ", "z": "źżž"} {
		for _, r := range all {
			m[r] = plain
		}
	}
	return m
}()

// folded is a title without case, accents, spaces and punctuation. What carries a
// meaning stays: "Alien³" is "Alien 3" and not "Alien", and "9½ Weeks" not "9 Weeks".
// Signs such as + # % stay only when signs is true.
func folded(s string, signs bool) string {
	var out strings.Builder
	s = strings.NewReplacer("&", "and", "и\u0306", "й", "И\u0306", "й").Replace(s)
	last := ' '
	for _, r := range s {
		r = unicode.ToLower(r)
		plain, letter := plainLetters[r]
		raised := slices.Index([]rune("⁰¹²³⁴⁵⁶⁷⁸⁹"), r)
		switch {
		case letter:
			out.WriteString(plain)
		case raised >= 0 && !unicode.IsNumber(last):
			out.WriteRune('0' + rune(raised))
		case r >= '\u0300' && r <= '\u036f': // an accent of its own
		case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r), signs && (unicode.IsSymbol(r) || strings.ContainsRune("#%@", r)):
			out.WriteRune(r)
		}
		last = r
	}
	return out.String()
}

var qualifier = regexp.MustCompile(`\s*[(\[][^()\[\]]*[)\]]\s*$`)

// fit is how well a title answers a query. An exact one is that title apart from
// case, accents, spaces and punctuation. A near one may be meant as well: it differs in
// signs too, or by a remark in brackets, as TVDB tells namesakes apart ("(US)").
type fit struct{ exact, near bool }

func fits(query string, year, itsYear uint16, titles ...string) fit {
	exact, near := folded(query, true), folded(query, false)
	var f fit
	for _, t := range titles {
		f.exact = f.exact || exact == folded(t, true)
		f.near = f.near || near == folded(t, false) || near == folded(qualifier.ReplaceAllString(t, ""), false)
	}
	// A year that is not known may be the one that was given.
	f.exact = f.exact && near != "" && (year == 0 || year == itsYear)
	f.near = f.near && near != "" && (year == 0 || year == itsYear || itsYear == 0)
	return f
}

// single is the place of the exact fit when no other title is even near, or -1.
func single(all []fit) int {
	place := -1
	for i, f := range all {
		if !f.near { // an exact one is near too
			continue
		}
		if place >= 0 {
			return -1
		}
		place = i
	}
	if place >= 0 && !all[place].exact {
		return -1
	}
	return place
}

// posterAddress lets only TMDB's images through: a card may load them.
func posterAddress(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host != "image.tmdb.org" || u.User != nil {
		return ""
	}
	return s
}

// Streamline tells the poster of a film only in the title search, which asks TMDB. Asked
// again after a release search, a silent TMDB would take the found releases with it, as
// no request here has a time limit. So the title search leaves the addresses in the store.
const maxPosters = 500

type posterStore interface {
	keepPosters(found map[uint32]string, now time.Time) error // found is not empty
	poster(tmdb uint32) (string, error)                       // "" when there is none
}

// headed is an answer with what a card shows above it. The text for the model has only data.
type headed struct{ data, head map[string]any }

func (a headed) whole() map[string]any {
	all := maps.Clone(a.head)
	maps.Copy(all, a.data)
	return all
}

// movieHead names a film of the library. The releases are of use without it, so what
// cannot be read is left out.
func (h *host) movieHead(id uint32) map[string]any {
	head := map[string]any{}
	var m title
	err := h.call("GET", fmt.Sprintf("/movies/%d", id), nil, &m)
	if err == nil && (m.ID != id || m.Title == "") {
		err = errUnreadable
	}
	if err != nil {
		h.log("search_movie_releases", because("the title of the movie could not be read", err).Error())
		return head
	}
	head["title"] = m.Title
	if m.Year != 0 {
		head["year"] = m.Year
	}
	address, err := h.posters.poster(m.TMDB)
	if err != nil {
		h.log("search_movie_releases", "the poster could not be read from the store")
	}
	if address = posterAddress(address); address != "" {
		head["poster_url"] = address
	}
	return head
}

type movieHit struct {
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	Year          uint16 `json:"year"`
	TMDB          uint32 `json:"tmdb_id"`
	Overview      string `json:"overview,omitempty"`
	AlreadyAdded  bool   `json:"already_added,omitempty"`
	PosterURL     string `json:"poster_url,omitempty"`
	MovieID       uint32 `json:"movie_id,omitempty"`
	Exact         bool   `json:"exact_match,omitempty"`
}

func searchMovieTitles(h *host, a args) (any, error) {
	q, err := titleQuery(a)
	if err != nil {
		return nil, err
	}
	params := url.Values{"q": {q}}
	if year := a.small("year"); year != 0 {
		params.Set("year", strconv.Itoa(int(year)))
	}
	var hits []movieHit
	if err := h.call("GET", "/search/movie?"+params.Encode(), nil, &hits); err != nil {
		if failed(err, 500, "") {
			return nil, errors.New("movie search failed, check TMDB configuration")
		}
		return nil, because("movie search failed", err)
	}
	if hits == nil {
		return nil, because("movie search failed", errUnreadable)
	}
	hits = slices.DeleteFunc(hits, func(m movieHit) bool { return m.TMDB == 0 })
	var found []fit
	for _, m := range hits {
		found = append(found, fits(q, a.small("year"), m.Year, m.Title, m.OriginalTitle))
	}
	if i := single(found); i >= 0 {
		m := hits[i]
		m.Exact = true
		hits = slices.Insert(slices.Delete(hits, i, i+1), 0, m)
	}
	movies, posters := []movieHit{}, map[uint32]string{}
	var added []uint32
	for _, m := range hits[:min(len(hits), 15)] {
		if m.PosterURL = posterAddress(m.PosterURL); m.PosterURL != "" {
			posters[m.TMDB] = m.PosterURL
		}
		if m.AlreadyAdded {
			added = append(added, m.TMDB)
		}
		movies = append(movies, m)
	}
	if len(posters) > 0 && h.posters.keepPosters(posters, h.now()) != nil {
		h.log("search_movie_titles", "the posters could not be stored")
	}
	library, err := h.inLibrary("movies", added...)
	if err != nil {
		return nil, because("could not check the movie library", err)
	}
	for i, m := range movies {
		if !m.AlreadyAdded {
			continue
		}
		t, ok := library[m.TMDB]
		if !ok {
			return nil, because("could not check the movie library", errChanged)
		}
		movies[i].MovieID = t.ID
	}
	return map[string]any{"movies": movies}, nil
}

func addMovie(h *host, a args) (any, error) {
	if !a.yes("confirm") {
		return nil, errors.New("confirm adding this movie to the library first")
	}
	id := a.id("tmdb_id")
	if id == 0 {
		return nil, errors.New("select a movie by its TMDB ID")
	}
	m, err := h.addTitle("movies", id, map[string]any{"tmdb_id": id})
	if err != nil {
		return nil, err
	}
	return m.added(map[string]any{
		"id": m.ID, "movie_id": m.ID, "title": m.Title, "tmdb_id": m.TMDB, "year": m.Year, "monitored": *m.Monitored,
	}), nil
}

func searchMovieReleases(h *host, a args) (any, error) {
	id := a.id("movie_id")
	var results []json.RawMessage
	err := h.call("POST", fmt.Sprintf("/movies/%d/search", id), nil, &results)
	if err == nil && results == nil {
		err = errUnreadable
	}
	if err != nil {
		return nil, because("movie release search failed", err)
	}
	options, out, err := h.offer(kindMovie, target{Movie: id}, results)
	if err != nil {
		return nil, because("movie release search failed", err)
	}
	data := map[string]any{"releases": options}
	out.tell(data, h.limit)
	return headed{data, h.movieHead(id)}, nil
}

func startMovieDownload(h *host, a args) (any, error) {
	c, r, err := h.take(kindMovie, a)
	if err != nil {
		return nil, err
	}
	start := h.now()
	at, until, err := h.grab(fmt.Sprintf("/movies/%d/grab", c.target.Movie), c)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"movie_id": c.target.Movie, "dispatched_at": at}
	h.addDownloadID(out, c.target, r.Title, start, until)
	return out, nil
}
