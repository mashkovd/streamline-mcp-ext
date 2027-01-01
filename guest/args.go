package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// toolsJSON is the answer to tools/list, and its input schemas are what
// parseArgs checks a call against.
//
//go:embed tools.json
var toolsJSON []byte

var toolHandlers = map[string]func(*host, args) (any, error){
	"search_movie_titles":    searchMovieTitles,
	"add_movie_to_library":   addMovie,
	"search_movie_releases":  searchMovieReleases,
	"start_movie_download":   startMovieDownload,
	"search_series_titles":   searchSeriesTitles,
	"get_series_details":     seriesDetails,
	"add_series_to_library":  addSeries,
	"search_series_releases": searchSeriesReleases,
	"start_series_download":  startSeriesDownload,
	"download_queue":         downloadQueue,
	"control_download":       controlDownload,
	"download_status":        downloadStatus,
	"get_playback_status":    playbackStatus,
	"cancel_download":        cancelDownload,
	"download_alternatives":  downloadAlternatives,
	"replace_download":       replaceDownload,
	magnetTool:               addMagnet,
}

// args holds checked arguments: int64, string or bool.
type args map[string]any

func (a args) id(name string) uint32    { n, _ := a[name].(int64); return uint32(n) }
func (a args) small(name string) uint16 { n, _ := a[name].(int64); return uint16(n) }
func (a args) text(name string) string  { s, _ := a[name].(string); return s }
func (a args) yes(name string) bool     { b, _ := a[name].(bool); return b }

type inputSchema struct {
	Properties map[string]struct {
		Type    string `json:"type"`
		Minimum int64  `json:"minimum"`
		Maximum int64  `json:"maximum"`
	} `json:"properties"`
	Required []string `json:"required"`
}

func parseArgs(tool string, raw json.RawMessage) (args, error) {
	var tools []struct {
		Name        string      `json:"name"`
		InputSchema inputSchema `json:"inputSchema"`
	}
	if err := json.Unmarshal(toolsJSON, &tools); err != nil {
		return nil, errors.New("the tool list is damaged")
	}
	var schema inputSchema
	for _, t := range tools {
		if t.Name == tool {
			schema = t.InputSchema
		}
	}
	given := map[string]any{}
	if len(raw) > 0 {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if raw[0] != '{' || d.Decode(&given) != nil {
			return nil, errors.New("arguments must be an object")
		}
	}
	for _, name := range schema.Required {
		if _, ok := given[name]; !ok {
			return nil, fmt.Errorf("argument %s is required", name)
		}
	}
	out := args{}
	for _, name := range slices.Sorted(maps.Keys(given)) {
		p, ok := schema.Properties[name]
		if !ok {
			return nil, fmt.Errorf("unknown argument %.60q", name)
		}
		switch v := given[name].(type) {
		case json.Number:
			f, err := v.Float64()
			if p.Type != "integer" || err != nil || f != float64(int64(f)) || f < float64(p.Minimum) || f > float64(p.Maximum) {
				if p.Type == "integer" {
					return nil, fmt.Errorf("argument %s must be a whole number from %d to %d", name, p.Minimum, p.Maximum)
				}
				return nil, fmt.Errorf("argument %s must be a %s", name, p.Type)
			}
			out[name] = int64(f)
			continue
		case string:
			ok = p.Type == "string"
		case bool:
			ok = p.Type == "boolean"
		default:
			ok = false
		}
		if !ok {
			return nil, fmt.Errorf("argument %s must be of type %s", name, p.Type)
		}
		out[name] = given[name]
	}
	return out, nil
}
