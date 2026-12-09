package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

var white = ui.RGB(255, 255, 255)

// npSettle is how long Now Playing takes to come or go, its spring at rest.
const npSettle = 640 * time.Millisecond

// npTextStart is when the playback controls and lyrics begin to appear.
const npTextStart = 0.45

// npPageBackground fades out what the transparent view still shows through
// before the page is unmounted, and fades it back after it is built again.
func npPageBackground(progress float32) float32 {
	return 1 - easeRange(progress, 0.52, 1)
}

// How Now Playing opens and closes. They end at rest rather than settling as
// a spring does, for what flies to land with nothing left of its speed, and
// closing starts gently, or it would cross the handover in a couple of frames.
var (
	npOpening = ui.Animation{Duration: 580 * time.Millisecond, Ease: ui.CubicBezier(0.32, 0.72, 0, 1)}
	npClosing = ui.Animation{Duration: 500 * time.Millisecond, Ease: ui.CubicBezier(0.42, 0, 0.12, 1)}
)

// npState tracks Now Playing opening and closing, and reports whether it is
// open and whether it has come to rest, open or closed. Call it once a
// build, before the window's content.
func (a *app) npState(c *ui.Context) (open, settled bool) {
	open = a.nowPlaying && a.pl.Current() != nil
	now := c.Now()
	if open != a.npOpen {
		a.npOpen, a.npChangedAt = open, now
		// The window buttons light over its dark backdrop, and as the
		// theme over the pages (Windows).
		if a.win != nil {
			buttons := mygo.ThemeSystem
			if open {
				buttons = mygo.ThemeDark
			}
			a.win.SetWindowButtonsTheme(buttons)
		}
	}
	remaining := npSettle - now.Sub(a.npChangedAt)
	if remaining > 0 {
		// Each build must ask again. Another redraw during the transition
		// can replace the previous timer before the backdrop is released.
		c.After(remaining)
	}
	return open, remaining <= 0
}

// npProgress is shared by the playback view and the page beneath it, so
// their handover stays in sync even if the animation reverses midway.
func (a *app) npProgress(root ui.Element, open bool) float32 {
	to, move := float32(0), npClosing
	if open {
		to, move = 1, npOpening
	}
	if a.motion == motionOff || a.pl.Current() == nil {
		return to
	}
	return clamp01(root.AnimateTo("now-playing", to, move))
}

