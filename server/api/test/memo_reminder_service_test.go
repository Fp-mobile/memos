package test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/usememos/memos/core/memoreminder"
	apipb "github.com/usememos/memos/proto/gen/api"
)

func createReminderTestMemo(userCtx context.Context, t *testing.T, ts *TestService) *apipb.Memo {
	t.Helper()
	memo, err := ts.Service.CreateMemo(userCtx, &apipb.CreateMemoRequest{
		Memo: &apipb.Memo{Content: "take meds", Visibility: apipb.Visibility_PRIVATE},
	})
	require.NoError(t, err)
	return memo
}

func requireCode(t *testing.T, err error, code codes.Code) {
	t.Helper()
	require.Error(t, err)
	require.Equal(t, code, status.Code(err), err.Error())
}

func TestMemoReminder_RecurringLifecycle(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()

	owner, err := ts.CreateRegularUser(ctx, "reminder-owner")
	require.NoError(t, err)
	ownerCtx := ts.CreateUserContext(ctx, owner.ID)
	memo := createReminderTestMemo(ownerCtx, t, ts)
	reminderName := memo.Name + "/reminder"

	_, err = ts.Service.GetMemoReminder(ownerCtx, &apipb.GetMemoReminderRequest{Name: reminderName})
	requireCode(t, err, codes.NotFound)

	start := time.Now().UTC().AddDate(0, 0, -10).Truncate(time.Hour)
	reminder, err := ts.Service.UpsertMemoReminder(ownerCtx, &apipb.UpsertMemoReminderRequest{
		Reminder: &apipb.MemoReminder{
			Name:       reminderName,
			RemindTime: timestamppb.New(start),
			Recurrence: &apipb.MemoReminder_Recurrence{Frequency: apipb.MemoReminder_DAILY},
		},
	})
	require.NoError(t, err)
	require.Equal(t, reminderName, reminder.Name)
	require.Equal(t, "UTC", reminder.TimeZone)
	require.Equal(t, apipb.MemoReminder_DAILY, reminder.Recurrence.Frequency)
	require.NotNil(t, reminder.NextRemindTime)
	require.True(t, reminder.NextRemindTime.AsTime().After(time.Now()))

	listed, err := ts.Service.ListMemoReminders(ownerCtx, &apipb.ListMemoRemindersRequest{})
	require.NoError(t, err)
	require.Len(t, listed.Reminders, 1)
	require.Equal(t, reminderName, listed.Reminders[0].Name)

	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	occurrence, err := ts.Service.CreateMemoReminderOccurrence(ownerCtx, &apipb.CreateMemoReminderOccurrenceRequest{
		Parent:     memo.Name,
		Occurrence: &apipb.MemoReminderOccurrence{OccurrenceDate: yesterday},
	})
	require.NoError(t, err)
	require.Equal(t, memo.Name+"/reminderOccurrences/"+yesterday, occurrence.Name)
	_, err = ts.Service.CreateMemoReminderOccurrence(ownerCtx, &apipb.CreateMemoReminderOccurrenceRequest{
		Parent:     memo.Name,
		Occurrence: &apipb.MemoReminderOccurrence{OccurrenceDate: yesterday},
	})
	require.NoError(t, err, "marking an occurrence twice is not an error")

	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	_, err = ts.Service.CreateMemoReminderOccurrence(ownerCtx, &apipb.CreateMemoReminderOccurrenceRequest{
		Parent:     memo.Name,
		Occurrence: &apipb.MemoReminderOccurrence{OccurrenceDate: tomorrow},
	})
	requireCode(t, err, codes.InvalidArgument)
	beforeStart := start.AddDate(0, 0, -1).Format("2006-01-02")
	_, err = ts.Service.CreateMemoReminderOccurrence(ownerCtx, &apipb.CreateMemoReminderOccurrenceRequest{
		Parent:     memo.Name,
		Occurrence: &apipb.MemoReminderOccurrence{OccurrenceDate: beforeStart},
	})
	requireCode(t, err, codes.InvalidArgument)

	occurrences, err := ts.Service.ListMemoReminderOccurrences(ownerCtx, &apipb.ListMemoReminderOccurrencesRequest{Parent: memo.Name})
	require.NoError(t, err)
	require.Len(t, occurrences.Occurrences, 1)
	occurrences, err = ts.Service.ListMemoReminderOccurrences(ownerCtx, &apipb.ListMemoReminderOccurrencesRequest{Parent: memo.Name, StartDate: tomorrow})
	require.NoError(t, err)
	require.Empty(t, occurrences.Occurrences)

	_, err = ts.Service.DeleteMemoReminderOccurrence(ownerCtx, &apipb.DeleteMemoReminderOccurrenceRequest{Name: occurrence.Name})
	require.NoError(t, err)
	occurrences, err = ts.Service.ListMemoReminderOccurrences(ownerCtx, &apipb.ListMemoReminderOccurrencesRequest{Parent: memo.Name})
	require.NoError(t, err)
	require.Empty(t, occurrences.Occurrences)

	_, err = ts.Service.DeleteMemoReminder(ownerCtx, &apipb.DeleteMemoReminderRequest{Name: reminderName})
	require.NoError(t, err)
	_, err = ts.Service.GetMemoReminder(ownerCtx, &apipb.GetMemoReminderRequest{Name: reminderName})
	requireCode(t, err, codes.NotFound)
}

