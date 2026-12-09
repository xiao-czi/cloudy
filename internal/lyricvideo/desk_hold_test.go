package lyricvideo

import (
	"image/color"
	"testing"
	"time"

	"netease-music-mygo/internal/lyrics"
)

// A line the lyric times word by word may begin before the line before it is
// done, and the frame must hold the line being sung till its last word rather
// than turn the page under it (the user, 2026-12-05).
func TestLineHeldTillItsLastWord(t *testing.T) {
	lines := []lyrics.Line{
		{At: 0, End: 4 * time.Second, Text: "hold on", Words: []lyrics.Word{
			{Text: "hold ", Start: 0, End: 2 * time.Second},
			{Text: "on", Start: 2 * time.Second, End: 4 * time.Second},
		}},
		{At: 3 * time.Second, End: 6 * time.Second, Text: "next", Words: []lyrics.Word{
			{Text: "next", Start: 3 * time.Second, End: 6 * time.Second},
		}},
	}
	if got := lineAt(lines, 2500*time.Millisecond); got != 0 {
		t.Errorf("while the first is sung: %d", got)
	}
	if got := lineAt(lines, 3500*time.Millisecond); got != 0 {
		t.Errorf("with its last word still sounding: %d", got)
	}
	if got := lineAt(lines, 4100*time.Millisecond); got != 1 {
		t.Errorf("after its last word: %d", got)
	}
	if p := slideP(lines, 0, 3500*time.Millisecond); p != 0 {
		t.Errorf("the roll had gone %v before the last word was done", p)
	}
	if p := slideP(lines, 0, 4500*time.Millisecond); p <= 0 || p > 1 {
		t.Errorf("after it, the roll is %v", p)
	}
}

// The capsule is cut out of the transparent export when it is not wanted,
// and the words are left, on nothing.
func TestDeskWithoutPill(t *testing.T) {
	otf, err := loadFont()
	if err != nil {
		t.Skip(err)
	}
	frames := deskFrames()
	covered := make([]int, 2)
	for i, noPill := range []bool{false, true} {
		o := Options{Style: "desk", DeskStyle: "light", Highlight: true, NoPill: noPill, TextAlpha: 1,
			Width: 1280, Height: 200, FPS: 30, Lines: frames, Duration: 9 * time.Second,
			Accent: color.NRGBA{236, 92, 140, 255}}
		r := newRenderer(o, otf)
		img := r.frame(1500 * time.Millisecond)
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				if img.RGBAAt(x, y).A > 0 {
					covered[i]++
				}
			}
		}
	}
	if covered[1] >= covered[0] {
		t.Errorf("without the capsule %d pixels are drawn, with it %d", covered[1], covered[0])
	}
	// The words alone still reach the frame's edge nowhere it did: the
	// capsule was the box around them.
	if covered[1]*4 > covered[0] {
		t.Errorf("the capsule is %d of %d pixels, the words alone %d", covered[0]-covered[1], covered[0], covered[1])
	}
}
