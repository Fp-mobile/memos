# Memo Reminders Design

Status: Unreleased

Date: 2026-12-05

## Summary

A memo's creator can ask to be reminded about it, once or on a schedule: every day, every week on chosen
weekdays, or every month. A reminder is set from the memo's detail page or while the memo is written. When
an occurrence comes due, the server puts a notification in the creator's inbox, and the web app announces it.
On a day with an occurrence, the creator can check it off as done.

## Goals

- Remind the creator of a memo at a time they choose, in their own time zone.
- Repeat daily, weekly on chosen ISO weekdays, or monthly, with an optional end time.
- Let the creator check off one day's occurrence without changing the schedule.
- Deliver each due occurrence once, even with several server processes or after a restart.

## Non-goals

- Reminders on other users' memos. A reminder is personal: only the memo's active creator can manage it,
  and instance administrators cannot manage reminders on other users' memos.
- Email or push delivery. A reminder arrives in the inbox; the browser shows it as a toast and, when the
  user allows it, as a system notification.
- Exceptions to a schedule, such as skipping one date.

## Data model

Three tables, added in migrations `26.12/00` and `26.12/01` for SQLite, MySQL and PostgreSQL.

| Table | Holds |
| --- | --- |
| `memo_reminder` | One row per memo: remind time (unix seconds), IANA time zone, optional dismiss time, and the recurrence: frequency, weekdays such as `1,3,5`, and an optional end time |
| `memo_reminder_occurrence` | The dates (`YYYY-MM-DD` in the reminder's time zone) the creator checked off |
| `memo_reminder_notification` | The due time of the last occurrence that was notified, per reminder |

Every occurrence keeps the local time of day of the first remind time, so a 9:00 reminder stays at 9:00
across daylight saving changes. A monthly reminder on the 31st falls on the last day of shorter months.

## API

Seven `MemoService` methods. The reminder is a singleton under its memo; checked-off occurrences are a
collection under the memo, because the OpenAPI generator cannot produce a usable path for a collection under
a singleton.

| Method | Route |
| --- | --- |
| `GetMemoReminder` | `GET /api/memos/{memo}/reminder` |
| `UpsertMemoReminder` | `PUT /api/memos/{memo}/reminder` |
| `DeleteMemoReminder` | `DELETE /api/memos/{memo}/reminder` |
| `ListMemoReminders` | `GET /api/memos/-/reminders` |
| `ListMemoReminderOccurrences` | `GET /api/memos/{memo}/reminderOccurrences` |
| `CreateMemoReminderOccurrence` | `POST /api/memos/{memo}/reminderOccurrences` |
| `DeleteMemoReminderOccurrence` | `DELETE /api/memos/{memo}/reminderOccurrences/{date}` |

Each reminder in a response carries `next_remind_time`. An occurrence can be checked off only on a scheduled
date that is not in the future. A due reminder arrives as a `UserNotification` of type `MEMO_REMINDER`,
with the memo, a preview of its text, and the occurrence's time.

## Rules

`core/memoreminder` holds the rules, with no HTTP and no SQL:

- `CanManage` allows the memo's active creator only.
- `Normalize` validates a reminder before it is stored and fills defaults: the UTC time zone, and for a
  weekly reminder without weekdays, the weekday of the remind time.
- `Schedule` places occurrences: `OccursOn`, `Next` and `CheckCompletable`.
- `DueOccurrence` returns the latest occurrence that is due and not yet notified. It looks back at most one
  day, and never before the reminder was last saved, so a time set in the past does not notify at once.

## Notification delivery

The server runs a `Notifier` every minute beside its other background jobs. For each reminder with a due
occurrence, it checks that the memo is active, still the creator's, and not checked off for that date. It then
claims the occurrence in `memo_reminder_notification` with an insert, or an update that only moves the time
forward, and creates the inbox entry only when the claim succeeds. A second server process loses the claim,
so each occurrence is notified once. The claim comes before the inbox entry: a failure in between loses one
notification rather than sending it twice.

The web app refetches notifications every minute. `useReminderAlerts` announces each unread reminder that
arrived in the last 15 minutes once per browser, remembered in local storage: a toast with an Open memo
action, and a system notification when the browser allows them. Permission is asked when the user sets a
reminder, because browsers only ask in answer to a user's action.

## Web app

- The memo detail sidebar has a Reminder action for the creator. Its dialog sets the time, the repeat and
  weekdays, checks off today's occurrence, and removes the reminder.
- The memo composer has a bell button that keeps a reminder with the draft. Because a new memo is written to
  the offline outbox first, the reminder is saved once the memo reaches the server.
- The inbox shows a due reminder with the memo's text; opening it archives the notification.

## Tests

- `core/memoreminder`: validation, schedules across time zones, daylight saving and month ends, and which
  occurrence is due.
- `store/test`: reminder storage, cleanup when a memo is deleted, and the notification claim.
- `server/api/test`: the reminder lifecycle through the API, permissions, and a due reminder reaching the inbox
  once.
- `web/tests/memo-reminder.test.ts`: occurrence dates in the reminder's time zone, and which notifications
  are announced.
