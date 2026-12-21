package store

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/simpleremind/app/internal/domain"
)

// TransferVersion is the shape of the JSON the app exports and reads.
const TransferVersion = 1

// TransferFile is the readable form of the app's data: reminders
// with their rules, and calendars with their marked days. It is not
// the single-file backup — that is the .db file — but a way to look
// at, edit, and move the data between machines.
type TransferFile struct {
	// Format names the file, so an unrelated JSON is not imported.
	Format string `json:"format"`
	// Version is the shape of this document.
	Version int `json:"version"`
	// ExportedAt is when the document was made.
	ExportedAt time.Time `json:"exportedAt"`
	// Note explains what is fact and what is a derived view.
	Note string `json:"note"`

	Reminders []TransferReminder `json:"reminders"`
	Calendars []TransferCalendar `json:"calendars"`
}

// TransferReminder is one reminder in the readable document.
type TransferReminder struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Note      string   `json:"note,omitempty"`
	Category  string   `json:"category,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	// Rule is the fact: the single source of when the reminder fires.
	Rule domain.RuleSpec `json:"rule"`
	// Cron is a view of the rule, for the reader. It is not read back
	// on import: the rule above is the fact.
	Cron *TransferView `json:"cronView,omitempty"`
	// RRule is a view of the rule, when it came from one.
	RRule *TransferView `json:"rruleView,omitempty"`
	Channels []string   `json:"channels,omitempty"`
	MaxLevel int        `json:"maxLevel"`
	Enabled  bool       `json:"enabled"`
	FiredAt  *time.Time `json:"firedAt,omitempty"`
}

// TransferView is a derived expression, with the reason it may be
// absent. It is written for the reader, never used as the fact.
type TransferView struct {
	Expr string `json:"expr,omitempty"`
	Note string `json:"note,omitempty"`
}

// TransferCalendar is one calendar and its marked days.
type TransferCalendar struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Kind        string              `json:"kind"`
	Region      string              `json:"region,omitempty"`
	Source      string              `json:"source,omitempty"`
	Enabled     bool                `json:"enabled"`
	DataVersion string              `json:"dataVersion,omitempty"`
	Days        []TransferCalendarDay `json:"days,omitempty"`
}

// TransferCalendarDay is one marked day in a calendar.
type TransferCalendarDay struct {
	Date    string `json:"date"`
	DayType string `json:"dayType,omitempty"`
	Name    string `json:"name,omitempty"`
	Note    string `json:"note,omitempty"`
}

// ExportJSON makes the readable document from what the file holds.
func (s *Store) ExportJSON(now time.Time) ([]byte, error) {
	reminders, err := s.ListReminders()
	if err != nil {
		return nil, err
	}
	calendars, err := s.ListCalendars()
	if err != nil {
		return nil, err
	}
	doc := TransferFile{
		Format:     "simple-remind",
		Version:    TransferVersion,
		ExportedAt: now.UTC(),
		Note:       "rule 是触发时刻的唯一事实；cronView / rruleView 只是可读的派生视图，导入时不会被当作规则。",
		Reminders:  make([]TransferReminder, 0, len(reminders)),
		Calendars:  make([]TransferCalendar, 0, len(calendars)),
	}
	for _, r := range reminders {
		item := TransferReminder{
			ID: r.ID, Title: r.Title, Note: r.Note, Category: r.Category,
			Tags: r.Tags, Rule: r.Rule, Channels: r.Channels,
			MaxLevel: int(r.MaxLevel), Enabled: r.Enabled,
		}
		if !r.FiredAt.IsZero() {
			at := r.FiredAt.UTC()
			item.FiredAt = &at
		}
		if cron := domain.ConvertRule(r.Rule); cron.Exists {
			item.Cron = &TransferView{Expr: cron.Expr}
		} else {
			item.Cron = &TransferView{Note: cron.Note}
		}
		if strings.TrimSpace(r.Rule.RRuleExpr) != "" {
			item.RRule = &TransferView{Expr: r.Rule.RRuleExpr}
		}
		doc.Reminders = append(doc.Reminders, item)
	}
	for _, c := range calendars {
		item := TransferCalendar{
			ID: c.ID, Name: c.Name, Kind: c.Kind, Region: c.Region,
			Source: c.Source, Enabled: c.Enabled, DataVersion: c.DataVersion,
		}
		for _, day := range c.Days {
			item.Days = append(item.Days, TransferCalendarDay{
				Date: day.Date, DayType: day.DayType, Name: day.Name, Note: day.Note,
			})
		}
		doc.Calendars = append(doc.Calendars, item)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("store: writing JSON: %w", err)
	}
	return data, nil
}

// ImportResult says how many things a JSON document brought in.
type ImportResult struct {
	Reminders int
	Calendars int
	Days      int
}

// ImportJSON reads a readable document and writes what it holds to
// the file. It is idempotent: an id already in the file is replaced,
// so importing the same document twice does not duplicate anything.
// The whole thing is one transaction; a bad document changes nothing.
func (s *Store) ImportJSON(data []byte) (ImportResult, error) {
	var doc TransferFile
	if err := json.Unmarshal(data, &doc); err != nil {
		return ImportResult{}, fmt.Errorf("store: broken JSON: %w", err)
	}
	if doc.Format != "simple-remind" {
		return ImportResult{}, fmt.Errorf("store: 这不是简单提醒导出的 JSON")
	}
	if doc.Version < 1 || doc.Version > TransferVersion {
		return ImportResult{}, fmt.Errorf("store: 不支持的 JSON 版本 %d", doc.Version)
	}

	// Validate before writing, so a half-good document is refused as
	// a whole rather than leaving the file partially replaced.
	for i, item := range doc.Reminders {
		if strings.TrimSpace(item.ID) == "" {
			return ImportResult{}, fmt.Errorf("store: 第 %d 条提醒没有 id", i+1)
		}
		if strings.TrimSpace(item.Title) == "" {
			return ImportResult{}, fmt.Errorf("store: 第 %d 条提醒没有标题", i+1)
		}
		if item.Rule.Kind == "" {
			return ImportResult{}, fmt.Errorf("store: 提醒 %q 没有规则", item.Title)
		}
	}
	for i, item := range doc.Calendars {
		if strings.TrimSpace(item.ID) == "" {
			return ImportResult{}, fmt.Errorf("store: 第 %d 个日历没有 id", i+1)
		}
		for _, day := range item.Days {
			if !validDayKey(day.Date) {
				return ImportResult{}, fmt.Errorf("store: 日历 %q 的日期 %q 不是 YYYY-MM-DD", item.Name, day.Date)
			}
		}
	}

	result := ImportResult{Reminders: len(doc.Reminders), Calendars: len(doc.Calendars)}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		for _, item := range doc.Reminders {
			row, err := reminderFromDomain(domain.Reminder{
				ID: item.ID, Title: item.Title, Note: item.Note,
				Category: item.Category, Tags: item.Tags, Rule: item.Rule,
				Channels: item.Channels, MaxLevel: domain.Level(item.MaxLevel),
				Enabled: item.Enabled,
				FiredAt: derefTime(item.FiredAt),
				CreatedAt: nowForImport(doc.ExportedAt),
				UpdatedAt: nowForImport(doc.ExportedAt),
			})
			if err != nil {
				return err
			}
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
		}
		for _, item := range doc.Calendars {
			row := calendarRow{
				ID: item.ID, Name: item.Name, Kind: item.Kind,
				Region: item.Region, Source: item.Source, Enabled: item.Enabled,
				DataVersion: item.DataVersion, UpdatedMs: unixMilli(nowForImport(doc.ExportedAt)),
			}
			if row.Source == "" {
				row.Source = "manual"
			}
			if row.UpdatedMs == 0 {
				row.UpdatedMs = unixMilli(doc.ExportedAt)
			}
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
			days := make([]calendarDateRow, 0, len(item.Days))
			seen := map[string]bool{}
			for _, day := range item.Days {
				if seen[day.Date] {
					continue
				}
				seen[day.Date] = true
				dayType := day.DayType
				if dayType == "" {
					dayType = "event"
				}
				days = append(days, calendarDateRow{
					CalendarID: item.ID, Date: day.Date,
					DayType: dayType, Name: day.Name, Note: day.Note,
				})
			}
			result.Days += len(days)
			if err := tx.Where("calendar_id = ?", item.ID).Delete(&calendarDateRow{}).Error; err != nil {
				return err
			}
			if len(days) > 0 {
				if err := tx.Create(&days).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, fmt.Errorf("store: importing JSON: %w", err)
	}
	return result, nil
}

// nowForImport is the document's export time, or the current time
// when the document left it out.
func nowForImport(at time.Time) time.Time {
	if at.IsZero() {
		return time.Now()
	}
	return at
}

// derefTime turns an optional time into a value time.
func derefTime(at *time.Time) time.Time {
	if at == nil {
		return time.Time{}
	}
	return *at
}

// validDayKey says whether a string is a "YYYY-MM-DD" day.
func validDayKey(text string) bool {
	if len(text) != 10 || text[4] != '-' || text[7] != '-' {
		return false
	}
	year, month, day := int(text[0]-'0')*1000+int(text[1]-'0')*100+int(text[2]-'0')*10+int(text[3]-'0'),
		int(text[5]-'0')*10+int(text[6]-'0'),
		int(text[8]-'0')*10+int(text[9]-'0')
	if year < 1970 || month < 1 || month > 12 || day < 1 || day > 31 {
		return false
	}
	_, err := time.Parse("2006-01-02", text)
	return err == nil
}

// SortedReminders sorts a slice of reminders by id, for tests that
// compare exports.
func SortedReminders(list []TransferReminder) {
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
}
