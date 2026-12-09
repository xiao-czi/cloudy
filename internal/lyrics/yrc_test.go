package lyrics

import (
	"strings"
	"testing"
	"time"
)

// yrcSample is word-timed lyrics as they are saved: a line's start and
// length, then each word's.
const yrcSample = "[20686,1300](20686,120,0)Hello (20806,160,0)world\r\n" +
	"[22000,900](22000,300,0)Again\r\n"

func TestFromTextReadsWordTimedLyrics(t *testing.T) {
	lines := FromText(yrcSample)
	if len(lines) != 2 {
		t.Fatalf("lines %+v", lines)
	}
	first := lines[0]
	if first.At != 20686*time.Millisecond || first.End != 21986*time.Millisecond || !first.Timed {
		t.Errorf("line %+v", first)
	}
	if first.Text != "Hello world" || len(first.Words) != 2 {
		t.Fatalf("text %q, words %+v", first.Text, first.Words)
	}
	if w := first.Words[1]; w.Text != "world" || w.Start != 20806*time.Millisecond || w.End != 20966*time.Millisecond {
		t.Errorf("word %+v", w)
	}
}

// A word-timed file saved from the lyrics it was read from reads back the
// same, its words lit as they are sung rather than spread through the line,
// and its translations beside their lines.
func TestYRCTextRoundTrip(t *testing.T) {
	lines := Build("", "", yrcSample)
	lines[0].Translation = "你好世界"
	text := YRCText(lines, true)
	if !strings.HasPrefix(text, "[20686,1300](20686,120,0)Hello (20806,160,0)world\r\nt[20686,1300]你好世界\r\n") {
		t.Fatalf("wrote %q", text)
	}
	if untranslated := YRCText(lines, false); strings.Contains(untranslated, "你好世界") {
		t.Errorf("translation written without being asked for: %q", untranslated)
	}
	back := FromText(text)
	if len(back) != len(lines) {
		t.Fatalf("read back %+v", back)
	}
	for i := range lines {
		if back[i].At != lines[i].At || back[i].End != lines[i].End || back[i].Text != lines[i].Text {
			t.Errorf("line %d: %+v, was %+v", i, back[i], lines[i])
		}
		if back[i].Translation != lines[i].Translation {
			t.Errorf("line %d translation %q, was %q", i, back[i].Translation, lines[i].Translation)
		}
		if !back[i].Timed {
			t.Errorf("line %d is not word-timed: %+v", i, back[i])
		}
		for k := range lines[i].Words {
			if back[i].Words[k] != lines[i].Words[k] {
				t.Errorf("line %d word %d: %+v, was %+v", i, k, back[i].Words[k], lines[i].Words[k])
			}
		}
	}
}

// Lyrics timed only by line give their words YRC times, spread evenly.
func TestYRCTextSpreadsUntimedWords(t *testing.T) {
	lines := Build("[00:10.00]一 二 三", "", "")
	text := YRCText(lines, false)
	back := FromText(text)
	if len(back) != 1 || back[0].Text != "一 二 三" {
		t.Fatalf("read back %+v", back)
	}
	if !back[0].Timed || len(back[0].Words) != 3 {
		t.Fatalf("words %+v", back[0].Words)
	}
	if back[0].Words[0].Start != 10*time.Second || back[0].Words[2].End <= back[0].Words[1].End {
		t.Errorf("words %+v", back[0].Words)
	}
}
