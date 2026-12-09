package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The lyrics video group of the settings: its capsule switch, and what the
// lyrics page offers for the fill. NM_FIX_FRAMES names where the frames go.
func TestVideoSettingsPill(t *testing.T) {
	dir := os.Getenv("NM_FIX_FRAMES")
	if dir == "" {
		t.Skip("set NM_FIX_FRAMES")
	}
	_ = dir
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "Seven", Duration: 180000}})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	settle(tt)
	a.settingsView.open, a.settingsView.tab = true, settingsLyrics
	settle(tt)
	settle(tt)
	if _, ok := tt.Find("歌词视频胶囊底板"); !ok {
		t.Fatal("the capsule switch is not in the lyrics video group")
	}
	saveFixFrame(t, tt, "settings-video.png")
}
