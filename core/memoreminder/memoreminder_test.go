package memoreminder

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/store"
)

func mustTime(t *testing.T, value, zone string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	require.NoError(t, err)
	parsed, err := time.ParseInLocation("2006-01-02 15:04", value, loc)
	require.NoError(t, err)
	return parsed
}

func mustDate(t *testing.T, value string) time.Time {
	t.Helper()
	date, err := ParseDate(value)
	require.NoError(t, err)
	return date
}

func mustSchedule(t *testing.T, reminder *store.MemoReminder) *Schedule {
	t.Helper()
	require.NoError(t, Normalize(reminder))
	schedule, err := NewSchedule(reminder)
	require.NoError(t, err)
	return schedule
}

func TestCanManage(t *testing.T) {
	owner := &store.User{ID: 1, Role: store.RoleUser, RowStatus: store.Normal}
	admin := &store.User{ID: 2, Role: store.RoleAdmin, RowStatus: store.Normal}
	archived := &store.User{ID: 1, Role: store.RoleUser, RowStatus: store.Archived}
	memo := &store.Memo{ID: 10, CreatorID: 1}

	require.True(t, CanManage(owner, memo))
	require.False(t, CanManage(admin, memo), "admins may not manage other users' reminders")
	require.False(t, CanManage(archived, memo))
	require.False(t, CanManage(nil, memo))
	require.False(t, CanManage(owner, nil))
}

func TestNormalize(t *testing.T) {
	remindSec := mustTime(t, "2027-01-06 09:00", "America/Toronto").Unix() // a Wednesday
	untilSec := remindSec - 1

	tests := []struct {
		name     string
		reminder store.MemoReminder
		wantErr  string
		check    func(t *testing.T, r *store.MemoReminder)
	}{
		{
			name:     "one-time defaults to UTC",
			reminder: store.MemoReminder{RemindTs: remindSec},
			check: func(t *testing.T, r *store.MemoReminder) {
				require.Equal(t, DefaultTimeZone, r.Timezone)
			},
		},
		{
			name:     "weekly defaults to the remind weekday",
			reminder: store.MemoReminder{RemindTs: remindSec, Timezone: "America/Toronto", RecurrenceFreq: FrequencyWeekly},
			check: func(t *testing.T, r *store.MemoReminder) {
				require.Equal(t, "3", r.RecurrenceWeekdays)
			},
		},
		{
			name:     "weekly weekdays are sorted and deduplicated",
			reminder: store.MemoReminder{RemindTs: remindSec, RecurrenceFreq: FrequencyWeekly, RecurrenceWeekdays: "5,1,5,3"},
			check: func(t *testing.T, r *store.MemoReminder) {
				require.Equal(t, "1,3,5", r.RecurrenceWeekdays)
			},
		},
		{name: "missing remind time", reminder: store.MemoReminder{}, wantErr: "remind time is required"},
		{name: "unknown time zone", reminder: store.MemoReminder{RemindTs: remindSec, Timezone: "Mars/Olympus"}, wantErr: "unknown time zone"},
		{name: "local time zone", reminder: store.MemoReminder{RemindTs: remindSec, Timezone: "Local"}, wantErr: "IANA name"},
		{name: "unknown frequency", reminder: store.MemoReminder{RemindTs: remindSec, RecurrenceFreq: "HOURLY"}, wantErr: "unsupported recurrence frequency"},
		{name: "weekdays on daily", reminder: store.MemoReminder{RemindTs: remindSec, RecurrenceFreq: FrequencyDaily, RecurrenceWeekdays: "1"}, wantErr: "WEEKLY"},
		{name: "weekdays on one-time", reminder: store.MemoReminder{RemindTs: remindSec, RecurrenceWeekdays: "1"}, wantErr: "WEEKLY"},
		{name: "weekday out of range", reminder: store.MemoReminder{RemindTs: remindSec, RecurrenceFreq: FrequencyWeekly, RecurrenceWeekdays: "0"}, wantErr: "between 1"},
		{name: "end time on one-time", reminder: store.MemoReminder{RemindTs: remindSec, RecurrenceUntilTs: &untilSec}, wantErr: "requires a recurrence"},
		{name: "end before start", reminder: store.MemoReminder{RemindTs: remindSec, RecurrenceFreq: FrequencyDaily, RecurrenceUntilTs: &untilSec}, wantErr: "must not be before"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reminder := tt.reminder
			err := Normalize(&reminder)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.check(t, &reminder)
		})
	}
}

func TestParseDate(t *testing.T) {
	_, err := ParseDate("2027-01-06")
	require.NoError(t, err)
	for _, bad := range []string{"", "2027-1-6", "2027-02-30", "06/01/2027", "2027-01-06T00:00:00Z"} {
		_, err := ParseDate(bad)
		require.Error(t, err, bad)
	}
}