// nowPlayingLayer holds Now Playing over the whole window, growing out of
// the player bar as it opens and folding back into it as it closes: the
// bar's shape opens up to the window, showing the view through it, the view
// staying put where it is at full size, so that nothing in it stretches.
func (a *app) nowPlayingLayer(c *ui.Context, open, settled bool) {
	w, h := c.Size()
	// The player measures the analysis only while its pane shows, or always
	// where the listener asked for it in the background (settings.AnalysisAlways).
	player.SetAnalyzing(a.settings.AnalysisAlways || open && a.npPane == paneAnalysis)
	if !open || a.npPane != paneAnalysis {
		// Shown again, its sleeve is there already, not coming in.
		a.an.sleeveTrack = 0
	}
	k := a.npK
	dim := 0.4 * k
	if a.settings.GlobalGlass {
		dim *= npPageBackground(k)
	}
	if dim > 0.001 {
		ui.Box(c.Key("now-playing-dim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
			Background(ui.RGB(0, 0, 0)).Opacity(dim)
	}
	layer := ui.Box(c.Key("now-playing-layer")).Absolute()
	if !open && settled || a.pl.Current() == nil {
		// Closed: nothing to paint or click.
		if a.backdropCache.canvas != nil || a.backdropCache.before != nil {
			a.releaseSoon()
		}
		a.backdropCache = backdropCache{}
		layer.Top(0).Left(0).Right(0).Bottom(0).Invisible()
		a.queueAt, a.wallState.track, a.wallState.find = -1, 0, wallFind{}
		a.npK = 0
		return
	}
	if !open {
		// On its way out, the window under it takes the clicks.
		layer.PassThrough()
	}
	from := a.barBox
	if from.W <= 0 {
		from = ui.Rect{Y: h - playerBarHeight, W: w, H: playerBarHeight}
	}
	r := lerpRect(from, ui.Rect{W: w, H: h}, k)
	layer.Left(r.X).Top(r.Y).Width(r.W).Height(r.H)
	if k < 1 {
		layer.Clip()
	}
	layer.Children(func() {
		full := ui.Box(c.Key("now-playing-full")).Absolute().Left(-r.X).Top(-r.Y).Size(w, h)
		if k < 1 {
			full.Effect(nowPlayingReveal{rect: r, radius: from.H / 2 * (1 - k)})
		}
		full.Children(func() {
			a.nowPlayingView(c)
			// Over the view, not in it: they don't fade with it, for what they
			// take over from in the bar has left.
			a.flights(c, a.pl.Current(), k)
		})
	})
}

// Round the composite in one draw. Clipping the subtree itself makes each
// transformed child share a changing clip mask the size of the reveal.
// The composite has the window's fixed size throughout the transition.
type nowPlayingReveal struct {
	rect   ui.Rect
	radius float32
}

func (nowPlayingReveal) EffectMargin() ui.Point { return ui.Point{} }

func (r nowPlayingReveal) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	src := ui.Rect{X: inset.X, Y: inset.Y, W: box.W * scale, H: box.H * scale}
	p.Clip(r.rect, r.radius, func() { p.ImageRegion(content, src, box, ui.ImageOptions{}) })
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView(c *ui.Context) {
	pl := a.pl
	tr := pl.Current()
	w, h := c.Size()
	art := a.art.get(netease.Sized(tr.Album.PicURL, 600), true)
	shown := a.npArt
	tint := ui.RGB(120, 120, 130)
	if shown != nil && !shown.failed {
		tint = shown.tint
	}
	accent := tint.Mix(white, 0.45)
	a.glowColor = tint.Mix(white, 0.75)
	a.npScrub.lamp = a.settings.NpLight

	root := ui.Box(c.Key("now-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.Hex("#0b0b0d")).TextColor(white)
	artOpacity := float32(1)
	if a.settings.GlobalGlass && c.Vibrancy() {
		root.Background(ui.Transparent)
		artOpacity = 0.53
	}
	// The pointer is over the view whenever it is in the window.
	pointerIn := root.Hovered()
	a.npPointer = pointerIn
	calm := a.npCalmness(c, root, pointerIn)
	// The tabs and the buttons over the view show with the pointer in it,
	// unless it has been still a while.
	// A menu open from it (律动效果, the song's menu) takes the pointer out
	// of the view, over it: the controls stay while it is open, the one
	// it came from among them.
	controls := (pointerIn || a.menu.open) && !a.more.npCalm.calm
	k := a.npK
	if k < 1 {
		// The view comes in through the bar's glass, and what is on it later,
		// once there is room for it.
		root.Opacity(easeRange(k, 0, 0.3))
	}
	if !commentable(tr) {
		a.npComments = false
	}
	a.npDrawer = root.AnimateTo("comments", b2f(a.npCommentsOut()), npDrawerMove)
	root.Children(func() {
		a.backdrop(c, shown, tint, artOpacity)

		// Over the backdrop, which is positioned too: positioned elements
		// paint over those in the flow.
		body := ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() { a.nowPlayingBody(c, tr, art, accent, w, h, controls, calm) })
		if k < 1 {
			body.Opacity(easeRange(k, npTextStart, 0.95))
		}
		a.commentDrawer(c, tr, w)
		a.npCalmCover(c)
	})
}

func (a *app) nowPlayingBody(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool, calm float32) {
	pl := a.pl
	a.commentsFor(tr)
	a.npSpot = flightSpot{radius: 14, track: white.Alpha(0.18), fill: white.Alpha(0.9), smoke: accent.Mix(white, 0.35)}
	// An episode has what it is about and its captions in place of lyrics;
	// a song, lyrics in place of those.
	switch program := tr.ProgramID != 0; {
	case program && (a.npPane == paneWall || a.npPane == paneWiki || a.npPane == paneAnalysis):
		a.npPane = paneQueue
	case program && (a.npPane == paneLyrics || a.npPane == paneStage):
		a.npPane = paneProgram
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case program && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions):
		a.npPane = a.lyricsPaneChosen()
	case a.npPane == paneWiki && !wikiShown(tr):
		a.npPane = a.lyricsPaneChosen()
	case a.npPane == paneComments:
		// The comments are a drawer now, not a pane.
		a.npPane, a.npComments = paneLyrics, true
	}
	if a.npPane != paneQueue {
		a.queueAt = -1
	}
	if a.npPane != paneWall {
		a.wallState.track, a.wallState.find = 0, wallFind{}
	}
	{
		// The top strip drags the window; the chevron closes the view,
		// showing only while the pointer is in the window, as the pane tabs do.
		// In full screen there is no window to drag.
		strip := ui.Row(c).Height(topBar(c)).Justify(ui.Center).AlignItems(ui.Center)
		if !a.npFull {
			strip.DragWindow()
		}
		strip.Children(func() {
			reveal(ui.Box(c.Key("close-reveal")), pointerIn).Children(func() {
				if iconButton(c.Key("close"), iconDown, 22, white.Alpha(0.7), "关闭").Clicked() {
					a.nowPlaying = false
				}
			})
		})
		a.fullScreenButton(c, pointerIn)
		if a.npPane == paneStage {
			// The stage takes the whole view: the lyrics are the show, the
			// controls a slim bar at the foot.
			// Calm, all but the lyrics and the progress fade away, as on
			// the lyrics.
			tabs := npTabsRow(c, w)
			npFade(reveal(tabs, pointerIn), npCalmFade(calm)).Children(func() {
				a.paneTabs(c, tabs)
				a.stageStyleButton(c)
			})
			a.stage(c, tr, accent)
			a.stageBar(c, tr, art, accent, calm)
			return
		}
		if a.npPane == paneAnalysis {
			// The analysis takes the whole view too.
			tabs := npTabsRow(c, w)
			npFade(reveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(c, tabs) })
			a.analysisPane(c, tr, art, accent, w, h, pointerIn, calm)
			return
		}
		if a.npPane == paneWall {
			// The wall takes the whole view too, under the song playing.
			a.wallPane(c, tr, art, accent, w, h, pointerIn)
			return
		}

		// The cover's column is laid out for two moments, awake and calm,
		// and goes between the two as Now Playing calms, everything in it
		// moving on one curve: its width holds what both need, for the
		// lyrics beside it not to wrap anew as it goes. Awake, the cover is
		// as large as the room the tabs over it and what goes under it
		// leave; calm, what folds up and the tabs are gone, and it grows
		// into their room. Too short for a cover over the title (under
		// npCardCover), it goes beside it, small, as the mini window's card
		// has it, and from there grows over it as the view calms.
		cs := &a.more.npCalm
		infoH, under := cs.infoH, cs.under
		if infoH <= 0 {
			infoH = 52
		}
		if under <= 0 {
			under = npRestGuess - 80
		}
		bar := topBar(c)
		big := func(room, under float32) float32 {
			return min(npSideMax(w), room-npTitleGap-infoH-under)
		}
		coverA := big(h-bar-npRowFoot-2*(npTabsHeight+npTabsGap), under)
		coverC := coverA
		if a.settings.NpCalm {
			coverC = max(coverA, big(h-bar-npCalmFoot, under-cs.foldedTotal()))
		}
		// With some slack, for a window resized about the threshold not to
		// go between the two at every step.
		card := func(cover float32, was bool) bool {
			if was {
				return cover < npCardCover+npCardSlack
			}
			return cover < npCardCover
		}
		cardA, cardC := card(coverA, cs.cardA), card(coverC, cs.cardC)
		cs.cardA, cs.cardC = cardA, cardC
		cardS := max(72, min(112, (h-bar)*0.2))
		side := float32(npSideLeast)
		if !cardA {
			side = max(side, coverA)
		}
		if !cardC {
			side = max(side, coverC)
		}
		lay := npCalmLay(calm)
		// What is in the column is as wide as the cover as it is now, for the
		// progress and the controls to line up with it; the room the column
		// keeps past it, for the calm cover, stays empty.
		inner := float32(npSideLeast)
		switch {
		case cardA && !cardC:
			inner = max(inner, lerp(cardS, coverC, lay))
		case !cardA:
			inner = max(inner, lerp(coverA, coverC, lay))
		}
		// Narrow, the heart, comments and menu go under the artist: beside
		// the title they left it a few letters.
		// By the column awake, which calming does not change.
		stacked := cardA || max(npSideLeast, coverA) < npStackWidth
		// Calming, the controls first fade (npCalmFade), then the column
		// closes up and the cover grows, on one curve (npCalmLay).
		// Calm, the room under the column for the lyrics' tools is gone.
		foot := lerp(npRowFoot, npCalmFoot, lay)
		padX := npSideX(w)
		// The comments, out, take their room from the pane's right, where
		// the window has it to spare — when they are out, rather than as
		// they come out: narrowed a little each frame, the pane laid every
		// line of the lyrics out again, and blurred it again, all through
		// the half second the drawer took (the user, 2026-12-06: the page
		// stuttered as the comments opened).
		padR := padX
		if a.npCommentsOut() {
			padR += npDrawerRoom(w)
		}
		a.more.npPaneW = w - padX - padR - side - npGapX(w)
		tabs := npTabsRow(c, w)
		npFade(reveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(c, tabs) })
		row := ui.Row(c.Key("np-row")).Grow(1).Padding(0, padR, foot, padX).Gap(npGapX(w)).AlignItems(ui.Stretch)
		row.Children(func() {
			var coverTop float32
			var volume ui.Element
			col := ui.Column(c.Key("np-side")).Width(inner).Justify(ui.Center).Gap(0)
			col.Children(func() {
				coverTop = ui.Box(c.Key("cover-top")).Height(0).LayoutBounds().Y
				// A card going over to a cover over the title: how far.
				k := float32(0)
				if cardA && !cardC {
					k = lay
				}
				titleSize := float32(22)
				if cardA {
					titleSize = lerp(19, 22, k)
				}
				var infoEl ui.Element
				info := func() {
					if r := pl.Radio(); r != "" {
						a.radioChip(c, r)
					}
					_, title := a.marqueeLine(c, "np-title", tr.Name, titleSize, 700, -0.3)
					a.npSpot.title = title.LayoutBounds()
					// Match fly-title's grayscale glyph coverage so landing on Windows
					// does not snap from grayscale AA to ClearType RGB subpixel fringes
					// after the opening motion finishes.
					title.Translate(-1e-4, 0)
					if a.npTitleFlying() {
						title.Opacity(0)
					}
					if !tr.Explicit() {
						a.artistLinks(c, tr, white.Alpha(0.6), white, true).FontSize(15).SingleLine()
						return
					}
					// Its E before the singers (#87), not by the title, which flies.
					ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
						explicitBadge(c, white.Alpha(0.6), ui.RGB(28, 28, 32), 14)
						a.artistLinks(c, tr, white.Alpha(0.6), white, true).FontSize(15).SingleLine().Shrink(1).MinWidth(0)
					})
				}
				actions := func(size float32) {
					a.likeCountButton(c.Key("like"), tr, size, white.Alpha(0.7))
					a.commentCountButton(c.Key("comment-count"), tr, size, white.Alpha(0.7))
					if a.inTogether() {
						// In a room, the two: what opens it (the song menu's row
						// does too).
						a.togetherAvatars(c.Key("together"), size, white, ui.RGB(40, 36, 46))
					}
					a.dislikeButton(c, tr, size, white.Alpha(0.7))
				}
				switch {
				case cardA:
					// The card, and on the way to a cover over the title: the
					// cover and what plays placed by hand, each between where
					// the card has it and where the cover over the title would.
					cover := lerp(cardS, coverC, k)
					if cardC {
						cover = cardS
					}
					cardH := max(cardS, infoH)
					// Room for what plays under the cover is made by the time it
					// fades in there, halfway.
					blockH := max(cardH, cover+(npTitleGap+infoH)*clamp01(k*2))
					ui.Box(c.Key("np-card")).Width(inner).Height(blockH).Children(func() {
						ui.Box(c.Key("np-card-cover")).Absolute().Left(0).Top(lerp((cardH-cardS)/2, 0, k)).Children(func() {
							a.npCover(c, tr, art, cover)
						})
						// What plays cannot slide across the cover growing under
						// it: it fades out beside the cover, and in under it.
						infoEl = ui.Column(c.Key("np-info")).Absolute().Gap(4)
						if k < 0.5 {
							infoEl.Left(cover + 16).Top((max(cover, infoH) - infoH) / 2).Width(max(40, inner-cover-16)).Opacity(1 - k*2)
						} else {
							infoEl.Left(0).Top(cover + npTitleGap).Width(inner).Opacity(k*2 - 1)
						}
						infoEl.Children(info)
					})
				default:
					a.npCover(c, tr, art, lerp(coverA, coverC, lay))
					if stacked {
						infoEl = ui.Column(c.Key("np-info")).Margin(npTitleGap, 0, 0, 0).Gap(4).Children(info)
					}
				}
				if stacked {
					gap := float32(6)
					if cardA {
						gap = lerp(14, 6, k)
					}
					// The heart and the comments at the left, the menu at the
					// right, as under a song in a list. Calm, they fold up.
					a.npFold(c, "np-actions", calm, func() {
						ui.Row(c.Key("np-actions")).Padding(gap, 0, 10, 0).Margin(0, -6, 0, -6).Gap(14).AlignItems(ui.Center).Children(func() {
							actions(20)
							ui.Spacer(c)
							a.songMenu(c.Key("more"), tr, 20, white.Alpha(0.7))
						})
					})
					// Folded, what plays keeps some room under it.
					ui.Box(c).Height(10 * lay)
				} else {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(npTitleGap+8, 0, 18, 0).Children(func() {
						infoEl = ui.Column(c.Key("np-info")).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(info)
						npFade(ui.Row(c.Key("np-actions")).Gap(8).AlignItems(ui.Center), npCalmFade(calm)).Children(func() {
							actions(22)
							a.songMenu(c.Key("more"), tr, 22, white.Alpha(0.7)).Margin(0, -8, 0, 0)
						})
					})
				}
				scrub := a.scrubber(c.Key("np-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
				a.npSpot.scrub = scrub.LayoutBounds()
				a.flown(scrub)
				// As tall with the quality's badge as without it: the badge goes
				// while the next song loads, and the column would move with it.
				a.npFold(c, "np-times", calm, func() {
					ui.Row(c).Height(16).AlignItems(ui.Center).Children(func() {
						ui.Text(c, clock(pl.Position())).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
						ui.Spacer(c)
						if tr.ProgramID != 0 {
							// An episode's speed, where a song shows its quality.
							a.speedButton(c)
						} else {
							a.qualityBadge(c)
						}
						ui.Spacer(c)
						status := "-" + clock(pl.Duration()-pl.Position())
						if pl.Loading() {
							status = "正在缓冲…"
						}
						ui.Text(c, status).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
					})
				})
				// Calm, the controls fold up, play too: what plays is all
				// there is to see.
				a.npFold(c, "np-transport", calm, func() {
					ui.Box(c).Padding(14, 0, 18, 0).Children(func() {
						a.playFlies = a.flown
						a.transport(c, white, white.Alpha(0.45), accent, 28)
						a.playFlies = nil
						a.npSpot.play = a.playSpot
					})
				})
				a.npFold(c, "np-volume", calm, func() {
					volume = ui.Row(c.Key("np-volume-row")).Justify(ui.Center).Children(func() {
						a.npVolume(c, 28, white.Alpha(0.7), white.Alpha(0.18), white.Alpha(0.5))
					})
				})
				// How tall what is under the cover came out, for the cover's
				// size in the next frame.
				// How tall what plays and what goes under it came out awake,
				// for the cover's sizes in the next frame.
				end := ui.Box(c.Key("np-end")).Height(0).LayoutBounds().Y
				if ib, cv := infoEl.LayoutBounds(), a.npSpot.cover; calm == 0 && ib.H > 0 && cv.H > 0 && end > 0 {
					got := end - max(ib.Y+ib.H, cv.Y+cv.H)
					if math.Abs(float64(ib.H-cs.infoH)) > 0.5 || math.Abs(float64(got-cs.under)) > 0.5 {
						cs.infoH, cs.under = ib.H, got
						c.AnimationFrame()
					}
				}
			})
			// The rest of the column's room, for the lyrics to stay put.
			ui.Box(c.Key("np-side-room")).Width(side-inner).Margin(0, -npGapX(w), 0, 0)
			tools := lyricToolsNone

			pane := ui.Column(c.Key("pane")).Grow(1).Basis(0).MinWidth(0)
			pane.Children(func() {
				// The pane starts level with the cover beside it, but below the
				// tabs, which start level with the pane's top: they come and go
				// with the pointer, so they sit out of the flow, never over it.
				b := pane.LayoutBounds()
				// It stays put as the view calms: the lyrics would slide.
				if b.H > 0 && coverTop > 0 && calm == 0 {
					if top := max(coverTop-b.Y, npTabsHeight+8); top != a.npPaneTop {
						a.npPaneTop = top
						c.AnimationFrame()
					}
				} else {
					c.AnimationFrame() // not laid out yet: the next frame places it
				}
				// Eased: going over to the card or back moves the cover's top,
				// which the lyrics would follow in one jump.
				ui.Box(c).Height(pane.AnimateTo("pane-top", a.npPaneTop, ui.Animation{Duration: 300 * time.Millisecond, Ease: motionEase}))
				switch a.npPane {
				case paneLyrics:
					tools = a.lyricsPane(c, tr, h)
				case paneComments:
					a.commentsPane(c, a.commentsFor(tr))
				case paneWiki:
					a.wikiPane(c, tr)
				case paneProgram:
					a.programPane(c, tr)
				case paneCaptions:
					a.captionsPane(c, tr, h)
				default:
					a.queuePane(c)
				}
			})
			// The lyrics' tools go under the volume, in the room the column
			// leaves at its foot: out of its flow, which moves nothing in it.
			if tools != lyricToolsNone && calm < 0.5 {
				r, s, v := row.LayoutBounds(), col.LayoutBounds(), volume.LayoutBounds()
				if v.H == 0 {
					c.AnimationFrame() // not laid out yet: the next frame places them
					return
				}
				a.lyricTools(c, tr.ID, ui.Rect{X: s.X - r.X, Y: v.Y + v.H - r.Y + 12, W: s.W}, tools)
			}
		})
	}
}

