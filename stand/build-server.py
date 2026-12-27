#!/usr/bin/env python3
"""Build the stand's throwaway Streamline server: upstream sources, unmodified on
disk, with a Go overlay that replaces TMDB and TVDB by fixtures, turns the
scheduler off, and sends what an extension asks of an https host to the loopback
address in STAND_HTTPS instead, so that no outside host is ever called.

    python3 -I stand/build-server.py <streamline checkout> <output binary> [<tag or commit>]

With a tag, such as v4.2.0, that release is built, whatever is checked out. The built web
interface is not in git: it is taken from the checkout, or an empty one stands in.
"""
import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

# Every show has the same shape: S00 2 episodes, S01 12, S02 45 (more than one
# page of 40), S03 6 aired and a 7th that airs in 2099.
FIXTURE = '''package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/datahearth/streamline/internal/metadata"
)

type standFilms struct{ metadata.Provider }
type standShows struct{ metadata.TVProvider }

var films = []metadata.MovieResult{
	{TMDBID: 157336, Title: "Interstellar", OriginalTitle: "Interstellar", Year: 2014, Overview: "Space."},
	{TMDBID: 603, Title: "The Matrix", OriginalTitle: "The Matrix", Year: 1999},
	{TMDBID: 438631, Title: "Dune", OriginalTitle: "Dune", Year: 2021, PosterPath: "/v1tRXZ4JtD2Iv6fjkPvT4GiwslV.jpg"},
	{TMDBID: 841, Title: "Dune", OriginalTitle: "Dune", Year: 1984},
	{TMDBID: 329865, Title: "Arrival", OriginalTitle: "Arrival", Year: 2016},
	{TMDBID: 949, Title: "Heat", OriginalTitle: "Heat", Year: 1995},
	{TMDBID: 348, Title: "Alien", OriginalTitle: "Alien", Year: 1979},
	{TMDBID: 335984, Title: "Blade Runner 2049", OriginalTitle: "Blade Runner 2049", Year: 2017, PosterPath: "/gajva2L0rPYkEWjzgFlBXCAVBE5.jpg"},
	{TMDBID: 78, Title: "Blade Runner", OriginalTitle: "Blade Runner", Year: 1982, PosterPath: "/63N9uy8nd9j7Eog2axPQ8lbr3Wj.jpg"},
	{TMDBID: 26555, Title: "On the Edge of Blade Runner", OriginalTitle: "On the Edge of Blade Runner", Year: 2000},
}

var shows = []metadata.TVResult{
	{TVDBID: 81189, Title: "Breaking Bad", OriginalTitle: "Breaking Bad", Year: 2008},
	{TVDBID: 79126, Title: "The Wire", OriginalTitle: "The Wire", Year: 2002},
	{TVDBID: 78874, Title: "Firefly", OriginalTitle: "Firefly", Year: 2002},
	{TVDBID: 269613, Title: "Fargo", OriginalTitle: "Fargo", Year: 2014},
}

// The query "provider down" stands for a provider that does not answer.
func (standFilms) SearchMovie(_ context.Context, q string, year uint16) ([]metadata.MovieResult, error) {
	if q == "provider down" {
		return nil, errors.New("stand: provider down")
	}
	var out []metadata.MovieResult
	for _, f := range films {
		if strings.Contains(strings.ToLower(f.Title), strings.ToLower(q)) && (year == 0 || year == f.Year) {
			out = append(out, f)
		}
	}
	return out, nil
}

func (standFilms) GetMovie(_ context.Context, id uint32) (*metadata.MovieDetails, error) {
	for _, f := range films {
		if f.TMDBID == id {
			return &metadata.MovieDetails{MovieResult: f}, nil
		}
	}
	return nil, errors.New("stand: unknown film")
}

func (standShows) SearchSeries(_ context.Context, q string) ([]metadata.TVResult, error) {
	if q == "provider down" {
		return nil, errors.New("stand: provider down")
	}
	var out []metadata.TVResult
	for _, s := range shows {
		if strings.Contains(strings.ToLower(s.Title), strings.ToLower(q)) {
			out = append(out, s)
		}
	}
	return out, nil
}

func (standShows) GetSeries(_ context.Context, id uint32) (*metadata.TVDetails, error) {
	for _, s := range shows {
		if s.TVDBID != id {
			continue
		}
		d := &metadata.TVDetails{TVResult: s, Status: "ended", Type: metadata.SeriesStandard}
		past := time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)
		future := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
		for season, count := range []uint16{2, 12, 45, 7} {
			d.Seasons = append(d.Seasons, metadata.SeasonInfo{Number: uint16(season), Name: fmt.Sprintf("Season %d", season)})
			for n := uint16(1); n <= count; n++ {
				air := past
				if season == 3 && n == 7 {
					air = future
				}
				d.Episodes = append(d.Episodes, metadata.EpisodeInfo{
					TVDBID:       id*1000 + uint32(season)*100 + uint32(n),
					SeasonNumber: uint16(season), Number: n,
					Title: fmt.Sprintf("Chapter %d-%d", season, n), AirDate: &air,
				})
			}
		}
		return d, nil
	}
	return nil, errors.New("stand: unknown show")
}

func (standShows) GetSeriesCredits(context.Context, uint32) ([]metadata.CastMember, error) {
	return nil, nil
}
'''


