import { timestampDate } from "@bufbuild/protobuf/wkt";
import { BellIcon, CheckIcon, TrashIcon } from "lucide-react";
import useNavigateTo from "@/hooks/useNavigateTo";
import { useArchiveNotification, useDeleteNotification } from "@/hooks/useUserQueries";
import { handleError } from "@/lib/error";
import { showErrorToast, toast } from "@/lib/toast";
import { cn } from "@/lib/utils";
import { type UserNotification, UserNotification_Status } from "@/types/proto/api/user_service_pb";
import { useTranslate } from "@/utils/i18n";

interface Props {
  notification: UserNotification;
}

const formatDateAt = (t: ReturnType<typeof useTranslate>, date: Date) =>
  t("common.date-at-time", {
    date: date.toLocaleDateString([], { month: "short", day: "numeric" }),
    time: date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }),
  });

/** A reminder the user set on their own memo that came due. */
function MemoReminderMessage({ notification }: Props) {
  const t = useTranslate();
  const archiveNotification = useArchiveNotification();
  const deleteNotification = useDeleteNotification();
  const navigateTo = useNavigateTo();
  const payload = notification.payload?.case === "memoReminder" ? notification.payload.value : undefined;
  const isUnread = notification.status === UserNotification_Status.UNREAD;

  const handleArchiveMessage = async (silence = false) => {
    try {
      await archiveNotification.mutateAsync(notification.name);
      if (!silence) {
        toast.add({ title: t("message.archived-successfully"), type: "success" });
      }
    } catch (error) {
      handleError(error, showErrorToast, { context: "Archive notification" });
    }
  };

  const handleDeleteMessage = async () => {
    try {
      await deleteNotification.mutateAsync(notification.name);
      toast.add({ title: t("message.deleted-successfully"), type: "success" });
    } catch (error) {
      handleError(error, showErrorToast, { context: "Delete notification" });
    }
  };

  if (!payload) return null;

  const handleNavigate = async () => {
    navigateTo(`/${payload.memo}`);
    if (isUnread) {
      await handleArchiveMessage(true);
    }
  };

  const remindTime = payload.remindTime ? timestampDate(payload.remindTime) : undefined;

  return (
    <div
      className={cn(
        "w-full px-5 py-4 border-b border-mu-line/60 last:border-b-0 transition-all duration-200 group relative",
        isUnread ? "bg-mu-primary/[0.03] hover:bg-mu-primary/[0.05]" : "hover:bg-mu-hover",
      )}
    >
      {isUnread && <div className="absolute left-0 top-0 bottom-0 w-0.5 bg-gradient-to-b from-mu-primary to-mu-primary/60" />}

      <div className="flex items-start gap-3">
        <div
          className={cn(
            "w-10 h-10 rounded-full flex items-center justify-center shrink-0",
            isUnread ? "bg-mu-primary text-mu-on-primary" : "bg-mu-well text-mu-text-secondary",
          )}
        >
          <BellIcon className="mu-icon" />
        </div>

        <div className="flex-1 min-w-0">
          <div className="flex items-center justify-between gap-3 mb-1">
            <div className="flex items-center gap-1.5 flex-wrap min-w-0">
              <span className="mu-label text-mu-text/95">{t("inbox.memo-reminder")}</span>
              {remindTime && <span className="mu-caption text-mu-text-secondary/60">{formatDateAt(t, remindTime)}</span>}
            </div>
            <div className="flex items-center gap-1 shrink-0">
              {isUnread ? (
                <button
                  type="button"
                  onClick={() => handleArchiveMessage()}
                  className="p-1.5 hover:bg-mu-primary/10 rounded-mu-lg transition-all duration-150 opacity-0 group-hover:opacity-100"
                  title={t("common.archive")}
                >
                  <CheckIcon className="mu-icon text-mu-text-secondary hover:text-mu-primary transition-colors" />
                </button>
              ) : (
                <button
                  type="button"
                  onClick={handleDeleteMessage}
                  className="p-1.5 hover:bg-mu-danger-soft rounded-mu-lg transition-all duration-150 opacity-0 group-hover:opacity-100"
                  title={t("common.delete")}
                >
                  <TrashIcon className="mu-icon text-mu-text-secondary hover:text-mu-danger transition-colors" />
                </button>
              )}
            </div>
          </div>

          <button
            type="button"
            onClick={handleNavigate}
            className="w-full p-2 text-left sm:p-3 rounded-mu-lg bg-mu-well/50 hover:bg-mu-hover cursor-pointer border border-mu-edge transition-colors duration-200 mu-focus focus-visible:border-mu-focus"
          >
            <p className="mu-label-sm text-mu-primary/60 mb-1 uppercase tracking-wider">{t("inbox.memo-heading")}</p>
            <p className="mu-body text-mu-text/90 line-clamp-2">
              {payload.memoSnippet || <span className="italic text-mu-text-secondary/50">{t("inbox.empty-memo")}</span>}
            </p>
          </button>
        </div>
      </div>
    </div>
  );
}

export default MemoReminderMessage;
