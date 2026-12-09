package lyricvideo

import (
	"context"
	"os"
	"testing"
	"time"

	"netease-music-mygo/internal/lyrics"
)

// A live export to a folder with room in it, to see the capsule on a
// transparent cut: NM_EXPORT_OUT names the file. Not run by default.
func TestDeskExportLive(t *testing.T) {
	out := os.Getenv("NM_EXPORT_OUT")
	if out == "" {
		t.Skip("set NM_EXPORT_OUT")
	}
	src := "[00:00.00]Once I was seven years old\n[00:03.00]my mama told me\n[00:06.00]Go make yourself some friends\n[00:09.00]or you'll be lonely\n"
	lines := lyrics.Build(src, "", "")
	for i := range lines {
		lines[i].End = lines[i].At + 3*time.Second
		lines[i].Words = lyrics.SpreadWords(lines[i].Text, lines[i].At, lines[i].End)
	}
	err := Write(context.Background(), Options{
		Width: 1920, Height: 1080, FPS: 30, Highlight: true, Scroll: true,
		Style: "desk", DeskStyle: "light", TextAlpha: 1,
		Title: "Seven", Artist: "Lukas Graham",
		Lines: lines, Duration: 12 * time.Second,
	}, "", out, func(p float32) {})
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		t.Fatalf("no file: %v", err)
	} else {
		t.Logf("%s %d bytes", out, st.Size())
	}
}