HTTPS = '''package extension

import (
	"net/http"
	"os"
)

type standHTTPS struct{ http.RoundTripper }

func (s standHTTPS) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme == "https" {
		r = r.Clone(r.Context())
		r.Host = r.URL.Host
		r.URL.Scheme, r.URL.Host = "http", os.Getenv("STAND_HTTPS")
	}
	return s.RoundTripper.RoundTrip(r)
}
'''


ASSETS = ('css/style.css', 'css/docs.min.css', 'js/docs.min.js', 'dist')


def export(checkout, ref, root):
    """The tree of one commit, with what `go build` embeds besides it."""
    root.mkdir()
    archive = root.parent / 'source.tar'
    subprocess.run(['git', '-C', str(checkout), 'archive', '-o', str(archive), ref], check=True)
    subprocess.run(['tar', '-xf', str(archive), '-C', str(root)], check=True)
    archive.unlink()
    for name in ASSETS:
        have, want = checkout / 'web/static' / name, root / 'web/static' / name
        if have.is_dir():
            shutil.copytree(have, want)
        elif have.is_file():
            shutil.copy(have, want)
        elif name == 'dist':
            want.mkdir()
            (want / 'spa.min.js').touch()
        else:
            want.touch()


def main():
    root, out, ref = Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve(), sys.argv[3:]
    out.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=out.parent) as tmp:
        tmp = Path(tmp).resolve()
        if ref:
            export(root, ref[0], tmp / 'source')
            root = tmp / 'source'
        replace = {}

        def overlay(file, pairs):
            text = (root / file).read_text()
            for old, new in pairs:
                assert text.count(old) == 1, f'{file}: expected exactly one {old!r}'
                text = text.replace(old, new)
            patched = Path(tmp) / Path(file).name
            patched.write_text(text)
            replace[str(root / file)] = str(patched)

        overlay('cmd/main.go', [('app.Scheduler.Start(ctx)', '<-ctx.Done()')])
        overlay('internal/server/wire.go', [
            ('tmdb := metadata.NewTMDB()', 'tmdb := standFilms{metadata.NewTMDB()}'),
            ('tvdb := metadata.NewTVDB()', 'tvdb := standShows{metadata.NewTVDB()}'),
            ('movieSvc := movie.NewService(', 'cfg.Metadata.TMDBRegion = ""\n\tmovieSvc := movie.NewService('),
        ])
        overlay('internal/extension/fetch.go', [('Transport: otelx.HTTPClient.Transport,', 'Transport: standHTTPS{otelx.HTTPClient.Transport},')])
        for package, text in (('server', FIXTURE), ('extension', HTTPS)):
            fixture = Path(tmp) / f'{package}_fixture.go'
            fixture.write_text(text)
            replace[str(root / f'internal/{package}/stand_fixture.go')] = str(fixture)
        spec = Path(tmp) / 'overlay.json'
        spec.write_text(json.dumps({'Replace': replace}))
        subprocess.run(['go', 'build', '-mod=readonly', '-overlay', str(spec), '-o', str(out), './cmd'],
                       cwd=root, check=True)
    print(out)


if __name__ == '__main__':
    main()
