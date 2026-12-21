package scheduler

import (
	"testing"
	"time"

	"github.com/simpleremind/app/internal/domain"
)

// daily is a reminder that fires every day at a time.
func daily(id string, at time.Time, clock string) domain.Reminder {
	return domain.Reminder{
		ID:      id,
		Title:   id,
		Rule:    domain.RuleSpec{Kind: domain.KindDaily, ByTimes: []string{clock}},
		Enabled: true,
	}
}

func TestARepeatingReminderComesBack(t *testing.T) {
	// A rule that fires every day does not stop after its first firing.
	now := time.Now()
	s := New()
	s.Sync([]domain.Reminder{daily("r", now, "09:00")}, now)

	due := s.Due(now.Add(24 * time.Hour))
	if len(due) != 1 {
		t.Fatalf("%d reminders were due, want one", len(due))
	}
	// It is queued again for the next day.
	if s.Pending() != 1 {
		t.Errorf("%d reminders are pending, want one", s.Pending())
	}
	next, ok := s.Next()
	if !ok {
		t.Fatal("no next time, want one")
	}
	if !next.After(now.Add(24 * time.Hour)) {
		t.Errorf("the next time is %v, want one after the firing", next)
	}
}

func TestARepeatingReminderFiresOnceEachTime(t *testing.T) {
	// The bug this guards against: a repeating rule that is re-queued
	// at the moment it fires would fire again at once, every tick.
	now := time.Now()
	s := New()
	s.Sync([]domain.Reminder{daily("r", now, "09:00")}, now)

	// The clock passes the firing time.
	due := s.Due(now.Add(24 * time.Hour))
	if len(due) != 1 {
		t.Fatalf("%d reminders were due, want one", len(due))
	}
	// Asking again at the same moment gives nothing: it is queued for
	// the next day, not for now.
	if again := s.Due(now.Add(24 * time.Hour)); len(again) != 0 {
		t.Errorf("%d reminders were due again, want none", len(again))
	}
}

func TestARepeatingReminderIsQueuedAtItsNextFiring(t *testing.T) {
	now := time.Now()
	s := New()
	s.Sync([]domain.Reminder{daily("r", now, "09:00")}, now)

	at, ok := s.Next()
	if !ok {
		t.Fatal("no next time, want one")
	}
	// The next firing is at nine the next morning, because nine has
	// already passed today.
	want, ok := domain.RuleSpec{Kind: domain.KindDaily, ByTimes: []string{"09:00"}}.Next(now)
	if !ok {
		t.Fatal("the rule does not fire, want one")
	}
	if !at.Equal(want) {
		t.Errorf("the next time is %v, want %v", at, want)
	}
}

func TestAPausedRepeatingReminderIsNotDue(t *testing.T) {
	now := time.Now()
	r := daily("r", now, "09:00")
	r.Enabled = false
	s := New()
	s.Sync([]domain.Reminder{r}, now)

	if due := s.Due(now.Add(48 * time.Hour)); len(due) != 0 {
		t.Errorf("%d reminders were due, want none", len(due))
	}
}

func TestARuleThatEndsStopsComingBack(t *testing.T) {
	// A rule with an end fires up to that end and then is quiet.
	now := time.Now()
	end := now.Add(25 * time.Hour)
	r := daily("r", now, "09:00")
	r.Rule.EndAt = &end
	s := New()
	s.Sync([]domain.Reminder{r}, now)

	if due := s.Due(now.Add(24 * time.Hour)); len(due) != 1 {
		t.Fatalf("%d reminders were due, want one", len(due))
	}
	// After the end, nothing is queued.
	if s.Pending() != 0 {
		t.Errorf("%d reminders are pending, want none", s.Pending())
	}
	if due := s.Due(now.Add(72 * time.Hour)); len(due) != 0 {
		t.Errorf("%d reminders were due past the end, want none", len(due))
	}
}

func TestAFiredRepeatingReminderStillComesBack(t *testing.T) {
	// A repeating rule that has fired once is not done: it fires again.
	now := time.Now()
	r := daily("r", now, "09:00")
	r.FiredAt = now
	s := New()
	s.Sync([]domain.Reminder{r}, now)

	if s.Pending() != 1 {
		t.Errorf("%d reminders are pending, want one", s.Pending())
	}
}

func TestTheSchedulerAndTheRuleAgree(t *testing.T) {
	// The scheduler's next time and the rule's next firing are the same
	// moment: the preview and the trigger cannot disagree.
	now := time.Now()
	r := daily("r", now, "09:00")
	s := New()
	s.Sync([]domain.Reminder{r}, now)

	at, ok := s.Next()
	if !ok {
		t.Fatal("no next time, want one")
	}
	want, ok := r.Rule.Next(now)
	if !ok {
		t.Fatal("the rule does not fire, want one")
	}
	if !at.Equal(want) {
		t.Errorf("the scheduler waits for %v but the rule fires at %v", at, want)
	}
}

func TestTheDueMomentIsTheOneTheReminderWasQueuedFor(t *testing.T) {
	// The moment a reminder was promised is the moment it was queued
	// for, not the moment the app happened to notice it was due.
	now := time.Now()
	s := New()
	s.Sync([]domain.Reminder{daily("r", now, "09:00")}, now)

	queued, ok := s.Next()
	if !ok {
		t.Fatal("no next time, want one")
	}
	// The app was busy: the clock passes the firing by an hour.
	due := s.DueAt(queued.Add(time.Hour))
	if len(due) != 1 {
		t.Fatalf("%d reminders were due, want one", len(due))
	}
	if !due[0].At.Equal(queued) {
		t.Errorf("the reminder was due at %v, want %v", due[0].At, queued)
	}
	if due[0].Reminder.ID != "r" {
		t.Errorf("the reminder is %q, want r", due[0].Reminder.ID)
	}
}

func TestDueAndDueAtAgree(t *testing.T) {
	// Asking takes the reminder away, so the two are asked of two
	// schedulers that hold the same reminder.
	now := time.Now()
	one, two := New(), New()
	list := []domain.Reminder{daily("r", now, "09:00")}
	one.Sync(list, now)
	two.Sync(list, now)

	due := one.Due(now.Add(24 * time.Hour))
	firing := two.DueAt(now.Add(24 * time.Hour))
	if len(due) != len(firing) {
		t.Fatalf("%d reminders were due and %d firings, want the same", len(due), len(firing))
	}
	for i := range due {
		if due[i].ID != firing[i].Reminder.ID {
			t.Errorf("the %dth reminder is %q and %q, want the same", i, due[i].ID, firing[i].Reminder.ID)
		}
	}
}