// Now Playing grows with its window rather than keeping to a column in the
// middle of it: in a wide window the room beside the cover's column, the
// gap after it, the cover and the lyrics' type all grow, so that the
// lyrics, still set from the left, take the width rather than leaving its
// right empty. Past npMaxWidth the two keep together in the middle.

// npMaxWidth is how wide the cover's column and the pane beside it go, at
// most.
const npMaxWidth = 1680

// npSideX is how far in from the sides of a view w wide the cover's column
// and the pane are: a share of the width, at least 72.
func npSideX(w float32) float32 {
	return max(72, w*0.075, (w-npMaxWidth)/2)
}

// npGapX is the room between the cover's column and the pane.
func npGapX(w float32) float32 {
	return max(64, min(136, w*0.055))
}

// npSideMax is how large the cover goes in a view w wide, room allowing.
func npSideMax(w float32) float32 {
	return min(w*0.34, 540)
}

// npLyricGrow is how much larger than at its usual size the lyrics are set
// in a pane paneW wide: none up to 640, at most a quarter more.
func npLyricGrow(paneW float32) float32 {
	return max(1, min(1.25, 1+(paneW-640)/1600))
}

// npLyricEdge is how far from the lyrics pane's top and foot their lines
// fade out.
const npLyricEdge = 72

