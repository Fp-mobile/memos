import { create } from "@bufbuild/protobuf";
import { timestampDate, timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code } from "@connectrpc/connect";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { memoServiceClient } from "@/connect";
import { hasConnectCode } from "@/lib/error";
import { getPendingMemo, subscribeOutbox } from "@/lib/offline/outbox";
import {
  CreateMemoReminderOccurrenceRequestSchema,
  DeleteMemoReminderOccurrenceRequestSchema,
  DeleteMemoReminderRequestSchema,
  GetMemoReminderRequestSchema,
  ListMemoReminderOccurrencesRequestSchema,
  ListMemoRemindersRequestSchema,
  type MemoReminder,
  MemoReminder_Frequency,
  MemoReminder_RecurrenceSchema,
  MemoReminderOccurrenceSchema,
  MemoReminderSchema,
  UpsertMemoReminderRequestSchema,
} from "@/types/proto/api/memo_service_pb";

// Query keys factory for reminder cache management.
export const memoReminderKeys = {
  all: ["memo-reminders"] as const,
  list: () => [...memoReminderKeys.all, "list"] as const,
  detail: (memoName: string) => [...memoReminderKeys.all, "detail", memoName] as const,
  occurrences: (memoName: string, startDate: string) => [...memoReminderKeys.all, "occurrences", memoName, startDate] as const,
  occurrencesOf: (memoName: string) => [...memoReminderKeys.all, "occurrences", memoName] as const,
};

/** The editable fields of a reminder, in the form the dialog keeps them. */
export interface MemoReminderInput {
  remindTime: Date;
  timeZone: string;
  frequency: MemoReminder_Frequency;
  /** ISO weekdays, 1 (Monday) to 7 (Sunday), for a weekly reminder. */
  weekdays: number[];
}

/**
 * Resolves once a new memo has left the outbox, so the server has it and a reminder can be
 * set on it. A memo saved while the server is unreachable waits until it syncs.
 */
export function whenMemoOnServer(memoName: string): Promise<void> {
  return new Promise((resolve) => {
    if (!getPendingMemo(memoName)) {
      resolve();
      return;
    }
    const unsubscribe = subscribeOutbox(() => {
      if (getPendingMemo(memoName)) return;
      unsubscribe();
      resolve();
    });
  });
}

/** The resource name of a memo's reminder: memos/{memo}/reminder. */
export const memoReminderName = (memoName: string) => `${memoName}/reminder`;

/** The browser's IANA time zone, used for reminders the user sets. */
export const browserTimeZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";

/** Formats a date as YYYY-MM-DD in the given IANA time zone. */
export function formatDateInTimeZone(date: Date, timeZone: string): string {
  // en-CA formats dates as YYYY-MM-DD.
  return new Intl.DateTimeFormat("en-CA", { timeZone, year: "numeric", month: "2-digit", day: "2-digit" }).format(date);
}

/**
 * Reports whether the reminder has an occurrence on today's date in its time
 * zone. The server checks this again when an occurrence is marked done.
 */
export function occursToday(reminder: MemoReminder, now = new Date()): boolean {
  if (!reminder.remindTime) return false;
  const timeZone = reminder.timeZone || "UTC";
  const start = timestampDate(reminder.remindTime);
  const today = formatDateInTimeZone(now, timeZone);
  const startDate = formatDateInTimeZone(start, timeZone);
  if (today < startDate) return false;
  if (reminder.recurrence?.untilTime && now > timestampDate(reminder.recurrence.untilTime)) return false;

  const [year, month, day] = today.split("-").map(Number);
  switch (reminder.recurrence?.frequency) {
    case undefined:
      return today === startDate;
    case MemoReminder_Frequency.DAILY:
      return true;
    case MemoReminder_Frequency.WEEKLY: {
      const weekday = new Date(Date.UTC(year, month - 1, day)).getUTCDay() || 7;
      return reminder.recurrence.weekdays.includes(weekday);
    }
    case MemoReminder_Frequency.MONTHLY: {
      const startDay = Number(startDate.slice(8, 10));
      const daysInMonth = new Date(Date.UTC(year, month, 0)).getUTCDate();
      return day === Math.min(startDay, daysInMonth);
    }
    default:
      return false;
  }
}

