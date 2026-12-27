package main

import (
	"encoding/json"
	"testing"
)

// ChatGPT wants these hints on every tool. Only a tool that stays inside the
// person's own Streamline may deny openWorldHint: the others ask catalogues,
// indexers or Jellyfin, or start a transfer with strangers.
func TestEveryToolHasItsHints(t *testing.T) {
	own := map[string]bool{"add_movie_to_library": true, "add_series_to_library": true, "control_download": true, "cancel_download": true, "download_queue": true, "download_status": true}
	var tools []struct {
		Name        string
		Annotations map[string]bool
	}
	if err := json.Unmarshal(toolsJSON, &tools); err != nil || len(tools) == 0 {
		t.Fatal(err, len(tools))
	}
	for _, tool := range tools {
		read, told := tool.Annotations["readOnlyHint"]
		_, harm := tool.Annotations["destructiveHint"]
		open, world := tool.Annotations["openWorldHint"]
		if !told || !read && !harm || !world || open == own[tool.Name] {
			t.Errorf("%s: %v", tool.Name, tool.Annotations)
		}
	}
}
