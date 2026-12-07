import { timestampDate } from "@bufbuild/protobuf/wkt";
import { type UserNotification, UserNotification_Status, UserNotification_Type } from "@/types/proto/api/user_service_pb";

// The reminder notifications this browser already announced, so a reload or another tab does not repeat them.
const ALERTED_KEY = "memos.reminder-alerts";
const ALERTED_LIMIT = 200;
// A reminder that arrived longer ago than this is left to the inbox.
const FRESH_MS = 15 * 60 * 1000;

export const readAlerted = (): string[] => {
  try {
    const value = JSON.parse(localStorage.getItem(ALERTED_KEY) ?? "[]");
    return Array.isArray(value) ? value.filter((item): item is string => typeof item === "string") : [];
  } catch {
    return [];
  }
};

export const writeAlerted = (names: string[]) => {
  try {
    localStorage.setItem(ALERTED_KEY, JSON.stringify(names.slice(-ALERTED_LIMIT)));
  } catch {
    // Storage may be full or blocked; the alert then shows again after a reload, which is harmless.
  }
};

/** Whether a notification is a reminder that just came due and was not announced here yet. */
export function isFreshReminder(notification: UserNotification, alerted: ReadonlySet<string>, now = Date.now()): boolean {
  return (
    notification.type === UserNotification_Type.MEMO_REMINDER &&
    notification.status === UserNotification_Status.UNREAD &&
    !alerted.has(notification.name) &&
    !!notification.createTime &&
    now - timestampDate(notification.createTime).getTime() < FRESH_MS
  );
}

/**
 * Asks the browser for permission to show reminders as system notifications. Call it from the
 * click that sets a reminder: browsers only ask in answer to a user's action. Asking again after
 * an answer does nothing.
 */
export function askForReminderAlertPermission() {
  if (typeof Notification === "undefined" || Notification.permission !== "default") return;
  void Notification.requestPermission().catch(() => undefined);
}