// lyricRoom is how wide the lines write, the pane's width less the padding it
// holds on the right: the air after the last letter, and, with the lyrics
// turned, the room the arc keeps for its rightmost point. The lines used to be
// measured by their own bounds instead, which a line already set wider than the
// pane kept at that width frame after frame (the user, 2026-12-06).
func lyricRoom(view ui.Rect, st linesStyle) float32 {
	return max(80, view.W-8-st.arcInset*st.tilt)
}

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 28

const (
	npTabsGap = 16 // between the tabs and the cover under them, at least
	npRowFoot = 44 // under the cover's column, for the lyrics' tools
	// npCalmFoot is kept under the column calm: with none, a wide window
	// at its least height grew the cover until the progress touched its
	// foot, half out of sight (the user, 1.3.3-test.1).
	npCalmFoot   = 28
	npRestGuess  = 270 // what goes under the cover, before it is laid out
	npCoverLeast = 96  // the cover's least size, in the shortest window
	npSideLeast  = 280 // how narrow the cover's column goes
	// npStackWidth is the column's width under which the heart, comments
	// and menu go under the title rather than beside it.
	npStackWidth = 380
	// npCardCover is how large the cover must come out over the title;
	// smaller, it goes beside it (the card).
	npCardCover = 150
	npCardSlack = 16 // how much larger it must be to leave the card
	npTitleGap  = 28 // between the cover and the title under it
)

// npTabsRow is the row of Now Playing's tabs, in the same place for every
// pane, so that they stay put going from one to another: at the top, level
// with the cover's left. They start from the left, so that only the last,
// the comments, moves as its count changes.
func npTabsRow(c *ui.Context, w float32) ui.Element {
	return ui.Row(c.Key("tabs")).Absolute().Top(topBar(c)).Left(npSideX(w)).Height(npTabsHeight).Gap(6).AlignItems(ui.Center)
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown bool) ui.Element {
	pose := ui.Pose{Fade: 1}
	if shown {
		pose = ui.Pose{}
	}
	return e.AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond})
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows an
// episode's in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneProgram
	paneCaptions
	paneWall
	paneWiki
	paneAnalysis
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order, for what plays: ⌘1
// chooses the first, ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	if tr := a.pl.Current(); tr != nil && tr.ProgramID != 0 {
		tabs := []npTab{{paneProgram, "简介"}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, "字幕"})
		}
		return append(tabs, npTab{paneQueue, "待播清单"})
	}
	// The comments have no tab: they come out from the right, in their
	// drawer, from the comments button (ui_comment_drawer.go).
	tabs := []npTab{{paneLyrics, "歌词"}, {paneStage, "律动"}, {paneAnalysis, "分析"}, {paneQueue, "待播清单"}, {paneWall, "选歌"}}
	if wikiShown(a.pl.Current()) {
		tabs = append(tabs, npTab{paneWiki, "百科"})
	}
	return tabs
}

// paneTabs fills row with the tabs of Now Playing, a pill sliding under them
// to the one chosen, which it finds laid out in the frame before.
func (a *app) paneTabs(c *ui.Context, row ui.Element) {
	move := ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.12}}
	x, w, h := row.AnimateTo("pill-x", a.npPill.X, move), row.AnimateTo("pill-w", a.npPill.W, move), a.npPill.H
	// Drawn on the row, under the tabs: over them, it would bend their words.
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if w <= 0 {
			return
		}
		pill := ui.Rect{X: r.X + x, Y: r.Y + (r.H-h)/2, W: w, H: h}
		p.Fill(pill, white.Alpha(0.14), h/2)
	})
	for _, t := range a.npTabs() {
		label := t.label
		if t.pane == paneComments {
			label = a.commentsTab()
		}
		tab := a.paneTab(c, t.pane, label)
		if t.pane == a.npPane {
			b, r := tab.LayoutBounds(), row.LayoutBounds()
			if at := (ui.Rect{X: b.X - r.X, W: b.W, H: b.H}); at != a.npPill && b.W > 0 {
				a.npPill = at
				c.AnimationFrame()
			}
		}
	}
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(c *ui.Context, name string) {
	icon, exit := iconRadio, "退出私人 FM"
	switch {
	case name == heartRadio:
		icon, exit = iconHeartFill, "退出心动模式"
	case isRoam(name):
		exit = "退出风格漫游"
	}
	chip := ui.ButtonBase(c.Key("radio-chip")).Gap(5).Padding(3, 6, 3, 8).Margin(0, 0, 4, -8).Radius(999).
		AlignItems(ui.Center).AlignSelf(ui.Start).FocusRing(false).Label(exit).Tooltip(exit)
	bg, fg, cross := ui.Transparent, white.Alpha(0.6), float32(0.5)
	if chip.Hovered() {
		bg, fg, cross = white.Alpha(0.12), white.Alpha(0.85), 1
	}
	chip.Background(chip.AnimateColor("bg", bg, motionHover)).TextColor(fg)
	chip.Children(func() {
		ui.Icon(c, icon).Size(12, 12)
		ui.Text(c, radioLabel(name)).FontSize(11.5).FontWeight(700).LetterSpacing(0.3)
		ui.Icon(c, iconX).Size(11, 11).Opacity(cross)
	})
	if chip.Clicked() {
		a.exitRadio()
	}
}

