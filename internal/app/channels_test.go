package app

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/simpleremind/app/internal/domain"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// makeReminderWith makes a reminder that reaches the user through the
// named channels, allowed to interrupt as far as the level named ("" keeps
// the default).
func makeReminderWith(t *testing.T, app *nsgotest.App, title, level string, channels ...string) {
	t.Helper()
	app.Press("id:new-reminder")
	app.Settle()
	if !app.Exists("id:editor") {
		t.Fatal("the editor did not open")
	}
	typeText(t, app, "id:field-title", title)
	app.Settle()
	for _, id := range channels {
		app.Press("id:channel-" + id)
		app.Settle()
	}
	if level != "" {
		app.Press("id:field-level")
		app.Settle()
		app.Press("role:option " + level)
		app.Settle()
	}
	app.Press("id:save")
	app.Settle()
}

// findSurface asks the harness for the open surface whose content's
// root view names itself with the test id, and reports nil instead of
// failing when there is none.
func findSurface(app *nsgotest.App, selector string) (found *nsgotest.Surface) {
	defer func() {
		// Surface fails the test rather than returning nil; a miss is
		// not a failure here, it is the answer to a question.
		if recover() != nil {
			found = nil
		}
	}()
	return app.Surface(selector)
}

// opened says whether the surface's window has been shown.
func opened(s *nsgotest.Surface) bool {
	for _, w := range s.Window() {
		if w.Action == nsgotest.WindowShow || w.Action == nsgotest.WindowOrderFront {
			return true
		}
	}
	return false
}

// hidden says whether the surface's window has been put away.
func hidden(s *nsgotest.Surface) bool {
	for _, w := range s.Window() {
		if w.Action == nsgotest.WindowHide {
			return true
		}
	}
	return false
}

// tookScreen says whether the surface asked to cover the screen.
func tookScreen(s *nsgotest.Surface) bool {
	for _, w := range s.Window() {
		if w.Action == nsgotest.WindowSetFullScreen && w.On {
			return true
		}
	}
	return false
}

// countPanels counts the windows and panels the app holds, leaving out
// the tray icon, which is a surface of its own but no window.
func countPanels(app *nsgotest.App) int {
	n := 0
	for _, s := range app.Surfaces() {
		if k := s.Config().Kind; k == nsgotest.SurfaceWindow || k == nsgotest.SurfacePanel {
			n++
		}
	}
	return n
}

func TestADesktopCardComesUpAndLeavesQuietly(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminderWith(t, app, "开会", "", "desktop_card")

	// The reminder's hour comes, and the card is on the desk: a panel
	// with no frame that never takes the keyboard, two seconds into
	// its minute of grace.
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	card := findSurface(app, "id:card-panel")
	if card == nil {
		t.Fatalf("no card came up; the app opened %+v", app.Opened)
	}
	c := card.Config()
	if !c.Transparent || !c.NoActivate || !c.NoAnimation {
		t.Errorf("the card opened %+v, want transparent, never activating, without animation", c)
	}
	if !opened(card) {
		t.Error("the card never showed")
	}

	// A reminder not allowed to take the screen does not grow into it:
	// its card just leaves.
	app.FastForward(2 * time.Minute)
	app.Settle()
	if !hidden(card) {
		t.Error("the card stayed up past its grace, want it to leave")
	}
	if n := countPanels(app); n != 2 {
		t.Errorf("%d windows and panels are open, want the main window and the card only", n)
	}
}

func TestACardGrowsIntoTheFullScreenWhenItIsAllowed(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminderWith(t, app, "救火", "L3 强制", "desktop_card")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	card := findSurface(app, "id:card-panel")
	if card == nil {
		t.Fatal("no card came up")
	}

	// The card waits a minute, and then the reminder takes the screen.
	app.FastForward(61 * time.Second)
	app.Settle()
	full := findSurface(app, "id:fullscreen")
	if full == nil {
		t.Fatalf("the card did not grow into the full screen; the app opened %+v", app.Opened)
	}
	if full.Config().Kind != nsgotest.SurfaceWindow {
		t.Errorf("the full screen is %+v, want a window", full.Config())
	}
	if !tookScreen(full) {
		t.Errorf("the full screen did not cover the screen; its window did %+v", full.Window())
	}
	if !hidden(card) {
		t.Error("the card stayed up beside the full screen, want it put away")
	}
}

func TestTheFullScreenWaitsForTheUser(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminderWith(t, app, "救火", "L3 强制", "fullscreen")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	full := findSurface(app, "id:fullscreen")
	if full == nil {
		t.Fatal("the full screen did not come up")
	}
	if full.Config().TitleBar != core.TitleBarHidden {
		t.Error("the full screen shows a title bar, want none: the way out is the two buttons")
	}

	// Nothing closes it on its own: the user has to act.
	app.FastForward(5 * time.Minute)
	app.Settle()
	if findSurface(app, "id:fullscreen") == nil {
		t.Fatal("the full screen left on its own")
	}
}

