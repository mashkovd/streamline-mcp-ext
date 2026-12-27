//go:build wasip1

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/datahearth/streamline/extensions/sdk"
)

//go:wasmexport manifest
func manifest() int32 {
	return sdk.WriteManifest(sdk.Manifest{
		Name: "mcp", Version: version, StreamlineAPI: sdk.APIVersion,
		Mounts:   []sdk.Mount{{Prefix: "/", Auth: "self"}, {Prefix: accountMount, Auth: "session"}},
		Services: []string{"http"},
		Hooks:    []string{sdk.HookSettings},
		AccountCards: []sdk.AccountCard{{
			ID: cardID, Kind: sdk.CardSettings, Title: "MCP",
			Fields: []sdk.CardField{{
				ID: cardSwitch, Kind: sdk.FieldSwitch,
				Label: "Allow changes through MCP (also needs writes: true in the extension's settings)",
			}},
		}},
	})
}

//go:wasmexport handle
func handle() int32 {
	return sdk.Dispatch(func(r sdk.Request) sdk.Response {
		store := sqlStore{query: sdk.Query, exec: sdk.Exec}
		s := &server{
			fetch:   fetch,
			choices: store,
			writers: store,
			checks:  store,
			posters: store,
			now:     time.Now,
			sleep:   time.Sleep,
			log:     func(tool, problem string) { sdk.Log("warn", "MCP tool failed", "tool", tool, "problem", problem) },
		}
		in := httpRequest{
			Method: r.Method, Path: r.Path, Query: r.Query, Mount: r.Mount, Headers: r.Headers, Body: r.Body,
			ClientIP: r.ClientIP, Settings: r.Settings, Secrets: r.Secrets, Hosts: r.Hosts, User: r.TargetUser,
		}
		if r.Caller != nil {
			in.Account, in.AccountRole, in.AccountKey = r.Caller.ID, r.Caller.Role, r.Caller.KeyID != 0
		}
		if r.Mount == "" {
			status, body := s.internal(in)
			return sdk.Response{Status: status, Body: body}
		}
		if oauthOn(in.Settings) {
			o := &oauth{
				server: s, r: in,
				exec: func(statement string, args ...any) (int64, error) {
					res, err := ran(sdk.Exec(statement, args...))
					return res.RowsAffected, err
				},
				query: func(statement string, args ...any) ([][]any, error) {
					res, err := ran(sdk.Query(statement, args...))
					return res.Rows, err
				},
			}
			a := o.serve(r.BasePath)
			return sdk.Response{Status: a.status, Headers: a.headers, Body: a.body}
		}
		if r.Mount != "/" {
			return sdk.Response{Status: 404, Body: []byte("Signing in is off on this server: use an API key.")}
		}
		status, headers, body := s.serve(in)
		return sdk.Response{Status: status, Headers: headers, Body: body}
	})
}

func fetch(method, url string, headers map[string][]string, body []byte) (int, map[string][]string, []byte, error) {
	res, err := sdk.Fetch(sdk.FetchRequest{Method: method, URL: url, Headers: headers, Body: body})
	return res.Status, res.Headers, res.Body, err
}

// sqlStore keeps the pending release choices and the users' switches in the
// extension's own database: every request runs in a fresh instance, so memory
// holds nothing.
type sqlStore struct {
	query, exec func(string, ...any) (sdk.SQLResult, error)
}

func ran(res sdk.SQLResult, err error) (sdk.SQLResult, error) {
	if err == nil && res.Error != "" {
		err = errors.New(res.Error)
	}
	return res, err
}

func (c sqlStore) offer(ch choice, now time.Time) (bool, error) {
	if _, err := ran(c.exec(`CREATE TABLE IF NOT EXISTS choices (
		id TEXT PRIMARY KEY, key_hash TEXT NOT NULL, kind TEXT NOT NULL,
		target TEXT NOT NULL, release TEXT NOT NULL, expires_ms INTEGER NOT NULL)`)); err != nil {
		return false, err
	}
	// A key also loses its own oldest choices beyond its share, so that one
	// key's searches cannot fill the table for all others.
	if _, err := ran(c.exec(`DELETE FROM choices WHERE expires_ms <= ? OR key_hash = ? AND rowid NOT IN (
		SELECT rowid FROM choices WHERE key_hash = ? ORDER BY expires_ms DESC, rowid DESC LIMIT ?)`,
		now.UnixMilli(), ch.keyHash, ch.keyHash, maxKeyChoices-1)); err != nil {
		return false, err
	}
	target, err := json.Marshal(ch.target)
	if err != nil {
		return false, err
	}
	// The count and the insert are one statement, so parallel requests cannot
	// pass the limit together.
	res, err := ran(c.exec(`INSERT INTO choices (id, key_hash, kind, target, release, expires_ms)
		SELECT ?, ?, ?, ?, ?, ? WHERE (SELECT count(*) FROM choices) < ?`,
		ch.id, ch.keyHash, ch.kind, string(target), string(ch.release),
		now.Add(choiceLifetime).UnixMilli(), maxChoices))
	return res.RowsAffected == 1, err
}

