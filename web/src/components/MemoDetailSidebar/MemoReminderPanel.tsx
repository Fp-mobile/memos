import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Button, Checkbox, Dialog, Field, Input, Select, Skeleton, Toggle, ToggleGroup } from "@usememos/ui";
import dayjs from "dayjs";
import { BellIcon } from "lucide-react";
import { useMemo, useState } from "react";
import {
  browserTimeZone,
  formatDateInTimeZone,
  type MemoReminderInput,
  occursToday,
  useDeleteMemoReminder,
  useMemoReminder,
  useMemoReminderOccurrences,
  useToggleMemoReminderOccurrence,
  useUpsertMemoReminder,
} from "@/hooks/useMemoReminderQueries";
import { showErrorToast, toast } from "@/lib/toast";
import { type MemoReminder, MemoReminder_Frequency } from "@/types/proto/api/memo_service_pb";
import { useTranslate } from "@/utils/i18n";

// The value format of a datetime-local input.
const LOCAL_DATE_TIME_FORMAT = "YYYY-MM-DDTHH:mm";

// ISO weekdays, Monday first.
const ISO_WEEKDAYS = [1, 2, 3, 4, 5, 6, 7];

type RepeatOption = "never" | "daily" | "weekly" | "monthly";

const REPEAT_TO_FREQUENCY: Record<RepeatOption, MemoReminder_Frequency> = {
  never: MemoReminder_Frequency.FREQUENCY_UNSPECIFIED,
  daily: MemoReminder_Frequency.DAILY,
  weekly: MemoReminder_Frequency.WEEKLY,
  monthly: MemoReminder_Frequency.MONTHLY,
};

const repeatFromReminder = (reminder: MemoReminder | null | undefined): RepeatOption => {
  switch (reminder?.recurrence?.frequency) {
    case MemoReminder_Frequency.DAILY:
      return "daily";
    case MemoReminder_Frequency.WEEKLY:
      return "weekly";
    case MemoReminder_Frequency.MONTHLY:
      return "monthly";
    default:
      return "never";
  }
};

const isoWeekdayOf = (date: Date) => date.getDay() || 7;

// A short weekday name in the viewer's language. 2024-01-01 was a Monday.
const weekdayLabel = (isoWeekday: number) => new Intl.DateTimeFormat(undefined, { weekday: "short" }).format(new Date(2024, 0, isoWeekday));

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

  const initialTime = reminder?.remindTime ? timestampDate(reminder.remindTime) : dayjs().add(1, "hour").startOf("hour").toDate();
  const [remindAt, setRemindAt] = useState(dayjs(initialTime).format(LOCAL_DATE_TIME_FORMAT));
  const [repeat, setRepeat] = useState<RepeatOption>(repeatFromReminder(reminder));
  const [weekdays, setWeekdays] = useState<string[]>(
    reminder?.recurrence?.weekdays.length ? reminder.recurrence.weekdays.map(String) : [String(isoWeekdayOf(initialTime))],
  );
  const [timeInvalid, setTimeInvalid] = useState(false);

  const repeatOptions = useMemo(
    () => [
      { value: "never", label: t("memo.reminder.repeat-never") },
      { value: "daily", label: t("memo.reminder.repeat-daily") },
      { value: "weekly", label: t("memo.reminder.repeat-weekly") },
      { value: "monthly", label: t("memo.reminder.repeat-monthly") },
    ],
    [t],
  );

  const handleSave = async () => {
    const remindTime = dayjs(remindAt);
    if (!remindAt || !remindTime.isValid()) {
      setTimeInvalid(true);
      return;
    }
    const input: MemoReminderInput = {
      remindTime: remindTime.toDate(),
      timeZone: browserTimeZone(),
      frequency: REPEAT_TO_FREQUENCY[repeat],
      weekdays: weekdays.map(Number),
    };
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

        <Field.Root invalid={timeInvalid}>
          <Field.Label>{t("memo.reminder.remind-at")}</Field.Label>
          <Input
            type="datetime-local"
            value={remindAt}
            onChange={(event) => {
              setRemindAt(event.target.value);
              setTimeInvalid(false);
            }}
          />
          <Field.Description>{t("memo.reminder.time-zone", { zone: browserTimeZone() })}</Field.Description>
          <Field.Error match>{t("memo.reminder.invalid-time")}</Field.Error>
        </Field.Root>

        <Field.Root>
          <Field.Label>{t("memo.reminder.repeat")}</Field.Label>
          <Select.Root value={repeat} items={repeatOptions} onValueChange={(value) => setRepeat(value as RepeatOption)}>
            <Select.Trigger>
              <Select.Value />
            </Select.Trigger>
            <Select.Popup>
              {repeatOptions.map((option) => (
                <Select.Item key={option.value} value={option.value}>
                  {option.label}
                </Select.Item>
              ))}
            </Select.Popup>
          </Select.Root>
        </Field.Root>

        {repeat === "weekly" && (
          <div className="flex flex-col gap-1">
            <p className="mu-label text-mu-text">{t("memo.reminder.weekdays")}</p>
            <ToggleGroup
              multiple
              fullWidth
              value={weekdays}
              onValueChange={(next) => next.length > 0 && setWeekdays(next)}
              aria-label={t("memo.reminder.weekdays")}
            >
              {ISO_WEEKDAYS.map((weekday) => (
                <Toggle key={weekday} value={String(weekday)}>
                  {weekdayLabel(weekday)}
                </Toggle>
              ))}
            </ToggleGroup>
          </div>
        )}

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
