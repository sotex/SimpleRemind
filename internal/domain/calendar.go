package domain

import "time"

// Calendar is a calendar the app knows about: the built-in ones and
// the ones the user made.
//
// A calendar does not decide when a reminder fires on its own. A rule
// asks for it through a CalendarFilter, so the same calendar can be
// used as an include ("only these days") or an exclude ("never these
// days").
type Calendar struct {
	ID   string
	Name string
	// Kind is gregorian, workday, lunar, or custom.
	Kind string
	// Region is the place the calendar applies to, "CN" for the
	// built-in workday calendar.
	Region string
	// Source is builtin, manual, or url.
	Source string
	// Enabled says the app may ask this calendar.
	Enabled bool
	// DataVersion is the version of the data, for calendars that
	// come from somewhere else.
	DataVersion string
	UpdatedAt   time.Time
	// Days are the marked dates. The built-in calendars read their
	// days from the app's own data instead.
	Days []CalendarDate
}

// CalendarDate is one marked day in a calendar.
type CalendarDate struct {
	// Date is "2006-01-02".
	Date string
	// DayType is event, holiday, makeup_workday, or custom.
	DayType string
	Name    string
	Note    string
}

// IsBuiltin says whether the calendar came with the app rather than
// from the user. Built-in calendars cannot be deleted.
func (c Calendar) IsBuiltin() bool { return c.Source == "builtin" }

// DateCount is how many days the calendar marks.
func (c Calendar) DateCount() int { return len(c.Days) }

// BuiltinCalendars are the calendars the app starts with. They are
// written into the file on first run so the user sees them alongside
// their own, but their days come from the app's embedded data.
func BuiltinCalendars() []Calendar {
	return []Calendar{
		{
			ID:          "cn-workday",
			Name:        "中国工作日",
			Kind:        "workday",
			Region:      "CN",
			Source:      "builtin",
			Enabled:     true,
			DataVersion: "2024-2027",
		},
		{
			ID:          "lunar",
			Name:        "农历",
			Kind:        "lunar",
			Region:      "CN",
			Source:      "builtin",
			Enabled:     true,
			DataVersion: "lunar-go",
		},
	}
}
