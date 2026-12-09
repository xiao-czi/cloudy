package netease

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Probe: which paths of the client answer a sound effect list. NM_PROBE=1 runs.
func TestEffectProbe(t *testing.T) {
	if os.Getenv("NM_PROBE") == "" {
		t.Skip("set NM_PROBE")
	}
	paths := []string{
		"/api/song/enhance/player/audio/effect",
		"/api/v1/audio/effect/list",
		"/api/audio/effect/list",
		"/api/sound/music/effect/list",
		"/api/whale/effect/list",
		"/api/v1/sound/effect/list",
		"/api/effect/list",
		"/api/song/enhance/audio/effect",
	}
	for _, p := range paths {
		var out map[string]any
		err := eapiPost(p, map[string]any{"songId": 1}, &out)
		body, _ := json.Marshal(out)
		if len(body) > 300 {
			body = body[:300]
		}
		t.Logf("%s: err %v, %s", p, err, strings.TrimSpace(string(body)))
	}
}
