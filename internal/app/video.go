package app

import (
	"context"
	"fmt"
	"image/color"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/lyrics"
	lv "netease-music-mygo/internal/lyricvideo"
	"netease-music-mygo/internal/netease"
)

// The lyrics video: the desktop lyrics' look, exported as an MP4 for the
// song playing (lyricvideo). It is drawn in Go and encoded by ffmpeg, so it
// runs while the app plays on.

// videoSizes are the frames a lyrics video may have.
var videoSizes = []struct {
	id, label string
	w, h      int
}{
	{"1080p", "横屏 1080p", 1920, 1080},
	{"720p", "横屏 720p", 1280, 720},
	{"vertical", "竖屏 1080×1920", 1080, 1920},
}

// videoFPSs are the frame rates it may run at.
var videoFPSs = []int{24, 30, 60}

// videoExport is the export running, as the settings show it: what it is
// doing, and how far it has gone.
type videoExport struct {
	status string
	done   float32
}

// videoFPS is the frame rate chosen, 30 if none.
func (a *app) videoFPS() int {
	if a.settings.VideoFPS > 0 {
		return a.settings.VideoFPS
	}
	return 30
}

// videoSizeOf returns the frame of the id chosen.
func videoSizeOf(id string) (w, h int) {
	for _, s := range videoSizes {
		if s.id == id {
			return s.w, s.h
		}
	}
	return videoSizes[0].w, videoSizes[0].h
}

// startLyricVideo exports the lyrics of the song playing, as the settings
// have them, in style: "page", the whole lyrics page in a frame, or "desk",
// the desktop lyrics' one line at a time.
func (a *app) startLyricVideo(style string) {
	if a.videoJob != nil {
		a.toast = "上一个视频还在导出"
		return
	}
	tr := a.pl.Current()
	if tr == nil {
		a.toast = "先播放一首歌"
		return
	}
	lines, loaded := a.shownLyrics()
	if !loaded || len(lines) == 0 {
		a.toast = "这首歌的歌词还没加载好"
		return
	}
	job := &videoExport{status: "准备中…"}
	fps, highlight, scroll := a.videoFPS(), a.settings.VideoHighlight, a.settings.VideoScroll
	w, h := videoSizeOf(a.settings.VideoSize)
	level := a.settings.Quality
	out := filepath.Join(a.videoFolder(), videoName(tr, style))
	// The folder has to take the file the whole way: a disk without room fails
	// deep inside ffmpeg, which leaves nothing to say of it but a broken pipe
	// (the user, 2026-12-05).
	if err := probeFolder(filepath.Dir(out)); err != nil {
		a.toast = "歌词视频导出不了：" + err.Error()
		return
	}
	a.videoJob = job
	a.toast = "开始导出歌词视频：" + tr.Name
	accent := a.pal.accent
	desk := a.deskStyleNow()
	go func() {
		err := a.exportLyricVideo(context.Background(), tr, lines, job, lv.Options{
			Width: w, Height: h, FPS: fps, Highlight: highlight, Scroll: scroll,
			Style: style, DeskStyle: desk, NoPill: !a.settings.VideoPill,
			PillAlpha: clamp01(float32(a.settings.VideoPillAlpha)),
			TextAlpha: clamp01(float32(a.settings.VideoTextAlpha)),
			Title: tr.Name, Artist: tr.ArtistNames(),
			Lines: lines, Duration: time.Duration(tr.Duration) * time.Millisecond,
			Accent: colorRGBA(accent),
		}, level, out)
		a.post(func() {
			a.videoJob = nil
			if err != nil {
				msg := err.Error()
				if strings.Contains(msg, "pipe") {
					msg = "写不进 ffmpeg，多半是磁盘满了或文件被占用（" + filepath.Dir(out) + "）"
				}
				a.toast = "歌词视频导出失败：" + msg
			} else {
				a.toast = "歌词视频已保存到 " + out
				a.toastAction = "打开文件夹"
				a.toastDo = func() { mygo.Shell.ShowItemInFolder(out) }
			}
			a.redraw()
		})
	}()
}