func TestScheduleOccursOn(t *testing.T) {
	startSec := mustTime(t, "2027-01-31 08:30", "America/Toronto").Unix() // a Sunday
	untilSec := mustTime(t, "2027-05-31 08:30", "America/Toronto").Unix()

	oneTime := mustSchedule(t, &store.MemoReminder{RemindTs: startSec, Timezone: "America/Toronto"})
	require.True(t, oneTime.OccursOn(mustDate(t, "2027-01-31")))
	require.False(t, oneTime.OccursOn(mustDate(t, "2027-02-01")))

	daily := mustSchedule(t, &store.MemoReminder{RemindTs: startSec, Timezone: "America/Toronto", RecurrenceFreq: FrequencyDaily, RecurrenceUntilTs: &untilSec})
	require.False(t, daily.OccursOn(mustDate(t, "2027-01-30")), "nothing before the start")
	require.True(t, daily.OccursOn(mustDate(t, "2027-03-14")))
	require.True(t, daily.OccursOn(mustDate(t, "2027-05-31")), "the end time is inclusive")
	require.False(t, daily.OccursOn(mustDate(t, "2027-06-01")))

	weekly := mustSchedule(t, &store.MemoReminder{RemindTs: startSec, Timezone: "America/Toronto", RecurrenceFreq: FrequencyWeekly, RecurrenceWeekdays: "1,3"})
	require.True(t, weekly.OccursOn(mustDate(t, "2027-02-01")))  // Monday
	require.True(t, weekly.OccursOn(mustDate(t, "2027-02-03")))  // Wednesday
	require.False(t, weekly.OccursOn(mustDate(t, "2027-02-02"))) // Tuesday

	monthly := mustSchedule(t, &store.MemoReminder{RemindTs: startSec, Timezone: "America/Toronto", RecurrenceFreq: FrequencyMonthly})
	require.True(t, monthly.OccursOn(mustDate(t, "2027-02-28")), "short months fall on their last day")
	require.False(t, monthly.OccursOn(mustDate(t, "2027-03-28")))
	require.True(t, monthly.OccursOn(mustDate(t, "2027-03-31")))
	require.True(t, monthly.OccursOn(mustDate(t, "2027-04-30")))
}

func TestScheduleNext(t *testing.T) {
	zone := "America/Toronto"
	startSec := mustTime(t, "2027-03-12 08:30", zone).Unix() // a Friday, two days before DST starts

	oneTime := mustSchedule(t, &store.MemoReminder{RemindTs: startSec, Timezone: zone})
	next, ok := oneTime.Next(mustTime(t, "2027-03-01 00:00", zone))
	require.True(t, ok)
	require.Equal(t, startSec, next.Unix())
	_, ok = oneTime.Next(mustTime(t, "2027-03-12 09:00", zone))
	require.False(t, ok, "a past one-time reminder has no next occurrence")

	daily := mustSchedule(t, &store.MemoReminder{RemindTs: startSec, Timezone: zone, RecurrenceFreq: FrequencyDaily})
	next, ok = daily.Next(mustTime(t, "2027-03-13 09:00", zone))
	require.True(t, ok)
	require.Equal(t, mustTime(t, "2027-03-14 08:30", zone), next, "local time of day survives the DST change")

	weekly := mustSchedule(t, &store.MemoReminder{RemindTs: startSec, Timezone: zone, RecurrenceFreq: FrequencyWeekly, RecurrenceWeekdays: "1"})
	next, ok = weekly.Next(mustTime(t, "2027-03-12 09:00", zone))
	require.True(t, ok)
	require.Equal(t, mustTime(t, "2027-03-15 08:30", zone), next)

	untilSec := mustTime(t, "2027-03-13 08:30", zone).Unix()
	ending := mustSchedule(t, &store.MemoReminder{RemindTs: startSec, Timezone: zone, RecurrenceFreq: FrequencyDaily, RecurrenceUntilTs: &untilSec})
	_, ok = ending.Next(mustTime(t, "2027-03-13 09:00", zone))
	require.False(t, ok, "no occurrence after the end time")
}

func TestScheduleCheckCompletable(t *testing.T) {
	zone := "America/Toronto"
	startSec := mustTime(t, "2027-01-04 08:00", zone).Unix() // a Monday
	schedule := mustSchedule(t, &store.MemoReminder{RemindTs: startSec, Timezone: zone, RecurrenceFreq: FrequencyWeekly, RecurrenceWeekdays: "1"})
	now := mustTime(t, "2027-01-11 07:00", zone) // Monday, before the reminder fires

	require.NoError(t, schedule.CheckCompletable(mustDate(t, "2027-01-04"), now))
	require.NoError(t, schedule.CheckCompletable(mustDate(t, "2027-01-11"), now), "today counts even before the reminder fires")
	require.ErrorContains(t, schedule.CheckCompletable(mustDate(t, "2027-01-05"), now), "not a scheduled occurrence")
	require.ErrorContains(t, schedule.CheckCompletable(mustDate(t, "2027-01-18"), now), "in the future")
}