/** Returns a memo's reminder, or null when it has none. Creator only. */
export function useMemoReminder(memoName: string, options?: { enabled?: boolean }) {
  return useQuery({
    queryKey: memoReminderKeys.detail(memoName),
    queryFn: async () => {
      try {
        return await memoServiceClient.getMemoReminder(create(GetMemoReminderRequestSchema, { name: memoReminderName(memoName) }));
      } catch (error) {
        if (hasConnectCode(error, Code.NotFound)) return null;
        throw error;
      }
    },
    enabled: options?.enabled ?? !!memoName,
  });
}

/** Lists the current user's reminders across all of their memos. */
export function useMemoReminders(options?: { enabled?: boolean }) {
  return useQuery({
    queryKey: memoReminderKeys.list(),
    queryFn: async () => {
      const response = await memoServiceClient.listMemoReminders(create(ListMemoRemindersRequestSchema, {}));
      return response.reminders;
    },
    enabled: options?.enabled ?? true,
  });
}

/** Creates or replaces a memo's reminder. */
export function useUpsertMemoReminder() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ memoName, input }: { memoName: string; input: MemoReminderInput }) => {
      const reminder = create(MemoReminderSchema, {
        name: memoReminderName(memoName),
        remindTime: timestampFromDate(input.remindTime),
        timeZone: input.timeZone,
        recurrence:
          input.frequency === MemoReminder_Frequency.FREQUENCY_UNSPECIFIED
            ? undefined
            : create(MemoReminder_RecurrenceSchema, {
                frequency: input.frequency,
                weekdays: input.frequency === MemoReminder_Frequency.WEEKLY ? input.weekdays : [],
              }),
      });
      return memoServiceClient.upsertMemoReminder(create(UpsertMemoReminderRequestSchema, { reminder }));
    },
    onSuccess: (reminder, { memoName }) => {
      queryClient.setQueryData(memoReminderKeys.detail(memoName), reminder);
      queryClient.invalidateQueries({ queryKey: memoReminderKeys.list() });
    },
  });
}

/** Removes a memo's reminder and its completed occurrences. */
export function useDeleteMemoReminder() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ memoName }: { memoName: string }) => {
      await memoServiceClient.deleteMemoReminder(create(DeleteMemoReminderRequestSchema, { name: memoReminderName(memoName) }));
    },
    onSuccess: (_data, { memoName }) => {
      queryClient.setQueryData(memoReminderKeys.detail(memoName), null);
      queryClient.invalidateQueries({ queryKey: memoReminderKeys.list() });
      queryClient.removeQueries({ queryKey: memoReminderKeys.occurrencesOf(memoName) });
    },
  });
}

/** Lists the completed occurrences of a memo's reminder from a date on. */
export function useMemoReminderOccurrences(memoName: string, startDate: string, options?: { enabled?: boolean }) {
  return useQuery({
    queryKey: memoReminderKeys.occurrences(memoName, startDate),
    queryFn: async () => {
      const response = await memoServiceClient.listMemoReminderOccurrences(
        create(ListMemoReminderOccurrencesRequestSchema, { parent: memoName, startDate }),
      );
      return response.occurrences;
    },
    enabled: options?.enabled ?? !!memoName,
  });
}

/** Marks one occurrence done, or unmarks it. */
export function useToggleMemoReminderOccurrence() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ memoName, date, done }: { memoName: string; date: string; done: boolean }) => {
      if (done) {
        await memoServiceClient.createMemoReminderOccurrence(
          create(CreateMemoReminderOccurrenceRequestSchema, {
            parent: memoName,
            occurrence: create(MemoReminderOccurrenceSchema, { occurrenceDate: date }),
          }),
        );
      } else {
        await memoServiceClient.deleteMemoReminderOccurrence(
          create(DeleteMemoReminderOccurrenceRequestSchema, { name: `${memoName}/reminderOccurrences/${date}` }),
        );
      }
    },
    onSuccess: (_data, { memoName }) => {
      queryClient.invalidateQueries({ queryKey: memoReminderKeys.occurrencesOf(memoName) });
    },
  });
}