func (c sqlStore) has(table string) (bool, error) {
	res, err := ran(c.query(`SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?`, table))
	return len(res.Rows) > 0, err
}

func (c sqlStore) writer(user uint32) (bool, error) {
	if ok, err := c.has("writers"); err != nil || !ok {
		return false, err
	}
	res, err := ran(c.query(`SELECT 1 FROM writers WHERE user_id = ?`, user))
	return err == nil && len(res.Rows) == 1, err
}

func (c sqlStore) setWriter(user uint32, on bool) error {
	if _, err := ran(c.exec(`CREATE TABLE IF NOT EXISTS writers (user_id INTEGER PRIMARY KEY)`)); err != nil {
		return err
	}
	statement := `DELETE FROM writers WHERE user_id = ?`
	if on {
		statement = `INSERT OR IGNORE INTO writers (user_id) VALUES (?)`
	}
	_, err := ran(c.exec(statement, user))
	return err
}

// begin drops the marks that are too old to count, looks for two that have waited
// too long and leaves its own.
func (c sqlStore) begin(user uint32, now time.Time) (bool, error) {
	if _, err := ran(c.exec(`CREATE TABLE IF NOT EXISTS jellyfin_checks (user_id INTEGER NOT NULL, started_ms INTEGER NOT NULL)`)); err != nil {
		return false, err
	}
	if _, err := ran(c.exec(`DELETE FROM jellyfin_checks WHERE started_ms <= ? OR started_ms > ?`, now.Add(-jellyfinPause).UnixMilli(), now.UnixMilli())); err != nil {
		return false, err
	}
	res, err := ran(c.exec(`INSERT INTO jellyfin_checks (user_id, started_ms) SELECT ?, ?
		WHERE coalesce((SELECT max(started_ms) - min(started_ms) FROM jellyfin_checks WHERE user_id = ? AND started_ms <= ?), 0) < ?`,
		user, now.UnixMilli(), user, now.Add(-jellyfinSlow).UnixMilli(), jellyfinSlow.Milliseconds()))
	return res.RowsAffected == 1, err
}

func (c sqlStore) end() error {
	_, err := ran(c.exec(`DELETE FROM jellyfin_checks`))
	return err
}

func (c sqlStore) keepPosters(found map[uint32]string, now time.Time) error {
	if _, err := ran(c.exec(`CREATE TABLE IF NOT EXISTS posters (tmdb_id INTEGER PRIMARY KEY, url TEXT NOT NULL, seen_ms INTEGER NOT NULL)`)); err != nil {
		return err
	}
	var rows []string
	var values []any
	for id, address := range found {
		rows, values = append(rows, "(?, ?, ?)"), append(values, id, address, now.UnixMilli())
	}
	if _, err := ran(c.exec(`INSERT OR REPLACE INTO posters (tmdb_id, url, seen_ms) VALUES `+strings.Join(rows, ", "), values...)); err != nil {
		return err
	}
	_, err := ran(c.exec(`DELETE FROM posters WHERE tmdb_id NOT IN (SELECT tmdb_id FROM posters ORDER BY seen_ms DESC LIMIT ?)`, maxPosters))
	return err
}

func (c sqlStore) poster(tmdb uint32) (string, error) {
	if ok, err := c.has("posters"); err != nil || !ok {
		return "", err
	}
	res, err := ran(c.query(`SELECT url FROM posters WHERE tmdb_id = ?`, tmdb))
	if err != nil || len(res.Rows) == 0 || len(res.Rows[0]) != 1 {
		return "", err
	}
	address, _ := res.Rows[0][0].(string)
	return address, nil
}

// take deletes the choice and returns it in one statement: of two requests
// with the same id, only one gets the row.
func (c sqlStore) take(id, keyHash, kind string, now time.Time) (*choice, error) {
	if ok, err := c.has("choices"); err != nil || !ok {
		return nil, err
	}
	res, err := ran(c.query(`DELETE FROM choices
		WHERE id = ? AND key_hash = ? AND kind = ? AND expires_ms > ?
		RETURNING target, release`, id, keyHash, kind, now.UnixMilli()))
	if err != nil || len(res.Rows) == 0 {
		return nil, err
	}
	if len(res.Rows[0]) != 2 {
		return nil, errors.New("unexpected choice row")
	}
	target, ok1 := res.Rows[0][0].(string)
	release, ok2 := res.Rows[0][1].(string)
	if !ok1 || !ok2 {
		return nil, errors.New("unexpected choice row")
	}
	ch := &choice{id: id, keyHash: keyHash, kind: kind, release: json.RawMessage(release)}
	if err := json.Unmarshal([]byte(target), &ch.target); err != nil {
		return nil, fmt.Errorf("unreadable choice target: %w", err)
	}
	return ch, nil
}
