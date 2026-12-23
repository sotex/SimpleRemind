package app

import (
	_ "embed"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/domain"
	"github.com/simpleremind/app/internal/platform"
)

// The pet's frames. They are bitmaps on purpose: a pet drawn from
// vectors looks like the app drew it, and the user may replace these
// files and rebuild to dress the pet differently.
//
// The art is megupets' Orange Fat Cat (CC0, via OpenGameArt), each
// pose normalized onto one 256×256 canvas by tools/mkpet: the pet
// animates by switching these frames, two waiting, two speaking up,
// one asleep.
//
//go:embed pet/idle-1.png
var petIdle1 []byte

//go:embed pet/idle-2.png
var petIdle2 []byte

//go:embed pet/alert-1.png
var petAlert1 []byte

//go:embed pet/alert-2.png
var petAlert2 []byte

//go:embed pet/sleep-1.png
var petSleep1 []byte

// The keys the channel panels open under: a firing finds the panel that
// is already up and reuses it, instead of stacking another.
const (
	cardPanelKey  = "card"
	hudPanelKey   = "hud"
	petPanelKey   = "pet"
	fullWindowKey = "fullscreen"
)

// cardData is what a desktop card shows.
type cardData struct {
	Title string
	Body  string
	// ID and At are the reminder and the moment it was due, for the
	// buttons to act on.
	ID string
	At time.Time
}

// hudData is what the banner shows.
type hudData struct {
	Title string
	Body  string
}

// petMood is what the pet is doing: waiting, speaking up, or sleeping
// through the quiet hours.
type petMood struct {
	Mood   string // idle, alert, sleep
	Bubble string
}

// cardFrame is the rectangle a card covers: the main display's
// bottom-right corner, where the eye is not.
func cardFrame(cx *core.Scope) core.WindowFrame {
	const (
		width  = 360
		height = 240
		margin = 24
	)
	var f core.WindowFrame
	d, ok := mainDisplay(cx)
	if !ok {
		return f
	}
	vis := d.VisibleFrame
	if vis.Size.Width == 0 {
		vis = d.Frame
	}
	f.Move = true
	f.Width = width
	f.Height = height
	f.X = vis.Origin.X + vis.Size.Width - width - margin
	f.Y = vis.Origin.Y + vis.Size.Height - height - margin
	return f
}

// mainDisplay is the display the app treats as its own: the one marked
// main, or the first the platform lists.
func mainDisplay(cx *core.Scope) (core.DisplayInfo, bool) {
	mons := platform.Monitors(cx)
	for _, d := range mons {
		if d.Main {
			return d, true
		}
	}
	if len(mons) > 0 {
		return mons[0], true
	}
	return core.DisplayInfo{}, false
}

// showCard puts the reminder up as a card on the desktop.
//
// The card never takes the keyboard: the user keeps typing in whatever
// they were in. It waits escalateAfter, and then either leaves or —
// when the reminder is allowed to take the screen — grows into the
// full screen.
func (s *state) showCard(r domain.Reminder, at time.Time, title, body string) {
	s.cardContent.Set(cardData{Title: title, Body: body, ID: r.ID, At: at})
	if s.cardPanel == nil {
		s.cardPanel = platform.OpenPanel(s.app, desktop.PanelOptions{
			Key:         cardPanelKey,
			Frame:       cardFrame(s.app),
			Transparent: true,
			NoActivate:  true,
			NoAnimation: true,
		}, s.cardView)
	}
	s.cardPanel.Show()

	after := s.escalateAfter
	panel := s.cardPanel
	s.app.AfterFunc(after, func() {
		if s.cardPanel == nil || panel != s.cardPanel || !s.cardPanel.Visible() {
			return
		}
		if r.EscalatesTo() {
			s.cardPanel.Hide()
			s.showFullscreen(r, at, title, body)
			return
		}
		s.cardPanel.Hide()
	})
}

