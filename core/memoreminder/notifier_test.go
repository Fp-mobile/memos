package memoreminder

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/store"
)

func TestDueOccurrence(t *testing.T) {
	const zone = "America/Toronto"
	start := mustTime(t, "2027-02-01 09:00", zone)
	savedSec := mustTime(t, "2027-01-31 12:00", zone).Unix()
	reminder := func(frequency string) *store.MemoReminder {
		r := &store.MemoReminder{MemoID: 1, CreatorID: 1, RemindTs: start.Unix(), Timezone: zone, RecurrenceFreq: frequency, UpdatedTs: savedSec}
		require.NoError(t, Normalize(r))
		return r
	}
	unix := func(value string) *int64 {
		tsSec := mustTime(t, value, zone).Unix()
		return &tsSec
	}

	t.Run("not yet due", func(t *testing.T) {
		_, ok, err := DueOccurrence(reminder(""), mustTime(t, "2027-02-01 08:59", zone))
		require.NoError(t, err)
		require.False(t, ok)
	})

	t.Run("one-time reminder comes due once", func(t *testing.T) {
		r := reminder("")
		due, ok, err := DueOccurrence(r, mustTime(t, "2027-02-01 09:01", zone))
		require.NoError(t, err)
		require.True(t, ok)
		require.True(t, due.Equal(start))

		r.NotifiedTs = unix("2027-02-01 09:00")
		_, ok, err = DueOccurrence(r, mustTime(t, "2027-02-01 09:30", zone))
		require.NoError(t, err)
		require.False(t, ok)
	})

	t.Run("daily reminder comes due again the next day", func(t *testing.T) {
		r := reminder(FrequencyDaily)
		r.NotifiedTs = unix("2027-02-01 09:00")
		due, ok, err := DueOccurrence(r, mustTime(t, "2027-02-02 09:00", zone))
		require.NoError(t, err)
		require.True(t, ok)
		require.True(t, due.Equal(mustTime(t, "2027-02-02 09:00", zone)))
	})

	t.Run("only the latest missed occurrence is due", func(t *testing.T) {
		r := reminder(FrequencyDaily)
		r.NotifiedTs = unix("2027-02-01 09:00")
		due, ok, err := DueOccurrence(r, mustTime(t, "2027-02-03 10:00", zone))
		require.NoError(t, err)
		require.True(t, ok)
		require.True(t, due.Equal(mustTime(t, "2027-02-03 09:00", zone)))
	})

	t.Run("occurrences older than a day are skipped", func(t *testing.T) {
		_, ok, err := DueOccurrence(reminder(""), mustTime(t, "2027-02-03 09:01", zone))
		require.NoError(t, err)
		require.False(t, ok)
	})

	t.Run("a time already past when saved does not notify", func(t *testing.T) {
		r := reminder("")
		r.UpdatedTs = mustTime(t, "2027-02-01 09:30", zone).Unix()
		_, ok, err := DueOccurrence(r, mustTime(t, "2027-02-01 09:31", zone))
		require.NoError(t, err)
		require.False(t, ok)
	})

	t.Run("a dismissed reminder stays quiet", func(t *testing.T) {
		r := reminder(FrequencyDaily)
		r.DismissedTs = unix("2027-01-31 13:00")
		_, ok, err := DueOccurrence(r, mustTime(t, "2027-02-01 09:01", zone))
		require.NoError(t, err)
		require.False(t, ok)
	})
}

func TestScheduleLocalDate(t *testing.T) {
	schedule := mustSchedule(t, &store.MemoReminder{MemoID: 1, CreatorID: 1, RemindTs: time.Now().Unix(), Timezone: "America/Toronto"})
	// 03:00 UTC on 1 February is 22:00 on 31 January in Toronto.
	require.Equal(t, "2027-01-31", schedule.LocalDate(time.Date(2027, 2, 1, 3, 0, 0, 0, time.UTC)))
}
