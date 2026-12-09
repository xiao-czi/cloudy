// Package lyricvideo exports a song's lyrics as an MP4, the way the
// desktop lyrics show them: a dark frame, the line sung filled with light
// as it is sung, the lines around it dim, rolling past or one at a time.
//
// Frames are drawn here, in Go, and piped raw into ffmpeg, which encodes
// them with the song's audio; nothing of the app's GPU is needed, so a
// video exports while the app keeps playing.
package lyricvideo

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"netease-music-mygo/internal/lyrics"
)

// Options say what to draw.
type Options struct {
	Width, Height int
	FPS           int
	// Highlight fills the line sung with light as it is sung, and Scroll
	// rolls the lines past it; neither, the lines change whole.
	Highlight bool
	Scroll    bool
	// Style is what the frame shows: "" or "page", the lyrics page, all the
	// lines on a dark ground; "desk", the desktop lyrics' one line at a
	// time, filled, with its translation under it.
	Style string
	// DeskStyle is the desktop lyrics' look drawn in style "desk": light,
	// the white capsule, outline, white words in a dark edge, or any other,
	// white on the dark ground. NoPill cuts the capsule out and leaves the
	// words, on nothing (the user, 2026-12-05).
	DeskStyle string
	NoPill    bool
	// PillAlpha is how opaque that capsule is, 0 to 1; zero is as opaque as
	// it always was (the user, 2026-12-06).
	PillAlpha float32
	// TextAlpha is how opaque the words of that cut are, 0 to 1: the line,
	// its reading and the line coming under it, and their edge with them.
	// It is set apart from the capsule's, so that either can go faint with
	// the other plain (the user, 2026-12-08).
	TextAlpha float32
	// Title and Artist go at the frame's foot, small.
	Title, Artist string
	// Lines are the lyrics, Duration the length of the song.
	Lines    []lyrics.Line
	Duration time.Duration
	// Accent is the color the light is.
	Accent color.NRGBA
}

// Progress is told how far the export has gone, from 0 to 1, as it goes.
type Progress func(done float32)

var (
	// ErrNoFFmpeg says the computer has no ffmpeg to encode with.
	ErrNoFFmpeg = errors.New("lyricvideo: ffmpeg not found")
	// ErrNoFont says no font was found to draw the lyrics in.
	ErrNoFont = errors.New("lyricvideo: no font found")
)

// Write exports o to out as an MP4, with the audio of audioPath if it is
// not "". It reports progress as it goes, and stops when ctx does.
func Write(ctx context.Context, o Options, audioPath, out string, progress Progress) error {
	if o.Width < 0 || o.Height < 0 {
		return errors.New("lyricvideo: no frame")
	}
	if o.FPS <= 0 {
		o.FPS = 30
	}
	ff, err := lookFFmpeg()
	if err != nil {
		return ErrNoFFmpeg
	}
	otf, err := loadFont()
	if err != nil {
		return err
	}
	if len(o.Lines) == 0 {
		return errors.New("lyricvideo: nothing to draw")
	}
	length := o.Duration
	if length <= 0 {
		for _, l := range o.Lines {
			length = max(length, l.End)
		}
		length += 2 * time.Second
	}
	if length <= 0 {
		return errors.New("lyricvideo: nothing to draw")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	// The desktop lyrics' frame is the capsule itself, as big as its lines
	// are, and made before ffmpeg is told the frame's size.
	v := newRenderer(o, otf)
	if v.o.Width <= 0 || v.o.Height <= 0 {
		return errors.New("lyricvideo: no frame")
	}
	o.Width, o.Height = v.o.Width, v.o.Height

	args := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgba",
		"-s", fmt.Sprintf("%dx%d", o.Width, o.Height),
		"-r", fmt.Sprint(o.FPS), "-i", "-"}
	if audioPath != "" {
		args = append(args, "-i", audioPath)
	}
	if o.Style == "desk" {
		// Nothing behind the words, and the cut keeps their alpha: QuickTime
		// Animation carries it, and the editors this goes into (剪映, PR)
		// take a .mov with one (the user, 2026-12-05).
		args = append(args, "-c:v", "qtrle", "-pix_fmt", "argb")
	} else {
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "20",
			"-pix_fmt", "yuv420p", "-movflags", "+faststart")
	}
	if audioPath != "" {
		args = append(args, "-c:a", "aac", "-b:a", "192k", "-shortest")
	}
	args = append(args, out)

	cmd := exec.CommandContext(ctx, ff, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	var stderr lockedWriter
	cmd.Stderr = &stderr
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		return err
	}
	go io.Copy(io.Discard, stdout)

	frames := int(math.Ceil(length.Seconds() * float64(o.FPS)))
	buf := make([]byte, 0, o.Width*o.Height*4)
	var werr error
	for i := range frames {
		if ctx.Err() != nil {
			werr = ctx.Err()
			break
		}
		at := time.Duration(float64(i) / float64(o.FPS) * float64(time.Second))
		img := v.frame(at)
		buf = buf[:0]
		for y := range o.Height {
			buf = append(buf, img.Pix[y*img.Stride:y*img.Stride+o.Width*4]...)
		}
		if _, err := stdin.Write(buf); err != nil {
			werr = err
			break
		}
		if progress != nil && i%max(1, o.FPS/4) == 0 {
			progress(float32(i) / float32(max(frames, 1)))
		}
	}
	stdin.Close()
	if werr != nil {
		cmd.Process.Kill()
		cmd.Wait()
		os.Remove(out)
		return werr
	}
	if err := cmd.Wait(); err != nil {
		os.Remove(out)
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("lyricvideo: ffmpeg: %s", msg)
	}
	if progress != nil {
		progress(1)
	}
	return nil
}