func TestTheBannerAcrossTheTopComesAndGoes(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminderWith(t, app, "开会", "", "hud")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	hud := findSurface(app, "id:hud")
	if hud == nil {
		t.Fatalf("no banner came up; the app opened %+v", app.Opened)
	}
	if !opened(hud) {
		t.Error("the banner never showed")
	}

	// It leaves on its own after a few seconds.
	app.FastForward(10 * time.Second)
	app.Settle()
	if !hidden(hud) {
		t.Error("the banner stayed past its welcome")
	}
}

func TestThePetComesUpAndItsPixelsTakeThePointer(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminderWith(t, app, "喝水", "", "desktop_pet")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	pet := findSurface(app, "id:pet")
	if pet == nil {
		t.Fatalf("the pet did not come up; the app opened %+v", app.Opened)
	}
	c := pet.Config()
	if !c.Transparent {
		t.Error("the pet's window is not transparent, want the desk to show around it")
	}
	if c.PointerEvents != core.WindowPointerPainted {
		t.Error("the pet's window takes the pointer everywhere, want it only on the pet's own pixels")
	}

	// The pet has a close button at its top right; pressing it puts
	// this appearance away without turning the pet off in the settings.
	pet.Press("id:pet-close")
	app.Settle()
	pet = findSurface(app, "id:pet")
	if pet == nil {
		t.Fatal("the pet's surface is gone")
	}
	if !hidden(pet) {
		t.Error("the pet stayed up after its X button was pressed")
	}

	// The next reminder brings it out again, proving X did not turn
	// the pet off in the settings.
	makeReminderWith(t, app, "伸个懒腰", "", "desktop_pet")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	pet = findSurface(app, "id:pet")
	if pet == nil {
		t.Fatal("the pet did not come out for the next reminder")
	}
	ws := pet.Window()
	if len(ws) == 0 || ws[len(ws)-1].Action != nsgotest.WindowShow {
		t.Errorf("the pet did not come back; its window commands are %+v", ws)
	}
}

func TestAQuietNightHoldsAReminderUntilItIsOver(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 22, 30, 0, 0, time.Local))
	app.PermissionAnswers[core.PermissionNotifications] = core.PermissionGranted

	// It fires at 23:30, inside the night.
	makeReminder(t, app, "喝水")
	app.FastForward(61 * time.Minute)
	app.Settle()

	// The night keeps it back: nothing comes up, nothing sounds.
	if len(app.Notifications) != 0 {
		t.Errorf("%d notifications were shown in the quiet hours, want none", len(app.Notifications))
	}
	if n := countPanels(app); n != 1 {
		t.Errorf("%d windows and panels are open in the quiet hours, want the main window only", n)
	}

	// The night ends at 08:00, and the app says what was held.
	app.FastForward(9 * time.Hour)
	app.Settle()

	if len(app.Notifications) != 1 {
		t.Fatalf("%d notifications were shown after the night, want the one summary", len(app.Notifications))
	}
	n := app.Notifications[0]
	if n.Title != "勿扰时段结束了" {
		t.Errorf("the summary says %q, want 勿扰时段结束了", n.Title)
	}
	if !strings.Contains(n.Body, "喝水") {
		t.Errorf("the summary does not name the reminder it held; it says %q", n.Body)
	}
}

func TestAQuietNightEvenHoldsTheFullScreen(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 22, 30, 0, 0, time.Local))

	makeReminderWith(t, app, "救火", "L3 强制", "fullscreen")
	app.FastForward(61 * time.Minute)
	app.Settle()
	if n := countPanels(app); n != 1 {
		t.Errorf("%d windows and panels are open in the quiet hours, want the full screen held back", n)
	}
}

func TestThePetTurnsOffAndBackOn(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminderWith(t, app, "喝水", "", "desktop_pet")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	if findSurface(app, "id:pet") == nil {
		t.Fatalf("the pet did not come up; the app opened %+v", app.Opened)
	}

	// The settings' switch puts it away.
	app.Press("id:open-settings")
	app.Settle()
	app.Press("id:setting-pet")
	app.Settle()
	pet := findSurface(app, "id:pet")
	if pet == nil {
		t.Fatal("the pet's surface is gone")
	}
	if !hidden(pet) {
		t.Error("the pet stayed up after the switch turned it off")
	}

	// Turning the switch back on does not summon the pet by itself;
	// it waits for the next reminder to come out.
	app.Press("id:setting-pet")
	app.Settle()
	app.Press("id:settings-close")
	app.Settle()
	ws := pet.Window()
	if len(ws) == 0 || ws[len(ws)-1].Action != nsgotest.WindowHide {
		t.Errorf("the pet came up without a reminder; its window commands are %+v", ws)
	}
	makeReminderWith(t, app, "伸个懒腰", "", "desktop_pet")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	ws = pet.Window()
	if len(ws) == 0 || ws[len(ws)-1].Action != nsgotest.WindowShow {
		t.Errorf("the pet did not come back for the next reminder; its window commands are %+v", ws)
	}
}

