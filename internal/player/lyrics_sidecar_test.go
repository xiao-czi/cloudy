package player

import (
	"os"
	"path/filepath"
	"testing"

	"netease-music-mygo/internal/netease"
)

// Lyrics of the listener's own files may be word-timed: a .yrc beside a
// song, read before the .lrc of the same name, or word-timed lyrics in
// either file.
func TestFetchLyricsReadsWordTimedFiles(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "song.mp3")
	if err := os.WriteFile(song, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	lrc := filepath.Join(dir, "song.lrc")
	yrc := filepath.Join(dir, "song.yrc")
	const wordTimed = "[1000,800](1000,200,0)by (1200,300,0)word\r\n"
	for _, tc := range []struct {
		name       string
		lrc, yrc   string
		wantText   string
		wantByLine bool
	}{
		{"sidecar", "[00:01]by line", wordTimed, "by word", false},
		{"word-timed lrc", wordTimed, "", "by word", false},
		{"timed by line", "[00:01]by line", "", "by line", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range []string{lrc, yrc} {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}
			for path, text := range map[string]string{lrc: tc.lrc, yrc: tc.yrc} {
				if text != "" {
					if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			lines, err := FetchLyrics(netease.Track{LocalPath: song}, func(int64) (netease.LyricTexts, error) {
				return netease.LyricTexts{}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(lines) != 1 || lines[0].Text != tc.wantText {
				t.Fatalf("lines %+v", lines)
			}
			if lines[0].Timed == tc.wantByLine {
				t.Fatalf("word timing = %v, want lines timed by %s", lines[0].Timed, map[bool]string{false: "word", true: "line"}[tc.wantByLine])
			}
			if !tc.wantByLine && len(lines[0].Words) != 2 {
				t.Errorf("words %+v", lines[0].Words)
			}
		})
	}
}