// cardView is what a card draws. It reads the card signal, so a second
// firing while the first is up replaces its words in place.
func (s *state) cardView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "card-panel",
		Style:  core.Style{Padding: core.Edges{Right: 24, Bottom: 24}},
		Children: []core.Node{
			core.View{
				TestID: "card",
				Style: core.Style{
					Padding:      core.All(16),
					CornerRadius: 14,
					Background:   colors.Background(),
					BorderWidth:  1,
					BorderColor:  colors.Border(),
					Gap:          10,
					MinWidth:     core.Pt(336),
				},
				Children: []core.Node{
					core.Text{
						TestID:      "card-title",
						ContentFunc: func() string { return s.cardContent.Get().Title },
						Role:        core.RoleHeader,
						Style:       ui.TypeHeading,
					},
					core.Text{
						TestID:      "card-body",
						ContentFunc: func() string { return s.cardContent.Get().Body },
						StyleFunc: func() core.Style {
							return ui.TypeBody.Merge(core.Style{Color: colors.Muted()})
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, Gap: 8, JustifyContent: core.JustifyEnd, FlexGrow: 1, AlignItems: core.AlignEnd},
						Children: []core.Node{
							ui.Button{
								Text:    "推迟 10 分钟",
								Variant: ui.ButtonGhost,
								OnPress: func() {
									s.snooze(s.cardContent.Get().ID, 10*time.Minute)
									s.cardPanel.Hide()
								},
								TestID: "card-snooze",
							},
							ui.Button{
								Text: "完成",
								OnPress: func() {
									s.complete(s.cardContent.Get().ID)
									s.cardPanel.Hide()
								},
								TestID: "card-done",
							},
						},
					},
				},
			},
		},
	}
}

// hudFrame is the rectangle the banner covers: a strip across the top
// of the main display.
func hudFrame(cx *core.Scope) core.WindowFrame {
	const height = 64
	var f core.WindowFrame
	d, ok := mainDisplay(cx)
	if !ok {
		return f
	}
	f.Move = true
	f.Width = d.Frame.Size.Width
	f.Height = height
	f.X = d.Frame.Origin.X
	f.Y = d.Frame.Origin.Y
	return f
}

// showHUD puts the reminder up as a strip across the top of the screen.
// It leaves on its own after a few seconds; pressing it brings the app
// up.
func (s *state) showHUD(title, body string) {
	s.hudContent.Set(hudData{Title: title, Body: body})
	if s.hudPanel == nil {
		s.hudPanel = platform.OpenPanel(s.app, desktop.PanelOptions{
			Key:         hudPanelKey,
			Frame:       hudFrame(s.app),
			Transparent: false,
			NoActivate:  true,
			NoAnimation: true,
		}, s.hudView)
	}
	s.hudPanel.Show()

	panel := s.hudPanel
	s.app.AfterFunc(hudStay, func() {
		if s.hudPanel != nil && panel == s.hudPanel {
			s.hudPanel.Hide()
		}
	})
}

// hudStay is how long the banner stays up before it leaves on its own.
const hudStay = 8 * time.Second

// hudView is what the banner draws.
func (s *state) hudView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "hud",
		StyleFunc: func() core.Style {
			return core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
				Padding:      core.Symmetric(8, 20),
				Background:   colors.Background(),
				BorderWidth:  1,
				BorderColor:  colors.Border(),
				FlexGrow:     1,
				MinHeight:    core.Pt(64),
				CornerRadius: 0,
			}
		},
		OnPress: func(core.PressEvent) {
			s.hudPanel.Hide()
			s.showMainWindow()
		},
		Children: []core.Node{
			core.Icon{SVG: lucide.BellRing(), StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(20), Height: core.Pt(20), Color: colors.Accent()}
			}},
			core.View{
				Style: core.Style{Direction: core.Column, Gap: 2, FlexGrow: 1},
				Children: []core.Node{
					core.Text{
						TestID:      "hud-title",
						ContentFunc: func() string { return s.hudContent.Get().Title },
						Style:       ui.TypeLabel,
					},
					core.Text{
						TestID:      "hud-body",
						ContentFunc: func() string { return s.hudContent.Get().Body },
						StyleFunc: func() core.Style {
							return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
						},
					},
				},
			},
			ui.IconButton{
				Icon:    lucide.X,
				Label:   "关闭",
				OnPress: func() { s.hudPanel.Hide() },
				TestID:  "hud-close",
			},
		},
	}
}

