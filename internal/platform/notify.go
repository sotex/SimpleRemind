package platform

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// Action is a button of a notification.
type Action struct {
	ID    string
	Title string
}

// Notification is a system notification: the app's name for it, its
// text, and the buttons it offers.
type Notification struct {
	ID    string
	Title string
	Body  string
	// Actions are the buttons, in order.
	Actions []Action
	// At, when it is later than now, schedules the notification for then.
	At time.Time
	// Silent shows it without a sound.
	Silent bool
}

// ActionResponse is what the user chose in a notification: which
// notification, and which button of it.
type ActionResponse struct {
	NotificationID string
	ActionID       string
	Text           string
}

// ShowNotification shows a system notification, or schedules it for its
// At.
func ShowNotification(cx *core.Scope, n Notification) error {
	note := core.Notification{
		ID:      n.ID,
		Title:   n.Title,
		Body:    n.Body,
		At:      n.At,
		Silent:  n.Silent,
		Actions: toCoreActions(n.Actions),
	}
	return cx.ShowNotification(note, nil)
}

// toCoreActions are the notification's buttons in NSGo's own shape.
func toCoreActions(actions []Action) []core.NotificationAction {
	if len(actions) == 0 {
		return nil
	}
	out := make([]core.NotificationAction, 0, len(actions))
	for _, a := range actions {
		out = append(out, core.NotificationAction{ID: a.ID, Title: a.Title})
	}
	return out
}

// RequestNotificationPermission asks the system to let the app show
// notifications, and answers with what it says.
func RequestNotificationPermission(cx *core.Scope, done func(core.NotificationPermission)) {
	cx.RequestNotificationPermission(done)
}

// NotificationPermission asks whether the app may show notifications,
// without prompting the user.
func NotificationPermission(cx *core.Scope, done func(core.NotificationPermission)) {
	cx.NotificationPermission(done)
}

// OnNotificationPress runs when the user clicks a notification.
func OnNotificationPress(cx *core.Scope, fn func(id string)) {
	cx.OnNotificationPress(fn)
}

// OnNotificationAction runs when the user chooses a button of a
// notification.
func OnNotificationAction(cx *core.Scope, fn func(ActionResponse)) {
	cx.OnNotificationAction(func(r core.NotificationResponse) {
		fn(ActionResponse{NotificationID: r.NotificationID, ActionID: r.ActionID, Text: r.Text})
	})
}

// CloseNotification takes a notification down.
func CloseNotification(cx *core.Scope, id string) {
	cx.CloseNotification(id)
}
