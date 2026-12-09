package lyricvideo

// The desktop lyrics' frame (Options.Style "desk"): one line at a time,
// where the desktop lyrics have it, filled as it is sung and its translation
// under it, the next coming up as this one ends. It is the look of the
// listener's own desktop lyrics: white words in a dark edge, or the light
// capsule, as they set them.

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// A deskBlock is one line as a picture: dim and lit, where each word ends
// across it, and its translation above it, as the desktop lyrics have it, with
// the line under the one sung below.
type deskBlock struct {
	dim, lit *image.RGBA
	sec      *image.RGBA // the line as it shows under the one sung
	tr       *image.RGBA
	w, h     int // the line sung
	trW, trH int // its reading, above it
	nextW    int // the line under it, if any: from the block after
	nextH    int
	marks    []float32
}

// The desktop lyrics' frame is the capsule itself, as wide as its longest
// line: this is the room one is laid out in, and the type size it starts at.
const (
	deskRoom   = 1180.0
	deskSize   = 58.0
	deskAir    = 0.28 // the air between the reading and the line, of the size
	deskPadX   = 1.47 // the capsule's padding across, of the size, as the app's
	deskPadY   = 0.53 // and down it
	deskCorner = 1.37 // the capsule's corner, of the size (26 at 19, as the app's)
	deskRead   = 0.84 // the reading's size, of the line's
)

// buildDesk lays the lines out one by one at one size, the longest of them
// measured to fit the room, with each reading above it and each line under it
// held for the one below.
func (r *renderer) buildDesk() {
	light := r.o.DeskStyle == "light"
	// Without the capsule the words stand on the frame's own nothing: they
	// keep the edge they have over a dark ground, and the light they had on
	// white goes (the user, 2026-12-05).
	r.pill = light && !r.o.NoPill
	dimC, litC, trC := r.deskInk(r.pill)
	// The words keep an alpha of their own, apart from the capsule's: the
	// listener tunes the two on their own (the user, 2026-12-08).
	w := r.wordA()
	dimC, litC, trC = inkAlpha(dimC, w), inkAlpha(litC, w), inkAlpha(trC, w)
	if len(r.o.Lines) == 0 {
		return
	}
	// One size for the song: the longest of its lines decides it, so that a
	// line running long does not come out smaller than those around it.
	face, err := r.faceAt(deskSize)
	if err != nil {
		return
	}
	wide := 0.0
	for i := range r.o.Lines {
		wide = max(wide, measure(face, strings.TrimSpace(r.o.Lines[i].Text)))
	}
	size := float32(deskSize)
	if wide > deskRoom {
		size = float32(deskSize * deskRoom / wide)
	}
	r.size = size
	r.padX, r.padY = int(size*deskPadX), int(size*deskPadY)
	for i := range r.o.Lines {
		l := &r.o.Lines[i]
		text := strings.TrimSpace(l.Text)
		if text == "" {
			text = " "
		}
		face, err := r.faceAt(float64(size))
		if err != nil {
			continue
		}
		dim, h := r.lineText(face, text, dimC)
		lit, _ := r.lineText(face, text, litC)
		sec, _ := r.lineText(face, text, trC)
		b := deskBlock{dim: dim, lit: lit, sec: sec, w: dim.Bounds().Dx(), h: h}
		var x float32
		b.marks = make([]float32, 0, len(l.Words))
		for _, w := range l.Words {
			x += float32(measure(face, w.Text))
			b.marks = append(b.marks, x)
		}
		// The reading above, as the desktop lyrics have it: its translation, or
		// the way it reads.
		reading := strings.TrimSpace(l.Translation)
		if reading == "" {
			reading = strings.TrimSpace(l.Roman)
		}
		if reading != "" {
			if tf, err := r.faceAt(float64(size) * deskRead); err == nil {
				tr, th := r.lineText(tf, reading, trC)
				b.tr, b.trW, b.trH = tr, tr.Bounds().Dx(), th
			}
		}
		r.desks = append(r.desks, b)
	}
	// The line under each is the one after it, as the desktop lyrics show the
	// line coming below the one sung.
	for i := 0; i+1 < len(r.desks); i++ {
		r.desks[i].nextW, r.desks[i].nextH = r.desks[i+1].w, r.desks[i+1].h
	}
}

