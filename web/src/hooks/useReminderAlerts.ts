import { useEffect } from "react";
import { useNotifications } from "@/hooks/useUserQueries";
import { isFreshReminder, readAlerted, writeAlerted } from "@/lib/reminder-alerts";
import { toast } from "@/lib/toast";
import router from "@/router";
import { useTranslate } from "@/utils/i18n";

const openMemo = (memoName: string) => {
  void router.navigate(`/${memoName}`);
};

/**
 * Announces a reminder as it arrives in the inbox: a toast in the app, and a system
 * notification when the browser allows them, which shows even while the tab is in the background.
 */
export function useReminderAlerts() {
  const t = useTranslate();
  const { data: notifications } = useNotifications();

  useEffect(() => {
    if (!notifications?.length) return;
    const alerted = readAlerted();
    const alertedSet = new Set(alerted);
    const fresh = notifications.filter((notification) => isFreshReminder(notification, alertedSet));
    if (fresh.length === 0) return;

    for (const notification of fresh) {
      const payload = notification.payload.case === "memoReminder" ? notification.payload.value : undefined;
      if (!payload) continue;
      const title = t("memo.reminder.title");
      const body = payload.memoSnippet || t("inbox.empty-memo");
      toast.add({
        title,
        description: body,
        actionProps: { children: t("memo.reminder.open"), onClick: () => openMemo(payload.memo) },
      });
      if (typeof Notification !== "undefined" && Notification.permission === "granted") {
        try {
          // The tag keeps two open tabs from showing the same reminder twice.
          const systemNotification = new Notification(title, { body, tag: notification.name });
          systemNotification.onclick = () => {
            window.focus();
            openMemo(payload.memo);
            systemNotification.close();
          };
        } catch {
          // Some browsers only allow notifications from a service worker; the toast is enough there.
        }
      }
    }
    writeAlerted([...alerted, ...fresh.map((notification) => notification.name)]);
  }, [notifications, t]);
}
