package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The export running shows over the player bar, saying how far it has come
// (the user, 2026-12-05: nothing to see of it at all). NM_FIX_FRAMES names
// where the frame goes.
func TestVideoJobChipFrame(t *testing.T) {
	dir := os.Getenv("NM_FIX_FRAMES")
	if dir == "" {
		t.Skip("set NM_FIX_FRAMES")
	}
	_ = dir
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 7, Name: "Seven", Artists: []netease.Artist{{Name: "Lukas Graham"}}, Duration: 200000}})
	a.videoJob = &videoExport{status: "导出中 42%", done: 0.42}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("导出中 42%") {
		t.Fatal("the export says nothing of where it has come")
	}
	saveFixFrame(t, tt, "video-job-chip.png")
}