func TestMemoReminder_UpsertReplacesAndDismisses(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()

	owner, err := ts.CreateRegularUser(ctx, "reminder-replace")
	require.NoError(t, err)
	ownerCtx := ts.CreateUserContext(ctx, owner.ID)
	memo := createReminderTestMemo(ownerCtx, t, ts)
	reminderName := memo.Name + "/reminder"

	remindTime := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	_, err = ts.Service.UpsertMemoReminder(ownerCtx, &apipb.UpsertMemoReminderRequest{
		Reminder: &apipb.MemoReminder{
			Name:       reminderName,
			RemindTime: timestamppb.New(remindTime),
			TimeZone:   "America/Toronto",
			Recurrence: &apipb.MemoReminder_Recurrence{Frequency: apipb.MemoReminder_WEEKLY, Weekdays: []int32{5, 1, 5}},
		},
	})
	require.NoError(t, err)

	oneTime, err := ts.Service.UpsertMemoReminder(ownerCtx, &apipb.UpsertMemoReminderRequest{
		Reminder: &apipb.MemoReminder{Name: reminderName, RemindTime: timestamppb.New(remindTime)},
	})
	require.NoError(t, err)
	require.Nil(t, oneTime.Recurrence, "upsert replaces the whole reminder")
	require.Equal(t, remindTime.Unix(), oneTime.NextRemindTime.AsTime().Unix())

	dismissed, err := ts.Service.UpsertMemoReminder(ownerCtx, &apipb.UpsertMemoReminderRequest{
		Reminder: &apipb.MemoReminder{Name: reminderName, RemindTime: timestamppb.New(remindTime), DismissTime: timestamppb.Now()},
	})
	require.NoError(t, err)
	require.NotNil(t, dismissed.DismissTime)
	require.Nil(t, dismissed.NextRemindTime, "a dismissed reminder does not fire")

	listed, err := ts.Service.ListMemoReminders(ownerCtx, &apipb.ListMemoRemindersRequest{})
	require.NoError(t, err)
	require.Len(t, listed.Reminders, 1, "a memo has one reminder")
}

func TestMemoReminder_WeeklyWeekdaysNormalized(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()

	owner, err := ts.CreateRegularUser(ctx, "reminder-weekly")
	require.NoError(t, err)
	ownerCtx := ts.CreateUserContext(ctx, owner.ID)
	memo := createReminderTestMemo(ownerCtx, t, ts)

	reminder, err := ts.Service.UpsertMemoReminder(ownerCtx, &apipb.UpsertMemoReminderRequest{
		Reminder: &apipb.MemoReminder{
			Name:       memo.Name + "/reminder",
			RemindTime: timestamppb.Now(),
			Recurrence: &apipb.MemoReminder_Recurrence{Frequency: apipb.MemoReminder_WEEKLY, Weekdays: []int32{5, 1, 5}},
		},
	})
	require.NoError(t, err)
	require.Equal(t, []int32{1, 5}, reminder.Recurrence.Weekdays)
}

func TestMemoReminder_InvalidInput(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()

	owner, err := ts.CreateRegularUser(ctx, "reminder-invalid")
	require.NoError(t, err)
	ownerCtx := ts.CreateUserContext(ctx, owner.ID)
	memo := createReminderTestMemo(ownerCtx, t, ts)
	reminderName := memo.Name + "/reminder"

	tests := []struct {
		name     string
		reminder *apipb.MemoReminder
	}{
		{name: "missing remind time", reminder: &apipb.MemoReminder{Name: reminderName}},
		{name: "unknown time zone", reminder: &apipb.MemoReminder{Name: reminderName, RemindTime: timestamppb.Now(), TimeZone: "Mars/Olympus"}},
		{name: "missing frequency", reminder: &apipb.MemoReminder{Name: reminderName, RemindTime: timestamppb.Now(), Recurrence: &apipb.MemoReminder_Recurrence{}}},
		{name: "weekday out of range", reminder: &apipb.MemoReminder{Name: reminderName, RemindTime: timestamppb.Now(), Recurrence: &apipb.MemoReminder_Recurrence{Frequency: apipb.MemoReminder_WEEKLY, Weekdays: []int32{8}}}},
		{name: "bad name", reminder: &apipb.MemoReminder{Name: memo.Name, RemindTime: timestamppb.Now()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ts.Service.UpsertMemoReminder(ownerCtx, &apipb.UpsertMemoReminderRequest{Reminder: tt.reminder})
			requireCode(t, err, codes.InvalidArgument)
		})
	}

	_, err = ts.Service.ListMemoReminderOccurrences(ownerCtx, &apipb.ListMemoReminderOccurrencesRequest{Parent: memo.Name, StartDate: "06/01/2027"})
	requireCode(t, err, codes.InvalidArgument)
}

