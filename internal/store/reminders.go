package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/simpleremind/app/internal/domain"
)

// reminderRow is a reminder as the file holds it: the rule and the
// channels as JSON, the times as Unix milliseconds.
type reminderRow struct {
	ID           string `gorm:"primaryKey;size:64"`
	Title        string `gorm:"size:256;not null"`
	Note         string `gorm:"type:text;not null"`
	Category     string `gorm:"size:64;not null"`
	Tags         string `gorm:"type:text;not null"`
	RuleJSON     string `gorm:"type:text;not null"`
	ChannelsJSON string `gorm:"type:text;not null"`
	MaxLevel     int    `gorm:"not null;default:2"`
	Enabled      bool   `gorm:"not null;default:true"`
	FiredAt      int64  `gorm:"not null"`
	CreatedAt    int64  `gorm:"not null"`
	UpdatedAt    int64  `gorm:"not null"`
}

// TableName is the reminders table's name.
func (reminderRow) TableName() string { return "reminders" }

// occurrenceRow is one time a reminder was due.
type occurrenceRow struct {
	ID          string `gorm:"primaryKey;size:64"`
	ReminderID  string `gorm:"size:64;index;not null"`
	ScheduledAt int64  `gorm:"index;not null"`
	FiredAt     int64  `gorm:"not null"`
	Status      string `gorm:"size:16;not null"`
	Channel     string `gorm:"size:32;not null"`
	RespondedAt int64  `gorm:"not null"`
}

// TableName is the occurrences table's name.
func (occurrenceRow) TableName() string { return "occurrences" }

// Status is how an occurrence ended.
type Status string

const (
	// StatusFired means the reminder reached the user.
	StatusFired Status = "fired"
	// StatusSnoozed means it was put off.
	StatusSnoozed Status = "snoozed"
	// StatusDone means the user dealt with it.
	StatusDone Status = "done"
	// StatusMissed means its time passed while the app was asleep.
	StatusMissed Status = "missed"
	// StatusSkipped means it was not shown, by a quiet hour or a level.
	StatusSkipped Status = "skipped"
	// StatusCancelled means it was called off.
	StatusCancelled Status = "cancelled"
)

// Occurrence is one time a reminder was due.
type Occurrence struct {
	ID          string
	ReminderID  string
	ScheduledAt time.Time
	FiredAt     time.Time
	Status      Status
	Channel     string
	RespondedAt time.Time
}

// ListReminders returns every reminder, in the order the file keeps them.
func (s *Store) ListReminders() ([]domain.Reminder, error) {
	var rows []reminderRow
	if err := s.db.Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("store: listing reminders: %w", err)
	}
	list := make([]domain.Reminder, 0, len(rows))
	for _, row := range rows {
		r, err := row.toDomain()
		if err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, nil
}

// GetReminder returns the reminder with the id.
func (s *Store) GetReminder(id string) (domain.Reminder, error) {
	var row reminderRow
	err := s.db.Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Reminder{}, fmt.Errorf("store: no reminder %q", id)
	}
	if err != nil {
		return domain.Reminder{}, fmt.Errorf("store: reading reminder %q: %w", id, err)
	}
	return row.toDomain()
}

// SaveReminder writes the reminder, replacing what was there.
func (s *Store) SaveReminder(r domain.Reminder) error {
	row, err := reminderFromDomain(r)
	if err != nil {
		return err
	}
	if err := s.db.Save(&row).Error; err != nil {
		return fmt.Errorf("store: saving reminder %q: %w", r.ID, err)
	}
	return nil
}

// DeleteReminder removes the reminder and what it left behind.
func (s *Store) DeleteReminder(id string) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("reminder_id = ?", id).Delete(&occurrenceRow{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&reminderRow{}).Error
	})
	if err != nil {
		return fmt.Errorf("store: deleting reminder %q: %w", id, err)
	}
	return nil
}

// RecordOccurrence writes down that a reminder was due.
func (s *Store) RecordOccurrence(o Occurrence) error {
	row := occurrenceRow{
		ID:          o.ID,
		ReminderID:  o.ReminderID,
		ScheduledAt: unixMilli(o.ScheduledAt),
		FiredAt:     unixMilli(o.FiredAt),
		Status:      string(o.Status),
		Channel:     o.Channel,
		RespondedAt: unixMilli(o.RespondedAt),
	}
	if err := s.db.Save(&row).Error; err != nil {
		return fmt.Errorf("store: writing occurrence %q: %w", o.ID, err)
	}
	return nil
}