// qualityTier is the quality a stream plays at, as the badge under the
// progress names it, and the badge's color: "" for one under lossless, or a
// lossless one not yet decoded far enough to tell. NetEase serves a better
// file than its level says: asked for Hi-Res, it answered "lossless" for
// every song of a listener's cache, a third of them 24-bit or 96 kHz, where
// its own lossless goes to 48 kHz/16-bit at most; and a FLAC of the
// listener's own is "lossless" by its name. So the file decides too: past
// 48 kHz or 16 bits, Hi-Res. 超清母带 only NetEase can say (1.4.1-test.11).
func qualityTier(st *netease.Stream, rate, bits int) (string, ui.Color) {
	if st == nil {
		return "", ui.Color{}
	}
	switch {
	case st.Level == "jymaster":
		return "超清母带", ui.Hex("#d8b4ff")
	case st.Level == "dolby":
		return "杜比全景声", ui.Hex("#8fd0ff")
	case st.Level == "vivid":
		return "臻音全景声", ui.Hex("#a5e5ff")
	case st.Level == "jyeffect":
		return "高清臻音", ui.Hex("#ffd27a")
	case st.Level == "hires" || bits == 1:
		return "Hi-Res", ui.Hex("#ffb86b")
	case !netease.Lossless(st.Level) || rate <= 0:
		return "", ui.Color{}
	case bits >= 24 || rate > 48000:
		return "Hi-Res", ui.Hex("#ffb86b")
	}
	return "无损", ui.Hex("#f5d58a")
}

// qualityBadge marks a lossless stream, Hi-Res or 超清母带, as it plays. It
// is as tall as the row of times it sits in: taller, its top was cut off
// as the row folded open again after Now Playing calmed (1.4.1-test.10).
func (a *app) qualityBadge(c *ui.Context) {
	rate, bits := a.pl.SourceFormat()
	label, ink := qualityTier(a.pl.Stream(), rate, bits)
	if label == "Hi-Res" && !a.servedHiRes() {
		// The file is 24-bit or 96 kHz though the song is not served at
		// Hi-Res at all: the menu offers no such level, so naming the file
		// that here read as a level the song did not have (the user,
		// 2026-12-06).
		label, ink = "无损", ui.Hex("#f5d58a")
	}
	if label == "" {
		return
	}
	ui.Box(c.Key("quality-badge")).Height(16).Padding(0, 6).Radius(4).Center().Border(1, ink.Alpha(0.55)).
		Label("音质：" + label).Children(func() {
		ui.Text(c, label).FontSize(9.5).FontWeight(800).LetterSpacing(0.6).TextColor(ink).SingleLine()
	})
}

// servedHiRes says whether the song playing is served at Hi-Res, or whether
// NetEase has not said what it is served at yet: then the file's own answer
// stands.
func (a *app) servedHiRes() bool {
	tr := a.pl.Current()
	if tr == nil {
		return true
	}
	id := tr.ID
	if tr.LocalPath != "" || tr.ProgramID > 0 || id <= 0 {
		return true
	}
	levels, asked := a.qualities[id]
	if levels == nil {
		return !asked
	}
	_, ok := levels["hires"]
	return ok
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, calm float32) {
	a.tickTimes(c)
	pl := a.pl
	ui.Column(c).Padding(0, 48, 28, 48).Gap(10).Children(func() {
		a.scrubber(c.Key("stage-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		// Calm, what plays and the controls fade, the progress stays.
		npFade(ui.Row(c.Key("stage-controls")), npCalmFade(calm)).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
				if bmp := bitmap(art); bmp != nil {
					cov := ui.Box(c.Key(tr.ID)).Size(44, 44).Label("律动封面")
					a.coverContext(cov, tr)
					in := artIn(cov, bmp)
					cov.Children(func() { artImage(c, bmp, 8, in) })
				}
				ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, tr.Name).FontSize(14).FontWeight(700).SingleLine()
					a.artistLinks(c, tr, white.Alpha(0.55), white).FontSize(12).SingleLine()
				})
				a.likeCountButton(c.Key("like"), tr, 17, white.Alpha(0.6))
				a.commentCountButton(c.Key("comment-count"), tr, 17, white.Alpha(0.6))
				a.dislikeButton(c, tr, 17, white.Alpha(0.6))
				a.songMenu(c.Key("more"), tr, 17, white.Alpha(0.6)).Margin(0, 0, 0, -10)
			})
			a.transport(c, white, white.Alpha(0.45), white, 22)
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).Children(func() {
				ui.Text(c, clock(pl.Position())+" / "+clock(pl.Duration())).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			})
		})
	})
}

func (a *app) paneTab(c *ui.Context, i int, label string) ui.Element {
	b := ui.ButtonBase(c.Key(i)).Padding(6, 14).Radius(999).FocusRing(false).Label(label)
	bg, fg := ui.Transparent, white.Alpha(0.55)
	if a.npPane == i {
		fg = white
	} else if b.Hovered() {
		bg = white.Alpha(0.06)
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	b.Children(func() {
		if i != paneComments {
			ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg)
			return
		}
		// The count rolls as it changes, from one song's to the next.
		n, text := a.commentCount(), ""
		if n > 0 {
			text = " " + count(n)
		}
		ui.Text(c, "评论").FontSize(13).FontWeight(600).TextColor(fg)
		rollCount(c, &a.tabCount, n, text, fg)
	})
	if b.Clicked() {
		a.choosePane(i)
	}
	return b
}