func TestMemoReminder_OnlyTheMemoCreator(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()

	owner, err := ts.CreateRegularUser(ctx, "reminder-creator")
	require.NoError(t, err)
	other, err := ts.CreateRegularUser(ctx, "reminder-other")
	require.NoError(t, err)
	admin, err := ts.CreateHostUser(ctx, "reminder-admin")
	require.NoError(t, err)
	ownerCtx := ts.CreateUserContext(ctx, owner.ID)
	memo := createReminderTestMemo(ownerCtx, t, ts)
	reminderName := memo.Name + "/reminder"

	_, err = ts.Service.UpsertMemoReminder(ownerCtx, &apipb.UpsertMemoReminderRequest{
		Reminder: &apipb.MemoReminder{Name: reminderName, RemindTime: timestamppb.New(time.Now().Add(time.Hour))},
	})
	require.NoError(t, err)

	for _, user := range []struct {
		name string
		id   int32
	}{{"other user", other.ID}, {"instance admin", admin.ID}} {
		t.Run(user.name, func(t *testing.T) {
			userCtx := ts.CreateUserContext(ctx, user.id)
			_, err := ts.Service.GetMemoReminder(userCtx, &apipb.GetMemoReminderRequest{Name: reminderName})
			requireCode(t, err, codes.PermissionDenied)
			_, err = ts.Service.UpsertMemoReminder(userCtx, &apipb.UpsertMemoReminderRequest{
				Reminder: &apipb.MemoReminder{Name: reminderName, RemindTime: timestamppb.Now()},
			})
			requireCode(t, err, codes.PermissionDenied)
			_, err = ts.Service.DeleteMemoReminder(userCtx, &apipb.DeleteMemoReminderRequest{Name: reminderName})
			requireCode(t, err, codes.PermissionDenied)
			_, err = ts.Service.ListMemoReminderOccurrences(userCtx, &apipb.ListMemoReminderOccurrencesRequest{Parent: memo.Name})
			requireCode(t, err, codes.PermissionDenied)

			listed, err := ts.Service.ListMemoReminders(userCtx, &apipb.ListMemoRemindersRequest{})
			require.NoError(t, err)
			require.Empty(t, listed.Reminders, "other users' reminders are never listed")
		})
	}

	_, err = ts.Service.ListMemoReminders(ctx, &apipb.ListMemoRemindersRequest{})
	requireCode(t, err, codes.Unauthenticated)
}

func TestMemoReminder_NotifiesCreatorWhenDue(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()

	owner, err := ts.CreateRegularUser(ctx, "reminder-notified")
	require.NoError(t, err)
	ownerCtx := ts.CreateUserContext(ctx, owner.ID)
	memo := createReminderTestMemo(ownerCtx, t, ts)

	remindAt := time.Now().UTC().Add(time.Hour).Truncate(time.Minute)
	_, err = ts.Service.UpsertMemoReminder(ownerCtx, &apipb.UpsertMemoReminderRequest{
		Reminder: &apipb.MemoReminder{
			Name:       memo.Name + "/reminder",
			RemindTime: timestamppb.New(remindAt),
			Recurrence: &apipb.MemoReminder_Recurrence{Frequency: apipb.MemoReminder_DAILY},
		},
	})
	require.NoError(t, err)

	notifier := memoreminder.NewNotifier(ts.Store)
	sent, err := notifier.NotifyDue(ctx, time.Now())
	require.NoError(t, err)
	require.Zero(t, sent, "nothing is due before the remind time")

	sent, err = notifier.NotifyDue(ctx, remindAt.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, 1, sent)
	sent, err = notifier.NotifyDue(ctx, remindAt.Add(2*time.Minute))
	require.NoError(t, err)
	require.Zero(t, sent, "an occurrence is notified once")

	notifications, err := ts.Service.ListUserNotifications(ownerCtx, &apipb.ListUserNotificationsRequest{Parent: "users/" + owner.Username})
	require.NoError(t, err)
	require.Len(t, notifications.Notifications, 1)
	notification := notifications.Notifications[0]
	require.Equal(t, apipb.UserNotification_MEMO_REMINDER, notification.Type)
	require.Equal(t, apipb.UserNotification_UNREAD, notification.Status)
	payload := notification.GetMemoReminder()
	require.NotNil(t, payload)
	require.Equal(t, memo.Name, payload.Memo)
	require.Equal(t, "take meds", payload.MemoSnippet)
	require.True(t, payload.RemindTime.AsTime().Equal(remindAt))

	// The next day's occurrence comes due again.
	sent, err = notifier.NotifyDue(ctx, remindAt.Add(24*time.Hour))
	require.NoError(t, err)
	require.Equal(t, 1, sent)
}
