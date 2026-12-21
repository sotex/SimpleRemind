package scheduler

import (
	"testing"
	"time"

	"github.com/simpleremind/app/internal/domain"
)

func once(id string, at time.Time) domain.Reminder {
	return domain.Reminder{
		ID:      id,
		Title:   id,
		Rule:    domain.RuleSpec{Kind: domain.KindOnce, At: at},
		Enabled: true,
	}
}

func TestDueTakesWhatIsDue(t *testing.T) {
	now := time.Now()
	s := New()
	s.Sync([]domain.Reminder{
		once("past", now.Add(-time.Minute)),
		once("now", now),
		once("future", now.Add(time.Hour)),
	}, now)

	due := s.Due(now)
	if len(due) != 2 {
		t.Fatalf("%d reminders were due, want 2", len(due))
	}
	// The soonest comes first.
	if due[0].ID != "past" || due[1].ID != "now" {
		t.Errorf("the due reminders were %s and %s, want past and now", due[0].ID, due[1].ID)
	}
	// A reminder that fired does not fire again.
	if again := s.Due(now); len(again) != 0 {
		t.Errorf("%d reminders were due again, want none", len(again))
	}
	if s.Pending() != 1 {
		t.Errorf("%d reminders are pending, want 1", s.Pending())
	}
}

func TestDisabledRemindersAreNotDue(t *testing.T) {
	now := time.Now()
	disabled := once("off", now.Add(-time.Minute))
	disabled.Enabled = false
	s := New()
	s.Sync([]domain.Reminder{disabled}, now)

	if due := s.Due(now); len(due) != 0 {
		t.Errorf("%d reminders were due, want none", len(due))
	}
}

func TestAMissedReminderIsStillDue(t *testing.T) {
	// The app was closed when the reminder was due. The user is owed
	// it, late rather than not at all.
	now := time.Now()
	s := New()
	s.Sync([]domain.Reminder{once("missed", now.Add(-time.Hour))}, now)

	due := s.Due(now)
	if len(due) != 1 || due[0].ID != "missed" {
		t.Fatalf("the due reminders were %v, want the missed one", due)
	}
}

func TestNextIsTheSoonest(t *testing.T) {
	now := time.Now()
	s := New()
	s.Sync([]domain.Reminder{
		once("later", now.Add(2*time.Hour)),
		once("sooner", now.Add(30*time.Minute)),
	}, now)

	at, ok := s.Next()
	if !ok {
		t.Fatal("no next time, want one")
	}
	if !at.Equal(now.Add(30 * time.Minute)) {
		t.Errorf("the next time is %v, want %v", at, now.Add(30*time.Minute))
	}
}

func TestAFiredReminderDoesNotFireAgain(t *testing.T) {
	// The app marks a reminder as fired and reads the file again. If
	// the fired reminder went back into the queue, it would fire over
	// and over.
	now := time.Now()
	r := once("r", now.Add(-time.Minute))
	s := New()
	s.Sync([]domain.Reminder{r}, now)

	if due := s.Due(now); len(due) != 1 {
		t.Fatalf("%d reminders were due, want one", len(due))
	}

	r.FiredAt = now
	s.Sync([]domain.Reminder{r}, now)

	if again := s.Due(now); len(again) != 0 {
		t.Errorf("%d reminders were due again, want none", len(again))
	}
}

func TestAPutOffReminderFiresAgain(t *testing.T) {
	// Putting a reminder off clears the mark that it fired, so that it
	// comes again at its new time.
	now := time.Now()
	r := once("r", now.Add(-time.Minute))
	r.FiredAt = now
	s := New()
	s.Sync([]domain.Reminder{r}, now)

	if due := s.Due(now); len(due) != 0 {
		t.Fatalf("%d reminders were due, want none", len(due))
	}

	r.FiredAt = time.Time{}
	r.Rule.At = now.Add(10 * time.Minute)
	s.Sync([]domain.Reminder{r}, now)

	// It waits for its new time rather than firing at once.
	if due := s.Due(now); len(due) != 0 {
		t.Fatalf("%d reminders were due, want none", len(due))
	}
	due := s.Due(now.Add(11 * time.Minute))
	if len(due) != 1 {
		t.Fatalf("%d reminders were due, want one", len(due))
	}
}

func TestUpsertReplacesTheTime(t *testing.T) {
	now := time.Now()
	s := New()
	s.Sync([]domain.Reminder{once("r", now.Add(time.Hour))}, now)

	moved := once("r", now.Add(2*time.Hour))
	s.Upsert(moved, now)

	at, ok := s.Next()
	if !ok {
		t.Fatal("no next time, want one")
	}
	if !at.Equal(now.Add(2 * time.Hour)) {
		t.Errorf("the next time is %v, want %v", at, now.Add(2*time.Hour))
	}
}
