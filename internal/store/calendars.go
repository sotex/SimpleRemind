package store

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"

	"github.com/simpleremind/app/internal/domain"
)

// calendarRow is a calendar as the file holds it.
type calendarRow struct {
	ID          string `gorm:"primaryKey;size:64"`
	Name        string `gorm:"size:128;not null"`
	Kind        string `gorm:"size:32;not null"`
	Region      string `gorm:"size:64;not null"`
	Source      string `gorm:"size:32;not null"`
	Enabled     bool   `gorm:"not null;default:true"`
	DataVersion string `gorm:"size:64;not null"`
	UpdatedMs   int64  `gorm:"column:updated_at;not null"`
}

// TableName is the calendars table's name.
func (calendarRow) TableName() string { return "calendars" }

// calendarDateRow is one marked day in a calendar.
type calendarDateRow struct {
	CalendarID string `gorm:"primaryKey;size:64;column:calendar_id"`
	Date       string `gorm:"primaryKey;size:16"`
	DayType    string `gorm:"size:32;not null;column:day_type"`
	Name       string `gorm:"size:128;not null"`
	Note       string `gorm:"type:text;not null"`
}

// TableName is the calendar_dates table's name.
func (calendarDateRow) TableName() string { return "calendar_dates" }

// ListCalendars returns every calendar, with its marked days, sorted
// by id so the list does not jump around between runs.
func (s *Store) ListCalendars() ([]domain.Calendar, error) {
	var rows []calendarRow
	if err := s.db.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("store: listing calendars: %w", err)
	}
	list := make([]domain.Calendar, 0, len(rows))
	for _, row := range rows {
		c := row.toDomain()
		days, err := s.CalendarDates(row.ID)
		if err != nil {
			return nil, err
		}
		c.Days = days
		list = append(list, c)
	}
	return list, nil
}

// GetCalendar returns one calendar, with its marked days.
func (s *Store) GetCalendar(id string) (domain.Calendar, error) {
	var row calendarRow
	err := s.db.Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Calendar{}, fmt.Errorf("store: no calendar %q", id)
	}
	if err != nil {
		return domain.Calendar{}, fmt.Errorf("store: reading calendar %q: %w", id, err)
	}
	c := row.toDomain()
	days, err := s.CalendarDates(id)
	if err != nil {
		return domain.Calendar{}, err
	}
	c.Days = days
	return c, nil
}

// SaveCalendar writes the calendar's details, replacing what was
// there. Its days are written separately, so changing a name does not
// touch the marked dates.
func (s *Store) SaveCalendar(c domain.Calendar) error {
	row := calendarRow{
		ID:          c.ID,
		Name:        c.Name,
		Kind:        c.Kind,
		Region:      c.Region,
		Source:      c.Source,
		Enabled:     c.Enabled,
		DataVersion: c.DataVersion,
		UpdatedMs:   unixMilli(c.UpdatedAt),
	}
	if row.Source == "" {
		row.Source = "manual"
	}
	if row.UpdatedMs == 0 {
		row.UpdatedMs = unixMilli(time.Now())
	}
	if err := s.db.Save(&row).Error; err != nil {
		return fmt.Errorf("store: saving calendar %q: %w", c.ID, err)
	}
	return nil
}

// DeleteCalendar removes the calendar and all its marked days.
func (s *Store) DeleteCalendar(id string) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("calendar_id = ?", id).Delete(&calendarDateRow{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&calendarRow{}).Error
	})
	if err != nil {
		return fmt.Errorf("store: deleting calendar %q: %w", id, err)
	}
	return nil
}

// CalendarDates returns the marked days of a calendar, sorted by date.
func (s *Store) CalendarDates(id string) ([]domain.CalendarDate, error) {
	var rows []calendarDateRow
	if err := s.db.Where("calendar_id = ?", id).Order("date ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("store: listing days of %q: %w", id, err)
	}
	days := make([]domain.CalendarDate, 0, len(rows))
	for _, row := range rows {
		days = append(days, domain.CalendarDate{
			Date:    row.Date,
			DayType: row.DayType,
			Name:    row.Name,
			Note:    row.Note,
		})
	}
	return days, nil
}

// SetCalendarDates replaces a calendar's marked days with the given
// set. It is one transaction: a half-written calendar would make the
// rule engine see days that were never saved.
func (s *Store) SetCalendarDates(id string, days []domain.CalendarDate) error {
	sort.Slice(days, func(i, j int) bool { return days[i].Date < days[j].Date })
	rows := make([]calendarDateRow, 0, len(days))
	seen := map[string]bool{}
	for _, day := range days {
		if day.Date == "" || seen[day.Date] {
			continue
		}
		seen[day.Date] = true
		dayType := day.DayType
		if dayType == "" {
			dayType = "event"
		}
		rows = append(rows, calendarDateRow{
			CalendarID: id,
			Date:       day.Date,
			DayType:    dayType,
			Name:       day.Name,
			Note:       day.Note,
		})
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("calendar_id = ?", id).Delete(&calendarDateRow{}).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
	if err != nil {
		return fmt.Errorf("store: saving days of %q: %w", id, err)
	}
	return nil
}

// EnsureBuiltinCalendars writes the built-in calendars if they are
// missing. It never overwrites a calendar the user has changed.
func (s *Store) EnsureBuiltinCalendars() error {
	for _, c := range domain.BuiltinCalendars() {
		var count int64
		if err := s.db.Model(&calendarRow{}).Where("id = ?", c.ID).Count(&count).Error; err != nil {
			return fmt.Errorf("store: checking calendar %q: %w", c.ID, err)
		}
		if count > 0 {
			continue
		}
		if err := s.SaveCalendar(c); err != nil {
			return err
		}
	}
	return nil
}

// toDomain reads one calendar row.
func (row calendarRow) toDomain() domain.Calendar {
	return domain.Calendar{
		ID:          row.ID,
		Name:        row.Name,
		Kind:        row.Kind,
		Region:      row.Region,
		Source:      row.Source,
		Enabled:     row.Enabled,
		DataVersion: row.DataVersion,
		UpdatedAt:   fromUnixMilli(row.UpdatedMs),
	}
}
