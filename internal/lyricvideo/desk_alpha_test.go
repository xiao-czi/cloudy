package lyricvideo

import (
	"testing"
	"time"
)

// The words of the capsule's cut and the capsule behind them have an alpha
// each: one may go faint while the other stays plain (the user, 2026-12-08).
func TestDeskWordsAndCapsuleFadeApart(t *testing.T) {
	otf := mustFont(t)
	shot := func(textAlpha, pillAlpha float32) (ink int, capsuleAlpha uint8) {
		r := newRenderer(Options{Style: "desk", DeskStyle: "light", Highlight: true,
			TextAlpha: textAlpha, PillAlpha: pillAlpha, Lines: deskFrames(), Duration: 9 * time.Second}, otf)
		// A line sung to its end, so that the light lies over the words too.
		img := r.deskFrame(2500*time.Millisecond, 0)
		// The room the capsule keeps on its left, at its middle height: the
		// capsule there, and no letter of the line.
		at := img.RGBAAt(r.padX/2+12, img.Bounds().Dy()/2)
		// The words are dark on the light capsule: how dark the frame is
		// across is how much of them shows.
		for i := 0; i < len(img.Pix); i += 4 {
			ink += 255 - int(img.Pix[i])
		}
		return ink, at.A
	}
	inkFull, capsule := shot(1, 1)
	inkWords, capsuleUnderFaint := shot(0.4, 1)
	_, capsuleFaint := shot(1, 0.4)
	if inkWords >= inkFull {
		t.Errorf("the words' ink at 0.4 of their alpha is %d, at 1 %d: they did not fade", inkWords, inkFull)
	}
	if capsuleUnderFaint != capsule {
		t.Errorf("the capsule went from %d to %d as only the words faded", capsule, capsuleUnderFaint)
	}
	if capsuleFaint >= capsule {
		t.Errorf("the capsule at 0.4 of its alpha is %d, at 1 %d: it did not fade", capsuleFaint, capsule)
	}
}
