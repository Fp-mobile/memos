// Package memoreminder holds the rules a memo reminder must meet before it is
// stored, who may manage it, and the schedule of its occurrences.
package memoreminder

import (
	"slices"
	"strconv"
	"strings"
	"time"

	// Embed the IANA time zone database so time zones resolve on hosts without one.
	_ "time/tzdata"

	"github.com/pkg/errors"

	"github.com/usememos/memos/core/access"
	"github.com/usememos/memos/store"
)

// Recurrence frequencies stored in store.MemoReminder.RecurrenceFreq. An empty
// frequency is a one-time reminder.
const (
	FrequencyDaily   = "DAILY"
	FrequencyWeekly  = "WEEKLY"
	FrequencyMonthly = "MONTHLY"
)

// DefaultTimeZone is used when a reminder names no time zone.
const DefaultTimeZone = "UTC"

// DateLayout is the format of an occurrence date.
const DateLayout = "2006-01-02"

// searchDays bounds the search for the next occurrence. Every frequency has an
// occurrence within 62 days: a week for WEEKLY, at most two months for MONTHLY.
const searchDays = 62

// CanManage reports whether the actor may read or change reminders on the memo.
// Reminders are personal: only the memo's active creator may, and instance
// administrators may not manage reminders on other users' memos.
func CanManage(actor *store.User, memo *store.Memo) bool {
	return memo != nil && access.IsActiveUser(actor) && actor.ID == memo.CreatorID
}

// Normalize checks a reminder as it will be stored and fills in defaults: the
// UTC time zone, and for WEEKLY the weekday of the remind time. Weekdays are
// stored sorted and without duplicates. Every error describes invalid input.
func Normalize(reminder *store.MemoReminder) error {
	if reminder.RemindTs <= 0 {
		return errors.New("remind time is required")
	}
	if reminder.Timezone == "" {
		reminder.Timezone = DefaultTimeZone
	}
	loc, err := loadLocation(reminder.Timezone)
	if err != nil {
		return err
	}

	switch reminder.RecurrenceFreq {
	case "":
		if reminder.RecurrenceWeekdays != "" {
			return errors.New("weekdays require a WEEKLY recurrence")
		}
		if reminder.RecurrenceUntilTs != nil {
			return errors.New("an end time requires a recurrence")
		}
		return nil
	case FrequencyDaily, FrequencyMonthly:
		if reminder.RecurrenceWeekdays != "" {
			return errors.New("weekdays require a WEEKLY recurrence")
		}
	case FrequencyWeekly:
		weekdays, err := ParseWeekdays(reminder.RecurrenceWeekdays)
		if err != nil {
			return err
		}
		if len(weekdays) == 0 {
			weekdays = []int{isoWeekday(time.Unix(reminder.RemindTs, 0).In(loc).Weekday())}
		}
		reminder.RecurrenceWeekdays = FormatWeekdays(weekdays)
	default:
		return errors.Errorf("unsupported recurrence frequency %q", reminder.RecurrenceFreq)
	}

	if reminder.RecurrenceUntilTs != nil && *reminder.RecurrenceUntilTs < reminder.RemindTs {
		return errors.New("end time must not be before the remind time")
	}
	return nil
}

// ParseWeekdays parses a stored comma-separated list of ISO weekdays (1 is
// Monday, 7 is Sunday) and returns them sorted and without duplicates.
func ParseWeekdays(value string) ([]int, error) {
	if value == "" {
		return nil, nil
	}
	weekdays := []int{}
	for part := range strings.SplitSeq(value, ",") {
		weekday, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || weekday < 1 || weekday > 7 {
			return nil, errors.Errorf("weekday %q must be between 1 (Monday) and 7 (Sunday)", part)
		}
		weekdays = append(weekdays, weekday)
	}
	slices.Sort(weekdays)
	return slices.Compact(weekdays), nil
}

// FormatWeekdays returns the stored form of ISO weekdays, such as "1,3,5".
func FormatWeekdays(weekdays []int) string {
	parts := make([]string, len(weekdays))
	for i, weekday := range weekdays {
		parts[i] = strconv.Itoa(weekday)
	}
	return strings.Join(parts, ",")
}