// blockSize is how large a block is drawn: the line, and one line under it,
// its reading where it has one and the line coming where it has not — two
// lines, as the desktop lyrics show (the user, 2026-12-06).
func (r *renderer) blockSize(b deskBlock, withNext bool) (w, h int) {
	w, h = b.w, b.h
	switch {
	case b.trH > 0:
		w, h = max(w, b.trW), h+int(r.size*deskAir)+b.trH
	case withNext && b.nextH > 0:
		w, h = max(w, b.nextW), h+int(r.size*deskAir)+b.nextH
	}
	return w, h
}

// fitDesk makes the frame the capsule's own: as wide as the longest line and
// as tall as the tallest, with the room about it, and nothing behind it.
func (r *renderer) fitDesk() {
	var w, h int
	for _, b := range r.desks {
		bw, bh := r.blockSize(b, true)
		w, h = max(w, bw), max(h, bh)
	}
	if w <= 0 || h <= 0 {
		w, h = 640, 140
	}
	// Even, as the encoder takes the frame, and a few pixels of nothing
	// about the capsule so that its own edge is not cut by the frame's.
	const margin = 12
	w, h = w+2*r.padX+2*margin, h+2*r.padY+2*margin
	r.o.Width, r.o.Height = w+w%2, h+h%2
	r.base = image.NewRGBA(image.Rect(0, 0, r.o.Width, r.o.Height))
}

// deskInk is what a style draws in: the words waiting, the light along
// them, and the translation under them.
func (r *renderer) deskInk(light bool) (dim, lit, tr color.NRGBA) {
	if light {
		// On white, the grey that waits is light, and the light is the color
		// itself, brought dark enough to read on white; a dark shade of it,
		// as the app first had it, sat too near the grey it follows.
		return color.NRGBA{20, 20, 24, 110}, darkWithin(r.accent, 0.45), color.NRGBA{20, 20, 24, 130}
	}
	return color.NRGBA{255, 255, 255, 225}, lighten(r.accent, 0.35), color.NRGBA{255, 255, 255, 170}
}

// lighten brings c k of the way to white, as the desktop lyrics' light is
// held on a dark ground.
func lighten(c color.NRGBA, k float64) color.NRGBA {
	f := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*k) }
	return color.NRGBA{f(c.R), f(c.G), f(c.B), 255}
}

