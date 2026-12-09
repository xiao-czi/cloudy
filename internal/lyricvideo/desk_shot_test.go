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

// deskFrames are three lines of a song three seconds each, with a
// translation, as the frames are drawn for a shot.
func deskFrames() []lyrics.Line {
	line := func(from time.Duration, text, trans string, words ...string) lyrics.Line {
		l := lyrics.Line{At: from, End: from + 3*time.Second, Text: text, Translation: trans, Timed: true}
		step := 3 * time.Second / time.Duration(len(words))
		for i, w := range words {
			l.Words = append(l.Words, lyrics.Word{Text: w, Start: from + step*time.Duration(i), End: from + step*time.Duration(i+1)})
		}
		return l
	}
	return []lyrics.Line{
		line(0, "That was when I ruled the world", "那时我统治着世界", "That ", "was ", "when ", "I ", "ruled ", "the ", "world"),
		line(3*time.Second, "One minute I held the key", "那一刻我握着钥匙", "One ", "minute ", "I ", "held ", "the ", "key"),
		line(6*time.Second, "Now in the morning I sleep alone", "如今清晨我独自入眠", "Now ", "in ", "the ", "morning ", "I ", "sleep ", "alone"),
	}
}

// TestDeskFramesShot writes frames of the video as it is drawn, for a look
// at them: NM_VIDEO_FRAMES names the folder they go in.
func TestDeskFramesShot(t *testing.T) {
	dir := os.Getenv("NM_VIDEO_FRAMES")
	if dir == "" {
		t.Skip("set NM_VIDEO_FRAMES for the frames")
	}
	otf, err := loadFont()
	if err != nil {
		t.Skip(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		o    Options
	}{
		{"page", Options{Style: "page", Highlight: true, Scroll: true}},
		{"desk-outline", Options{Style: "desk", DeskStyle: "outline", Highlight: true, TextAlpha: 1}},
		{"desk-light", Options{Style: "desk", DeskStyle: "light", Highlight: true, TextAlpha: 1}},
	}
	for _, c := range cases {
		o := c.o
		o.Width, o.Height, o.FPS = 1280, 720, 30
		o.Title, o.Artist = "Viva La Vida", "Coldplay"
		o.Lines = deskFrames()
		o.Duration = 9 * time.Second
		o.Accent = color.NRGBA{236, 92, 140, 255}
		r := newRenderer(o, otf)
		t.Logf("%s: %dx%d", c.name, r.o.Width, r.o.Height)
		for _, at := range []time.Duration{1500 * time.Millisecond, 2900 * time.Millisecond, 3300 * time.Millisecond} {
			f, err := os.Create(filepath.Join(dir, c.name+"-"+at.String()+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, r.frame(at)); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
