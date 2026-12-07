package memoreminder

import (
	"context"
	"log/slog"
	"time"

	"github.com/pkg/errors"

	storepb "github.com/usememos/memos/proto/gen/store"
	"github.com/usememos/memos/store"
)

// NotifyInterval is how often the notifier looks for reminders that came due.
const NotifyInterval = time.Minute

// catchUp bounds how far back a missed occurrence is still notified, for
// example after the server was down. Older occurrences are skipped.
const catchUp = 24 * time.Hour

// DueOccurrence returns the latest occurrence of the reminder that is due at
// now and was not notified yet, and false when there is none. An occurrence
// is due once its time has passed, but only within the catch-up window and not
// before the reminder was last saved: setting a reminder in the past does not
// notify at once.
func DueOccurrence(reminder *store.MemoReminder, now time.Time) (time.Time, bool, error) {
	if reminder.DismissedTs != nil {
		return time.Time{}, false, nil
	}
	schedule, err := NewSchedule(reminder)
	if err != nil {
		return time.Time{}, false, err
	}
	// Next returns occurrences strictly after its argument.
	after := now.Add(-catchUp)
	if saved := time.Unix(reminder.UpdatedTs, 0); saved.After(after) {
		after = saved
	}
	after = after.Add(-time.Second)
	if reminder.NotifiedTs != nil {
		if notified := time.Unix(*reminder.NotifiedTs, 0); !notified.Before(after) {
			after = notified
		}
	}

	var due time.Time
	for next, ok := schedule.Next(after); ok && !next.After(now); next, ok = schedule.Next(next) {
		due = next
	}
	return due, !due.IsZero(), nil
}

// Notifier puts a notification in a memo creator's inbox when a reminder on
// their memo comes due.
type Notifier struct {
	store *store.Store
}

// NewNotifier returns a notifier that reads reminders from the store.
func NewNotifier(store *store.Store) *Notifier {
	return &Notifier{store: store}
}

// Run notifies due reminders now and then every NotifyInterval, until ctx ends.
func (n *Notifier) Run(ctx context.Context) {
	ticker := time.NewTicker(NotifyInterval)
	defer ticker.Stop()
	for {
		if _, err := n.NotifyDue(ctx, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("failed to send memo reminder notifications", slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// NotifyDue sends one notification for each reminder with an occurrence due
// at now, and returns how many it sent. A reminder that cannot be checked is
// logged and skipped, so it does not hold up the others.
func (n *Notifier) NotifyDue(ctx context.Context, now time.Time) (int, error) {
	reminders, err := n.store.ListMemoReminders(ctx, &store.FindMemoReminder{})
	if err != nil {
		return 0, errors.Wrap(err, "failed to list memo reminders")
	}
	sent := 0
	for _, reminder := range reminders {
		if ctx.Err() != nil {
			return sent, ctx.Err()
		}
		notified, err := n.notify(ctx, reminder, now)
		if err != nil {
			slog.Warn("failed to notify memo reminder",
				slog.Int64("reminder_id", int64(reminder.ID)),
				slog.String("error", err.Error()))
			continue
		}
		if notified {
			sent++
		}
	}
	return sent, nil
}

func (n *Notifier) notify(ctx context.Context, reminder *store.MemoReminder, now time.Time) (bool, error) {
	due, ok, err := DueOccurrence(reminder, now)
	if err != nil || !ok {
		return false, err
	}

	memo, err := n.store.GetMemo(ctx, &store.FindMemo{ID: &reminder.MemoID, ExcludeContent: true})
	if err != nil {
		return false, errors.Wrap(err, "failed to get memo")
	}
	creator, err := n.store.GetUser(ctx, &store.FindUser{ID: &reminder.CreatorID})
	if err != nil {
		return false, errors.Wrap(err, "failed to get reminder creator")
	}
	// An archived memo, or one its creator no longer owns or can use, stays quiet.
	if memo == nil || memo.RowStatus != store.Normal || !CanManage(creator, memo) {
		return false, nil
	}

	// An occurrence already checked off as done needs no reminder.
	schedule, err := NewSchedule(reminder)
	if err != nil {
		return false, err
	}
	date := schedule.LocalDate(due)
	done, err := n.store.ListMemoReminderOccurrences(ctx, &store.FindMemoReminderOccurrence{
		ReminderID: &reminder.ID,
		FromDate:   &date,
		ToDate:     &date,
	})
	if err != nil {
		return false, errors.Wrap(err, "failed to list completed occurrences")
	}

	// Claim the occurrence first, so a second server process never sends it twice.
	claimed, err := n.store.ClaimMemoReminderNotification(ctx, reminder.ID, due.Unix())
	if err != nil {
		return false, errors.Wrap(err, "failed to claim reminder notification")
	}
	if !claimed || len(done) > 0 {
		return false, nil
	}

	if _, err := n.store.CreateInbox(ctx, &store.Inbox{
		SenderID:   creator.ID,
		ReceiverID: creator.ID,
		Status:     store.UNREAD,
		Message: &storepb.InboxMessage{
			Type: storepb.InboxMessage_MEMO_REMINDER,
			Payload: &storepb.InboxMessage_MemoReminder{
				MemoReminder: &storepb.InboxMessage_MemoReminderPayload{
					MemoId:   memo.ID,
					RemindTs: due.Unix(),
				},
			},
		},
	}); err != nil {
		return false, errors.Wrap(err, "failed to create reminder notification")
	}
	return true, nil
}
