import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Button, Checkbox, Dialog, Field, Skeleton } from "@usememos/ui";
import { BellIcon } from "lucide-react";
import { ReminderFields, reminderInputOf, useReminderFields } from "@/components/MemoReminder/ReminderFields";
import {
  formatDateInTimeZone,
  occursToday,
  useDeleteMemoReminder,
  useMemoReminder,
  useMemoReminderOccurrences,
  useToggleMemoReminderOccurrence,
  useUpsertMemoReminder,
} from "@/hooks/useMemoReminderQueries";
import { askForReminderAlertPermission } from "@/lib/reminder-alerts";
import { showErrorToast, toast } from "@/lib/toast";
import type { MemoReminder } from "@/types/proto/api/memo_service_pb";
import { useTranslate } from "@/utils/i18n";

const formatDateTime = (date: Date) => date.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });

interface ReminderFormProps {
  memoName: string;
  reminder: MemoReminder | null;
  onClose: () => void;
}

/** The form for one memo's reminder. Mounted once the current reminder has loaded. */
function ReminderForm({ memoName, reminder, onClose }: ReminderFormProps) {
  const t = useTranslate();
  const upsertReminder = useUpsertMemoReminder();
  const deleteReminder = useDeleteMemoReminder();

  const fields = useReminderFields(reminder ? reminderInputOf(reminder) : undefined);

  const handleSave = async () => {
    const input = fields.toInput();
    if (!input) return;
    askForReminderAlertPermission();
    try {
      await upsertReminder.mutateAsync({ memoName, input });
      toast.add({ title: t("memo.reminder.saved"), type: "success" });
      onClose();
    } catch {
      showErrorToast(t("memo.reminder.save-failed"));
    }
  };

  const handleRemove = async () => {
    try {
      await deleteReminder.mutateAsync({ memoName });
      toast.add({ title: t("memo.reminder.removed"), type: "success" });
      onClose();
    } catch {
      showErrorToast(t("memo.reminder.remove-failed"));
    }
  };

  return (
    <>
      <div className="flex flex-col gap-4 py-2">
        {reminder && <TodayCheckOff memoName={memoName} reminder={reminder} />}

        <ReminderFields fields={fields} />

        {reminder?.nextRemindTime && (
          <p className="mu-caption text-mu-text-secondary">
            {t("memo.reminder.next", { time: formatDateTime(timestampDate(reminder.nextRemindTime)) })}
          </p>
        )}
      </div>

      <Dialog.Footer>
        {reminder && (
          <Button variant="ghost" onClick={handleRemove} loading={deleteReminder.isPending} loadingLabel={t("memo.reminder.remove")}>
            {t("memo.reminder.remove")}
          </Button>
        )}
        <Button variant="primary" onClick={handleSave} loading={upsertReminder.isPending} loadingLabel={t("memo.reminder.save")}>
          {t("memo.reminder.save")}
        </Button>
      </Dialog.Footer>
    </>
  );
}

/** A check-off for today's occurrence, shown only when the reminder falls on today. */
function TodayCheckOff({ memoName, reminder }: { memoName: string; reminder: MemoReminder }) {
  const t = useTranslate();
  const today = formatDateInTimeZone(new Date(), reminder.timeZone || "UTC");
  const showCheckOff = !reminder.dismissTime && occursToday(reminder);
  const { data: occurrences = [], isLoading } = useMemoReminderOccurrences(memoName, today, { enabled: showCheckOff });
  const toggleOccurrence = useToggleMemoReminderOccurrence();

  if (!showCheckOff) return null;
  if (isLoading) return <Skeleton height={20} />;

  const doneToday = occurrences.some((occurrence) => occurrence.occurrenceDate === today);
  const handleChange = async (done: boolean) => {
    try {
      await toggleOccurrence.mutateAsync({ memoName, date: today, done });
    } catch {
      showErrorToast(t("memo.reminder.check-failed"));
    }
  };

  return (
    <Field.Root>
      <Field.Label>
        <Checkbox checked={doneToday} disabled={toggleOccurrence.isPending} onCheckedChange={handleChange} />
        {t("memo.reminder.done-today")}
      </Field.Label>
    </Field.Root>
  );
}

interface MemoReminderPanelProps {
  open: boolean;
  onClose: () => void;
  memoName: string;
}

/** Sets, changes or removes a memo's reminder, and checks off today's occurrence. */
const MemoReminderPanel = ({ open, onClose, memoName }: MemoReminderPanelProps) => {
  const t = useTranslate();
  const { data: reminder, isLoading } = useMemoReminder(memoName, { enabled: open });

  return (
    <Dialog.Root open={open} onOpenChange={(value) => !value && onClose()}>
      <Dialog.Popup closeLabel={t("common.close")}>
        <Dialog.Title className="flex items-center gap-2">
          <BellIcon className="mu-icon" />
          {t("memo.reminder.title")}
        </Dialog.Title>
        <Dialog.Description>{t("memo.reminder.description")}</Dialog.Description>
        {isLoading || reminder === undefined ? (
          <div className="flex flex-col gap-2 py-2" aria-busy="true" aria-label={t("editor.blocks.loading")}>
            <Skeleton height={32} />
            <Skeleton height={32} />
          </div>
        ) : (
          <ReminderForm key={reminder?.updateTime?.seconds.toString() ?? "new"} memoName={memoName} reminder={reminder} onClose={onClose} />
        )}
      </Dialog.Popup>
    </Dialog.Root>
  );
};

export default MemoReminderPanel;
