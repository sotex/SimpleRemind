// Package app wires the parts together and draws the windows.
//
// It is the only package that knows how a reminder looks on screen; the
// model, the store and the scheduler know nothing of it.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/simpleremind/app/internal/domain"
	"github.com/simpleremind/app/internal/platform"
	"github.com/simpleremind/app/internal/scheduler"
	"github.com/simpleremind/app/internal/store"
)

// The filters the sidebar offers.
const (
	filterAll     = "all"
	filterEnabled = "enabled"
	filterPaused  = "paused"
	filterFired   = "fired"
)

// diag appends a line to a log in the data dir when the app runs with
// SIMPLEREMIND_DIAG set. It chases reports that a click does nothing in
// the real window, which nsgotest cannot see: it presses nodes by ID,
// never through the real pixel hit test.
func (s *state) diag(format string, args ...any) {
	if os.Getenv("SIMPLEREMIND_DIAG") == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(platform.DataDir(s.app), "diag.log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, s.now().Format("15:04:05.000")+" "+format+"\n", args...)
}

// The identifiers the app's own notifications carry, so a press or a
// button tells which reminder it belongs to.
const (
	notificationPrefix = "reminder:"
	actionSnooze       = "snooze"
	actionDone         = "done"
)

// banner is the notice the window shows across its top.
type banner struct {
	Title string
	Body  string
	// Tone is info, warn or error.
	Tone string
}

// state is what the app's windows share.
type state struct {
	app   *core.Scope
	store *store.Store
	sched *scheduler.Scheduler
	// profile is the platform the app is on: which channels work here,
	// and whether the desktop can start the app at login.
	profile           platform.Profile
	launchAtLogin     *core.Signal[bool]
	notificationState *core.Signal[string]
	// selftestStatus is the in-place result of the notification
	// self-test, shown in the system panel. It deliberately does not
	// use the top banner: the banner's close button sits where the
	// settings' own close button is, and a notice there made the
	// settings impossible to leave.
	selftestStatus *core.Signal[string]

	// reminders is every reminder, in the order the list shows them.
	reminders *core.Signal[[]domain.Reminder]
	// filter is which of them the list shows.
	filter *core.Signal[string]
	// selected is the reminder the detail panel shows.
	selected *core.Signal[string]
	// editing is the reminder being edited: nothing for none, "new" for
	// one being made, the reminder's id for one being changed.
	editing *core.Signal[string]
	// draft is the reminder being edited, the form's fields bound to.
	draft *core.Signal[domain.Reminder]
	// paused holds every reminder back until it is lifted.
	paused *core.Signal[bool]
	// banner is the notice at the top of the window.
	banner *core.Signal[banner]
	// settings is what the app does for every reminder: the default
	// strength and the quiet hours.
	settings *core.Signal[domain.Settings]
	// held are the firings the quiet hours kept back, for the summary
	// when the night ends.
	held []missedFiring
	// wasQuiet is whether the last tick was inside the quiet hours, so
	// that the tick that leaves them can tell.
	wasQuiet bool
	// cardContent, hudContent and fullContent are what the channel
	// panels show; petMood is what the pet is doing.
	cardContent *core.Signal[cardData]
	hudContent  *core.Signal[hudData]
	fullContent *core.Signal[fullData]
	petMood     *core.Signal[petMood]
	// petFrame ticks about twice a second to step the pet's frames:
	// the pet animates by switching bitmaps, one per tick.
	petFrame *core.Signal[int]
	// petAnimArmed says the frame cycle is running; it stops whenever
	// the pet is hidden or turned off, and ensurePet arms it again.
	petAnimArmed bool
	// petShowSeq counts appearances: a pending hide timer only acts on
	// the appearance that armed it, so a new firing cannot be cut short
	// by an old one's timer.
	petShowSeq int
	// petSavedX/Y is where the pet was last written to the settings, so
	// the animation tick saves a native drag only once it really moved.
	petSavedX, petSavedY core.Points
	// petConstrained says the pet panel has already been told never to
	// resize or maximize; a double-click on its drag handle must not
	// zoom it over the whole desktop.
	petConstrained bool
	// fullArmed says the full-screen window has already taken the
	// screen, so its content does not take it again on a rebuild.
	fullArmed bool
	// settingsOpen says the settings pane is up in the right column.
	settingsOpen *core.Signal[bool]
	// calendarOpen says the calendar pane is up in the right column.
	calendarOpen *core.Signal[bool]
	// calendars are the calendars the rule engine can ask about.
	calendars *core.Signal[[]domain.Calendar]
	// selectedCalendar is the calendar whose days the pane shows.
	selectedCalendar *core.Signal[string]
	// newCalendarDate and newCalendarLabel are the day being added to
	// the selected calendar.
	newCalendarDate  *core.Signal[string]
	newCalendarLabel *core.Signal[string]
	// smartInput is the phrase or expression typed into the editor's
	// quick input; parsedRules are the readings the parser found.
	smartInput  *core.Signal[string]
	parsedRules *core.Signal[[]parsedRule]
	// editorScrollAt is where the editor's scroll view last sat, and
	// editorScrollFor the reminder being edited when it did. The editor
	// rebuilds wholesale each time a field changes, and a fresh scroll
	// view starts at the top; these bring it back to where the user
	// was. Plain fields, not signals: writing a signal here would
	// rebuild the editor again for nothing.
	editorScrollAt  core.Point
	editorScrollFor string	// transferText is the JSON shown by export and read by import
	// in the settings pane; transferStatus reports what the last
	// such action did, next to the buttons.
	transferText   *core.Signal[string]
	transferStatus *core.Signal[string]
	// cardPanel, hudPanel, fullPanel and petPanel are the windows the
	// channels keep open, each under its own key.
	cardPanel *desktop.Window
	hudPanel  *desktop.Window
	fullPanel *desktop.Window
	petPanel  *desktop.Window
	// askedPermission says the app has already asked the system for
	// permission to show notifications.
	askedPermission bool
	// escalateAfter is how long a card waits before it grows into the
	// full screen, when the reminder is allowed to. The tests make it
	// short; the user gets a minute.
	escalateAfter time.Duration
}

// newState opens the store and reads what is in it.
func newState(app *core.Scope) (*state, error) {
	path := storePath(app)
	s, err := store.Open(path)
	if err != nil {
		return nil, err
	}
	st := &state{
		app:               app,
		store:             s,
		sched:             scheduler.New(),
		profile:           platform.Detect(app),
		launchAtLogin:     core.NewSignal(app, false),
		notificationState: core.NewSignal(app, "尚未询问"),
		// The list and the draft hold slices and structs that are not
		// comparable, so their signals always tell their readers that
		// something changed.
		reminders:        core.NewSignalFunc(app, []domain.Reminder(nil), func(a, b []domain.Reminder) bool { return false }),
		draft:            core.NewSignalFunc(app, domain.Reminder{}, func(a, b domain.Reminder) bool { return false }),
		banner:           core.NewSignalFunc(app, banner{}, func(a, b banner) bool { return false }),
		settings:         core.NewSignal(app, domain.DefaultSettings()),
		cardContent:      core.NewSignalFunc(app, cardData{}, func(a, b cardData) bool { return false }),
		hudContent:       core.NewSignalFunc(app, hudData{}, func(a, b hudData) bool { return false }),
		fullContent:      core.NewSignalFunc(app, fullData{}, func(a, b fullData) bool { return false }),
		petMood:          core.NewSignalFunc(app, petMood{Mood: "idle"}, func(a, b petMood) bool { return false }),
		petFrame:         core.NewSignal(app, 0),
		settingsOpen:     core.NewSignal(app, false),
		calendarOpen:     core.NewSignal(app, false),
		calendars:        core.NewSignalFunc(app, []domain.Calendar(nil), func(a, b []domain.Calendar) bool { return false }),
		selectedCalendar: core.NewSignal(app, ""),
		newCalendarDate:  core.NewSignal(app, ""),
		newCalendarLabel: core.NewSignal(app, ""),
		smartInput:       core.NewSignal(app, ""),
		parsedRules:      core.NewSignalFunc(app, []parsedRule(nil), func(a, b []parsedRule) bool { return false }),
		transferText:     core.NewSignal(app, ""),
		transferStatus:   core.NewSignal(app, ""),
		selftestStatus:   core.NewSignal(app, ""),
		filter:           core.NewSignal(app, filterAll),
		selected:         core.NewSignal(app, ""),
		editing:          core.NewSignal(app, ""),
		paused:           core.NewSignal(app, false),
		// A card waits a minute before it takes the screen, if the
		// reminder is allowed to.
		escalateAfter: time.Minute,
	}
	st.loadSettings()
	if err := s.EnsureBuiltinCalendars(); err != nil {
		return nil, err
	}
	st.reloadCalendars()
	list, err := s.ListReminders()
	if err != nil {
		return nil, err
	}
	domain.SortReminders(list)
	st.reminders.Set(list)
	st.sched.Sync(list, st.now())
	// Read the platform's own state: whether it starts the app at login,
	// and whether it will let the app show notifications. Both answer
	// through a callback, so the window fills them in when they arrive.
	platform.LaunchAtLogin(app, st.launchAtLogin.Set)
	platform.NotificationPermission(app, func(p core.NotificationPermission) {
		st.notificationState.Set(platform.NotificationPermissionText(p))
	})
	st.diag("startup: data dir=%s", path)
	return st, nil
}

// now is the current moment, as the app's clock has it.
//
// The app never reads the machine's clock for itself: what it shows,
// what it schedules and what it fires all come from the one clock the
// platform gives it, so they cannot disagree.
func (s *state) now() time.Time { return platform.Now(s.app) }

// reload reads every reminder from the file and tells the app.
func (s *state) reload() {
	list, err := s.store.ListReminders()
	if err != nil {
		s.showBanner("读取提醒失败", err.Error(), "error")
		return
	}
	domain.SortReminders(list)
	s.reminders.Set(list)
	s.sched.Sync(list, s.now())
	s.updateBadge()
}

// all is every reminder.
func (s *state) all() []domain.Reminder { return s.reminders.Get() }

// visible is the reminders the list shows under the filter.
func (s *state) visible() []domain.Reminder {
	filter := s.filter.Get()
	var list []domain.Reminder
	for _, r := range s.all() {
		switch filter {
		case filterEnabled:
			if r.Enabled && r.FiredAt.IsZero() {
				list = append(list, r)
			}
		case filterPaused:
			if !r.Enabled {
				list = append(list, r)
			}
		case filterFired:
			if !r.FiredAt.IsZero() {
				list = append(list, r)
			}
		default:
			list = append(list, r)
		}
	}
	return list
}

// counts are how many reminders each filter holds.
func (s *state) counts() map[string]int {
	counts := map[string]int{filterAll: 0, filterEnabled: 0, filterPaused: 0, filterFired: 0}
	for _, r := range s.all() {
		counts[filterAll]++
		switch {
		case !r.FiredAt.IsZero():
			counts[filterFired]++
		case r.Enabled:
			counts[filterEnabled]++
		default:
			counts[filterPaused]++
		}
	}
	return counts
}

// find is the reminder with the id.
func (s *state) find(id string) (domain.Reminder, bool) {
	for _, r := range s.all() {
		if r.ID == id {
			return r, true
		}
	}
	return domain.Reminder{}, false
}

// selectedReminder is the reminder the detail panel shows.
func (s *state) selectedReminder() (domain.Reminder, bool) {
	return s.find(s.selected.Get())
}

// newReminder opens the editor on a reminder being made: an hour from
// now, enabled, reaching the user by a system notification, allowed to
// interrupt as far as the settings let a new reminder.
func (s *state) newReminder() {
	at := s.now().Add(time.Hour).Truncate(time.Minute)
	s.draft.Set(domain.Reminder{
		ID:       s.newID(),
		Title:    "",
		Note:     "",
		Rule:     domain.RuleSpec{Kind: domain.KindOnce, At: at.UTC()},
		Channels: []string{"system_notification", "notification_actions"},
		MaxLevel: s.settings.Get().DefaultMaxLevel,
		Enabled:  true,
	})
	s.editing.Set("new")
	s.selected.Set("")
}

// edit opens the editor on a reminder being changed.
func (s *state) edit(id string) {
	r, ok := s.find(id)
	if !ok {
		return
	}
	s.draft.Set(r)
	s.editing.Set(id)
}

// cancelEdit closes the editor without saving.
func (s *state) cancelEdit() {
	s.editing.Set("")
	s.forgetEditorScroll()
}

// saveDraft writes the reminder being edited.
func (s *state) saveDraft() {
	d := s.draft.Get()
	if strings.TrimSpace(d.Title) == "" {
		s.showBanner("还差一个标题", "提醒需要一个名字。", "warn")
		return
	}
	if err := validateRule(d.Rule); err != "" {
		s.showBanner("还差一个时间", err, "warn")
		return
	}
	if len(d.Channels) == 0 {
		s.showBanner("还差一个提醒方式", "选一种它提醒你的方式。", "warn")
		return
	}
	now := s.now()
	if d.CreatedAt.IsZero() {
		d.CreatedAt = now
	}
	d.UpdatedAt = now
	// A reminder that was given a new moment has not fired yet.
	d.FiredAt = time.Time{}
	d.Rule.At = d.Rule.At.UTC()

	if err := s.store.SaveReminder(d); err != nil {
		s.showBanner("保存失败", err.Error(), "error")
		return
	}
	s.editing.Set("")
	s.selected.Set(d.ID)
	s.forgetEditorScroll()
	s.reload()
	s.showBanner("已保存", d.Title, "info")
}

// deleteReminder removes a reminder.
func (s *state) deleteReminder(id string) {
	r, ok := s.find(id)
	if !ok {
		return
	}
	if err := s.store.DeleteReminder(id); err != nil {
		s.showBanner("删除失败", err.Error(), "error")
		return
	}
	s.sched.Remove(id)
	if s.selected.Get() == id {
		s.selected.Set("")
	}
	if s.editing.Get() == id {
		s.editing.Set("")
		s.forgetEditorScroll()
	}
	s.reload()
	s.showBanner("已删除", r.Title, "info")
}

// toggle turns a reminder on or off.
func (s *state) toggle(id string, on bool) {
	r, ok := s.find(id)
	if !ok {
		return
	}
	r.Enabled = on
	r.UpdatedAt = s.now()
	if err := s.store.SaveReminder(r); err != nil {
		s.showBanner("保存失败", err.Error(), "error")
		return
	}
	s.sched.Upsert(r, s.now())
	s.reload()
}

// toggleAll turns every reminder on or off.
func (s *state) toggleAll(on bool) {
	for _, r := range s.all() {
		if r.Enabled == on {
			continue
		}
		r.Enabled = on
		r.UpdatedAt = s.now()
		if err := s.store.SaveReminder(r); err != nil {
			s.showBanner("保存失败", err.Error(), "error")
			return
		}
	}
	s.reload()
}

// setPaused holds every reminder back, or lets them go.
func (s *state) setPaused(paused bool) {
	s.paused.Set(paused)
	s.updateBadge()
}

// fire delivers a reminder now.
//
// The moment is the one the reminder was queued for, which the scheduler
// knows and the app does not have to guess.
//
// Each channel the reminder names delivers at the quieter of what the
// channel does and what the reminder is allowed; inside the quiet hours
// anything louder than silence is held for the summary when the night
// ends.
//
// A test fire shows the reminder without marking it done, so that the
// user can see what it looks like and the reminder still comes.
//
// A repeating rule is not done when it fires: it comes back at its next
// firing, and the time it last fired is written down rather than used
// to stop it.
func (s *state) fire(r domain.Reminder, at time.Time, test bool) {
	now := s.now()
	late := !at.IsZero() && now.After(at.Add(time.Minute))

	title := r.Title
	body := r.Note
	if body == "" {
		body = domain.FormatMoment(s.now(), at)
	}

	channels := r.Channels
	if len(channels) == 0 {
		channels = []string{"system_notification"}
	}
	// A channel the platform cannot deliver becomes a notification, so
	// that a reminder still reaches the user when they move the same
	// data file from Windows to a Wayland desktop, for example.
	channels = s.profile.ResolveChannels(channels)

	settings := s.settings.Get()
	delivered, held := 0, 0
	deliveredBy := ""
	for _, id := range channels {
		ch, ok := domain.ChannelByID(id)
		if !ok {
			continue
		}
		if settings.DeliveryFor(ch, r, now) == domain.Hold {
			held++
			continue
		}
		if s.deliver(id, r, at, title, body, late) {
			delivered++
			if deliveredBy == "" {
				deliveredBy = id
			}
		}
	}

	if test {
		return
	}

	if held > 0 {
		s.holdFiring(r, at, now)
	}

	// The reminder has been delivered where it was allowed. A one-time
	// rule is done; a repeating one is not.
	r.FiredAt = now
	r.UpdatedAt = now
	if err := s.store.SaveReminder(r); err != nil {
		s.showBanner("记录失败", err.Error(), "error")
	}
	status := store.StatusFired
	switch {
	case delivered == 0 && held > 0:
		status = store.StatusSkipped
	case late:
		status = store.StatusMissed
	}
	s.recordOccurrenceIn(r, at, now, status, deliveredBy)
	if r.Rule.IsRepeating() {
		// It comes back at its next firing.
		s.sched.Upsert(r, now)
	} else {
		s.sched.Remove(r.ID)
	}
	s.reload()
}

// deliver sends a reminder through one channel, and says whether it
// went. A channel that delivers nothing on its own — the badge counts
// what is waiting — reports true all the same.
func (s *state) deliver(id string, r domain.Reminder, at time.Time, title, body string, late bool) bool {
	switch id {
	case "system_notification", "notification_actions":
		// The buttons ride on the notification itself: a second
		// notification would only replace the first.
		s.askPermission()
		note := platform.Notification{
			ID:    s.notificationID(r, at),
			Title: title,
			Body:  body,
		}
		if r.HasChannel("notification_actions") {
			note.Actions = []platform.Action{
				{ID: actionSnooze, Title: "推迟 10 分钟"},
				{ID: actionDone, Title: "完成"},
			}
		}
		if err := platform.ShowNotification(s.app, note); err != nil {
			s.showBanner("通知没有发出", err.Error(), "error")
			return false
		}
		return true
	case "app_toast":
		tone := "info"
		if late {
			tone = "warn"
		}
		s.showBanner(title, body, tone)
		return true
	case "desktop_card":
		s.showCard(r, at, title, body)
		return true
	case "hud":
		s.showHUD(title, body)
		return true
	case "fullscreen":
		s.showFullscreen(r, at, title, body)
		return true
	case "desktop_pet":
		// A pet turned off delivers nothing of its own: the reminder
		// goes to the user as a notification instead, rather than
		// into the empty air while the app claims it was delivered.
		if !s.settings.Get().Pet {
			s.diag("pet off; %s falls back to a notification", r.ID)
			return s.deliver("system_notification", r, at, title, body, late)
		}
		s.petAlert(r, title, body)
		return true
	case "badge":
		// The badge counts what is waiting; the scheduler keeps it in
		// step rather than a fire.
		return true
	}
	return false
}

// notificationID is the name the app gives a notification.
//
// The system replaces a notification that has the same name as one it
// already shows, so a repeating rule's notifications are named after the
// moment they are for. Without that, the second day of a daily reminder
// would silently take the place of the first, and the user would never
// see it.
func (s *state) notificationID(r domain.Reminder, at time.Time) string {
	if !r.Rule.IsRepeating() {
		return notificationPrefix + r.ID
	}
	return notificationPrefix + r.ID + "@" + strconv.FormatInt(at.Unix(), 36)
}

// reminderIDFromNotification reads the reminder back out of a notification
// name.
//
// A repeating rule's notification carries the moment it was for, so that
// two firings do not take each other's place. That suffix is not part of
// the reminder's id and has to come off before the reminder is looked up.
func reminderIDFromNotification(name string) string {
	id := strings.TrimPrefix(name, notificationPrefix)
	if at := strings.LastIndex(id, "@"); at >= 0 {
		id = id[:at]
	}
	return id
}

// firesAt is the moment a reminder fires at, for a reminder shown to the
// user outside the scheduler's own firing.
//
// A one-time rule names its moment. A repeating rule does not, so the
// moment is the next one it will fire at.
func (s *state) firesAt(r domain.Reminder, now time.Time) time.Time {
	if at := r.Rule.Moment(); !at.IsZero() {
		return at
	}
	if at, ok := r.Rule.Next(now); ok {
		return at
	}
	return time.Time{}
}

// snooze puts a reminder off for a while.
//
// A one-time reminder moves to a new moment. A repeating one keeps its
// rule and skips the firing that is coming: the rule itself would bring
// it back tomorrow, and moving the whole rule would change what it
// means.
func (s *state) snooze(id string, by time.Duration) {
	r, ok := s.find(id)
	if !ok {
		return
	}
	now := s.now()
	if r.Rule.IsRepeating() {
		s.skipNext(r, by)
		return
	}
	r.Rule.At = now.Add(by).UTC()
	r.FiredAt = time.Time{}
	r.Enabled = true
	r.UpdatedAt = now
	if err := s.store.SaveReminder(r); err != nil {
		s.showBanner("推迟失败", err.Error(), "error")
		return
	}
	if err := s.store.RecordOccurrence(store.Occurrence{
		ID:          s.newID(),
		ReminderID:  id,
		ScheduledAt: r.Rule.Moment(),
		Status:      store.StatusSnoozed,
	}); err != nil {
		s.showBanner("记录失败", err.Error(), "error")
	}
	s.sched.Upsert(r, now)
	s.reload()
	s.showBanner("已推迟", domain.FormatMoment(now, r.Rule.Moment()), "info")
}

// skipNext puts off the firing of a repeating rule that is coming.
//
// The rule is not changed: it fires again at its next time after the
// one that was skipped.
func (s *state) skipNext(r domain.Reminder, by time.Duration) {
	now := s.now()
	next, ok := r.Rule.Next(now)
	if !ok {
		s.showBanner("这条规则不再触发", "", "warn")
		return
	}
	// The firing that was coming is the one after the next time: the
	// rule waits until then, and the skipped one is written down.
	after := next
	for i := 0; i < 1000; i++ {
		later, ok := r.Rule.Next(after)
		if !ok {
			break
		}
		after = later
		if later.After(next.Add(by)) {
			break
		}
	}
	if err := s.store.RecordOccurrence(store.Occurrence{
		ID:          s.newID(),
		ReminderID:  r.ID,
		ScheduledAt: next,
		Status:      store.StatusSnoozed,
	}); err != nil {
		s.showBanner("记录失败", err.Error(), "error")
	}
	r.UpdatedAt = now
	if err := s.store.SaveReminder(r); err != nil {
		s.showBanner("推迟失败", err.Error(), "error")
		return
	}
	// The rule waits until after the moment it would have fired.
	until := next.Add(by)
	s.sched.Upsert(r, until)
	s.reload()
	s.showBanner("已推迟这一次", domain.FormatMoment(now, next), "info")
}

// complete marks a reminder as dealt with. A one-time rule is done for
// good and goes to sleep; a repeating one has only had this round of it
// answered — the rule itself stays on, and its next firing keeps its
// place.
func (s *state) complete(id string) {
	r, ok := s.find(id)
	if !ok {
		return
	}
	r.FiredAt = s.now()
	r.UpdatedAt = s.now()
	repeating := r.Rule.IsRepeating()
	if !repeating {
		r.Enabled = false
	}
	if err := s.store.SaveReminder(r); err != nil {
		s.showBanner("保存失败", err.Error(), "error")
		return
	}
	if !repeating {
		s.sched.Remove(id)
	}
	s.reload()
}

// showBanner puts a notice at the top of the window.
func (s *state) showBanner(title, body, tone string) {
	s.banner.Set(banner{Title: title, Body: body, Tone: tone})
}

// askPermission asks the system to let the app show notifications. It
// asks once, the first time a reminder needs one, so that the app does
// not greet the user with a prompt before it has anything to say.
func (s *state) askPermission() {
	if s.askedPermission {
		return
	}
	s.askedPermission = true
	platform.RequestNotificationPermission(s.app, func(core.NotificationPermission) {})
}

// onNotificationAction is what the user chose in a notification: the
// "推迟" or "完成" button.
func (s *state) onNotificationAction(r platform.ActionResponse) {
	id := reminderIDFromNotification(r.NotificationID)
	if id == "" {
		return
	}
	switch r.ActionID {
	case actionSnooze:
		s.snooze(id, 10*time.Minute)
	case actionDone:
		s.complete(id)
	}
}

// onNotificationPress is the user clicking a notification: the app comes
// up with the reminder it was about.
func (s *state) onNotificationPress(id string) {
	s.diag("notification press %q", id)
	if rid := reminderIDFromNotification(id); rid != "" {
		s.selected.Set(rid)
	}
	s.showMainWindow()
}

// clearBanner takes the notice away.
func (s *state) clearBanner() {
	s.banner.Set(banner{})
}

// updateBadge puts the number of reminders waiting on the app's icon.
func (s *state) updateBadge() {
	pending := s.sched.Pending()
	if s.paused.Get() {
		pending = 0
	}
	platform.SetBadge(s.app, pending)
}

// tick fires what is due, and keeps the badge and the tray in step. It
// also watches the quiet hours, so that the tick that leaves the night
// can say what was held back in it.
func (s *state) tick(now time.Time) {
	s.watchQuietHours(now)
	if s.paused.Get() {
		return
	}
	due := s.sched.DueAt(now)
	for _, f := range due {
		s.fire(f.Reminder, f.At, false)
	}
	s.updateBadge()
}

// newID is a new reminder's or occurrence's identifier.
func (s *state) newID() string {
	return strconv.FormatInt(s.now().UnixNano(), 36) + "-" + strconv.FormatInt(nextSeq(), 36)
}

// nextSeq counts the identifiers made in a run, so that two of them in
// the same nanosecond do not share one.
var seq int64

func nextSeq() int64 {
	seq++
	return seq
}
