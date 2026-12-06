import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { describe, expect, it } from "vitest";
import { formatDateInTimeZone, occursToday } from "@/hooks/useMemoReminderQueries";
import { isFreshReminder } from "@/lib/reminder-alerts";
import { MemoReminder_Frequency, MemoReminder_RecurrenceSchema, MemoReminderSchema } from "@/types/proto/api/memo_service_pb";
import { UserNotification_Status, UserNotification_Type, UserNotificationSchema } from "@/types/proto/api/user_service_pb";

// 2027-01-31 13:30 UTC is 08:30 on Sunday 31 January in Toronto.
const start = new Date(Date.UTC(2027, 0, 31, 13, 30));

const reminder = (recurrence?: { frequency: MemoReminder_Frequency; weekdays?: number[]; until?: Date }) =>
  create(MemoReminderSchema, {
    name: "memos/abc/reminder",
    remindTime: timestampFromDate(start),
    timeZone: "America/Toronto",
    recurrence: recurrence
      ? create(MemoReminder_RecurrenceSchema, {
          frequency: recurrence.frequency,
          weekdays: recurrence.weekdays ?? [],
          untilTime: recurrence.until ? timestampFromDate(recurrence.until) : undefined,
        })
      : undefined,
  });

// Noon UTC is the same calendar day in Toronto.
const on = (date: string) => new Date(`${date}T12:00:00Z`);

describe("formatDateInTimeZone", () => {
  it("uses the date in the reminder's time zone", () => {
    const lateEvening = new Date(Date.UTC(2027, 1, 1, 3, 0)); // 22:00 on 31 January in Toronto
    expect(formatDateInTimeZone(lateEvening, "America/Toronto")).toBe("2027-01-31");
    expect(formatDateInTimeZone(lateEvening, "UTC")).toBe("2027-02-01");
  });
});

describe("occursToday", () => {
  it("places a one-time reminder on its own date only", () => {
    expect(occursToday(reminder(), on("2027-01-31"))).toBe(true);
    expect(occursToday(reminder(), on("2027-02-01"))).toBe(false);
  });

  it("repeats daily from the start date", () => {
    const daily = reminder({ frequency: MemoReminder_Frequency.DAILY });
    expect(occursToday(daily, on("2027-01-30"))).toBe(false);
    expect(occursToday(daily, on("2027-03-14"))).toBe(true);
  });

  it("repeats weekly on the chosen ISO weekdays", () => {
    const weekly = reminder({ frequency: MemoReminder_Frequency.WEEKLY, weekdays: [1, 3] });
    expect(occursToday(weekly, on("2027-02-01"))).toBe(true); // Monday
    expect(occursToday(weekly, on("2027-02-02"))).toBe(false); // Tuesday
    expect(occursToday(weekly, on("2027-02-03"))).toBe(true); // Wednesday
  });

  it("falls on the last day of shorter months", () => {
    const monthly = reminder({ frequency: MemoReminder_Frequency.MONTHLY });
    expect(occursToday(monthly, on("2027-02-28"))).toBe(true);
    expect(occursToday(monthly, on("2027-03-28"))).toBe(false);
    expect(occursToday(monthly, on("2027-03-31"))).toBe(true);
  });

  it("stops after the end time", () => {
    const ending = reminder({ frequency: MemoReminder_Frequency.DAILY, until: new Date(Date.UTC(2027, 1, 2, 0, 0)) });
    expect(occursToday(ending, on("2027-02-01"))).toBe(true);
    expect(occursToday(ending, on("2027-02-05"))).toBe(false);
  });
});

describe("isFreshReminder", () => {
  const now = Date.UTC(2027, 1, 1, 14, 0);
  const notification = (overrides: { type?: UserNotification_Type; status?: UserNotification_Status; minutesAgo?: number } = {}) =>
    create(UserNotificationSchema, {
      name: "users/serena/notifications/7",
      type: overrides.type ?? UserNotification_Type.MEMO_REMINDER,
      status: overrides.status ?? UserNotification_Status.UNREAD,
      createTime: timestampFromDate(new Date(now - (overrides.minutesAgo ?? 1) * 60 * 1000)),
    });

  it("announces an unread reminder that just arrived", () => {
    expect(isFreshReminder(notification(), new Set(), now)).toBe(true);
  });

  it("announces each reminder once", () => {
    expect(isFreshReminder(notification(), new Set(["users/serena/notifications/7"]), now)).toBe(false);
  });

  it("leaves old, read and other notifications to the inbox", () => {
    expect(isFreshReminder(notification({ minutesAgo: 30 }), new Set(), now)).toBe(false);
    expect(isFreshReminder(notification({ status: UserNotification_Status.ARCHIVED }), new Set(), now)).toBe(false);
    expect(isFreshReminder(notification({ type: UserNotification_Type.MEMO_COMMENT }), new Set(), now)).toBe(false);
  });
});