// fullData is what the full screen shows.
type fullData struct {
	Title string
	Body  string
	// ID is the reminder the screen is about, for the buttons.
	ID string
	// At is when it was due, for the countdown to count to.
	At time.Time
	// Left is the countdown, kept by a timer in the window's scope.
	Left time.Duration
}

// showFullscreen takes the screen over.
//
// The screen stays until the user acts: complete it, or put it off.
// Nothing else closes it — that is what makes it worth reaching for,
// and why only a reminder allowed L3 may ask for it.
func (s *state) showFullscreen(r domain.Reminder, at time.Time, title, body string) {
	s.fullContent.Set(fullData{Title: title, Body: body, ID: r.ID, At: at})
	if s.fullPanel == nil {
		s.fullArmed = false
		// The title bar hides: the only way out of the screen is the
		// two things it offers, completing it or putting it off.
		s.fullPanel = platform.OpenWindow(s.app, desktop.WindowOptions{
			Key:         fullWindowKey,
			Title:       "简单提醒",
			SkipTaskbar: true,
			TitleBar:    desktop.TitleBarHidden,
		}, s.fullView)
	}
	s.fullPanel.Show()
	s.fullPanel.Focus()
}

// fullView is what the full screen draws: the reminder, how long there
// was to it, and the two things the user may do about it.
func (s *state) fullView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	// Taking the screen is the window's own business, and it happens
	// from the window's content as it mounts: the scope a window opens
	// from has no screen of its own to take.
	if !s.fullArmed {
		s.fullArmed = true
		platform.SetFullScreen(cx, true)
	}
	// The countdown ticks with the window's own clock.
	var tick func()
	tick = func() {
		d := s.fullContent.Get()
		left := time.Duration(0)
		if !d.At.IsZero() {
			left = d.At.Sub(platform.Now(cx))
			if left < 0 {
				left = 0
			}
		}
		if d.Left != left {
			d.Left = left
			s.fullContent.Set(d)
		}
		cx.AfterFunc(time.Second, tick)
	}
	tick()

	return core.View{
		TestID: "fullscreen",
		StyleFunc: func() core.Style {
			return core.Style{
				FlexGrow:       1,
				Background:     colors.Background(),
				Gap:            18,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
			}
		},
		Children: []core.Node{
			core.Text{
				TestID:      "fullscreen-countdown",
				ContentFunc: func() string { return countdownOf(s.fullContent.Get().Left) },
				StyleFunc: func() core.Style {
					return core.Style{FontSize: 64, Color: colors.Accent()}
				},
			},
			core.Text{
				TestID:      "fullscreen-title",
				ContentFunc: func() string { return s.fullContent.Get().Title },
				Role:        core.RoleHeader,
				Style:       ui.TypeHeading,
			},
			core.Text{
				TestID:      "fullscreen-body",
				ContentFunc: func() string { return s.fullContent.Get().Body },
				StyleFunc: func() core.Style {
					return ui.TypeBody.Merge(core.Style{Color: colors.Muted()})
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignCenter},
				Children: []core.Node{
					ui.Button{
						Text:    "推迟 10 分钟",
						Variant: ui.ButtonGhost,
						OnPress: func() { s.leaveFullscreen(); s.snooze(s.fullContent.Get().ID, 10*time.Minute) },
						TestID:  "fullscreen-snooze",
					},
					ui.Button{
						Text:    "完成",
						OnPress: func() { s.leaveFullscreen(); s.complete(s.fullContent.Get().ID) },
						TestID:  "fullscreen-done",
					},
				},
			},
		},
	}
}

// leaveFullscreen gives the screen back.
func (s *state) leaveFullscreen() {
	if s.fullPanel == nil {
		return
	}
	platform.SetFullScreen(s.fullPanel.Scope(), false)
	s.fullPanel.Close()
	s.fullPanel = nil
}

// countdownOf says how long there was to a moment, as minutes and
// seconds; overdue says so.
func countdownOf(left time.Duration) string {
	if left <= 0 {
		return "时间到"
	}
	m := int(left.Minutes())
	sec := int(left.Seconds()) % 60
	if m >= 60 {
		return strconv.Itoa(int(left.Hours())) + " 小时 " + strconv.Itoa(m%60) + " 分"
	}
	return strconv.Itoa(m) + ":" + two(sec)
}