func TestThePetComesBackWhereItWasDragged(t *testing.T) {
	// A pet never dragged opens at the platform's default spot.
	opts := petOptions(domain.Settings{Pet: true})
	if opts.Frame.Move {
		t.Errorf("an undragged pet's options carry a frame %+v, want none", opts.Frame)
	}

	// One dragged to the desk's far side comes back there, at the
	// pet's own size.
	opts = petOptions(domain.Settings{Pet: true, PetX: 960, PetY: 540})
	if !opts.Frame.Move || opts.Frame.X != 960 || opts.Frame.Y != 540 {
		t.Errorf("the dragged pet's options carry frame %+v, want it placed at (960, 540)", opts.Frame)
	}
	if opts.Width != 200 || opts.Height != 240 {
		t.Errorf("the dragged pet's options size the panel %vx%v, want 200x240", opts.Width, opts.Height)
	}

	// A position left over from a monitor since unplugged — anywhere
	// impossibly far — is let go of, not kept.
	st := domain.Settings{Pet: true, PetX: 60000, PetY: -8000}.Sanitize()
	if st.PetX != 0 || st.PetY != 0 {
		t.Errorf("an impossible position %v sanitized to (%v, %v), want the pet back at its default spot", st.PetX, st.PetX, st.PetY)
	}
}

func TestAPetReminderFallsBackToANotificationWhenThePetIsOff(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	app.PermissionAnswers[core.PermissionNotifications] = core.PermissionGranted

	// The pet is turned off in the settings.
	app.Press("id:open-settings")
	app.Settle()
	app.Press("id:setting-pet")
	app.Settle()
	app.Press("id:settings-close")
	app.Settle()

	makeReminderWith(t, app, "喝水", "", "desktop_pet")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()

	// The reminder reaches the user anyway, as a notification, not
	// into the empty air.
	if len(app.Notifications) != 1 {
		t.Errorf("the pet being off swallowed the reminder; %d notifications are up", len(app.Notifications))
	}
	// Only the main window is up: no pet panel, no card for it.
	if n := countPanels(app); n != 1 {
		t.Errorf("%d windows and panels are open, want the main window only", n)
	}
}

func TestThePetGoesAwayAfterItsAppearance(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminderWith(t, app, "喝水", "", "desktop_pet")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	pet := findSurface(app, "id:pet")
	if pet == nil {
		t.Fatal("the pet did not come out")
	}

	// It leaves on its own after its appearance, not staying on the
	// desk forever.
	app.FastForward(petStay + time.Second)
	app.Settle()
	pet = findSurface(app, "id:pet")
	if !hidden(pet) {
		t.Error("the pet stayed on the desk after its appearance ended")
	}
}

func TestTheFullScreenActsLikeAScreensaver(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminderWith(t, app, "救火", "L3 强制", "fullscreen")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	full := findSurface(app, "id:fullscreen")
	if full == nil {
		t.Fatal("the full screen did not come up")
	}
	if !tookScreen(full) {
		t.Errorf("the full screen did not cover the screen; its window commands are %+v", full.Window())
	}
	// Its two big buttons still answer, and put the screen away.
	full.Press("id:fullscreen-done")
	app.Settle()
	// Closing the full screen destroys its surface; only the main
	// window is left.
	if n := countPanels(app); n != 1 {
		t.Errorf("%d windows and panels are open after 完成, want the main window only", n)
	}
}

// The takeover must be display-sized from its first frame, not the main
// window's size: the native full-screen request can arrive too early for
// the window to claim a monitor.
func TestTheFullScreenOpensAtTheWholeDisplaySize(t *testing.T) {
	const displayW, displayH = 1920, 1080
	clock := core.NewManualClock(time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	app := nsgotest.StartApp(t, App, nsgotest.Clock(clock),
		nsgotest.Environment(core.Environment{
			OS: core.OSWindows,
			Displays: []core.DisplayInfo{{
				ID:   "display-1",
				Main: true,
				Frame: core.Bounds{
					Origin: core.Point{X: 0, Y: 0},
					Size:   core.Size{Width: displayW, Height: displayH},
				},
				VisibleFrame: core.Bounds{
					Origin: core.Point{X: 0, Y: 0},
					Size:   core.Size{Width: displayW, Height: displayH - 40},
				},
			}},
		}))
	app.Resize(1200, 800)
	app.Settle()

	makeReminderWith(t, app, "救火", "L3 强制", "fullscreen")
	app.FastForward(60*time.Minute + 2*time.Second)
	app.Settle()
	full := findSurface(app, "id:fullscreen")
	if full == nil {
		t.Fatal("the full screen did not come up")
	}
	frame := full.Config().Frame
	if !frame.Move || frame.Width != displayW || frame.Height != displayH {
		t.Errorf("the full screen opened at %+v, want the whole %dx%d display", frame, displayW, displayH)
	}
	if !tookScreen(full) {
		t.Errorf("the full screen did not ask for native full screen; its window commands are %+v", full.Window())
	}
}
