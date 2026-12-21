// Package scheduler keeps the times at which reminders are due and hands
// the ones that are to the app.
package scheduler

import (
	"sort"
	"sync"
	"time"

	"github.com/simpleremind/app/internal/domain"
)

// entry is a reminder and the moment it is due.
type entry struct {
	reminder domain.Reminder
	at       time.Time
}

// Scheduler holds the next time each reminder fires.
//
// It knows no clock of its own: the app asks it what is due at a moment
// it names. The preview and the trigger therefore ask the same question
// of the same code, and cannot disagree.
type Scheduler struct {
	mu    sync.Mutex
	dueAt map[string]entry
}

// New makes a scheduler with nothing in it.
func New() *Scheduler { return &Scheduler{dueAt: map[string]entry{}} }

// Sync replaces what the scheduler holds with the next time each of the
// reminders fires.
func (s *Scheduler) Sync(list []domain.Reminder, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dueAt = make(map[string]entry, len(list))
	for _, r := range list {
		s.put(r, now)
	}
}

// Upsert sets the time one reminder fires at, or drops it when it fires
// no more.
func (s *Scheduler) Upsert(r domain.Reminder, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.put(r, now)
}

// Remove drops a reminder.
func (s *Scheduler) Remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.dueAt, id)
}

// put is one reminder's entry, when it is due. The caller holds the lock.
//
// A reminder whose moment has passed is still queued: the app was closed
// when it was due, and the user is owed the reminder, late rather than
// not at all.
//
// A reminder that has already fired is not queued again: it has been
// delivered, and putting it back would fire it over and over.
func (s *Scheduler) put(r domain.Reminder, now time.Time) {
	if !r.Enabled {
		delete(s.dueAt, r.ID)
		return
	}
	if !r.FiredAt.IsZero() {
		delete(s.dueAt, r.ID)
		return
	}
	at := r.Rule.Moment()
	if at.IsZero() {
		delete(s.dueAt, r.ID)
		return
	}
	s.dueAt[r.ID] = entry{reminder: r, at: at}
}

// Due takes the reminders whose time has come and removes them from the
// queue: a one-time reminder does not fire again on its own.
func (s *Scheduler) Due(now time.Time) []domain.Reminder {
	s.mu.Lock()
	defer s.mu.Unlock()
	var due []domain.Reminder
	for id, e := range s.dueAt {
		if !e.at.After(now) {
			due = append(due, e.reminder)
			delete(s.dueAt, id)
		}
	}
	sort.Slice(due, func(i, j int) bool { return due[i].Rule.At.Before(due[j].Rule.At) })
	return due
}

// Next is the soonest moment a reminder fires, and whether one does.
func (s *Scheduler) Next() (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var soonest time.Time
	found := false
	for _, e := range s.dueAt {
		if !found || e.at.Before(soonest) {
			soonest, found = e.at, true
		}
	}
	return soonest, found
}

// NextReminder is the reminder that fires soonest, and when it fires.
func (s *Scheduler) NextReminder() (domain.Reminder, time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var soonest domain.Reminder
	var at time.Time
	found := false
	for _, e := range s.dueAt {
		if !found || e.at.Before(at) {
			soonest, at, found = e.reminder, e.at, true
		}
	}
	return soonest, at, found
}

// Pending is how many reminders are waiting to fire.
func (s *Scheduler) Pending() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.dueAt)
}

// PendingAt is the moment each waiting reminder fires, soonest first.
func (s *Scheduler) PendingAt() []time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]time.Time, 0, len(s.dueAt))
	for _, e := range s.dueAt {
		out = append(out, e.at)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}
