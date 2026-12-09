package lyricvideo

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/image/font/opentype"

	"netease-music-mygo/internal/lyrics"
)

// frames returns test lyrics: three lines, each timed word by word.
func frames() []lyrics.Line {
	line := func(from time.Duration, text string, words ...string) lyrics.Line {
		l := lyrics.Line{At: from, End: from + time.Second, Text: text, Timed: true}
		step := time.Second / time.Duration(len(words))
		for i, w := range words {
			l.Words = append(l.Words, lyrics.Word{Text: w, Start: from + step*time.Duration(i), End: from + step*time.Duration(i+1)})
		}
		return l
	}
	return []lyrics.Line{
		line(0, "第一句歌词", "第", "一", "句", "歌", "词"),
		line(time.Second, "第二句歌词", "第", "二", "句", "歌", "词"),
		line(2*time.Second, "第三句歌词", "第", "三", "句", "歌", "词"),
	}
}

// The exporter draws the frames and ffmpeg makes a file of them.
func TestWrite(t *testing.T) {
	if _, err := lookFFmpeg(); err != nil {
		t.Skip("no ffmpeg")
	}
	out := filepath.Join(t.TempDir(), "lyrics.mp4")
	err := Write(context.Background(), Options{
		Width: 640, Height: 360, FPS: 12, Highlight: true, Scroll: true,
		Title: "测试歌曲", Artist: "Cloudy", Lines: frames(), Duration: 3 * time.Second,
	}, "", out, nil)
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() < 4096 {
		t.Errorf("video of %d bytes", st.Size())
	}
}

// The desktop lyrics' frame is the capsule itself, small and transparent,
// and goes into a webm that keeps its alpha.
func TestWriteDesk(t *testing.T) {
	if _, err := lookFFmpeg(); err != nil {
		t.Skip("no ffmpeg")
	}
	out := filepath.Join(t.TempDir(), "desk.mov")
	err := Write(context.Background(), Options{
		FPS: 12, Style: "desk", DeskStyle: "light", Highlight: true, TextAlpha: 1,
		Lines: deskFrames(), Duration: 3 * time.Second,
	}, "", out, nil)
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() < 1024 {
		t.Errorf("video of %d bytes", st.Size())
	}
	// The frame is the capsule's, not a screen's: its reading, the line, and
	// the line under it, as the desktop lyrics show them.
	o := Options{FPS: 12, Style: "desk", DeskStyle: "light", TextAlpha: 1, Lines: deskFrames()}
	r := newRenderer(o, mustFont(t))
	if r.o.Width > 1400 || r.o.Height > 440 {
		t.Errorf("desk frame %dx%d", r.o.Width, r.o.Height)
	}
	if r.o.Height >= r.o.Width/2 {
		t.Errorf("desk frame %dx%d is not a strip", r.o.Width, r.o.Height)
	}
}

// mustFont is the lyrics' font, or the test stops.
func mustFont(t *testing.T) *opentype.Font {
	f, err := loadFont()
	if err != nil {
		t.Skip(err)
	}
	return f
}

// A frame is drawn for the line sung, and one with nothing sung yet still
// has the lines waiting.
func TestFrame(t *testing.T) {
	otf, err := loadFont()
	if err != nil {
		t.Skip(err)
	}
	r := newRenderer(Options{Width: 320, Height: 180, FPS: 10, Highlight: true, Scroll: true,
		Title: "t", Lines: frames(), Duration: 3 * time.Second}, otf)
	if len(r.rows) != 3 {
		t.Fatalf("%d rows", len(r.rows))
	}
	img := r.frame(1500 * time.Millisecond)
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 180 {
		t.Errorf("frame %v", img.Bounds())
	}
	if got, want := karaoke(r.rows[1].marks, frames()[1], 1500*time.Millisecond), r.rows[1].marks[2]; got < want/2 || got > want+1 {
		t.Errorf("karaoke at half the line: %v, of %v", got, want)
	}
}
