package app

import (
	"testing"

	"netease-music-mygo/internal/netease"
)

// A video is named as the song is when it is downloaded (the user,
// 2026-12-06): the characters a file system refuses taken out alike, the
// missing artist and title named alike, and the desktop lyrics' frame the
// same name, its extension alone telling it apart.
func TestVideoNameMatchesDownloads(t *testing.T) {
	tr := netease.Track{Name: "晴:天?", Artists: []netease.Artist{{Name: "A/B"}}}
	if got, want := videoName(&tr, ""), "A-B - 晴-天-.mp4"; got != want {
		t.Errorf("video %q, want %q", got, want)
	}
	if got, want := videoName(&tr, "desk"), "A-B - 晴-天-.mov"; got != want {
		t.Errorf("desktop video %q, want %q", got, want)
	}
	tr.Name, tr.Artists = "", nil
	if got, want := videoName(&tr, ""), "未知歌手 - 未知歌曲.mp4"; got != want {
		t.Errorf("video %q, want %q", got, want)
	}
	// As long a name as a download's, which is cut short alike.
	tr.Name, tr.Artists = longName(200), []netease.Artist{{Name: "歌手"}}
	if got := len([]rune(videoName(&tr, ""))); got > 126 {
		t.Errorf("video name %d characters long, a download's is cut at 120", got)
	}
}

func longName(n int) string {
	runes := make([]rune, n)
	for i := range runes {
		runes[i] = '歌'
	}
	return string(runes)
}
