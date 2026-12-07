package mysql

import (
	"context"
	"strings"

	"github.com/usememos/memos/store"
)

func (d *DB) UpsertMemoReminder(ctx context.Context, upsert *store.MemoReminder) (*store.MemoReminder, error) {
	stmt := "INSERT INTO `memo_reminder` (`memo_id`, `creator_id`, `remind_ts`, `timezone`, `dismissed_ts`, `recurrence_freq`, `recurrence_weekdays`, `recurrence_until_ts`) " +
		"VALUES (?, ?, ?, ?, ?, ?, ?, ?) " +
		"ON DUPLICATE KEY UPDATE " +
		"`remind_ts` = VALUES(`remind_ts`), `timezone` = VALUES(`timezone`), `dismissed_ts` = VALUES(`dismissed_ts`), " +
		"`recurrence_freq` = VALUES(`recurrence_freq`), `recurrence_weekdays` = VALUES(`recurrence_weekdays`), " +
		"`recurrence_until_ts` = VALUES(`recurrence_until_ts`), `updated_ts` = UNIX_TIMESTAMP()"
	if _, err := d.db.ExecContext(ctx, stmt,
		upsert.MemoID, upsert.CreatorID, upsert.RemindTs, upsert.Timezone, upsert.DismissedTs,
		upsert.RecurrenceFreq, upsert.RecurrenceWeekdays, upsert.RecurrenceUntilTs,
	); err != nil {
		return nil, err
	}
	if err := d.db.QueryRowContext(ctx,
		"SELECT `id`, `created_ts`, `updated_ts` FROM `memo_reminder` WHERE `memo_id` = ?",
		upsert.MemoID,
	).Scan(&upsert.ID, &upsert.CreatedTs, &upsert.UpdatedTs); err != nil {
		return nil, err
	}
	return upsert, nil
}

func (d *DB) ClaimMemoReminderNotification(ctx context.Context, id int32, dueTs int64) (bool, error) {
	result, err := d.db.ExecContext(ctx,
		"INSERT IGNORE INTO `memo_reminder_notification` (`reminder_id`, `notified_ts`) VALUES (?, ?)",
		id, dueTs)
	if err != nil {
		return false, err
	}
	if rows, err := result.RowsAffected(); err != nil || rows > 0 {
		return rows > 0, err
	}
	result, err = d.db.ExecContext(ctx,
		"UPDATE `memo_reminder_notification` SET `notified_ts` = ? WHERE `reminder_id` = ? AND `notified_ts` < ?",
		dueTs, id, dueTs)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func (d *DB) ListMemoReminders(ctx context.Context, find *store.FindMemoReminder) ([]*store.MemoReminder, error) {
	where, args := []string{"1 = 1"}, []any{}

	if find.ID != nil {
		where, args = append(where, "`id` = ?"), append(args, *find.ID)
	}
	if find.MemoID != nil {
		where, args = append(where, "`memo_id` = ?"), append(args, *find.MemoID)
	}
	if find.CreatorID != nil {
		where, args = append(where, "`creator_id` = ?"), append(args, *find.CreatorID)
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
		where, args = append(where, "`id` = ?"), append(args, *delete.ID)
	}
	if delete.MemoID != nil {
		where, args = append(where, "`memo_id` = ?"), append(args, *delete.MemoID)
	}
	_, err := d.db.ExecContext(ctx, "DELETE FROM `memo_reminder` WHERE "+strings.Join(where, " AND "), args...)
	return err
}

func (d *DB) CreateMemoReminderOccurrence(ctx context.Context, create *store.MemoReminderOccurrence) (*store.MemoReminderOccurrence, error) {
	stmt := "INSERT INTO `memo_reminder_occurrence` (`reminder_id`, `occurrence_date`) VALUES (?, ?) " +
		"ON DUPLICATE KEY UPDATE `done_ts` = `done_ts`"
	if _, err := d.db.ExecContext(ctx, stmt, create.ReminderID, create.OccurrenceDate); err != nil {
		return nil, err
	}
	if err := d.db.QueryRowContext(ctx,
		"SELECT `id`, `done_ts` FROM `memo_reminder_occurrence` WHERE `reminder_id` = ? AND `occurrence_date` = ?",
		create.ReminderID, create.OccurrenceDate,
	).Scan(&create.ID, &create.DoneTs); err != nil {
		return nil, err
	}
	return create, nil
}

func (d *DB) ListMemoReminderOccurrences(ctx context.Context, find *store.FindMemoReminderOccurrence) ([]*store.MemoReminderOccurrence, error) {
	where, args := []string{"1 = 1"}, []any{}

	if find.ReminderID != nil {
		where, args = append(where, "`reminder_id` = ?"), append(args, *find.ReminderID)
	}
	if find.FromDate != nil {
		where, args = append(where, "`occurrence_date` >= ?"), append(args, *find.FromDate)
	}
	if find.ToDate != nil {
		where, args = append(where, "`occurrence_date` <= ?"), append(args, *find.ToDate)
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
		"DELETE FROM `memo_reminder_occurrence` WHERE `reminder_id` = ? AND `occurrence_date` = ?",
		delete.ReminderID, delete.OccurrenceDate)
	return err
}