// lyricsPane shows the lyrics of tr, and reports which of their tools to
// show with them.
func (a *app) lyricsPane(c *ui.Context, tr *netease.Track, h float32) lyricToolSet {
	pl := a.pl
	lines, loaded := a.shownLyrics()
	if len(lines) == 0 {
		col := ui.Column(c).Grow(1)
		if loaded {
			col.Center()
		}
		dim, _ := a.quietShown(c, col, tr, lines, loaded)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(c, npShimmer(c))
				return
			}
			ui.Text(c, "纯音乐，请欣赏").FontSize(24).FontWeight(700).TextColor(white.Alpha(0.4))
		})
		a.quietCard(c, dim, h*0.18)
		// Nothing to size or time: the settings are at the top right.
		return lyricToolsNone
	}
	if lyrics.IsPlain(lines) {
		a.plainLyrics(c, "plain-lyrics", lines, 24*a.lyricScale(), false)
		return lyricToolsPlain
	}
	shift := a.lyricShift(tr.ID)
	pos := pl.Position() + shift
	cur := lyrics.Index(lines, pos)
	// Redraw as the next line begins.
	if pl.Playing() && cur+1 < len(lines) {
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		a.lyricScroll, a.lyricGlide = ui.ScrollState{}, lyricGlide{}
	}
	beforeY := a.lyricScroll.Y
	lag := a.lyricGlide.step(c, &a.lyricScroll)

	// The first line keeps clear of the top edge: laid out at the very top of
	// the pane, the one sung there faded to a third of itself as the song
	// began, where the list could not scroll it down any further (the user,
	// 2026-12-06).
	scroll := ui.Scroll(c.Key("lyrics")).Grow(1).TrackScroll(&a.lyricScroll).Padding(npLyricEdge, 8, h*0.5, 0)
	a.lyricFace(scroll)
	// The lines dissolve at the pane's edges rather than being cut there:
	// a blurred line cut in half showed as a hard seam. The perspective
	// lyrics fade the pane as a whole, through an image of it; the flat
	// ones fade each line by where it is (linesStyle.edges), which costs
	// nothing: redrawing the image each frame made resizing the window
	// stutter.
	if a.settings.LyricPerspective {
		scroll.Effect(scrollEdgeFade{depth: 72, top: easeRange(a.lyricScroll.Y, 0, 16), bottom: 1})
	}
	st := linesStyle{size: 30 * a.lyricScale() * npLyricGrow(a.more.npPaneW), weight: 800, lineHeight: 1.25, shift: shift,
		edges: !a.settings.LyricPerspective, scrolled: a.lyricScroll.Y - beforeY}
	if a.settings.LyricPerspective {
		st.tilt = 2 * clamp01(float32(a.settings.LyricTilt))
		if a.motion != motionOff {
			st.bounce = clamp01(float32(a.settings.LyricBounce))
		}
	}
	if box := scroll.LayoutBounds(); st.tilt > 0 && box.H > 0 {
		// The sung line passes through the rightmost point of the arc.
		st.focusY = max(1, min(box.H, h*0.53-box.Y))
		st.arcY = box.Y + st.focusY + lag + a.lyricScroll.Y - beforeY
		st.arcInset, st.arcRadius = min(125, box.W*0.17), box.H*0.82
		scroll.Padding(st.focusY, 8+st.arcInset*st.tilt, max(h*0.5, box.H-st.focusY), 0).
			TransformOrigin(0, st.focusY/box.H).RotateY(-19 * st.tilt).Perspective(max(700, box.W*2.7))
	}
	// The perspective lyrics blur as they always did; the regular view
	// as the listener chose. Never to save power.
	st.blurLevel = clamp01(float32(a.settings.LyricBlurLevel))
	st.blur = (st.focusY > 0 || a.settings.LyricBlur) && !a.settings.PowerSaver && st.blurLevel > 0
	// Scrolling the lyrics by hand, the listener is reading them, and reads
	// them better sharp: the blur lifts while they hold the list where they
	// scrolled it and comes again once it follows the song. The song's own
	// scrolling keeps it: lifting it there blinked the blurred lines sharp
	// and back at every line (the user, 2026-12-06). The setting itself is
	// left as it is.
	st.sharp = a.lyricGlide.holding(c, scroll)
	dim, quiet := a.quietShown(c, scroll, tr, lines, loaded)
	if dim > 0.98 {
		// Under the hot comment, gone, not drawn faint.
		scroll.Invisible()
	}
	defer a.quietCard(c, dim, h*0.18)
	st.quiet = quiet
	if a.npCommentsOut() {
		// The comments out, the lyrics are what they are written over: set
		// back, the line sung still lit, and still filling as it is sung.
		st.muted = 1
	}
	a.timedLines(c, scroll, lines, pos, cur, lag, st, nil)
	return lyricToolsAll
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	focusY     float32 // active line's anchor in the pane, or 0 in the regular view
	blur       bool    // the lines other than the one sung are blurred
	blurLevel  float32 // how much, 0 to 1, 0.5 as designed
	sharp      bool    // the listener is scrolling them: nothing blurred while they read
	edges      bool    // lines fade as they near the pane's top and foot
	// scrolled is how far the offset moved since the lines were laid out
	// last, which their bounds are of: the frame the glide jumps to the
	// next line, they show that much higher than they were laid out.
	scrolled  float32
	arcY      float32 // arc center in the previous layout's coordinates
	arcInset  float32 // horizontal room reserved for the arc's rightmost point
	arcRadius float32
	tilt      float32 // 1 preserves the original arc, 0 uses the flat layout
	bounce    float32 // the strength of the automatic scroll's overshoot
	quiet     bool
	muted     float32       // how far under the comments out the lyrics are, 0 to 1
	shift     time.Duration // how early they run, as a line clicked seeks
}

// lineEdge is how much of a line shows by the lyrics pane's top and foot,
// view: b is where it was laid out last, scrolled how far the offset has
// moved since, and lag how far the glide holds it back. The frame the glide
// jumps to the next line, the offset moves a line on and lag holds the lines
// back as far: they show where they were. Faded by where they were laid out,
// held back by lag alone, they faded as a line lower, and the line gone out
// at the top showed for that frame, a flash at the lyrics' top (#202).
func lineEdge(b, view ui.Rect, scrolled, lag float32) float32 {
	mid := b.Y + b.H/2 - scrolled - lag - view.Y
	return min(easeRange(mid, 0, npLyricEdge), easeRange(view.H-mid, 0, npLyricEdge))
}