// lockedWriter keeps what ffmpeg says of a failure, written from the
// goroutine that reads it while the frames go the other way.
type lockedWriter struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.b.Len() < 1<<16 {
		l.b.Write(p)
	}
	return len(p), nil
}

func (l *lockedWriter) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// lookFFmpeg finds ffmpeg: on the path, beside the app, or where it is
// commonly put on Windows (it is not always on the path, even installed).
func lookFFmpeg() (string, error) {
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p, nil
	}
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		dirs = append(dirs, dir, filepath.Join(dir, "resources"), filepath.Join(dir, "resources", "ffmpeg"),
			filepath.Join(dir, "resources", "ffmpeg", "bin"))
	}
	home, _ := os.UserHomeDir()
	local := os.Getenv("LOCALAPPDATA")
	dirs = append(dirs,
		`C:\ffmpeg\bin`,
		filepath.Join(local, "Microsoft", "WinGet", "Links"),
		filepath.Join(os.Getenv("ProgramData"), "chocolatey", "bin"),
		filepath.Join(home, "scoop", "shims"),
	)
	for _, d := range dirs {
		if d == "" {
			continue
		}
		p := filepath.Join(d, "ffmpeg.exe")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	// A download left unpacked where the browser put it.
	if matches, err := filepath.Glob(filepath.Join(home, "Downloads", "ffmpeg*", "*", "bin", "ffmpeg.exe")); err == nil {
		for _, p := range matches {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	if matches, err := filepath.Glob(filepath.Join(home, "Downloads", "ffmpeg*", "bin", "ffmpeg.exe")); err == nil {
		for _, p := range matches {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	return "", ErrNoFFmpeg
}

// loadFont reads a font the lyrics are drawn in: the system's Chinese
// fonts, or the one the app carries.
func loadFont() (*opentype.Font, error) {
	var files []string
	switch runtime.GOOS {
	case "windows":
		dir := os.Getenv("WINDIR")
		if dir == "" {
			dir = `C:\Windows`
		}
		files = []string{
			filepath.Join(dir, "Fonts", "msyhbd.ttc"),
			filepath.Join(dir, "Fonts", "msyh.ttc"),
			filepath.Join(dir, "Fonts", "simhei.ttf"),
			filepath.Join(dir, "Fonts", "simsun.ttc"),
		}
	case "darwin":
		files = []string{"/System/Library/Fonts/PingFang.ttc", "/System/Library/Fonts/STHeiti Medium.ttc"}
	default:
		files = []string{
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
		}
	}
	if exe, err := os.Executable(); err == nil {
		files = append(files, filepath.Join(filepath.Dir(exe), "resources", "fonts", "LXGWWenKai-Medium.ttf"))
	}
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var f *opentype.Font
		if strings.HasSuffix(strings.ToLower(path), ".ttc") {
			coll, err := opentype.ParseCollection(b)
			if err != nil || coll.NumFonts() == 0 {
				continue
			}
			if f, err = coll.Font(0); err != nil {
				continue
			}
		} else if f, err = opentype.Parse(b); err != nil {
			continue
		}
		return f, nil
	}
	return nil, ErrNoFont
}

// A renderer draws the frames of a video: the lines laid out once, each
// as a picture, and a frame put together from them as it is asked for.
type renderer struct {
	o    Options
	font *opentype.Font
	rows []row
	// accent is the light, and dim what waits for it.
	accent, dim color.NRGBA
	// base is the frame, laid out once: its ground and the light in it.
	base *image.RGBA
	// desks are the lines as style "desk" shows them, one at a time; pill
	// is the light capsule, and padX, padY the room about the words in it.
	desks      []deskBlock
	pill       bool
	padX, padY int
	// size is the type the desktop lyrics' lines are set at, once measured.
	size float32
}

// A row is one line of the lyrics as a picture, dim and lit, with where
// each of its words ends across it.
type row struct {
	dim, lit *image.RGBA
	w, h     int
	y        float32
	marks    []float32
}

func newRenderer(o Options, f *opentype.Font) *renderer {
	accent := o.Accent
	if accent.A == 0 {
		accent = color.NRGBA{132, 196, 255, 255}
	}
	r := &renderer{o: o, font: f, accent: accent, dim: color.NRGBA{255, 255, 255, 150}}
	if o.Style == "desk" {
		// The capsule is the frame: nothing behind the words.
		r.buildDesk()
		r.fitDesk()
		return r
	}
	r.base = background(o, accent)
	r.build()
	return r
}

// faceAt is the lyrics' font at size, in pixels.
func (r *renderer) faceAt(size float64) (font.Face, error) {
	return opentype.NewFace(r.font, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

// build lays the lines out: each hung below the one before by its own
// height, with room around it.
func (r *renderer) build() {
	room := float64(r.o.Width) * 0.86
	base := float64(r.o.Height) * 0.062
	y := float32(r.o.Height) * 0.5
	for i := range r.o.Lines {
		l := &r.o.Lines[i]
		text := strings.TrimSpace(l.Text)
		if text == "" {
			text = " "
		}
		size := base
		if face, err := r.faceAt(base); err == nil {
			if w := measure(face, text); w > room {
				size = base * room / w
			}
		}
		face, err := r.faceAt(size)
		if err != nil {
			continue
		}
		dim, h := drawText(face, text, r.dim)
		lit, _ := drawText(face, text, r.bright())
		marks := make([]float32, 0, len(l.Words))
		var x float32
		for _, w := range l.Words {
			x += float32(measure(face, w.Text))
			marks = append(marks, x)
		}
		if i > 0 {
			y += float32(h) * 1.55
		}
		r.rows = append(r.rows, row{dim: dim, lit: lit, w: dim.Bounds().Dx(), h: h, y: y, marks: marks})
	}
}

// bright is the color of a line sung: the accent, lightened well towards
// white, so that the color the frames are subsampled to leaves its edges
// clean (4:2:0 keeps little of a saturated edge).
func (r *renderer) bright() color.NRGBA {
	mix := func(a, b uint8) uint8 { return uint8((int(a) + int(b)*4) / 5) }
	return color.NRGBA{mix(r.accent.R, 255), mix(r.accent.G, 255), mix(r.accent.B, 255), 255}
}

// drawText draws text in c, and returns it with its height.
func drawText(face font.Face, text string, c color.NRGBA) (*image.RGBA, int) {
	w := measure(face, text)
	ascent, descent := face.Metrics().Ascent.Ceil(), face.Metrics().Descent.Ceil()
	h := ascent + descent + 8
	img := image.NewRGBA(image.Rect(0, 0, int(math.Ceil(w))+8, h))
	d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face,
		Dot: fixed.Point26_6{X: fixed.I(4), Y: fixed.I(ascent + 4)}}
	d.DrawString(text)
	return img, h
}

func measure(f font.Face, s string) float64 {
	return float64(font.MeasureString(f, s)) / 64
}

// frame draws the frame at at.
func (r *renderer) frame(at time.Duration) *image.RGBA {
	cur := lineAt(r.o.Lines, at)
	if r.o.Style == "desk" {
		return r.deskFrame(at, cur)
	}
	img := image.NewRGBA(r.base.Bounds())
	copy(img.Pix, r.base.Pix)
	if cur < 0 {
		cur = 0
	}
	if len(r.rows) == 0 {
		r.stamp(img)
		return img
	}
	if cur >= len(r.rows) {
		cur = len(r.rows) - 1
	}
	center := float32(r.o.Height) * 0.5
	// The line sung keeps its place in the middle of the frame, and in the
	// moment before the next starts it slides up into that place: a roll run
	// the line's whole length moved the words as they were being sung, and
	// began again from the top at every line (the user, 2026-12-05).
	shift := r.rows[cur].y - r.rows[0].y
	if r.o.Scroll && cur+1 < len(r.rows) {
		shift += (r.rows[cur+1].y - r.rows[cur].y) * slideP(r.o.Lines, cur, at)
	}
	for i := range r.rows {
		y := r.rows[i].y - shift
		if !r.o.Scroll && i != cur {
			continue
		}
		x := (r.o.Width - r.rows[i].w) / 2
		top := int(y) - r.rows[i].h/2
		fade := uint8(255)
		if r.o.Scroll {
			// Farther from the middle, fainter, as the desktop lyrics have
			// it, and gone at the frame's ends.
			d := math.Abs(float64(y)-float64(center)) / (float64(r.o.Height) * 0.5)
			fade = uint8(255 * clamp01(float32(1.15-0.75*d)))
			if i != cur {
				fade = uint8(float64(fade) * 0.55)
			}
		}
		switch {
		case i != cur:
			drawPart(img, r.rows[i].dim, x, top, 0, r.rows[i].w, fade)
		case r.o.Highlight:
			// The line sung waits lighter than the lines around it, and the
			// light runs along it as it is sung.
			reach := karaoke(r.rows[i].marks, r.o.Lines[i], at)
			drawPart(img, r.rows[i].dim, x, top, 0, r.rows[i].w, fade)
			drawPart(img, r.rows[i].dim, x, top, 0, r.rows[i].w, fade)
			drawPart(img, r.rows[i].lit, x, top, 0, int(reach), fade)
		default:
			drawPart(img, r.rows[i].lit, x, top, 0, r.rows[i].w, fade)
		}
	}
	r.stamp(img)
	return img
}

// stamp writes the song's name and artist at the frame's foot.
func (r *renderer) stamp(img *image.RGBA) {
	if r.o.Title == "" {
		return
	}
	size := float64(r.o.Height) * 0.022
	face, err := r.faceAt(size)
	if err != nil {
		return
	}
	d := font.Drawer{Dst: img, Src: image.NewUniform(color.NRGBA{255, 255, 255, 96}), Face: face,
		Dot: fixed.Point26_6{X: fixed.I(r.o.Width / 20), Y: fixed.I(r.o.Height - r.o.Height/9)}}
	d.DrawString(r.o.Title)
	if r.o.Artist != "" {
		d.Dot.X = fixed.I(r.o.Width / 20)
		d.Dot.Y += fixed.I(int(size * 1.4))
		d.Src = image.NewUniform(color.NRGBA{255, 255, 255, 70})
		d.DrawString(r.o.Artist)
	}
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

// slideWindow is how long before a line starts the line before it slides
// up out of its place: long enough to read as a move, short enough that it
// is not running under the words of the line being sung. The lyrics page
// takes it as 1.1 seconds (lyric_slide.go); this is the same.
const slideWindow = 1100 * time.Millisecond

// slideP is how far the roll has gone from the line cur to the one after
// it at at, from 0 to 1: 0 while the line is sung, and eased to 1 by the
// time the next begins. A word-timed line may be sung well past the moment
// the next begins, and the roll started a second before that: the line went
// before its last words were lit, which read as a page turning (the user,
// 2026-12-05).
func slideP(lines []lyrics.Line, cur int, at time.Duration) float32 {
	if cur < 0 || cur+1 >= len(lines) {
		return 0
	}
	next := lines[cur+1].At
	// The line is over when its last word is sung, not where the next begins.
	done := lineSungEnd(lines[cur])
	from := max(next-slideWindow, done)
	if from < lines[cur].At {
		// A line shorter than the window: it slides the whole of its time.
		from = lines[cur].At
	}
	to := max(next, from+400*time.Millisecond)
	if to <= from {
		return 1
	}
	return ease(clamp01(float32((at - from).Seconds()) / float32((to - from).Seconds())))
}

// lineSungEnd is when a line's last word is sung: the line is over then, not
// where the next one begins.
func lineSungEnd(l lyrics.Line) time.Duration {
	end := l.At
	for _, w := range l.Words {
		end = max(end, w.End)
	}
	if end == l.At {
		end = max(end, l.End)
	}
	return end
}

// lineAt is the line shown at at: the one the moment falls in, or the one
// before while its last words are still to be sung (word-timed lyrics begin
// a line before the one before it ends).
func lineAt(lines []lyrics.Line, at time.Duration) int {
	cur := lyrics.Index(lines, at)
	for cur > 0 && at < lineSungEnd(lines[cur-1]) {
		cur--
	}
	return cur
}

// ease is the roll's motion: slow at both ends, as a line comes to rest.
func ease(p float32) float32 {
	p = clamp01(p)
	return p * p * (3 - 2*p)
}

// karaoke is how far along a line the light has got at at, in its pixels:
// marks are where each of its words ends.
func karaoke(marks []float32, l lyrics.Line, at time.Duration) float32 {
	if len(marks) == 0 || len(l.Words) == 0 {
		if at >= l.At {
			if len(marks) > 0 {
				return marks[len(marks)-1]
			}
			return 0
		}
		return 0
	}
	var reach float32
	left := float32(0)
	for i := range min(len(l.Words), len(marks)) {
		w := l.Words[i]
		width := marks[i] - left
		left = marks[i]
		lit := float32(0)
		switch {
		case w.End > w.Start:
			lit = clamp01(float32((at - w.Start).Seconds()) / float32((w.End - w.Start).Seconds()))
		case at >= w.Start:
			lit = 1
		}
		reach += width * lit
		if lit < 1 {
			break
		}
	}
	return reach
}

// drawPart draws src at (x, y), its part from from to to across, at fade of
// its alpha, cut to the frame.
func drawPart(dst, src *image.RGBA, x, y, from, to int, fade uint8) {
	if to <= from || fade == 0 {
		return
	}
	r := image.Rect(x+from, y, x+to, y+src.Bounds().Dy()).Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	sp := image.Pt(r.Min.X-x, r.Min.Y-y)
	draw.DrawMask(dst, r, src, sp, image.NewUniform(color.Alpha{fade}), image.Point{}, draw.Over)
}

// background is the frame the lyrics are drawn over: a dark ground, the
// accent's faint light low in the middle, and the corners darkened.
func background(o Options, accent color.NRGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, o.Width, o.Height))
	cx, cy := float64(o.Width)/2, float64(o.Height)*0.62
	radius := float64(o.Width) * 0.75
	for y := range o.Height {
		for x := range o.Width {
			f := float64(y) / float64(o.Height)
			base := 10 + 8*f
			dx, dy := float64(x)-cx, float64(y)-cy
			d := math.Sqrt(dx*dx+dy*dy) / radius
			glow := math.Max(0, 1-d)
			glow *= glow
			edge := math.Min(math.Min(float64(x), float64(o.Width-x))/float64(o.Width),
				math.Min(float64(y), float64(o.Height-y))/float64(o.Height))
			v := 0.55 + 0.45*math.Min(1, edge*6)
			i := y*img.Stride + x*4
			img.Pix[i] = uint8(math.Min(255, (base+glow*float64(accent.R)*0.20)*v))
			img.Pix[i+1] = uint8(math.Min(255, (base+glow*float64(accent.G)*0.20)*v))
			img.Pix[i+2] = uint8(math.Min(255, (base+4+glow*float64(accent.B)*0.20)*v))
			img.Pix[i+3] = 255
		}
	}
	return img
}