// ParseDate parses an occurrence date in YYYY-MM-DD form.
func ParseDate(value string) (time.Time, error) {
	date, err := time.Parse(DateLayout, value)
	if err != nil || date.Format(DateLayout) != value {
		return time.Time{}, errors.Errorf("date %q must be formatted YYYY-MM-DD", value)
	}
	return date, nil
}

// Schedule places a reminder's occurrences in its time zone. Every occurrence
// keeps the local time of day of the first remind time.
type Schedule struct {
	loc       *time.Location
	start     time.Time
	frequency string
	weekdays  []int
	until     *time.Time
}

// NewSchedule returns the schedule of a reminder that passed Normalize.
func NewSchedule(reminder *store.MemoReminder) (*Schedule, error) {
	loc, err := loadLocation(reminder.Timezone)
	if err != nil {
		return nil, err
	}
	weekdays, err := ParseWeekdays(reminder.RecurrenceWeekdays)
	if err != nil {
		return nil, err
	}
	schedule := &Schedule{
		loc:       loc,
		start:     time.Unix(reminder.RemindTs, 0).In(loc),
		frequency: reminder.RecurrenceFreq,
		weekdays:  weekdays,
	}
	if reminder.RecurrenceUntilTs != nil {
		until := time.Unix(*reminder.RecurrenceUntilTs, 0)
		schedule.until = &until
	}
	return schedule, nil
}

// OccursOn reports whether the reminder has an occurrence on the local date,
// given as midnight UTC as ParseDate returns it.
func (s *Schedule) OccursOn(date time.Time) bool {
	if date.Before(civilDate(s.start)) {
		return false
	}
	if s.until != nil && s.at(date).After(*s.until) {
		return false
	}
	switch s.frequency {
	case "":
		return date.Equal(civilDate(s.start))
	case FrequencyDaily:
		return true
	case FrequencyWeekly:
		return slices.Contains(s.weekdays, isoWeekday(date.Weekday()))
	case FrequencyMonthly:
		return date.Day() == min(s.start.Day(), daysIn(date.Year(), date.Month()))
	default:
		return false
	}
}

// Next returns the first occurrence strictly after the given time, and false
// when none is left.
func (s *Schedule) Next(after time.Time) (time.Time, bool) {
	date := civilDate(after.In(s.loc))
	if first := civilDate(s.start); date.Before(first) {
		date = first
	}
	for range searchDays {
		if s.until != nil && s.at(date).After(*s.until) {
			return time.Time{}, false
		}
		if s.OccursOn(date) {
			if at := s.at(date); at.After(after) {
				return at, true
			}
		}
		if s.frequency == "" && date.After(civilDate(s.start)) {
			return time.Time{}, false
		}
		date = date.AddDate(0, 0, 1)
	}
	return time.Time{}, false
}

// CheckCompletable returns an error unless the date is a scheduled occurrence
// that is not after today in the reminder's time zone.
func (s *Schedule) CheckCompletable(date time.Time, now time.Time) error {
	if !s.OccursOn(date) {
		return errors.Errorf("%s is not a scheduled occurrence", date.Format(DateLayout))
	}
	if date.After(civilDate(now.In(s.loc))) {
		return errors.Errorf("%s is in the future", date.Format(DateLayout))
	}
	return nil
}

// LocalDate returns the date of t in the reminder's time zone, in DateLayout form.
func (s *Schedule) LocalDate(t time.Time) string {
	return t.In(s.loc).Format(DateLayout)
}

// at returns the instant of the occurrence on a local date.
func (s *Schedule) at(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), s.start.Hour(), s.start.Minute(), s.start.Second(), 0, s.loc)
}

func loadLocation(name string) (*time.Location, error) {
	if name == "Local" {
		return nil, errors.New("time zone must be an IANA name such as America/Toronto")
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, errors.Errorf("unknown time zone %q", name)
	}
	return loc, nil
}

// civilDate returns the local date of t as midnight UTC, so dates compare
// without time zone effects.
func civilDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func daysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1).Day()
}

func isoWeekday(weekday time.Weekday) int {
	if weekday == time.Sunday {
		return 7
	}
	return int(weekday)
}