// exportLyricVideo draws and encodes the video, with the song's audio where
// it can be had: the desktop lyrics' frame goes over a cut of the listener's
// own, its silence theirs.
func (a *app) exportLyricVideo(ctx context.Context, tr *netease.Track, lines []lyrics.Line, job *videoExport, o lv.Options, level, out string) error {
	audio, cleanup := "", func() {}
	// Nothing to hear in a capsule: it goes over a cut of the listener's own.
	if o.Style != "desk" {
		if tr.LocalPath != "" {
			audio = tr.LocalPath
		} else if tr.ID > 0 {
			path, err := downloadAudio(ctx, tr.ID, level, func(p float32) {
				a.post(func() {
					job.status = fmt.Sprintf("下载音频 %d%%", int(p*100))
					job.done = p * 0.2
					a.redraw()
				})
			})
			if err == nil {
				audio, cleanup = path, func() { os.Remove(path) }
			}
		}
	}
	defer cleanup()
	a.post(func() {
		job.status = "导出中…"
		job.done = 0.2
		a.redraw()
	})
	return lv.Write(ctx, o, audio, out, func(p float32) {
		a.post(func() {
			job.done = 0.2 + 0.8*p
			job.status = fmt.Sprintf("导出中 %d%%", int(job.done*100))
			a.redraw()
		})
	})
}

// deskStyleNow is the style the desktop lyrics show in, resolved: 跟随系统 is
// the dark capsule or the light one, as the system is (ui_float.go).
func (a *app) deskStyleNow() string {
	if a.settings.DeskStyle == "auto" {
		if a.pal.dark {
			return "glass"
		}
		return "light"
	}
	return a.settings.DeskStyle
}

// probeFolder writes a few megabytes into dir and takes them away again: a// folder that cannot take that cannot take a video, and saying so beats
// ffmpeg dying of it half way (the user, 2026-12-05).
func probeFolder(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("导出文件夹建不了（%s）", dir)
	}
	f, err := os.CreateTemp(dir, "cloudy-probe-*")
	if err != nil {
		return fmt.Errorf("导出文件夹写不进去（%s）", dir)
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(make([]byte, 8<<20)); err != nil {
		f.Close()
		return fmt.Errorf("磁盘没空间了（%s）", dir)
	}
	return f.Close()
}

// videoFolder is where lyrics videos go: the folder chosen, or the folder the
// songs are downloaded to — the one place the listener already keeps what
// Cloudy saved (the user, 2026-12-06).
func (a *app) videoFolder() string {
	if a.settings.VideoFolder != "" {
		return a.settings.VideoFolder
	}
	if dir := a.downloadFolder(); dir != "" {
		return dir
	}
	dir, err := mygo.App.Path(mygo.PathDownloads)
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	return dir
}

// videoName is what a song's video is called: the name the song takes when it
// is downloaded (download.FileName), so that the two read alike, and the
// desktop lyrics' frame cut out with nothing behind it where it is that one
// (the user, 2026-12-06).
func videoName(tr *netease.Track, style string) string {
	name := download.FileName(*tr, "mp4")
	if style == "desk" {
		return strings.TrimSuffix(name, ".mp4") + ".mov"
	}
	return name
}

// downloadAudio fetches a song's stream at level into a temporary file, for
// the video's sound, reporting how far it has got.
func downloadAudio(ctx context.Context, id int64, level string, progress func(float32)) (string, error) {
	st, err := netease.SongURLContext(ctx, id, level)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, st.URL, nil)
	if err != nil {
		return "", err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("音频下载失败（%d）", res.StatusCode)
	}
	ext := st.Type
	if ext == "" {
		ext = "mp3"
	}
	f, err := os.CreateTemp("", "cloudy-lyric-*."+ext)
	if err != nil {
		return "", err
	}
	defer f.Close()
	total := res.ContentLength
	if total <= 0 {
		total = st.Size
	}
	buf := make([]byte, 256<<10)
	var done int64
	for {
		n, rerr := res.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				os.Remove(f.Name())
				return "", werr
			}
			done += int64(n)
			if progress != nil && total > 0 {
				progress(float32(done) / float32(total))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			os.Remove(f.Name())
			return "", rerr
		}
		if ctx.Err() != nil {
			os.Remove(f.Name())
			return "", ctx.Err()
		}
	}
	return f.Name(), nil
}

// colorRGBA is a ui.Color as the exporter takes it: not premultiplied by
// its alpha, as image's own colors are.
func colorRGBA(c ui.Color) color.NRGBA {
	return color.NRGBA{c.R, c.G, c.B, c.A}
}