// two says a number as two digits, for a clock.
func two(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// petStay is how long the pet stays out for one firing before it goes
// away on its own. It can also be dismissed sooner with its X button.
const petStay = 20 * time.Second

// petFrames is the pose each mood plays, in the order its frames step.
var petFrames = map[string][][]byte{
	"idle":  {petIdle1, petIdle2},
	"alert": {petAlert1, petAlert2},
	"sleep": {petSleep1},
}

// ensurePet brings the pet up for a reminder: a pet the user turned off
// stays hidden, and one that is already up comes back to the front. It
// only comes out when a reminder fires, and leaves again after petStay
// or when the user closes it with its X button.
func (s *state) ensurePet() {
	if !s.settings.Get().Pet {
		s.diag("ensurePet: the pet is turned off, staying hidden")
		return
	}
	if s.petPanel == nil {
		s.diag("ensurePet: opening the pet's panel")
		st := s.settings.Get().Sanitize()
		s.petSavedX, s.petSavedY = core.Points(st.PetX), core.Points(st.PetY)
		s.petPanel = platform.OpenPanel(s.app, petOptions(st), s.petView)
	}
	s.petPanel.Show()
	s.petAnimate()
}

// petOptions is how the pet's panel opens. Where the user dragged the
// pet last time is where it comes back to; both coordinates zero means
// it never was dragged, and opens at the platform's default spot.
func petOptions(st domain.Settings) desktop.PanelOptions {
	opts := desktop.PanelOptions{
		Key:           petPanelKey,
		Width:         200,
		Height:        240,
		Transparent:   true,
		NoActivate:    true,
		NoAnimation:   true,
		PointerEvents: core.WindowPointerPainted,
	}
	if st.PetX != 0 || st.PetY != 0 {
		opts.Frame = core.WindowFrame{X: core.Points(st.PetX), Y: core.Points(st.PetY), Move: true}
	}
	return opts
}

// setPet turns the desktop pet reminder on or off. Off, the panel hides
// and pet reminders fall back to a system notification; on, the pet
// waits for the next reminder to come out again.
func (s *state) setPet(on bool) {
	s.saveSettingsWith(func(st *domain.Settings) { st.Pet = on })
	if on {
		st := s.settings.Get().Sanitize()
		s.petSavedX, s.petSavedY = core.Points(st.PetX), core.Points(st.PetY)
		return
	}
	s.dismissPet()
}

// dismissPet puts the pet away for this appearance only: the setting
// stays on, so the next reminder brings it out again.
func (s *state) dismissPet() {
	s.diag("dismissPet: hiding this appearance")
	s.petShowSeq++
	s.petAnimArmed = false
	s.petMood.Set(petMood{Mood: "idle"})
	if s.petPanel != nil {
		s.petPanel.Hide()
	}
}

// petAlert makes the pet come out and speak up about a reminder.
func (s *state) petAlert(r domain.Reminder, title, body string) {
	s.diag("petAlert: %q speaks up", r.ID)
	s.ensurePet()
	if !s.settings.Get().Pet {
		return
	}
	s.petMood.Set(petMood{Mood: "alert", Bubble: bubbleFor(r, title)})
	seq := s.petShowSeq
	s.app.AfterFunc(petStay, func() {
		if s.petShowSeq != seq {
			return
		}
		s.dismissPet()
	})
}

// bubbleFor is what the pet says, in its own words rather than the
// app's: a reminder with a name gets a sentence, one without gets the
// body as it is.
func bubbleFor(r domain.Reminder, title string) string {
	switch r.Category {
	case "drink":
		return "该喝水啦～"
	case "meeting":
		return title + "，要开始啦！"
	case "trash":
		return "别忘了倒垃圾哦"
	}
	if title != "" {
		return "叮！ " + title
	}
	return "时间到啦～"
}

// petAnimate drives the pet's animation: it steps the frame signal
// about twice a second and remembers where the user dragged the panel
// natively. Hidden or turned off, the cycle stops; ensurePet arms it
// again.
func (s *state) petAnimate() {
	if s.petPanel == nil || !s.petPanel.Visible() || !s.settings.Get().Pet {
		s.petAnimArmed = false
		return
	}
	s.petAnimArmed = true
	s.petFrame.Set(s.petFrame.Get() + 1)
	s.petRememberFrame()
	s.app.AfterFunc(450*time.Millisecond, s.petAnimate)
}

// petRememberFrame saves a native drag's landing place, so the pet
// comes back where the user left it on the next reminder.
func (s *state) petRememberFrame() {
	f := s.petPanel.Frame()
	if !f.Move {
		return
	}
	if absPoints(f.X-s.petSavedX) <= 1 && absPoints(f.Y-s.petSavedY) <= 1 {
		return
	}
	s.petSavedX, s.petSavedY = f.X, f.Y
	s.saveSettingsWith(func(st *domain.Settings) {
		st.PetX = float64(f.X)
		st.PetY = float64(f.Y)
	})
}

// absPoints is the magnitude of one axis's step.
func absPoints(p core.Points) core.Points {
	if p < 0 {
		return -p
	}
	return p
}

// petView is what the pet draws: a close button at the top right, its
// bubble when it has something to say, and the pet itself. The window
// is transparent, so the desk shows everywhere the pet does not paint;
// the pointer passes through all of it except the pixels the pet paints.
func (s *state) petView(cx *core.Scope) core.Node {
	if !s.petConstrained {
		s.petConstrained = true
		// A double-click on the native drag handle must not zoom the
		// pet over the whole desktop.
		desktop.SetWindowConstraints(cx, desktop.WindowConstraints{
			NoResize: true, NoMinimize: true, NoMaximize: true,
		})
	}
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "pet",
		Style:  core.Style{Direction: core.Column, AlignItems: core.AlignCenter, Gap: 6},
		Children: []core.Node{
			// The X closes this appearance only: the setting stays on,
			// and the next reminder brings the pet back out.
			core.View{
				TestID:  "pet-close",
				OnPress: func(core.PressEvent) { s.dismissPet() },
				Style: core.Style{
					AlignSelf:    core.AlignEnd,
					Width:        core.Pt(24),
					Height:       core.Pt(24),
					CornerRadius: 12,
					Background:   colors.Background(),
					BorderWidth:  1,
					BorderColor:  colors.Border(),
					AlignItems:   core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					core.Icon{SVG: lucide.X(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), Color: colors.Text()}},
				},
			},
			core.Show{
				When: func() bool { return s.petMood.Get().Bubble != "" },
				Then: func(cx *core.Scope) core.Node {
					colors := ui.ColorsOf(cx)
					return core.View{
						TestID: "pet-bubble",
						StyleFunc: func() core.Style {
							return core.Style{
								Padding:      core.Symmetric(8, 12),
								CornerRadius: 12,
								Background:   colors.Background(),
								BorderWidth:  1,
								BorderColor:  colors.Border(),
							}
						},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return s.petMood.Get().Bubble },
								Style:       ui.TypeBody,
							},
						},
					}
				},
			},
			core.View{
				TestID: "pet-sprite",
				// The system moves the window natively when the user
				// holds the pet: standard mouse capture, no lag, and
				// it stops the instant the button is released.
				Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
				Style: core.Style{
					Width:      core.Pt(140),
					Height:     core.Pt(140),
					AlignItems: core.AlignCenter,
				},
				Children: []core.Node{
					core.Image{
						TestID: "pet-image",
						// The pet animates by switching frames: the
						// tick steps through the mood's frames, two
						// waiting, two speaking, one asleep.
						SourceFunc: func() core.ImageSource {
							mood := s.petMood.Get().Mood
							frames := petFrames[mood]
							if len(frames) == 0 {
								frames = petFrames["idle"]
							}
							i := s.petFrame.Get() % len(frames)
							return core.ImageSource{Data: frames[i]}
						},
						ResizeMode: core.Contain,
						Style:      core.Style{Width: core.Pt(128), Height: core.Pt(128)},
					},
				},
			},
		},
	}
}