// timedLines fills scroll with lines that follow the track playing at
// pos: the line at cur lit, and brought to a third of the way down once
// it changes, but none with cur -1 before the first; a click on one seeks
// to it. The lines are held back by lag, how far the glide to the line
// lit has still to go (lyricGlide). foot, if set, follows the lines.
func (a *app) timedLines(c *ui.Context, scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, lag float32, st linesStyle, foot func()) {
	pl := a.pl
	var active ui.Element
	view := scroll.LayoutBounds()
	rects := make([]ui.Rect, len(lines))
	scroll.Children(func() {
		ui.Column(c).Gap(2).Translate(0, -lag).Children(func() {
			// A song that starts more than an interlude in shows the dots
			// before its first line too, as it does between lines (the user,
			// 2026-12-06) — but only where nothing shows in that opening: with
			// the credits left in, the opening is theirs, and the dots standing
			// over the names read as a song that has not begun (the user,
			// 2026-12-08).
			if k, through, ok := interludeK(lines, -1, pos); ok && k > 0 && a.introDots() {
				a.interludeRow(c, k, through, st, false)
			}
			for i, l := range lines {
				l = a.npLine(l)
				on := i == cur
				line := ui.ButtonBase(c.Key(i)).Column().AlignItems(ui.Start).Padding(5, 12).Radius(14).Gap(4).FocusRing(false).Label(l.Text)
				// Under the comments out the lyrics are scenery: the pointer
				// resting on one still marks it with the card round it, but
				// lifts neither it nor its sharpness (the user's bug report,
				// 2026-12-05; the card back, 2026-12-06).
				hovering := line.Hovered()
				hovered := hovering && st.muted == 0
				alpha := float32(0.28)
				if on {
					alpha = 1
				} else if hovered {
					alpha = 0.55
				}
				blur := float32(0)
				if st.blur && cur >= 0 && !on && !hovered && !line.FocusVisible() {
					distance := abs32(float32(i - cur))
					alpha *= 1 - 0.5*clamp01((distance-1)/4)
					k := 2 * st.blurLevel
					blur = min(4*k, 0.9*distance*k)
				}
				if st.quiet {
					// Nearly gone under a hot comment.
					alpha *= quietFaded
				}
				if st.muted > 0 {
					// Under the comments out the lyrics are what they are
					// written over: set back, the one sung still the one
					// (the user, 2026-12-05: not all of them alike, so that
					// the song can be followed still).
					m := clamp01(st.muted)
					rest := float32(0.3)
					if on {
						rest = 0.95
					}
					alpha = alpha*(1-m) + rest*m
				}
				// Where the line lies this frame, for the edges' fade and the
				// list's slide: asked once, as each costs a layout.
				b := line.LayoutBounds()
				if st.edges && view.H > 0 && b.H > 0 {
					if edge := lineEdge(b, view, st.scrolled, lag); edge < 1 {
						line.Opacity(edge)
					}
				}
				if hovering {
					line.Background(white.Alpha(0.06))
				}
				scale := float32(0.94)
				if on && st.muted == 0 {
					scale = 1
				}
				line.TransformOrigin(0, 0.5)
				// Where it lies once its words are built: the turn and the
				// list's slide both need it, and one layout answers both.
				bb := line.LayoutBounds()
				if st.arcRadius > 0 && bb.H > 0 {
					// The left end follows a circle; the line turns gently
					// outward with its radius as the lyrics roll past.
					r := st.arcRadius
					dy := bb.Y + bb.H/2 - st.arcY
					dy = max(-0.8*r, min(0.8*r, dy))
					dx := float32(math.Sqrt(float64(r*r - dy*dy)))
					angle := float32(math.Atan2(float64(dy), float64(dx))) * (0.45 * 180 / math.Pi)
					line.Rotate(angle*st.tilt).Translate(max(0, st.arcInset-(r-dx))*st.tilt, 0)
				}
				line.AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})
				if bb.H > 0 {
					// Where the line lies this frame, for the list's slide
					// (lyric_slide.go).
					rects[i] = bb
				}
				// The glow is a second setting of the line, laid out again under
				// it: under a line filling by the sweep that copy drifted on its
				// own and showed the letters twice (the user, 2026-12-06). It
				// has a switch of its own now, apart from 播放页微光, which also
				// lights the progress bar and the volume (the user, 2026-12-06).
				// The comments drawer dims the lyrics, not the glow alone: the
				// glow lies under the words, in the subtree the drawer fades, so
				// it goes with them rather than going out while they still show
				// (the user, 2026-12-07: it went out as the drawer opened).
				glows := on && a.settings.NpLight && !a.settings.LyricGlowOff && !st.quiet
				line.Children(func() {
					// The line fades as a pose, in frames that only paint, rather
					// than building the view at the display's rate as it does.
					text := ui.Column(c).AlignItems(ui.Start).Gap(4)
					text.AnimatePose(ui.Pose{Fade: 1 - alpha}, ui.Animation{Duration: 380 * time.Millisecond})
					if st.blur {
						if st.sharp {
							// Read sharp while they scroll, fading out of and
							// back into the blur rather than cutting.
							blur = 0
						}
						text.Blur(text.AnimateTo("depth", blur, ui.Animation{Duration: 300 * time.Millisecond}))
						if !on {
							// A line not sung shows the same frame after frame:
							// its blur is worked out once and kept, where
							// re-blurring every line every frame cost the page
							// more than everything else it drew (the user,
							// 2026-12-06: lighter and smoother).
							text.Cache()
						}
					}
					text.Children(func() {
						sung := ui.Box(c.Key("sung"))
						sung.Children(func() {
							// The light lies under the words, set first in the
							// box so that it sits at their top, in the width they
							// wrap in (the user, 2026-12-07).
							if glows && a.lyricFill() != "sweep" {
								a.lineGlow(c, l, pos, st)
							}
							if len(l.Words) > 0 {
								// The line sung lights up word by word as it is sung.
								// Every line of words is built the same, lit or not:
								// the line coming in turned from one text into
								// a run per word, laid out anew, and the
								// lyrics hitched as they moved on (a viewer, 1.3.1).
								drawWords := func(key any, color func(int) ui.Color) {
									ui.RichText(c.Key(key)).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(-0.4).Children(func() {
										for wi, wd := range l.Words {
											ui.Text(c.Key(wi), wd.Text).TextColor(color(wi))
										}
									})
								}
								// The line lit as the voice crosses it: a cut
								// running along it as the desktop lyrics run
								// ("sweep"), or a letter at a time ("glyph").
								// The sweep breaks the line into its own rows
								// where it wraps, so the cut follows it down
								// (the user, 2026-12-05). Only the line sung is
								// measured, its widths of use to the fill alone:
								// shaping every line's words each frame was the
								// list's cost as it scrolled.
								if on && a.settings.LyricKaraoke {
									widths := a.widthsOf(c, a.lyricFamily(), l.Words, st.size, st.weight)
									reach := karaokeReach(widths, l.Words, pos)
									fill := a.lyricFill()
									// A line the lyric gives no word time runs
									// across at one pace, as its letters are lit
									// one at a time (the user, 2026-12-06).
									if fill != "sweep" && !karaokeTimed(l.Words) {
										reach = karaokeReachAcross(karaokeLineWidth(widths), l, pos)
									}
									// The room a line has is the pane's, not the line's
									// own: taken from the line's bounds, the first
									// frame (nothing laid out yet) measured the
									// whole window, the sweep set the line in one
									// row wider than the pane, and every frame
									// after measured that row — the line ran off
									// the pane instead of wrapping onto a second
									// row (the user, 2026-12-06).
									room := lyricRoom(view, st) - 24
									if fill == "sweep" {
										// A line with words sweeps word by word; one the
										// lyric timed whole sweeps across its letters at
										// the line's own pace (the user, 2026-12-06).
										if !a.karaokeSweep(c, l, st, room, pos, glows) && !a.karaokeSweepText(c, l, st, room, pos, glows) {
											a.karaokeGlyphs(c, l.Words, widths, reach, st)
										}
									} else {
										a.karaokeGlyphs(c, l.Words, widths, reach, st)
									}
								} else {
									drawWords("words", func(wi int) ui.Color {
										if !on {
											return white
										}
										return white.Alpha(0.38 + 0.62*wordLit(l.Words[wi], pos))
									})
								}
								if on && pl.Playing() {
									// The line sung is cut by the frame it is drawn
									// in: at twenty-five a second it read as steps,
									// and sixteen a frame still stood under what the
									// display draws (the user, 2026-12-06). The
									// rate chosen says how often (frame_rate.go).
									a.animationFrame(c)
								}
							} else if on && a.settings.LyricKaraoke && a.lyricFill() != "off" {
								// A line the lyric gives no words for fills too, its
								// letters lit across the line's own span; without
								// that it showed whole the moment it began. The sweep
								// cuts it the same way, where it cannot break it into
								// words (the user, 2026-12-06).
								if a.lyricFill() != "sweep" || !a.karaokeSweepText(c, l, st, lyricRoom(view, st)-24, pos, glows) {
									wide, _ := a.widthOf(c, a.lyricFamily(), l.Text, st.size, st.weight)
									span := max(0.05, (l.End - l.At).Seconds())
									at := clamp01(float32((pos - l.At).Seconds() / span))
									a.karaokeGlyphsOf(c, l.Text, wide, wide*at, st)
								}
								ui.Text(c, l.Text).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(-0.4).TextColor(white)
							} else {
								// 整句一起出来（丝滑滚动关）：句子被拆成整行，没有词
								// 可扫，上面两条分支都接不住它，整页歌词于是空了；这一
								// 行该整句一亮到底（the user, 2026-12-08）. 光在上面
								// 已经铺过，这里只管字.
								ui.Text(c.Key("whole"), l.Text).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(-0.4).TextColor(white)
							}
							// The sweep lights its rows itself, laid out with
							// the letters it lights; the line's own glow is the
							// one that would wrap on lines of its own and show
							// the letters twice over it (the user, 2026-12-06).
						})
						if l.Translation != "" && a.settings.LyricTrans {
							ui.Text(c, l.Translation).FontSize(17).FontWeight(600).TextColor(white.Alpha(0.7))
						} else if l.Roman != "" && a.settings.LyricRoman {
							// How it reads, where the translation goes (1.4.0).
							ui.Text(c.Key("roman"), l.Roman).FontSize(17).FontWeight(600).TextColor(white.Alpha(0.7))
						}
					})
				})
				// The silence after the line, if it is long: a row of its own
				// between it and the next, the three dots breathing in it, as
				// Apple Music's lyrics do (the user, 2026-12-06). Asked of every
				// line, not only the one sung, so that the dots stay to the end
				// of the silence however early the next line comes to be the
				// one lit.
				if k, through, ok := interludeK(lines, i, pos); ok && k > 0 {
					// A line that ends with its translation ends tight under the
					// box; the dots go a little lower to sit as far from the
					// words above as from the line below.
					tucked := (l.Translation != "" && a.settings.LyricTrans) || (l.Roman != "" && a.settings.LyricRoman)
					a.interludeRow(c, k, through, st, tucked)
				}
				if line.Clicked() {
					pl.Seek(l.At - st.shift)
				}
				if on {
					active = line
				}
			}
		})
		if foot != nil {
			foot()
		}
	})
	box := scroll.LayoutBounds()
	// The regular view too: the comments drawer narrows and widens the
	// pane, the lines wrap again, and the offset kept would show lines not
	// sung yet until the next one came (#56).
	focus := lyricFocus{st.focusY, box.W, box.H, st.size, st.tilt, a.lyricFamily(), a.settings.LyricTrans, a.settings.LyricRoman}
	// Wait for layout to take the new padding or type size before measuring the target.
	if focus != a.lyricGlide.focus {
		a.lyricGlide.focus = focus
		// The new layout may move the offset to keep it in range: not the
		// listener scrolling.
		a.lyricGlide.reflowed = true
		a.lyricAt = -2
		c.AnimationFrame()
		return
	}
	// The lines go as the line changes, not before it: the list used to set
	// off a second early and read as scrolling while the song was still on
	// its last words (the user, 2026-12-05). The glide below carries them,
	// springing from where they are to the line that has just begun.
	// Bring the line sung to the center of the arc, or a third of the way down.
	// Not while the listener looks through the lines.
	if cur != a.lyricAt && !a.lyricGlide.holding(c, scroll) {
		if st.focusY == 0 {
			box = scroll.Bounds()
		}
		target := float32(0)
		if active.Valid() {
			// Where the glide is going, without where it still is.
			if lb := active.LayoutBounds(); lb.H > 0 && box.H > 0 {
				target = lb.Y - box.Y + a.lyricScroll.Y - box.H*0.3
				if st.focusY > 0 {
					target = lb.Y + lb.H/2 - box.Y + a.lyricScroll.Y - st.focusY
				}
			} else {
				return // not laid out yet: the next frame scrolls
			}
		}
		a.lyricAt = cur
		rest := min(max(0, target), a.lyricScroll.MaxY)
		a.lyricGlide.to(c, &a.lyricScroll, rest, st.bounce)
		if a.npK < 0.5 {
			// Opening: they are there, rather than scrolling as the view grows.
			a.lyricGlide.on = false
		}
	}
}