// darkWithin is c brought toward black until its luminance is at most hi,
// as the desktop lyrics' light capsule does it.
func darkWithin(c color.NRGBA, hi float64) color.NRGBA {
	l := (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
	c.A = 255
	if l <= hi || l <= 0 {
		return c
	}
	k := 1 - hi/l
	return color.NRGBA{uint8(float64(c.R) * (1 - k)), uint8(float64(c.G) * (1 - k)), uint8(float64(c.B) * (1 - k)), 255}
}

// lineText draws a line of the desktop lyrics: white words in a dark edge
// unless the capsule is white, which needs no edge.
func (r *renderer) lineText(face font.Face, text string, c color.NRGBA) (*image.RGBA, int) {
	if r.pill {
		return drawText(face, text, c)
	}
	edge := max(1, face.Metrics().Height.Ceil()/18)
	// The edge is the words' own: it goes faint with them, so that what is
	// left of them still reads over the video under it (the user, 2026-12-08).
	return drawTextEdge(face, text, c, inkAlpha(color.NRGBA{0, 0, 0, 190}, r.wordA()), edge)
}

// wordA is how opaque the words are drawn, 0 to 1, as the listener set them
// in the cut: the capsule's alpha is their own (PillAlpha), and this one is
// theirs alone.
func (r *renderer) wordA() float32 { return clamp01(r.o.TextAlpha) }

// inkAlpha is c at a of its own alpha.
func inkAlpha(c color.NRGBA, a float32) color.NRGBA {
	c.A = uint8(float32(c.A) * clamp01(a))
	return c
}

// drawTextEdge draws text in c, edged in c's own outline of w, as the
// desktop lyrics' 白字描边 does.
func drawTextEdge(face font.Face, text string, c, edge color.NRGBA, w int) (*image.RGBA, int) {
	pad := w + 4
	width := measure(face, text)
	ascent, descent := face.Metrics().Ascent.Ceil(), face.Metrics().Descent.Ceil()
	h := ascent + descent + 2*pad
	img := image.NewRGBA(image.Rect(0, 0, int(math.Ceil(width))+2*pad, h))
	draw := func(dx, dy int, col color.NRGBA) {
		d := font.Drawer{Dst: img, Src: image.NewUniform(col), Face: face,
			Dot: fixed.Point26_6{X: fixed.I(pad + dx), Y: fixed.I(ascent + pad + dy)}}
		d.DrawString(text)
	}
	for _, d := range [][2]int{{-w, 0}, {w, 0}, {0, -w}, {0, w}, {-w, -w}, {w, -w}, {-w, w}, {w, w}} {
		draw(d[0], d[1], edge)
	}
	draw(0, 0, c)
	return img, h
}

// deskFrame draws the frame at at, the line sung (cur) and, as it ends, the
// next rising into its place.
func (r *renderer) deskFrame(at time.Duration, cur int) *image.RGBA {
	img := image.NewRGBA(r.base.Bounds())
	copy(img.Pix, r.base.Pix)
	if cur < 0 || len(r.desks) == 0 {
		r.stamp(img)
		return img
	}
	if cur >= len(r.desks) {
		cur = len(r.desks) - 1
	}
	// The line shown may have begun though the one before is still being sung
	// (word-timed lyrics); cur is held back to it, and next is the one coming.
	center := float32(r.o.Height) * 0.5
	next := cur + 1
	t := slideP(r.o.Lines, cur, at)
	wA, hA := r.blockSize(r.desks[cur], next < len(r.desks))
	if next < len(r.desks) && t > 0 {
		// This line dissolving as it rises a little, the next rising into
		// its place as it comes: both stay in the frame the whole way, so
		// the line being sung is not cut off before its last word.
		wB, hB := r.blockSize(r.desks[next], true)
		// One capsule through it all, growing from one line's size to the
		// other's as the lines change, rather than two jumping theirs (the
		// user, 2026-12-06). It eases in and out of it, as the desktop lyrics'
		// does: a straight line from one size to the other started and stopped
		// hard (the user, 2026-12-06).
		k := t * t * (3 - 2*t)
		w, h := float32(wA)+(float32(wB)-float32(wA))*k, float32(hA)+(float32(hB)-float32(hA))*k
		if r.pill {
			drawPillF(img, (float32(r.o.Width)-w)/2-float32(r.padX), center-h/2-float32(r.padY), w+2*float32(r.padX), h+2*float32(r.padY), int(r.size*deskCorner), r.pillInk())
		}
		rise := h * 0.34
		r.drawDesk(img, r.desks[cur], center-rise*k, fadeOf(1-k), at, cur, next < len(r.desks))
		r.drawDesk(img, r.desks[next], center+rise*(1-k), fadeOf(k), at, next, next+1 < len(r.desks))
	} else {
		if r.pill {
			drawPillF(img, float32((r.o.Width-wA)/2-r.padX), center-float32(hA)/2-float32(r.padY), float32(wA+2*r.padX), float32(hA+2*r.padY), int(r.size*deskCorner), r.pillInk())
		}
		r.drawDesk(img, r.desks[cur], center, 255, at, cur, next < len(r.desks))
	}
	r.stamp(img)
	return img
}

// drawDesk draws b with its middle at cy, at fade of its alpha, filled as far
// as the line fillFor is sung (none, -1): the line, its reading under it, and
// the line under the one sung below that.
func (r *renderer) drawDesk(img *image.RGBA, b deskBlock, cy float32, fade uint8, at time.Duration, fillFor int, withNext bool) {
	if fade == 0 {
		return
	}
	withNext = withNext && b.trH == 0 && b.nextH > 0 && fillFor+1 < len(r.desks)
	w, h := r.blockSize(b, withNext)
	top := int(cy - float32(h)/2)
	x := (r.o.Width - w) / 2
	y := top
	air := int(r.size * deskAir)
	lineX := (r.o.Width - b.w) / 2
	drawPart(img, b.dim, lineX, y, 0, b.w, fade)
	if fillFor >= 0 && r.o.Highlight {
		if reach := int(karaoke(b.marks, r.o.Lines[fillFor], at)); reach > 0 {
			drawPart(img, b.lit, lineX, y, 0, min(reach, b.w), fade)
		}
	}
	y += b.h
	if b.trH > 0 {
		// Its reading, under the line sung (the user, 2026-12-06).
		drawPart(img, b.tr, (r.o.Width-b.trW)/2, y+air, 0, b.trW, fade)
		y += b.trH + air
	}
	if withNext {
		// The line coming, in the color of the line under it.
		n := r.desks[fillFor+1]
		drawPart(img, n.sec, (r.o.Width-n.w)/2, y+air, 0, n.w, fade)
	}
	_ = x
}

// pillInk is the capsule's alpha: as opaque as the listener set it, 255
// where they left it at nought, as it always was.
func (r *renderer) pillInk() uint8 {
	if r.o.PillAlpha <= 0 {
		return 255
	}
	return uint8(255 * clamp01(r.o.PillAlpha))
}

// fadeOf is an alpha for a part of the way through, 0 to 1.
func fadeOf(v float32) uint8 { return uint8(255 * clamp01(v)) }

// drawPillF is the capsule drawn where a line's change has it, its size
// between two lines': rounded to the frame, as the picture it is.
func drawPillF(dst *image.RGBA, x, y, w, h float32, rad int, alpha uint8) {
	drawPill(dst, int(math.Round(float64(x))), int(math.Round(float64(y))), int(math.Round(float64(w))), int(math.Round(float64(h))), rad, alpha)
}

// drawPill rounds a capsule of the frame's light at x, y, w by h, in the
// color of white paper, at alpha, over what is under it.
func drawPill(dst *image.RGBA, x, y, w, h, rad int, alpha uint8) {
	if w <= 0 || h <= 0 {
		return
	}
	hw, hh := float64(w)/2, float64(h)/2
	rr := float64(min(rad, min(w, h)/2))
	b := dst.Bounds()
	for py := range h {
		for px := range w {
			cy := float64(py) - (hh - 0.5)
			cx := float64(px) - (hw - 0.5)
			qx, qy := math.Abs(cx)-(hw-rr), math.Abs(cy)-(hh-rr)
			d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - rr
			cov := clamp01(float32(0.5 - d))
			if cov <= 0 {
				continue
			}
			a := float64(alpha) / 255 * float64(cov)
			dx, dy := x+px, y+py
			if dx < b.Min.X || dy < b.Min.Y || dx >= b.Max.X || dy >= b.Max.Y {
				continue
			}
			i := dy*dst.Stride + dx*4
			for k, c := range []uint8{250, 250, 252} {
				dst.Pix[i+k] = uint8(float64(c)*a + float64(dst.Pix[i+k])*(1-a))
			}
			// The frame under it is the desktop's own: the paper keeps its
			// own alpha, as the video's does.
			dst.Pix[i+3] = uint8(255*a + float64(dst.Pix[i+3])*(1-a))
		}
	}
}
