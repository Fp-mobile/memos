package postgres

import (
	"context"
	"strconv"
	"strings"

	"github.com/usememos/memos/store"
)

func (d *DB) UpsertMemoReminder(ctx context.Context, upsert *store.MemoReminder) (*store.MemoReminder, error) {
	stmt := "INSERT INTO memo_reminder (memo_id, creator_id, remind_ts, timezone, dismissed_ts, recurrence_freq, recurrence_weekdays, recurrence_until_ts) " +
		"VALUES (" + placeholders(8) + ") " +
		"ON CONFLICT (memo_id) DO UPDATE SET " +
		"remind_ts = EXCLUDED.remind_ts, timezone = EXCLUDED.timezone, dismissed_ts = EXCLUDED.dismissed_ts, " +
		"recurrence_freq = EXCLUDED.recurrence_freq, recurrence_weekdays = EXCLUDED.recurrence_weekdays, " +
		"recurrence_until_ts = EXCLUDED.recurrence_until_ts, updated_ts = EXTRACT(EPOCH FROM NOW()) " +
		"RETURNING id, created_ts, updated_ts"
	if err := d.db.QueryRowContext(ctx, stmt,
		upsert.MemoID, upsert.CreatorID, upsert.RemindTs, upsert.Timezone, upsert.DismissedTs,
		upsert.RecurrenceFreq, upsert.RecurrenceWeekdays, upsert.RecurrenceUntilTs,
	).Scan(&upsert.ID, &upsert.CreatedTs, &upsert.UpdatedTs); err != nil {
		return nil, err
	}
	return upsert, nil
}

func (d *DB) ClaimMemoReminderNotification(ctx context.Context, id int32, dueTs int64) (bool, error) {
	result, err := d.db.ExecContext(ctx,
		"INSERT INTO memo_reminder_notification (reminder_id, notified_ts) VALUES ($1, $2) ON CONFLICT (reminder_id) DO NOTHING",
		id, dueTs)
	if err != nil {
		return false, err
	}
	if rows, err := result.RowsAffected(); err != nil || rows > 0 {
		return rows > 0, err
	}
	result, err = d.db.ExecContext(ctx,
		"UPDATE memo_reminder_notification SET notified_ts = $1 WHERE reminder_id = $2 AND notified_ts < $1",
		dueTs, id)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func (d *DB) ListMemoReminders(ctx context.Context, find *store.FindMemoReminder) ([]*store.MemoReminder, error) {
	where, args := []string{"1 = 1"}, []any{}

	if find.ID != nil {
		where, args = append(where, "id = $"+strconv.Itoa(len(args)+1)), append(args, *find.ID)
	}
	if find.MemoID != nil {
		where, args = append(where, "memo_id = $"+strconv.Itoa(len(args)+1)), append(args, *find.MemoID)
	}
	if find.CreatorID != nil {
		where, args = append(where, "creator_id = $"+strconv.Itoa(len(args)+1)), append(args, *find.CreatorID)
	}

	rows, err := d.db.QueryContext(ctx, `
		SELECT
			id,
			memo_id,
			creator_id,
			remind_ts,
			timezone,
			dismissed_ts,
			recurrence_freq,
			recurrence_weekdays,
			recurrence_until_ts,
			created_ts,
			updated_ts,
			memo_reminder_notification.notified_ts
		FROM memo_reminder
		LEFT JOIN memo_reminder_notification ON memo_reminder_notification.reminder_id = memo_reminder.id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY remind_ts ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []*store.MemoReminder{}
	for rows.Next() {
		reminder := &store.MemoReminder{}
		if err := rows.Scan(
			&reminder.ID,
			&reminder.MemoID,
			&reminder.CreatorID,
			&reminder.RemindTs,
			&reminder.Timezone,
			&reminder.DismissedTs,
			&reminder.RecurrenceFreq,
			&reminder.RecurrenceWeekdays,
			&reminder.RecurrenceUntilTs,
			&reminder.CreatedTs,
			&reminder.UpdatedTs,
			&reminder.NotifiedTs,
		); err != nil {
			return nil, err
		}
		list = append(list, reminder)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (d *DB) DeleteMemoReminder(ctx context.Context, delete *store.DeleteMemoReminder) error {
	where, args := []string{"1 = 1"}, []any{}
	if delete.ID != nil {
		where, args = append(where, "id = $"+strconv.Itoa(len(args)+1)), append(args, *delete.ID)
	}
	if delete.MemoID != nil {
		where, args = append(where, "memo_id = $"+strconv.Itoa(len(args)+1)), append(args, *delete.MemoID)
	}
	_, err := d.db.ExecContext(ctx, "DELETE FROM memo_reminder WHERE "+strings.Join(where, " AND "), args...)
	return err
}

func (d *DB) CreateMemoReminderOccurrence(ctx context.Context, create *store.MemoReminderOccurrence) (*store.MemoReminderOccurrence, error) {
	stmt := "INSERT INTO memo_reminder_occurrence (reminder_id, occurrence_date) VALUES ($1, $2) " +
		"ON CONFLICT (reminder_id, occurrence_date) DO UPDATE SET done_ts = memo_reminder_occurrence.done_ts " +
		"RETURNING id, done_ts"
	if err := d.db.QueryRowContext(ctx, stmt, create.ReminderID, create.OccurrenceDate).Scan(&create.ID, &create.DoneTs); err != nil {
		return nil, err
	}
	return create, nil
}

func (d *DB) ListMemoReminderOccurrences(ctx context.Context, find *store.FindMemoReminderOccurrence) ([]*store.MemoReminderOccurrence, error) {
	where, args := []string{"1 = 1"}, []any{}

	if find.ReminderID != nil {
		where, args = append(where, "reminder_id = $"+strconv.Itoa(len(args)+1)), append(args, *find.ReminderID)
	}
	if find.FromDate != nil {
		where, args = append(where, "occurrence_date >= $"+strconv.Itoa(len(args)+1)), append(args, *find.FromDate)
	}
	if find.ToDate != nil {
		where, args = append(where, "occurrence_date <= $"+strconv.Itoa(len(args)+1)), append(args, *find.ToDate)
	}

	rows, err := d.db.QueryContext(ctx, `
		SELECT
			id,
			reminder_id,
			occurrence_date,
			done_ts
		FROM memo_reminder_occurrence
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY occurrence_date ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []*store.MemoReminderOccurrence{}
	for rows.Next() {
		occurrence := &store.MemoReminderOccurrence{}
		if err := rows.Scan(&occurrence.ID, &occurrence.ReminderID, &occurrence.OccurrenceDate, &occurrence.DoneTs); err != nil {
			return nil, err
		}
		list = append(list, occurrence)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (d *DB) DeleteMemoReminderOccurrence(ctx context.Context, delete *store.DeleteMemoReminderOccurrence) error {
	_, err := d.db.ExecContext(ctx,
		"DELETE FROM memo_reminder_occurrence WHERE reminder_id = $1 AND occurrence_date = $2",
		delete.ReminderID, delete.OccurrenceDate)
	return err
}