// lyricFocus records the layout inputs that can move the line relative to the arc.
type lyricFocus struct {
	y, width, height, size, tilt float32
	font                         string
	translation, roman           bool
}

// lyricGlide scrolls the lyrics to the line sung with a damped spring.
// ScrollTo moves the offset in every frame,
// and MyGo builds the view again in the frame after each that moved it,
// and its spring creeps over the last pixel for half a second: with a line
// following another every second or two, most of a song. So the offset
// goes to the line at once, in one frame, and the lines are held back by
// what the glide has still to go, its lag, which settles to nothing within
// half a pixel.
type lyricGlide struct {
	on                     bool
	a, b, decay, frequency float64
	start                  time.Time
	// The offset it goes to, set in the next frame (pending), with the lag
	// that holds the lines back from it: the layout of the frame that
	// chose it takes the offset too, the lines built without the lag.
	target  float32
	pending bool
	set     float32 // the offset it set
	// When the listener last scrolled the lines: they stay where they
	// were taken for a while (lyricHold), to pick a line from.
	took  time.Time
	focus lyricFocus
	// The layout changed last frame: an offset moved with it is no
	// scroll of the listener.
	reflowed bool
}

// lyricHold is how long the lines stay where the listener scrolled them
// before following the song again; lyricHoldOver, while the pointer
// stays over them.
const (
	lyricHold     = 4 * time.Second
	lyricHoldOver = 10 * time.Second
)

// holding reports whether the lines stay where the listener scrolled
// them, rather than following the song.
func (g *lyricGlide) holding(c *ui.Context, scroll ui.Element) bool {
	if g.took.IsZero() {
		return false
	}
	hold := lyricHold
	if scroll.Hovered() {
		hold = lyricHoldOver
	}
	if left := hold - c.Now().Sub(g.took); left > 0 {
		c.After(left + 20*time.Millisecond)
		return true
	}
	g.took = time.Time{}
	return false
}

// lyricOmega is the spring's ω: a line or two away, it comes within half a
// pixel in about 800 ms.
const lyricOmega = 10

// at returns the lag at now, and how fast it changes, in DIPs a second.
func (g *lyricGlide) at(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	t := now.Sub(g.start).Seconds()
	e := math.Exp(-g.decay * t)
	if g.frequency == 0 {
		lag := g.a + g.b*t
		return lag * e, (g.b - g.decay*lag) * e
	}
	sin, cos := math.Sincos(g.frequency * t)
	lag = g.a*cos + g.b*sin
	return lag * e, (g.frequency*(g.b*cos-g.a*sin) - g.decay*lag) * e
}

// to scrolls s to target from the next frame, gliding from where it
// shows, at the speed it went if it was on its way.
func (g *lyricGlide) to(c *ui.Context, s *ui.ScrollState, target, bounce float32) {
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y) + lag
	g.target, g.pending = target, true
	g.on = !c.Preferences().ReduceMotion
	g.start, g.a = now, shown-float64(target)
	// Long seeks should land gently as well. Limit the bounce of a jump
	// across many lines without changing the speed of ordinary line changes.
	strength := float64(bounce) * 220 / max(220, math.Abs(g.a))
	ratio := 1 - 0.45*strength
	g.decay = lyricOmega * ratio
	g.frequency = lyricOmega * math.Sqrt(1-ratio*ratio)
	g.b = v + g.decay*g.a
	if g.frequency > 0 {
		g.b /= g.frequency
	}
	c.AnimationFrame()
}

// nudge moves the offset at once, with no lag, as the slide with the song
// does (lyric_slide.go): the glide is told where the lines were left, so it
// takes the movement for its own, not the listener's.
func (g *lyricGlide) nudge(s *ui.ScrollState, y float32) {
	if s.Y == y {
		return
	}
	s.Y, g.set = y, y
	g.pending, g.on, g.a, g.b = false, false, 0, 0
	// The scroll may hold the offset short of that (its end, a clamp): that
	// is the layout's to say, not the listener's.
	g.reflowed = true
}

// step returns the lag of the lines in this frame, and asks for the next
// while there is one. The listener scrolling stops the glide where it
// shows, and holds the lines there a while.
func (g *lyricGlide) step(c *ui.Context, s *ui.ScrollState) float32 {
	reflowed := g.reflowed
	g.reflowed = false
	if g.pending {
		s.Y, g.set, g.pending = g.target, g.target, false
		// The scroll may hold the offset short of that in this frame's layout
		// (its end, a max a frame behind): the layout's to say, not the
		// listener's — taken for a scroll of theirs, the list at the end of a
		// song lifted the blur for four seconds each time a line came (the
		// user, 2026-12-06).
		g.reflowed = true
	}
	lag, v := g.at(c.Now())
	if s.Y != g.set && reflowed {
		g.set = s.Y
	} else if s.Y != g.set {
		// The listener took over: the offset takes what showed.
		if g.on {
			s.Y, g.on = max(0, min(s.Y+float32(lag), s.MaxY)), false
		}
		g.set, g.took = s.Y, c.Now()
		return 0
	}
	if !g.on {
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	c.AnimationFrame()
	return float32(lag)
}

// queuePane lists the whole queue in play order, the track playing marked
// among the others: a click plays one there, and the list stays as it is.
func (a *app) queuePane(c *ui.Context) {
	a.queueRows(c, &a.queueList, &a.queueAt, queueLook{
		text: white, head: white.Alpha(0.5), artist: white.Alpha(0.55), time: white.Alpha(0.4),
		on: white.Alpha(0.12), hover: white.Alpha(0.08), pill: white.Alpha(0.1), dark: a.nowPlaying,
	}, 58, 42)
}
