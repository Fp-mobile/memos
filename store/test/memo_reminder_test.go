package test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/store"
)

// TestMemoReminderStore covers reminder upsert, occurrence check-off and cascade delete.
func TestMemoReminderStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ts := NewTestingStore(ctx, t)
	t.Cleanup(func() { require.NoError(t, ts.Close()) })
	user, err := createTestingHostUser(ctx, ts)
	require.NoError(t, err)
	memo, err := ts.CreateMemo(ctx, &store.Memo{UID: "reminder-memo", CreatorID: user.ID, Content: "take meds", Visibility: store.Private})
	require.NoError(t, err)

	reminder, err := ts.UpsertMemoReminder(ctx, &store.MemoReminder{
		MemoID: memo.ID, CreatorID: user.ID, RemindTs: 1800000000, Timezone: "America/Toronto", RecurrenceFreq: "DAILY",
	})
	require.NoError(t, err)
	require.NotZero(t, reminder.ID)

	until := int64(1900000000)
	updated, err := ts.UpsertMemoReminder(ctx, &store.MemoReminder{
		MemoID: memo.ID, CreatorID: user.ID, RemindTs: 1800003600, Timezone: "America/Toronto",
		RecurrenceFreq: "WEEKLY", RecurrenceWeekdays: "3", RecurrenceUntilTs: &until,
	})
	require.NoError(t, err)
	require.Equal(t, reminder.ID, updated.ID, "upsert keeps one reminder per memo")

	list, err := ts.ListMemoReminders(ctx, &store.FindMemoReminder{MemoID: &memo.ID})
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, int64(1800003600), list[0].RemindTs)
	require.Equal(t, "WEEKLY", list[0].RecurrenceFreq)
	require.Equal(t, "3", list[0].RecurrenceWeekdays)
	require.NotNil(t, list[0].RecurrenceUntilTs)
	require.Equal(t, until, *list[0].RecurrenceUntilTs)
	require.Nil(t, list[0].DismissedTs)

	_, err = ts.CreateMemoReminderOccurrence(ctx, &store.MemoReminderOccurrence{ReminderID: reminder.ID, OccurrenceDate: "2027-01-06"})
	require.NoError(t, err)
	_, err = ts.CreateMemoReminderOccurrence(ctx, &store.MemoReminderOccurrence{ReminderID: reminder.ID, OccurrenceDate: "2027-01-06"})
	require.NoError(t, err, "marking an occurrence twice is not an error")
	occurrences, err := ts.ListMemoReminderOccurrences(ctx, &store.FindMemoReminderOccurrence{ReminderID: &reminder.ID})
	require.NoError(t, err)
	require.Len(t, occurrences, 1)

	require.NoError(t, ts.DeleteMemoReminderOccurrence(ctx, &store.DeleteMemoReminderOccurrence{ReminderID: reminder.ID, OccurrenceDate: "2027-01-06"}))
	occurrences, err = ts.ListMemoReminderOccurrences(ctx, &store.FindMemoReminderOccurrence{ReminderID: &reminder.ID})
	require.NoError(t, err)
	require.Empty(t, occurrences)

	_, err = ts.CreateMemoReminderOccurrence(ctx, &store.MemoReminderOccurrence{ReminderID: reminder.ID, OccurrenceDate: "2027-01-13"})
	require.NoError(t, err)
	require.NoError(t, ts.DeleteMemoReminder(ctx, &store.DeleteMemoReminder{MemoID: &memo.ID}))
	occurrences, err = ts.ListMemoReminderOccurrences(ctx, &store.FindMemoReminderOccurrence{ReminderID: &reminder.ID})
	require.NoError(t, err)
	require.Empty(t, occurrences, "deleting a reminder cascades to its occurrences")
}

// TestMemoReminderDeletedWithMemo checks that deleting a memo removes its reminder and occurrences.
func TestMemoReminderDeletedWithMemo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ts := NewTestingStore(ctx, t)
	t.Cleanup(func() { require.NoError(t, ts.Close()) })
	user, err := createTestingHostUser(ctx, ts)
	require.NoError(t, err)
	memo, err := ts.CreateMemo(ctx, &store.Memo{UID: "reminder-memo-delete", CreatorID: user.ID, Content: "water plants", Visibility: store.Private})
	require.NoError(t, err)

	reminder, err := ts.UpsertMemoReminder(ctx, &store.MemoReminder{
		MemoID: memo.ID, CreatorID: user.ID, RemindTs: 1800000000, Timezone: "UTC", RecurrenceFreq: "DAILY",
	})
	require.NoError(t, err)
	_, err = ts.CreateMemoReminderOccurrence(ctx, &store.MemoReminderOccurrence{ReminderID: reminder.ID, OccurrenceDate: "2027-01-06"})
	require.NoError(t, err)

	require.NoError(t, ts.DeleteMemo(ctx, &store.DeleteMemo{ID: memo.ID}))

	reminders, err := ts.ListMemoReminders(ctx, &store.FindMemoReminder{MemoID: &memo.ID})
	require.NoError(t, err)
	require.Empty(t, reminders)
	occurrences, err := ts.ListMemoReminderOccurrences(ctx, &store.FindMemoReminderOccurrence{ReminderID: &reminder.ID})
	require.NoError(t, err)
	require.Empty(t, occurrences)
}

func TestMemoReminderClaimNotification(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ts := NewTestingStore(ctx, t)
	t.Cleanup(func() { require.NoError(t, ts.Close()) })
	user, err := createTestingHostUser(ctx, ts)
	require.NoError(t, err)
	memo, err := ts.CreateMemo(ctx, &store.Memo{UID: "reminder-claim", CreatorID: user.ID, Content: "stretch", Visibility: store.Private})
	require.NoError(t, err)
	reminder, err := ts.UpsertMemoReminder(ctx, &store.MemoReminder{
		MemoID: memo.ID, CreatorID: user.ID, RemindTs: 1800000000, Timezone: "UTC", RecurrenceFreq: "DAILY",
	})
	require.NoError(t, err)

	stored, err := ts.GetMemoReminder(ctx, &store.FindMemoReminder{ID: &reminder.ID})
	require.NoError(t, err)
	require.Nil(t, stored.NotifiedTs)

	claimed, err := ts.ClaimMemoReminderNotification(ctx, reminder.ID, 1800000000)
	require.NoError(t, err)
	require.True(t, claimed)
	claimed, err = ts.ClaimMemoReminderNotification(ctx, reminder.ID, 1800000000)
	require.NoError(t, err)
	require.False(t, claimed, "an occurrence is claimed once")
	claimed, err = ts.ClaimMemoReminderNotification(ctx, reminder.ID, 1799999999)
	require.NoError(t, err)
	require.False(t, claimed, "an earlier occurrence cannot be claimed after a later one")
	claimed, err = ts.ClaimMemoReminderNotification(ctx, reminder.ID, 1800086400)
	require.NoError(t, err)
	require.True(t, claimed)

	stored, err = ts.GetMemoReminder(ctx, &store.FindMemoReminder{ID: &reminder.ID})
	require.NoError(t, err)
	require.NotNil(t, stored.NotifiedTs)
	require.Equal(t, int64(1800086400), *stored.NotifiedTs)

	require.NoError(t, ts.DeleteMemo(ctx, &store.DeleteMemo{ID: memo.ID}))
	var remaining int
	require.NoError(t, ts.GetDriver().GetDB().QueryRowContext(ctx, "SELECT COUNT(*) FROM memo_reminder_notification").Scan(&remaining))
	require.Zero(t, remaining, "deleting the memo removes its notification mark")
}
