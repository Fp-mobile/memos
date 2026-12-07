package store

import (
	"context"
	"errors"
)

// MemoReminder is a reminder attached to a memo. A non-empty RecurrenceFreq makes it repeat.
type MemoReminder struct {
	ID        int32
	MemoID    int32
	CreatorID int32
	// RemindTs is the reminder time in unix seconds (UTC).
	RemindTs int64
	// Timezone is the IANA timezone name used to compute occurrence dates.
	Timezone string
	// DismissedTs is nil until the reminder has been dismissed.
	DismissedTs *int64

	// RecurrenceFreq is empty for a one-off reminder, otherwise DAILY, WEEKLY or MONTHLY.
	RecurrenceFreq string
	// RecurrenceWeekdays is a comma-separated list of ISO weekdays (1 = Monday to 7 = Sunday).
	RecurrenceWeekdays string
	// RecurrenceUntilTs is nil when the recurrence never ends.
	RecurrenceUntilTs *int64

	CreatedTs int64
	UpdatedTs int64
	// NotifiedTs is the due time of the last occurrence a notification was sent
	// for, or nil when none was. It is read only; see ClaimMemoReminderNotification.
	NotifiedTs *int64
}

// FindMemoReminder is used to filter reminders in list queries.
type FindMemoReminder struct {
	ID        *int32
	MemoID    *int32
	CreatorID *int32
}

// DeleteMemoReminder identifies a reminder to remove.
type DeleteMemoReminder struct {
	ID     *int32
	MemoID *int32
}

// MemoReminderOccurrence records that one occurrence of a reminder was completed.
type MemoReminderOccurrence struct {
	ID         int32
	ReminderID int32
	// OccurrenceDate is YYYY-MM-DD in the reminder's timezone.
	OccurrenceDate string
	DoneTs         int64
}

// FindMemoReminderOccurrence is used to filter occurrences in list queries.
type FindMemoReminderOccurrence struct {
	ReminderID *int32
	// FromDate and ToDate are inclusive YYYY-MM-DD bounds.
	FromDate *string
	ToDate   *string
}

// DeleteMemoReminderOccurrence identifies an occurrence to remove.
type DeleteMemoReminderOccurrence struct {
	ReminderID     int32
	OccurrenceDate string
}

// UpsertMemoReminder creates the reminder for a memo, or replaces its settings if one exists.
func (s *Store) UpsertMemoReminder(ctx context.Context, upsert *MemoReminder) (*MemoReminder, error) {
	if upsert == nil {
		return nil, errors.New("memo reminder is required")
	}
	if upsert.MemoID <= 0 || upsert.CreatorID <= 0 {
		return nil, errors.New("memo reminder requires memo and creator")
	}
	if upsert.RemindTs <= 0 {
		return nil, errors.New("memo reminder requires a reminder time")
	}
	return s.driver.UpsertMemoReminder(ctx, upsert)
}

// ListMemoReminders returns all reminders matching the filter.
func (s *Store) ListMemoReminders(ctx context.Context, find *FindMemoReminder) ([]*MemoReminder, error) {
	return s.driver.ListMemoReminders(ctx, find)
}

// GetMemoReminder returns the first reminder matching the filter, or nil if none found.
func (s *Store) GetMemoReminder(ctx context.Context, find *FindMemoReminder) (*MemoReminder, error) {
	list, err := s.driver.ListMemoReminders(ctx, find)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	return list[0], nil
}

// DeleteMemoReminder removes a reminder and, through the foreign key, its occurrences.
func (s *Store) DeleteMemoReminder(ctx context.Context, delete *DeleteMemoReminder) error {
	if delete == nil || (delete.ID == nil && delete.MemoID == nil) {
		return errors.New("memo reminder deletion requires id or memo")
	}
	return s.driver.DeleteMemoReminder(ctx, delete)
}

// ClaimMemoReminderNotification records that the occurrence due at dueTs is
// being notified. It reports false when that occurrence, or a later one, was
// already claimed, so each occurrence is notified once.
func (s *Store) ClaimMemoReminderNotification(ctx context.Context, id int32, dueTs int64) (bool, error) {
	if id <= 0 || dueTs <= 0 {
		return false, errors.New("memo reminder notification claim requires reminder and due time")
	}
	return s.driver.ClaimMemoReminderNotification(ctx, id, dueTs)
}

// CreateMemoReminderOccurrence marks an occurrence done. Marking it twice is not an error.
func (s *Store) CreateMemoReminderOccurrence(ctx context.Context, create *MemoReminderOccurrence) (*MemoReminderOccurrence, error) {
	if create == nil || create.ReminderID <= 0 || create.OccurrenceDate == "" {
		return nil, errors.New("memo reminder occurrence requires reminder and date")
	}
	return s.driver.CreateMemoReminderOccurrence(ctx, create)
}

// ListMemoReminderOccurrences returns the completed occurrences matching the filter.
func (s *Store) ListMemoReminderOccurrences(ctx context.Context, find *FindMemoReminderOccurrence) ([]*MemoReminderOccurrence, error) {
	return s.driver.ListMemoReminderOccurrences(ctx, find)
}

// DeleteMemoReminderOccurrence unmarks an occurrence.
func (s *Store) DeleteMemoReminderOccurrence(ctx context.Context, delete *DeleteMemoReminderOccurrence) error {
	if delete == nil || delete.ReminderID <= 0 || delete.OccurrenceDate == "" {
		return errors.New("memo reminder occurrence deletion requires reminder and date")
	}
	return s.driver.DeleteMemoReminderOccurrence(ctx, delete)
}
