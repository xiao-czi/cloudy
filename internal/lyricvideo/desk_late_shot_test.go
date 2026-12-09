package lyricvideo

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"netease-music-mygo/internal/lyrics"
)

// The line turned while its last words were still to be sung, as word-timed
// lyrics time it: the frames across it, for a look. NM_VIDEO_FRAMES names the
// folder they go in.
func TestDeskLateLineShot(t *testing.T) {
	dir := os.Getenv("NM_VIDEO_FRAMES")
	if dir == "" {
		t.Skip("set NM_VIDEO_FRAMES")
	}
	otf, err := loadFont()
	if err != nil {
		t.Skip(err)
	}
	line := func(from, to time.Duration, text string, words ...string) lyrics.Line {
		l := lyrics.Line{At: from, End: to, Text: text, Timed: true}
		step := (to - from) / time.Duration(len(words))
		for i, w := range words {
			l.Words = append(l.Words, lyrics.Word{Text: w, Start: from + step*time.Duration(i), End: from + step*time.Duration(i+1)})
		}
		return l
	}
	lines := []lyrics.Line{
		line(0, 4*time.Second, "That was when I ruled the world", "That ", "was ", "when ", "I ", "ruled ", "the ", "world"),
		// Begins while the line before still has its last word to sing.
		line(3200*time.Millisecond, 7*time.Second, "One minute I held the key", "One ", "minute ", "I ", "held ", "the ", "key"),
	}
	for _, noPill := range []bool{false, true} {
		o := Options{Style: "desk", DeskStyle: "light", Highlight: true, NoPill: noPill, TextAlpha: 1,
			Width: 1280, Height: 200, FPS: 30, Lines: lines, Duration: 8 * time.Second,
			Accent: color.NRGBA{236, 92, 140, 255}}
		r := newRenderer(o, otf)
		name := "late-pill"
		if noPill {
			name = "late-nopill"
		}
		for i, at := range []time.Duration{2800, 3300, 3800, 4300, 4800} {
			f, err := os.Create(filepath.Join(dir, name+"-"+string(rune('0'+i))+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, r.frame(at*time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