// OccurrencesOf returns what happened to a reminder, newest first.
func (s *Store) OccurrencesOf(reminderID string) ([]Occurrence, error) {
	var rows []occurrenceRow
	err := s.db.Where("reminder_id = ?", reminderID).Order("scheduled_at DESC").Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("store: listing occurrences of %q: %w", reminderID, err)
	}
	list := make([]Occurrence, 0, len(rows))
	for _, row := range rows {
		list = append(list, Occurrence{
			ID:          row.ID,
			ReminderID:  row.ReminderID,
			ScheduledAt: fromUnixMilli(row.ScheduledAt),
			FiredAt:     fromUnixMilli(row.FiredAt),
			Status:      Status(row.Status),
			Channel:     row.Channel,
			RespondedAt: fromUnixMilli(row.RespondedAt),
		})
	}
	return list, nil
}

// CleanupOccurrences removes what happened more than the given time ago.
// The app keeps no history to look at, so old rows are only clutter.
func (s *Store) CleanupOccurrences(olderThan time.Time) error {
	err := s.db.Where("scheduled_at < ?", unixMilli(olderThan)).Delete(&occurrenceRow{}).Error
	if err != nil {
		return fmt.Errorf("store: cleaning occurrences: %w", err)
	}
	return nil
}

// toDomain is the row as the app knows it.
func (row reminderRow) toDomain() (domain.Reminder, error) {
	var rule domain.RuleSpec
	if row.RuleJSON != "" {
		if err := json.Unmarshal([]byte(row.RuleJSON), &rule); err != nil {
			return domain.Reminder{}, fmt.Errorf("store: reminder %q has a broken rule: %w", row.ID, err)
		}
	}
	var channels []string
	if row.ChannelsJSON != "" {
		if err := json.Unmarshal([]byte(row.ChannelsJSON), &channels); err != nil {
			return domain.Reminder{}, fmt.Errorf("store: reminder %q has broken channels: %w", row.ID, err)
		}
	}
	return domain.Reminder{
		ID:        row.ID,
		Title:     row.Title,
		Note:      row.Note,
		Category:  row.Category,
		Tags:      splitTags(row.Tags),
		Rule:      rule,
		Channels:  channels,
		MaxLevel:  domain.Level(row.MaxLevel),
		Enabled:   row.Enabled,
		FiredAt:   fromUnixMilli(row.FiredAt),
		CreatedAt: fromUnixMilli(row.CreatedAt),
		UpdatedAt: fromUnixMilli(row.UpdatedAt),
	}, nil
}

// reminderFromDomain is the reminder as the file keeps it.
func reminderFromDomain(r domain.Reminder) (reminderRow, error) {
	rule := r.Rule
	// The rule's moment is kept in UTC, so a machine that changes its
	// time zone still fires the same instant.
	rule.At = rule.At.UTC()
	ruleJSON, err := json.Marshal(rule)
	if err != nil {
		return reminderRow{}, fmt.Errorf("store: writing the rule of %q: %w", r.ID, err)
	}
	channels := r.Channels
	if channels == nil {
		channels = []string{}
	}
	channelsJSON, err := json.Marshal(channels)
	if err != nil {
		return reminderRow{}, fmt.Errorf("store: writing the channels of %q: %w", r.ID, err)
	}
	return reminderRow{
		ID:           r.ID,
		Title:        r.Title,
		Note:         r.Note,
		Category:     r.Category,
		Tags:         joinTags(r.Tags),
		RuleJSON:     string(ruleJSON),
		ChannelsJSON: string(channelsJSON),
		MaxLevel:     int(r.MaxLevel),
		Enabled:      r.Enabled,
		FiredAt:      unixMilli(r.FiredAt),
		CreatedAt:    unixMilli(r.CreatedAt),
		UpdatedAt:    unixMilli(r.UpdatedAt),
	}, nil
}

// splitTags reads the tags out of the file's comma-separated column.
func splitTags(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	tags := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			tags = append(tags, p)
		}
	}
	return tags
}

// joinTags writes the tags into the file's comma-separated column.
func joinTags(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	return strings.Join(tags, ",")
}
